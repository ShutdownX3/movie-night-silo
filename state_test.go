package main

import (
	"context"
	"encoding/json"
	"fmt"
	"sync"
	"testing"
	"time"

	pluginv1 "github.com/Silo-Server/silo-plugin-sdk/pkg/pluginproto/silo/plugin/v1"
	"github.com/Silo-Server/silo-plugin-sdk/pkg/pluginsdk/runtimehost"
)

type memoryStore struct {
	mu   sync.Mutex
	rows map[string]runtimehost.VersionedState
}

func newMemoryStore() *memoryStore {
	return &memoryStore{rows: map[string]runtimehost.VersionedState{}}
}
func (m *memoryStore) ReadInstanceStateVersion(_ context.Context, key string) (runtimehost.VersionedState, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	return m.rows[key], nil
}
func (m *memoryStore) WriteInstanceStateIf(_ context.Context, key string, value []byte, expected int64) (int64, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	v := m.rows[key]
	if v.Version != expected {
		return 0, runtimehost.ErrInstanceStateConflict
	}
	v = runtimehost.VersionedState{Value: append([]byte(nil), value...), Found: true, Version: expected + 1}
	m.rows[key] = v
	return v.Version, nil
}
func req(t *testing.T, r routes, method, path, uid, pid string, primary bool, body any) (int, stateResponse) {
	t.Helper()
	headers := map[string]string{"X-Silo-User-Id": uid, "X-Silo-Profile-Id": pid, "Content-Type": "application/json"}
	if primary {
		headers["X-Silo-Profile-Primary"] = "true"
	}
	raw, _ := json.Marshal(body)
	result, err := r.Handle(context.Background(), &pluginv1.HandleHTTPRequest{Method: method, Path: path, Headers: headers, Body: raw})
	if err != nil {
		t.Fatal(err)
	}
	var s stateResponse
	_ = json.Unmarshal(result.GetBody(), &s)
	return int(result.GetStatusCode()), s
}
func mustState(t *testing.T, r routes, uid, pid string) stateResponse {
	t.Helper()
	code, s := req(t, r, "GET", "/movie-night-state", uid, pid, true, nil)
	if code != 200 {
		t.Fatalf("GET state status %d", code)
	}
	return s
}
func sendAction(t *testing.T, r routes, s stateResponse, a stateAction) (int, stateResponse) {
	t.Helper()
	a.Revision = &s.Revision
	a.CSRF = s.CSRF
	return req(t, r, "POST", "/movie-night-action", "7", "primary", true, a)
}
func mustAction(t *testing.T, r routes, s stateResponse, a stateAction) stateResponse {
	t.Helper()
	code, next := sendAction(t, r, s, a)
	if code != 200 {
		t.Fatalf("%s: HTTP %d", a.Action, code)
	}
	return next
}
func TestHouseholdWorkflow(t *testing.T) {
	store := newMemoryStore()
	r := routes{store: store}
	s := mustState(t, r, "7", "primary")
	if s.Revision != 0 || len(s.Family) != 0 || s.History == nil {
		t.Fatal(s)
	}
	s = mustAction(t, r, s, stateAction{Action: "configure", Family: []string{"Alex", "Jamie", "Sam"}})
	if s.Picker != "Alex" || s.Revision != 1 {
		t.Fatal(s)
	}
	s = mustAction(t, r, s, stateAction{Action: "select", Movie: &movieRef{ID: "movie-tmdb-949", Title: "Heat", Year: 1995}})
	if s.Selected == nil || s.Selected.Title != "Heat" {
		t.Fatal(s)
	}
	// Recreate the plugin handler; read from the persisted store, not memory.
	r = routes{store: store}
	saved := mustState(t, r, "7", "primary")
	if saved.Revision != s.Revision || saved.Selected.ID != "movie-tmdb-949" {
		t.Fatal(saved)
	}
	if code, _ := sendAction(t, r, s, stateAction{Action: "picker", Picker: "Sam"}); code != 422 {
		t.Fatal(code)
	}
	s = mustAction(t, r, s, stateAction{Action: "watched"})
	if s.Picker != "Jamie" || s.Selected != nil || len(s.History) != 1 || s.History[0].Picker != "Alex" || !s.CanUndo {
		t.Fatal(s)
	}
	s = mustAction(t, r, s, stateAction{Action: "undo"})
	if s.Picker != "Alex" || s.Selected == nil || len(s.History) != 0 || s.CanUndo {
		t.Fatal(s)
	}
	s = mustAction(t, r, s, stateAction{Action: "watched"})
	s = mustAction(t, r, s, stateAction{Action: "picker", Picker: "Sam"})
	if s.CanUndo {
		t.Fatal("editing picker must invalidate undo")
	}
	s = mustAction(t, r, s, stateAction{Action: "select", Movie: &movieRef{ID: "movie-tmdb-348", Title: "Alien"}})
	s = mustAction(t, r, s, stateAction{Action: "watched"})
	if s.Picker != "Alex" || len(s.History) != 2 {
		t.Fatal(s)
	}
	if isolated := mustState(t, r, "8", "primary"); len(isolated.Family) != 0 {
		t.Fatal("cross-account leakage")
	}
	if isolated := mustState(t, r, "7", "other-primary"); len(isolated.Family) != 0 {
		t.Fatal("cross-profile leakage")
	}
}
func TestStaleAndConcurrentWrites(t *testing.T) {
	r := routes{store: newMemoryStore()}
	s := mustState(t, r, "7", "primary")
	s = mustAction(t, r, s, stateAction{Action: "configure", Family: []string{"A", "B"}})
	s = mustAction(t, r, s, stateAction{Action: "select", Movie: &movieRef{ID: "movie:a", Title: "A"}})
	results := make(chan int, 2)
	for range 2 {
		go func() { code, _ := sendAction(t, r, s, stateAction{Action: "watched"}); results <- code }()
	}
	first, second := <-results, <-results
	if !((first == 200 && second == 409) || (first == 409 && second == 200)) {
		t.Fatalf("statuses %d %d", first, second)
	}
	n := mustState(t, r, "7", "primary")
	if len(n.History) != 1 || n.Picker != "B" {
		t.Fatal(n)
	}
}
func TestStateAuthorization(t *testing.T) {
	r := routes{store: newMemoryStore()}
	s := mustState(t, r, "7", "primary")
	if code, visitor := req(t, r, "GET", "/movie-night-state", "7", "child", false, nil); code != 200 || visitor.Access.Role != "visitor" || len(visitor.Family) != 0 {
		t.Fatal(code, visitor)
	}
	if code, _ := req(t, r, "GET", "/movie-night-state", "", "", false, nil); code != 401 {
		t.Fatal(code)
	}
	a := stateAction{Action: "configure", Revision: &s.Revision, CSRF: "wrong", Family: []string{"A"}}
	if code, _ := req(t, r, "POST", "/movie-night-action", "7", "primary", true, a); code != 403 {
		t.Fatal(code)
	}
	a.CSRF = s.CSRF
	if code, _ := req(t, r, "POST", "/movie-night-action", "8", "primary", true, a); code != 403 {
		t.Fatal(code)
	}
	if code, _ := req(t, r, "POST", "/movie-night-action", "7", "child", false, a); code != 403 {
		t.Fatal(code)
	}
	if code, _ := req(t, r, "GET", "/movie-night-action", "7", "primary", true, nil); code != 405 {
		t.Fatal(code)
	}
	res, _ := r.Handle(context.Background(), &pluginv1.HandleHTTPRequest{Method: "POST", Path: "/movie-night-action", Headers: map[string]string{"X-Silo-User-Id": "7", "X-Silo-Profile-Id": "primary", "X-Silo-Profile-Primary": "true", "Content-Type": "text/plain"}, Body: []byte("{}")})
	if res.GetStatusCode() != 415 {
		t.Fatal(res.GetStatusCode())
	}
}
func TestInputValidationAndNoSilentDeletion(t *testing.T) {
	s := newHousehold()
	now := time.Now()
	if _, err := transition(s, stateAction{Action: "configure", Family: []string{"Alex", "alex"}}, now); err == nil {
		t.Fatal("duplicate names")
	}
	s, err := transition(s, stateAction{Action: "configure", Family: []string{"A", "B"}}, now)
	if err != nil {
		t.Fatal(err)
	}
	for _, id := range []string{"series:a", "movie:../secret", "movie:a?b"} {
		if _, err := transition(s, stateAction{Action: "select", Movie: &movieRef{ID: id, Title: "x"}}, now); err == nil {
			t.Fatal(id)
		}
	}
	s, err = transition(s, stateAction{Action: "select", Movie: &movieRef{ID: "movie:a", Title: "A"}}, now)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := transition(s, stateAction{Action: "configure", Family: []string{"B"}}, now); err == nil {
		t.Fatal("removed current picker")
	}
	for range maxHistory {
		s.History = append(s.History, watchedEntry{Picker: "A", Movie: *s.Selected, WatchedAt: now.UTC().Format(time.RFC3339)})
	}
	if _, err = transition(s, stateAction{Action: "watched"}, now); err == nil {
		t.Fatal("history silently dropped")
	}
	if len(s.History) != maxHistory {
		t.Fatal("history mutated")
	}
}
func TestCorruptStateNotOverwritten(t *testing.T) {
	m := newMemoryStore()
	r := routes{store: m}
	s := mustState(t, r, "7", "primary")
	s = mustAction(t, r, s, stateAction{Action: "configure", Family: []string{"A"}})
	for key, v := range m.rows {
		v.Value = []byte(`{"schema":999}`)
		m.rows[key] = v
	}
	if code, _ := req(t, r, "GET", "/movie-night-state", "7", "primary", true, nil); code != 500 {
		t.Fatal(code)
	}
	if code, _ := sendAction(t, r, s, stateAction{Action: "configure", Family: []string{"B"}}); code != 500 {
		t.Fatal(code)
	}
	for _, v := range m.rows {
		if string(v.Value) != `{"schema":999}` {
			t.Fatal(fmt.Sprintf("overwritten %s", v.Value))
		}
	}
}
