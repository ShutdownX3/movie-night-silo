package main

import (
	"bytes"
	"context"
	pluginv1 "github.com/Silo-Server/silo-plugin-sdk/pkg/pluginproto/silo/plugin/v1"
	"testing"
	"time"
)

func TestSceneSaveAndLegacyState(t *testing.T) {
	store := newMemoryStore()
	r := routes{store: store}
	initial := mustState(t, r, "7", "primary")
	if initial.Scene != nil {
		t.Fatal("unexpected scene before selection")
	}
	s := mustAction(t, r, initial, stateAction{Action: "configure", Family: []string{"Alex", "Jamie"}})
	s = mustAction(t, r, s, stateAction{Action: "select", Movie: &movieRef{ID: "movie-tmdb-949", Title: "Heat"}})
	s = mustAction(t, r, s, stateAction{Action: "watched"})
	look := sceneLook{Frame: "neon", Background: "modern", Dim: 65, Light: 90, Sign: "custom", SignText: "Movie Night"}
	cfg := &sceneConfig{Look: look, Presets: []scenePreset{{Name: "Midnight", Look: look}}}
	old := s
	s = mustAction(t, r, s, stateAction{Action: "scene", Scene: cfg})
	if s.Scene == nil || s.Scene.Look != look || len(s.Scene.Presets) != 1 || !s.CanUndo || s.Picker != old.Picker || len(s.History) != len(old.History) {
		t.Fatal(s)
	}
	loaded := mustState(t, routes{store: store}, "7", "primary")
	if loaded.Scene.Look != look || loaded.Scene.Presets[0].Name != "Midnight" {
		t.Fatal(loaded)
	}
	if code, _ := sendAction(t, r, old, stateAction{Action: "scene", Scene: cfg}); code != 409 {
		t.Fatal("stale", code)
	}
	s = mustAction(t, r, s, stateAction{Action: "undo"})
	if s.Selected.ID != "movie-tmdb-949" || s.Scene.Look != look {
		t.Fatal(s)
	}
	for _, bad := range []sceneConfig{
		{Look: sceneLook{Frame: "evil"}, Presets: []scenePreset{}},
		{Look: look, Presets: []scenePreset{{Name: "Same", Look: look}, {Name: "same", Look: look}}},
		{Look: look, Presets: nil},
	} {
		if _, err := transition(s.household, stateAction{Action: "scene", Scene: &bad}, time.Now()); err == nil {
			t.Fatal("accepted invalid scene", bad)
		}
	}
	if other := mustState(t, r, "8", "primary"); other.Scene != nil {
		t.Fatal("cross-account scene")
	}
}
func TestTheaterAssets(t *testing.T) {
	for _, name := range []string{"deco", "modern", "palace"} {
		path := "/movie-night-theater-" + name + ".webp"
		res, err := (routes{}).Handle(context.Background(), &pluginv1.HandleHTTPRequest{Method: "GET", Path: path, Headers: map[string]string{"X-Silo-User-Id": "7"}})
		if err != nil || res.GetStatusCode() != 200 || res.GetHeaders()["Content-Type"] != "image/webp" || len(res.GetBody()) > 1<<20 || !bytes.HasPrefix(res.GetBody(), []byte("RIFF")) || !bytes.Equal(res.GetBody()[8:12], []byte("WEBP")) {
			t.Fatal(name, "invalid image response")
		}
		res, _ = (routes{}).Handle(context.Background(), &pluginv1.HandleHTTPRequest{Method: "GET", Path: path})
		if res.GetStatusCode() != 401 {
			t.Fatal(name, "unauthenticated asset")
		}
	}
}
