package main

import (
	"context"
	"crypto/hmac"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"errors"
	"slices"
	"strings"
	"time"

	pluginv1 "github.com/Silo-Server/silo-plugin-sdk/pkg/pluginproto/silo/plugin/v1"
	"github.com/Silo-Server/silo-plugin-sdk/pkg/pluginsdk/httproute"
	"github.com/Silo-Server/silo-plugin-sdk/pkg/pluginsdk/runtimehost"
)

const householdPrefix = "movie-night.household.v1."
const membershipPrefix = "movie-night.membership.v1."
const inviteLifetime = 7 * 24 * time.Hour

// Stored invitation digests and linked profile hashes are never included in public state.
// A newly generated bearer invitation is returned once to its organizer.
type memberLink struct {
	Slot    string `json:"slot"`
	Viewer  string `json:"viewer,omitempty"`
	Label   string `json:"label,omitempty"`
	Digest  string `json:"digest"`
	Expires int64  `json:"expires"`
}
type memberStatus struct {
	Slot   string `json:"slot"`
	Status string `json:"status"`
	Label  string `json:"label,omitempty"`
}
type membershipView struct {
	Role    string         `json:"role"`
	Slot    string         `json:"slot,omitempty"`
	CanPick bool           `json:"can_pick"`
	Members []memberStatus `json:"members"`
}
type membershipPointer struct {
	Group  string `json:"group,omitempty"`
	Digest string `json:"digest,omitempty"`
}

func validHash(s string) bool {
	if len(s) != 64 || s != strings.ToLower(s) {
		return false
	}
	_, err := hex.DecodeString(s)
	return err == nil
}
func validGroup(s string) bool {
	return strings.HasPrefix(s, householdPrefix) && validHash(strings.TrimPrefix(s, householdPrefix))
}
func validateLinks(s household) error {
	slots, viewers := map[string]bool{}, map[string]bool{}
	if len(s.Links) > len(s.Family) {
		return errors.New("invalid membership count")
	}
	for _, l := range s.Links {
		if !slices.Contains(s.Family, l.Slot) || slots[l.Slot] || !validHash(l.Digest) || l.Expires <= 0 {
			return errors.New("invalid membership")
		}
		slots[l.Slot] = true
		if l.Viewer != "" {
			if !validHash(l.Viewer) || viewers[l.Viewer] || !validText(l.Label, 240) {
				return errors.New("invalid linked profile")
			}
			viewers[l.Viewer] = true
		} else if l.Label != "" {
			return errors.New("invalid pending invitation")
		}
	}
	return nil
}
func viewerHash(v httproute.Viewer) string { return strings.TrimPrefix(stateKey(v), householdPrefix) }
func pointerKey(v httproute.Viewer) string { return membershipPrefix + viewerHash(v) }
func decodePointer(st runtimehost.VersionedState) (membershipPointer, error) {
	var p membershipPointer
	if !st.Found {
		return p, nil
	}
	if json.Unmarshal(st.Value, &p) != nil || (p.Group != "" && (!validGroup(p.Group) || !validHash(p.Digest))) || (p.Group == "" && p.Digest != "") {
		return p, errors.New("invalid membership pointer")
	}
	return p, nil
}

type householdAccess struct {
	key        string
	stored     runtimehost.VersionedState
	state      household
	role, slot string
	pointer    runtimehost.VersionedState
	pending    bool
}

func resolveHousehold(ctx context.Context, store versionedStore, v httproute.Viewer) (householdAccess, error) {
	a := householdAccess{key: stateKey(v), state: newHousehold(), role: "visitor"}
	pstate, err := store.ReadInstanceStateVersion(ctx, pointerKey(v))
	if err != nil {
		return a, err
	}
	a.pointer = pstate
	p, err := decodePointer(pstate)
	if err != nil {
		return a, err
	}
	if p.Group != "" && p.Group != a.key {
		st, err := store.ReadInstanceStateVersion(ctx, p.Group)
		if err != nil {
			return a, err
		}
		h, err := decodeHousehold(st)
		if err != nil {
			return a, err
		}
		for _, link := range h.Links {
			if link.Digest == p.Digest && link.Viewer == viewerHash(v) {
				a.key, a.stored, a.state, a.role, a.slot = p.Group, st, h, "member", link.Slot
				return a, nil
			}
			if link.Digest == p.Digest && link.Viewer == "" && link.Expires > time.Now().Unix() {
				a.pending = true
			}
		}
		// A revoked or incomplete invitation cannot expose the target's state.
	}
	if !v.ProfilePrimary {
		return a, nil
	}
	a.stored, err = store.ReadInstanceStateVersion(ctx, a.key)
	if err != nil {
		return a, err
	}
	a.state, err = decodeHousehold(a.stored)
	a.role = "owner"
	return a, err
}
func groupCSRF(v httproute.Viewer, key string) string {
	if key == stateKey(v) {
		return csrfFor(v)
	}
	h := hmac.New(sha256.New, csrfSecret)
	h.Write([]byte(stateKey(v) + "\x00" + key))
	return hex.EncodeToString(h.Sum(nil))
}
func publicState(v httproute.Viewer, a householdAccess, code string) stateResponse {
	s := a.state
	view := membershipView{Role: a.role, Slot: a.slot, CanPick: a.role == "owner" || (a.role == "member" && a.slot == s.Picker), Members: []memberStatus{}}
	if a.role == "owner" {
		for _, name := range s.Family {
			status := memberStatus{Slot: name, Status: "local"}
			for _, l := range s.Links {
				if l.Slot == name {
					if l.Viewer != "" {
						status.Status = "linked"
						status.Label = l.Label
					} else if time.Now().Unix() < l.Expires {
						status.Status = "invited"
					} else {
						status.Status = "expired"
					}
				}
			}
			view.Members = append(view.Members, status)
		}
	}
	s.Links = nil
	if a.role != "owner" {
		s.CanUndo = false
	}
	return stateResponse{household: s, Revision: a.stored.Version, CSRF: groupCSRF(v, a.key), Access: &view, InviteCode: code}
}
func saveHousehold(ctx context.Context, store versionedStore, key string, s household, rev int64) (int64, *pluginv1.HandleHTTPResponse) {
	raw, err := json.Marshal(s)
	if err != nil {
		return 0, stateError(500, "Could not encode saved state.")
	}
	if len(raw) > runtimehost.MaxInstanceStateValueBytes {
		return 0, stateError(422, "Storage limit reached. No history was deleted. Export a backup.")
	}
	version, err := store.WriteInstanceStateIf(ctx, key, raw, rev)
	if errors.Is(err, runtimehost.ErrInstanceStateConflict) {
		return 0, stateError(409, "Movie Night changed on another device. Refresh and try again.")
	}
	if err != nil {
		return 0, stateError(503, "Could not confirm the save. Refresh before trying again.")
	}
	return version, nil
}
func newInvitation(group string) (string, string, error) {
	id, err := hex.DecodeString(strings.TrimPrefix(group, householdPrefix))
	if err != nil || len(id) != 32 {
		return "", "", errors.New("invalid group")
	}
	secret := make([]byte, 24)
	if _, err = rand.Read(secret); err != nil {
		return "", "", err
	}
	sum := sha256.Sum256(secret)
	return "MN1." + base64.RawURLEncoding.EncodeToString(append(id, secret...)), hex.EncodeToString(sum[:]), nil
}
func readInvitation(code string) (string, string, bool) {
	code = strings.TrimSpace(code)
	if !strings.HasPrefix(code, "MN1.") || len(code) > 100 {
		return "", "", false
	}
	b, err := base64.RawURLEncoding.DecodeString(strings.TrimPrefix(code, "MN1."))
	if err != nil || len(b) != 56 {
		return "", "", false
	}
	sum := sha256.Sum256(b[32:])
	return householdPrefix + hex.EncodeToString(b[:32]), hex.EncodeToString(sum[:]), true
}
func memberLabel(v httproute.Viewer) string {
	label := strings.TrimSpace(v.ProfileName)
	user := strings.TrimSpace(v.UserName)
	if label == "" {
		label = user
	}
	if user != "" && user != label {
		label = user + " / " + label
	}
	if !validText(label, 240) {
		return "Linked Silo profile"
	}
	return label
}
func (r routes) joinHousehold(ctx context.Context, store versionedStore, v httproute.Viewer, a householdAccess, code string) *pluginv1.HandleHTTPResponse {
	group, digest, ok := readInvitation(code)
	invalid := func() *pluginv1.HandleHTTPResponse {
		return stateError(422, "Invitation is invalid, expired, or has already been used.")
	}
	if !ok || group == stateKey(v) {
		return invalid()
	}
	if a.role == "member" {
		return stateError(422, "Leave your current shared family before joining another.")
	}
	if len(a.state.Links) > 0 {
		return stateError(422, "Remove your own family's invitations and linked members before joining another family.")
	}
	st, err := store.ReadInstanceStateVersion(ctx, group)
	if err != nil {
		return stateError(503, "Could not read invitation.")
	}
	target, err := decodeHousehold(st)
	if err != nil {
		return stateError(500, "Could not read invitation.")
	}
	index := -1
	for i, l := range target.Links {
		if l.Viewer == viewerHash(v) && !hmac.Equal([]byte(l.Digest), []byte(digest)) {
			return stateError(422, "Your Silo profile already has a slot in that family.")
		}
		if hmac.Equal([]byte(l.Digest), []byte(digest)) {
			index = i
		}
	}
	if index < 0 {
		return invalid()
	}
	link := target.Links[index]
	if (link.Viewer != "" && link.Viewer != viewerHash(v)) || (link.Viewer == "" && link.Expires <= time.Now().Unix()) {
		return invalid()
	}
	// Write the locator first. It grants no access without the group-side link.
	// If binding fails, retrying the same code is safe; a stale locator is ignored.
	p, _ := decodePointer(a.pointer)
	if a.pending && (p.Group != group || p.Digest != digest) {
		return stateError(409, "An earlier invitation is still pending. Retry that code or ask its organizer to cancel it first.")
	}
	if p.Group != group || p.Digest != digest {
		raw, _ := json.Marshal(membershipPointer{Group: group, Digest: digest})
		if _, err = store.WriteInstanceStateIf(ctx, pointerKey(v), raw, a.pointer.Version); err != nil {
			return stateError(409, "Could not confirm membership. Refresh and retry the same invitation.")
		}
	}
	if link.Viewer == "" {
		target.Links[index].Viewer = viewerHash(v)
		target.Links[index].Label = memberLabel(v)
		version, failure := saveHousehold(ctx, store, group, target, st.Version)
		if failure != nil {
			return failure
		}
		st.Version = version
	}
	a.key, a.stored, a.state, a.role, a.slot = group, st, target, "member", link.Slot
	return jsonResponse(200, publicState(v, a, ""))
}
func (r routes) membershipAction(ctx context.Context, store versionedStore, v httproute.Viewer, a householdAccess, action stateAction) *pluginv1.HandleHTTPResponse {
	if action.Action == "join" {
		return r.joinHousehold(ctx, store, v, a, action.InviteCode)
	}
	s := a.state
	s.Links = slices.Clone(s.Links)
	if action.Action == "leave" {
		if a.role != "member" {
			return stateError(403, "Only a linked member can leave.")
		}
		s.Links = slices.DeleteFunc(s.Links, func(l memberLink) bool { return l.Viewer == viewerHash(v) })
	} else {
		if a.role != "owner" {
			return stateError(403, "Only the family organizer can manage invitations.")
		}
		if !slices.Contains(s.Family, action.Slot) {
			return stateError(422, "Choose an existing family member.")
		}
		index := slices.IndexFunc(s.Links, func(l memberLink) bool { return l.Slot == action.Slot })
		if action.Action == "unlink" {
			if index < 0 {
				return stateError(422, "This member is already local.")
			}
			s.Links = slices.Delete(s.Links, index, index+1)
		} else if action.Action == "invite" {
			if index >= 0 && s.Links[index].Viewer != "" {
				return stateError(422, "Unlink this member before generating another invitation.")
			}
			code, digest, err := newInvitation(a.key)
			if err != nil {
				return stateError(503, "Could not create an invitation.")
			}
			l := memberLink{Slot: action.Slot, Digest: digest, Expires: time.Now().Add(inviteLifetime).Unix()}
			if index >= 0 {
				s.Links[index] = l
			} else {
				s.Links = append(s.Links, l)
			}
			version, failure := saveHousehold(ctx, store, a.key, s, a.stored.Version)
			if failure != nil {
				return failure
			}
			a.state, a.stored.Version = s, version
			return jsonResponse(200, publicState(v, a, code))
		}
	}
	version, failure := saveHousehold(ctx, store, a.key, s, a.stored.Version)
	if failure != nil {
		return failure
	}
	if action.Action == "leave" {
		// Once the authoritative group link is removed the old pointer cannot grant access.
		next, err := resolveHousehold(ctx, store, v)
		if err != nil {
			return stateError(503, "Membership removed. Refresh Movie Night.")
		}
		return jsonResponse(200, publicState(v, next, ""))
	}
	a.state, a.stored.Version = s, version
	return jsonResponse(200, publicState(v, a, ""))
}

func (r routes) verifySharedMovie(ctx context.Context, store versionedStore, v httproute.Viewer, m *movieRef) (*movieRef, *pluginv1.HandleHTTPResponse) {
	st, err := store.ReadInstanceStateVersion(ctx, connectionKey(v))
	if err != nil {
		return nil, stateError(503, "Could not read your saved catalog connection.")
	}
	conn, err := decodeConnection(st)
	if err != nil || conn.Key == "" {
		return nil, stateError(422, "Connect your own Silo catalog before choosing a movie.")
	}
	item, err := r.getCatalog().Read(ctx, v, conn.Key, "/api/v2/catalog/items/"+m.ID, nil)
	if err != nil {
		return nil, nativeFailure(err)
	}
	title, _ := item["title"].(string)
	ref := &movieRef{ID: m.ID, Title: strings.TrimSpace(title)}
	if year, ok := item["year"].(float64); ok && year >= 0 && year <= 3000 && year == float64(int(year)) {
		ref.Year = int(year)
	}
	if item["type"] != "movie" || item["content_id"] != m.ID || !validateMovie(ref) {
		return nil, stateError(422, "Silo did not confirm this movie is available to your profile.")
	}
	return ref, nil
}
