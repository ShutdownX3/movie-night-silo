package main

import (
	"bytes"
	"context"
	"crypto/hmac"
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"io"
	"mime"
	"net/http"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"time"
	"unicode"
	"unicode/utf8"

	pluginv1 "github.com/Silo-Server/silo-plugin-sdk/pkg/pluginproto/silo/plugin/v1"
	"github.com/Silo-Server/silo-plugin-sdk/pkg/pluginsdk/httproute"
	sdkruntime "github.com/Silo-Server/silo-plugin-sdk/pkg/pluginsdk/runtime"
	"github.com/Silo-Server/silo-plugin-sdk/pkg/pluginsdk/runtimehost"
)

const schemaVersion = 1
const maxHistory = 500

// Native Silo SchemeVersion 1 IDs use hyphens, not the colon-delimited
// examples in the catalog API documentation. Local IDs have no media type;
// their type must be confirmed via the catalog before accepting selection.
// Keep the previous formats readable for persisted household records.
var validMovieID = regexp.MustCompile(`^(movie-(tmdb|tvdb)-[0-9]+|movie-imdb-tt[0-9]+|local-[0-9a-f]{28}|movie:[A-Za-z0-9._~:-]+)$`)
var csrfSecret = func() []byte {
	b := make([]byte, 32)
	if _, err := rand.Read(b); err != nil {
		panic("cannot initialize secure mutation credentials")
	}
	return b
}()

type movieRef struct {
	ID    string `json:"id"`
	Title string `json:"title"`
	Year  int    `json:"year,omitempty"`
}
type watchedEntry struct {
	Picker    string   `json:"picker"`
	Movie     movieRef `json:"movie"`
	WatchedAt string   `json:"watched_at"`
}
type household struct {
	Schema   int            `json:"schema"`
	Family   []string       `json:"family"`
	Picker   string         `json:"picker"`
	Selected *movieRef      `json:"selected"`
	History  []watchedEntry `json:"history"`
	CanUndo  bool           `json:"can_undo"`
	Scene    *sceneConfig   `json:"scene,omitempty"`
	Links    []memberLink   `json:"links,omitempty"`
}
type stateResponse struct {
	household
	Revision   int64           `json:"revision"`
	CSRF       string          `json:"csrf"`
	Access     *membershipView `json:"access,omitempty"`
	InviteCode string          `json:"invite_code,omitempty"`
}
type stateAction struct {
	Action     string       `json:"action"`
	Revision   *int64       `json:"revision"`
	CSRF       string       `json:"csrf"`
	Family     []string     `json:"family,omitempty"`
	Picker     string       `json:"picker,omitempty"`
	Movie      *movieRef    `json:"movie,omitempty"`
	Scene      *sceneConfig `json:"scene,omitempty"`
	Slot       string       `json:"slot,omitempty"`
	InviteCode string       `json:"invite_code,omitempty"`
}
type versionedStore interface {
	ReadInstanceStateVersion(context.Context, string) (runtimehost.VersionedState, error)
	WriteInstanceStateIf(context.Context, string, []byte, int64) (int64, error)
}

func newHousehold() household {
	return household{Schema: schemaVersion, Family: []string{}, History: []watchedEntry{}}
}

func validText(s string, maxBytes int) bool {
	return s != "" && strings.TrimSpace(s) == s && utf8.ValidString(s) && len(s) <= maxBytes &&
		!strings.ContainsFunc(s, unicode.IsControl)
}
func validateMovie(m *movieRef) bool {
	return m != nil && len(m.ID) <= 180 && validMovieID.MatchString(m.ID) && validText(m.Title, 300) && m.Year >= 0 && m.Year <= 3000
}
func normalizeFamily(names []string) ([]string, error) {
	if len(names) < 1 || len(names) > 20 {
		return nil, errors.New("Enter between 1 and 20 family members.")
	}
	result := make([]string, 0, len(names))
	for _, name := range names {
		name = strings.TrimSpace(name)
		if !validText(name, 120) || utf8.RuneCountInString(name) > 60 || strings.Contains(name, ",") {
			return nil, errors.New("Each name must be 1–60 characters and cannot contain commas.")
		}
		for _, old := range result {
			if strings.EqualFold(old, name) {
				return nil, errors.New("Family member names must be unique.")
			}
		}
		result = append(result, name)
	}
	return result, nil
}
func decodeHousehold(v runtimehost.VersionedState) (household, error) {
	if !v.Found {
		return newHousehold(), nil
	}
	var s household
	if err := json.Unmarshal(v.Value, &s); err != nil {
		return s, err
	}
	if s.Schema != schemaVersion || s.Family == nil || s.History == nil || len(s.History) > maxHistory {
		return s, errors.New("unsupported or invalid household state")
	}
	if len(s.Family) == 0 {
		if s.Picker != "" || s.Selected != nil || len(s.History) > 0 || s.CanUndo {
			return s, errors.New("invalid empty household")
		}
	} else {
		names, err := normalizeFamily(s.Family)
		if err != nil || !slices.Equal(names, s.Family) || !slices.Contains(s.Family, s.Picker) {
			return s, errors.New("invalid household family")
		}
	}
	if err := validateLinks(s); err != nil {
		return s, err
	}
	if s.Scene != nil && validateScene(s.Scene) != nil {
		return s, errors.New("invalid theater scene")
	}
	if s.Selected != nil && !validateMovie(s.Selected) {
		return s, errors.New("invalid selected movie")
	}
	for _, entry := range s.History {
		if !validateMovie(&entry.Movie) || !validText(entry.Picker, 120) {
			return s, errors.New("invalid history")
		}
		if _, err := time.Parse(time.RFC3339, entry.WatchedAt); err != nil {
			return s, errors.New("invalid history date")
		}
	}
	if s.CanUndo && (s.Selected != nil || len(s.History) == 0 || !slices.Contains(s.Family, s.History[0].Picker)) {
		return s, errors.New("invalid undo state")
	}
	return s, nil
}
func transition(s household, a stateAction, now time.Time) (household, error) {
	// Copy slices so rejected operations and concurrent callers cannot mutate the source.
	s.Family = slices.Clone(s.Family)
	s.History = slices.Clone(s.History)
	if s.Selected != nil {
		copy := *s.Selected
		s.Selected = &copy
	}
	if a.Action != "configure" && len(s.Family) == 0 {
		return s, errors.New("Set up your household first.")
	}
	switch a.Action {
	case "scene":
		if err := validateScene(a.Scene); err != nil {
			return s, err
		}
		copy := *a.Scene
		copy.Presets = slices.Clone(copy.Presets)
		s.Scene = &copy
		// Styling changes do not affect viewing history or its undo eligibility.
		return s, nil
	case "configure":
		family, err := normalizeFamily(a.Family)
		if err != nil {
			return s, err
		}
		for _, link := range s.Links {
			if !slices.Contains(family, link.Slot) {
				return s, errors.New("Unlink or cancel the invitation before removing or renaming " + link.Slot + ".")
			}
		}
		if s.Selected != nil && !slices.Contains(family, s.Picker) {
			return s, errors.New("Clear the selected movie before removing its picker.")
		}
		if !slices.Contains(family, s.Picker) {
			s.Picker = family[0]
		}
		s.Family = family
	case "picker":
		if !slices.Contains(s.Family, a.Picker) {
			return s, errors.New("Choose a member of the household.")
		}
		if s.Selected != nil {
			return s, errors.New("Clear the selected movie before changing the picker.")
		}
		s.Picker = a.Picker
	case "select":
		if !validateMovie(a.Movie) {
			return s, errors.New("Select a valid movie from the library.")
		}
		copy := *a.Movie
		s.Selected = &copy
	case "clear":
		if s.Selected == nil {
			return s, errors.New("There is no selected movie to clear.")
		}
		s.Selected = nil
	case "watched":
		if s.Selected == nil {
			return s, errors.New("Select a movie before marking it watched.")
		}
		if len(s.History) >= maxHistory {
			return s, errors.New("History is at its storage limit. Export a backup; no history was removed.")
		}
		s.History = append([]watchedEntry{{Picker: s.Picker, Movie: *s.Selected, WatchedAt: now.UTC().Format(time.RFC3339)}}, s.History...)
		s.Picker = s.Family[(slices.Index(s.Family, s.Picker)+1)%len(s.Family)]
		s.Selected = nil
		s.CanUndo = true
		return s, nil
	case "undo":
		if !s.CanUndo || len(s.History) == 0 {
			return s, errors.New("There is no recent watched action to undo.")
		}
		entry := s.History[0]
		s.History = s.History[1:]
		s.Picker = entry.Picker
		s.Selected = &entry.Movie
	default:
		return s, errors.New("Unknown Movie Night action.")
	}
	s.CanUndo = false
	return s, nil
}
func stateKey(v httproute.Viewer) string {
	// Scope by account AND primary profile. No raw identity or credentials in storage keys.
	sum := sha256.Sum256([]byte(strconv.Itoa(v.UserID) + "\x00" + v.ProfileID))
	return "movie-night.household.v1." + hex.EncodeToString(sum[:])
}
func csrfFor(v httproute.Viewer) string {
	h := hmac.New(sha256.New, csrfSecret)
	h.Write([]byte(stateKey(v)))
	return hex.EncodeToString(h.Sum(nil))
}
func jsonResponse(status int, val any) *pluginv1.HandleHTTPResponse {
	b, err := json.Marshal(val)
	if err != nil {
		return response(500, "application/json; charset=utf-8", []byte(`{"error":"Could not encode response."}`))
	}
	return response(status, "application/json; charset=utf-8", b)
}
func stateError(status int, message string) *pluginv1.HandleHTTPResponse {
	return jsonResponse(status, map[string]string{"error": message})
}

func (r routes) handleState(ctx context.Context, req *pluginv1.HandleHTTPRequest, v httproute.Viewer) *pluginv1.HandleHTTPResponse {
	if v.ProfileID == "" {
		return stateError(403, "Select a Silo profile first.")
	}
	var store versionedStore = r.store
	if store == nil {
		host := sdkruntime.Host()
		if host == nil {
			return stateError(503, "Silo's storage service is not available. Try reopening Movie Night.")
		}
		store = host
	}
	ctx, cancel := context.WithTimeout(ctx, 12*time.Second)
	defer cancel()
	// A fresh read for every request; no in-memory fallback or stale overwrite.
	var a stateAction
	if req.GetPath() == "/movie-night-action" {
		mt, _, err := mime.ParseMediaType(httproute.Header(req, "Content-Type"))
		if err != nil || mt != "application/json" {
			return stateError(415, "Expected application/json.")
		}
		if len(req.GetBody()) == 0 || len(req.GetBody()) > 16*1024 {
			return stateError(400, "Invalid request size.")
		}
		dec := json.NewDecoder(bytes.NewReader(req.GetBody()))
		dec.DisallowUnknownFields()
		if err := dec.Decode(&a); err != nil || dec.Decode(new(any)) != io.EOF || a.Revision == nil || *a.Revision < 0 {
			return stateError(400, "Invalid action.")
		}
	}
	access, err := resolveHousehold(ctx, store, v)
	if err != nil {
		return stateError(500, "Saved Movie Night data could not be read. No data was overwritten.")
	}
	if req.GetPath() == "/movie-night-state" {
		return jsonResponse(200, publicState(v, access, ""))
	}
	if !hmac.Equal([]byte(a.CSRF), []byte(groupCSRF(v, access.key))) {
		return stateError(403, "Movie Night session or family changed. Refresh before trying again.")
	}
	if *a.Revision != access.stored.Version {
		return stateError(409, "Movie Night changed on another device. Refresh and try again.")
	}
	switch a.Action {
	case "join", "invite", "unlink", "leave":
		return r.membershipAction(ctx, store, v, access, a)
	}
	if access.role != "owner" && !(access.role == "member" && access.slot == access.state.Picker && (a.Action == "select" || a.Action == "clear")) {
		return stateError(403, "Only the current picker can choose a movie. The organizer manages the family and viewing history.")
	}
	s := access.state
	if a.Action == "select" && (access.role == "member" || len(s.Links) > 0) {
		// Shared selections must be canonical and visible in the selecting profile's own catalog.
		if !validateMovie(a.Movie) {
			return stateError(422, "Select a valid movie from your library.")
		}
		item, failure := r.verifySharedMovie(ctx, store, v, a.Movie)
		if failure != nil {
			return failure
		}
		a.Movie = item
	}
	next, err := transition(s, a, time.Now())
	if err != nil {
		return stateError(422, err.Error())
	}
	// The local namespace is shared by all kinds of media. Verify the
	// requested item's identity and type before persisting a local selection.
	if a.Action == "select" && access.role == "owner" && len(s.Links) == 0 && strings.HasPrefix(a.Movie.ID, "local-") {
		credential, err := store.ReadInstanceStateVersion(ctx, connectionKey(v))
		if err != nil {
			return stateError(503, "Could not read your saved catalog connection.")
		}
		conn, err := decodeConnection(credential)
		if err != nil || conn.Key == "" {
			return stateError(422, "Connect your Silo catalog before selecting a local movie.")
		}
		item, err := r.getCatalog().Read(ctx, v, conn.Key, "/api/v2/catalog/items/"+a.Movie.ID, nil)
		if err != nil {
			return nativeFailure(err)
		}
		if item["type"] != "movie" || item["content_id"] != a.Movie.ID {
			return stateError(422, "Silo did not confirm this local item is a movie.")
		}
	}
	revision, failure := saveHousehold(ctx, store, access.key, next, access.stored.Version)
	if failure != nil {
		return failure
	}
	access.state, access.stored.Version = next, revision
	return jsonResponse(200, publicState(v, access, ""))
}

// Check that the required method and path match before entering the state handler.
func routeMethod(path string) string {
	switch path {
	case "/movie-night-icon.webp", "/movie-night-theater-deco.webp", "/movie-night-theater-modern.webp", "/movie-night-theater-palace.webp", "/movie-night", "/movie-night.js", "/movie-night-context", "/movie-night-state", "/movie-night-connection", "/movie-night-catalog", "/movie-night-font.woff2", "/movie-night-font-ext.woff2", "/movie-night-font-license.txt":
		return http.MethodGet
	case "/movie-night-action", "/movie-night-connection-action":
		return http.MethodPost
	default:
		return ""
	}
}
