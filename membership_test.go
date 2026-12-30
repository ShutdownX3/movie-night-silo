package main

import (
	"context"
	"encoding/json"
	"strings"
	"testing"
	"time"

	"github.com/Silo-Server/silo-plugin-sdk/pkg/pluginsdk/httproute"
	"github.com/Silo-Server/silo-plugin-sdk/pkg/pluginsdk/runtimehost"
)

func profileState(t *testing.T, r routes, uid, pid string, primary bool) stateResponse {
	t.Helper()
	status, s := req(t, r, "GET", "/movie-night-state", uid, pid, primary, nil)
	if status != 200 {
		t.Fatalf("GET state: %d", status)
	}
	return s
}
func profileAction(t *testing.T, r routes, uid, pid string, primary bool, s stateResponse, a stateAction, want int) stateResponse {
	t.Helper()
	a.Revision = &s.Revision
	a.CSRF = s.CSRF
	status, next := req(t, r, "POST", "/movie-night-action", uid, pid, primary, a)
	if status != want {
		t.Fatalf("%s %s: got %d want %d", uid, a.Action, status, want)
	}
	return next
}
func TestSharedFamilyWorkflow(t *testing.T) {
	store := newMemoryStore()
	r := routes{store: store, catalog: fakeCatalog{account: "8"}}
	owner := mustState(t, r, "7", "primary")
	owner = mustAction(t, r, owner, stateAction{Action: "configure", Family: []string{"Jamie", "Taylor", "Alex"}})
	owner = mustAction(t, r, owner, stateAction{Action: "select", Movie: &movieRef{ID: "movie-tmdb-949", Title: "Heat", Year: 1995}})
	owner = mustAction(t, r, owner, stateAction{Action: "watched"})
	if owner.Picker != "Taylor" || len(owner.History) != 1 {
		t.Fatal(owner)
	}
	owner = mustAction(t, r, owner, stateAction{Action: "invite", Slot: "Taylor"})
	code := owner.InviteCode
	if !strings.HasPrefix(code, "MN1.") || len(owner.Links) != 0 || owner.Access.Members[1].Status != "invited" {
		t.Fatal("bad invitation response")
	}
	for _, row := range store.rows {
		if strings.Contains(string(row.Value), code) {
			t.Fatal("raw invite stored")
		}
	}
	guest := profileState(t, r, "8", "remote", true)
	if len(guest.Family) != 0 || guest.Access.Role != "owner" {
		t.Fatal("uninvited state leaked")
	}
	guest = profileAction(t, r, "8", "remote", true, guest, stateAction{Action: "configure", Family: []string{"Private rotation"}}, 200)
	guest = profileAction(t, r, "8", "remote", true, guest, stateAction{Action: "join", InviteCode: code}, 200)
	if guest.Access.Role != "member" || guest.Access.Slot != "Taylor" || !guest.Access.CanPick || len(guest.History) != 1 || len(guest.Links) != 0 || guest.InviteCode != "" {
		t.Fatal(guest)
	}
	// Existing personal state survives, but a second device gets the same linked family.
	r = routes{store: store, catalog: fakeCatalog{account: "8"}}
	same := profileState(t, r, "8", "remote", true)
	if same.Access.Slot != "Taylor" || same.Revision != guest.Revision || same.CSRF != guest.CSRF {
		t.Fatal("membership not persisted")
	}
	if other := profileState(t, r, "8", "other", false); other.Access.Role != "visitor" || len(other.History) != 0 {
		t.Fatal("cross-profile access")
	}
	outsider := profileState(t, r, "9", "primary", true)
	profileAction(t, r, "9", "primary", true, outsider, stateAction{Action: "join", InviteCode: code}, 422)
	profileAction(t, r, "8", "remote", true, guest, stateAction{Action: "watched"}, 403)
	profileAction(t, r, "8", "remote", true, guest, stateAction{Action: "configure", Family: []string{"Hacked"}}, 403)
	profileAction(t, r, "8", "remote", true, guest, stateAction{Action: "invite", Slot: "Alex"}, 403)
	profileAction(t, r, "8", "remote", true, guest, stateAction{Action: "select", Movie: &movieRef{ID: "movie-tmdb-949", Title: "Forged"}}, 422)
	// Catalog key must be the guest's, not the organizer's.
	_, _, c := connReq(t, r, "GET", "/movie-night-connection", "8", "remote", nil, nil)
	status, _, _ := connReq(t, r, "POST", "/movie-night-connection-action", "8", "remote", connectionAction{Action: "save", Key: "sa_test_key", Revision: &c.Revision, CSRF: c.CSRF}, nil)
	if status != 200 {
		t.Fatal("guest connection", status)
	}
	profileAction(t, r, "8", "remote", true, guest, stateAction{Action: "select", Movie: &movieRef{ID: "movie-tmdb-999", Title: "Not in library"}}, 404)
	guest = profileAction(t, r, "8", "remote", true, guest, stateAction{Action: "select", Movie: &movieRef{ID: "movie-tmdb-949", Title: "Forged"}}, 200)
	if guest.Selected == nil || guest.Selected.Title != "Heat" {
		t.Fatal("unverified title", guest)
	}
	owner = mustState(t, r, "7", "primary")
	if owner.Selected == nil || owner.Selected.Title != "Heat" || owner.Access.Members[1].Status != "linked" {
		t.Fatal(owner)
	}
	owner = mustAction(t, r, owner, stateAction{Action: "watched"})
	if owner.Picker != "Alex" || len(owner.History) != 2 {
		t.Fatal(owner)
	}
	guest = profileState(t, r, "8", "remote", true)
	if guest.Access.CanPick || guest.CanUndo {
		t.Fatal(guest)
	}
	profileAction(t, r, "8", "remote", true, guest, stateAction{Action: "select", Movie: &movieRef{ID: "movie-tmdb-949", Title: "Heat"}}, 403)
	// Even the organizer cannot silently remove a linked slot via name edit.
	profileAction(t, r, "7", "primary", true, owner, stateAction{Action: "configure", Family: []string{"Alex", "Jamie"}}, 422)
	guest = profileAction(t, r, "8", "remote", true, guest, stateAction{Action: "leave"}, 200)
	if guest.Access.Role != "owner" || len(guest.Family) != 1 || guest.Family[0] != "Private rotation" || len(guest.History) != 0 {
		t.Fatal("personal state lost", guest)
	}
	owner = mustState(t, r, "7", "primary")
	if len(owner.History) != 2 || owner.Access.Members[1].Status != "local" {
		t.Fatal(owner)
	}
	// A revoked/left invitation cannot be replayed.
	profileAction(t, r, "8", "remote", true, guest, stateAction{Action: "join", InviteCode: code}, 422)
}
func TestSharedInviteConcurrencyAndRevocation(t *testing.T) {
	r := routes{store: newMemoryStore()}
	owner := mustState(t, r, "7", "primary")
	owner = mustAction(t, r, owner, stateAction{Action: "configure", Family: []string{"Jamie", "Alex"}})
	owner = mustAction(t, r, owner, stateAction{Action: "invite", Slot: "Jamie"})
	oldCode := owner.InviteCode
	owner = mustAction(t, r, owner, stateAction{Action: "invite", Slot: "Jamie"})
	code := owner.InviteCode
	a := profileState(t, r, "8", "p2", false)
	b := profileState(t, r, "9", "p3", true)
	profileAction(t, r, "8", "p2", false, a, stateAction{Action: "join", InviteCode: oldCode}, 422)
	statuses := make(chan int, 2)
	for _, x := range []struct {
		uid, pid string
		primary  bool
		s        stateResponse
	}{{"8", "p2", false, a}, {"9", "p3", true, b}} {
		go func() {
			status, _ := req(t, r, "POST", "/movie-night-action", x.uid, x.pid, x.primary, stateAction{Action: "join", InviteCode: code, Revision: &x.s.Revision, CSRF: x.s.CSRF})
			statuses <- status
		}()
	}
	x, y := <-statuses, <-statuses
	if !((x == 200 && (y == 409 || y == 422)) || (y == 200 && (x == 409 || x == 422))) {
		t.Fatal(x, y)
	}
	a = profileState(t, r, "8", "p2", false)
	b = profileState(t, r, "9", "p3", true)
	if (a.Access.Role == "member") == (b.Access.Role == "member") {
		t.Fatal("expected exactly one member")
	}
	owner = mustState(t, r, "7", "primary")
	owner = mustAction(t, r, owner, stateAction{Action: "unlink", Slot: "Jamie"})
	if a.Access.Role == "member" {
		profileAction(t, r, "8", "p2", false, a, stateAction{Action: "clear"}, 403)
	}
	if b.Access.Role == "member" {
		profileAction(t, r, "9", "p3", true, b, stateAction{Action: "clear"}, 403)
	}
	if p := profileState(t, r, "8", "p2", false); p.Access.Role != "visitor" || len(p.Family) != 0 {
		t.Fatal(p)
	}
	if p := profileState(t, r, "9", "p3", true); p.Access.Role != "owner" || len(p.Family) != 0 {
		t.Fatal(p)
	}
}
func TestExpiredInvite(t *testing.T) {
	store := newMemoryStore()
	r := routes{store: store}
	owner := mustState(t, r, "7", "primary")
	owner = mustAction(t, r, owner, stateAction{Action: "configure", Family: []string{"Jamie"}})
	owner = mustAction(t, r, owner, stateAction{Action: "invite", Slot: "Jamie"})
	key := stateKey(httproute.Viewer{UserID: 7, ProfileID: "primary"})
	st, _ := store.ReadInstanceStateVersion(context.Background(), key)
	s, err := decodeHousehold(st)
	if err != nil {
		t.Fatal(err)
	}
	s.Links[0].Expires = time.Now().Add(-time.Minute).Unix()
	raw, _ := json.Marshal(s)
	_, err = store.WriteInstanceStateIf(context.Background(), key, raw, st.Version)
	if err != nil {
		t.Fatal(err)
	}
	guest := profileState(t, r, "8", "p2", false)
	profileAction(t, r, "8", "p2", false, guest, stateAction{Action: "join", InviteCode: owner.InviteCode}, 422)
}

func TestOneProfileCannotClaimTwoFamiliesConcurrently(t *testing.T) {
	r := routes{store: newMemoryStore()}
	one := mustState(t, r, "7", "primary")
	one = mustAction(t, r, one, stateAction{Action: "configure", Family: []string{"Jamie"}})
	one = mustAction(t, r, one, stateAction{Action: "invite", Slot: "Jamie"})
	two := profileState(t, r, "11", "p11", true)
	two = profileAction(t, r, "11", "p11", true, two, stateAction{Action: "configure", Family: []string{"Second"}}, 200)
	two = profileAction(t, r, "11", "p11", true, two, stateAction{Action: "invite", Slot: "Second"}, 200)
	member := profileState(t, r, "12", "p12", true)
	statuses := make(chan int, 2)
	for _, code := range []string{one.InviteCode, two.InviteCode} {
		go func() {
			status, _ := req(t, r, "POST", "/movie-night-action", "12", "p12", true, stateAction{Action: "join", InviteCode: code, CSRF: member.CSRF, Revision: &member.Revision})
			statuses <- status
		}()
	}
	a, b := <-statuses, <-statuses
	if !((a == 200 && (b == 403 || b == 409 || b == 422)) || (b == 200 && (a == 403 || a == 409 || a == 422))) {
		t.Fatal(a, b)
	}
	first := mustState(t, r, "7", "primary")
	second := profileState(t, r, "11", "p11", true)
	if (first.Access.Members[0].Status == "linked") == (second.Access.Members[0].Status == "linked") {
		t.Fatal("duplicate or missing link")
	}
}

type failLinkStore struct {
	*memoryStore
	target string
	fail   bool
}

func (f *failLinkStore) WriteInstanceStateIf(ctx context.Context, key string, b []byte, version int64) (int64, error) {
	if f.fail && key == f.target {
		f.fail = false
		return 0, runtimehost.ErrInstanceStateConflict
	}
	return f.memoryStore.WriteInstanceStateIf(ctx, key, b, version)
}
func TestInterruptedJoinDoesNotExposeAndCanRetry(t *testing.T) {
	m := &failLinkStore{memoryStore: newMemoryStore(), target: stateKey(httproute.Viewer{UserID: 7, ProfileID: "primary"})}
	r := routes{store: m}
	owner := mustState(t, r, "7", "primary")
	owner = mustAction(t, r, owner, stateAction{Action: "configure", Family: []string{"Jamie"}})
	owner = mustAction(t, r, owner, stateAction{Action: "invite", Slot: "Jamie"})
	guest := profileState(t, r, "8", "remote", false)
	m.fail = true
	profileAction(t, r, "8", "remote", false, guest, stateAction{Action: "join", InviteCode: owner.InviteCode}, 409)
	guest = profileState(t, r, "8", "remote", false)
	if guest.Access.Role != "visitor" || len(guest.Family) != 0 {
		t.Fatal("partial join leaked household")
	}
	guest = profileAction(t, r, "8", "remote", false, guest, stateAction{Action: "join", InviteCode: owner.InviteCode}, 200)
	if guest.Access.Role != "member" || guest.Access.Slot != "Jamie" {
		t.Fatal("retry failed")
	}
}
