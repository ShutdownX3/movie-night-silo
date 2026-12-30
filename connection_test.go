package main

import (
	"context"
	"encoding/json"
	pluginv1 "github.com/Silo-Server/silo-plugin-sdk/pkg/pluginproto/silo/plugin/v1"
	"github.com/Silo-Server/silo-plugin-sdk/pkg/pluginsdk/httproute"
	"google.golang.org/protobuf/types/known/structpb"
	"net/url"
	"strings"
	"testing"
)

type fakeCatalog struct {
	account string
	denied  bool
}

func (f fakeCatalog) Read(_ context.Context, v httproute.Viewer, key, path string, q url.Values) (map[string]any, error) {
	if f.denied || key != "sa_test_key" {
		return nil, nativeError{403}
	}
	if path == "/api/v2/account/me" {
		return map[string]any{"id": f.account}, nil
	}
	movie := map[string]any{"type": "movie", "content_id": "movie:heat", "title": "Heat", "year": 1995, "poster_url": "/api/v2/artwork/id?sig=test", "secret": "do not return"}
	if path == "/api/v2/catalog/items/movie:heat" {
		return movie, nil
	}
	if path == "/api/v2/catalog" {
		return map[string]any{"items": []any{movie, map[string]any{"type": "series", "title": "series"}}, "total": 1, "total_exact": true}, nil
	}
	return nil, nativeError{404}
}
func connReq(t *testing.T, r routes, method, path, user, profile string, body any, query map[string]any) (int, string, connectionStatus) {
	t.Helper()
	raw, _ := json.Marshal(body)
	q, _ := structpb.NewStruct(query)
	res, err := r.Handle(context.Background(), &pluginv1.HandleHTTPRequest{Method: method, Path: path, Headers: map[string]string{"X-Silo-User-Id": user, "X-Silo-Profile-Id": profile, "X-Silo-Profile-Primary": "true", "Content-Type": "application/json"}, Body: raw, Query: q})
	if err != nil {
		t.Fatal(err)
	}
	var status connectionStatus
	_ = json.Unmarshal(res.GetBody(), &status)
	return int(res.GetStatusCode()), string(res.GetBody()), status
}
func TestConnectionLifecycle(t *testing.T) {
	store := newMemoryStore()
	r := routes{store: store, catalog: fakeCatalog{account: "7"}}
	code, _, s := connReq(t, r, "GET", "/movie-night-connection", "7", "p", nil, nil)
	if code != 200 || s.Configured {
		t.Fatal(code, s)
	}
	initialRevision := s.Revision
	a := connectionAction{Action: "save", Key: "sa_test_key", CSRF: s.CSRF, Revision: &initialRevision}
	code, raw, next := connReq(t, r, "POST", "/movie-night-connection-action", "7", "p", a, nil)
	if code != 200 || !next.Configured || strings.Contains(raw, "sa_test_key") {
		t.Fatal(code, raw)
	}
	r = routes{store: store, catalog: fakeCatalog{account: "7"}}
	code, raw, s = connReq(t, r, "GET", "/movie-night-connection", "7", "p", nil, nil)
	if code != 200 || !s.Configured || strings.Contains(raw, "sa_test_key") {
		t.Fatal(code, raw)
	}
	code, raw, _ = connReq(t, r, "GET", "/movie-night-catalog", "7", "p", nil, map[string]any{"q": "Heat", "sort": "title"})
	if code != 200 || !strings.Contains(raw, "Heat") || strings.Contains(raw, "do not return") || strings.Contains(raw, "sa_test_key") || strings.Contains(raw, "series") {
		t.Fatal(code, raw)
	}
	code, raw, _ = connReq(t, r, "GET", "/movie-night-catalog", "7", "p", nil, map[string]any{"id": "movie:heat"})
	if code != 200 || !strings.Contains(raw, "Heat") {
		t.Fatal(code, raw)
	}
	code, _, _ = connReq(t, r, "GET", "/movie-night-catalog", "7", "p", nil, map[string]any{"id": "movie:../bad"})
	if code != 400 {
		t.Fatal(code)
	}
	code, _, s2 := connReq(t, r, "GET", "/movie-night-connection", "7", "other", nil, nil)
	if code != 200 || s2.Configured {
		t.Fatal(code, s2)
	}
	code, _, _ = connReq(t, r, "GET", "/movie-night-catalog", "8", "p", nil, nil)
	if code != 403 {
		t.Fatal(code)
	}
	code, _, _ = connReq(t, r, "POST", "/movie-night-connection-action", "7", "p", a, nil)
	if code != 409 {
		t.Fatal(code)
	}
	a = connectionAction{Action: "forget", CSRF: s.CSRF, Revision: &s.Revision}
	code, _, s = connReq(t, r, "POST", "/movie-night-connection-action", "7", "p", a, nil)
	if code != 200 || s.Configured {
		t.Fatal(code, s)
	}
}
func TestConnectionRejectsBadCredential(t *testing.T) {
	for _, f := range []fakeCatalog{{account: "8"}, {account: "7", denied: true}} {
		store := newMemoryStore()
		r := routes{store: store, catalog: f}
		_, _, s := connReq(t, r, "GET", "/movie-night-connection", "7", "p", nil, nil)
		code, raw, _ := connReq(t, r, "POST", "/movie-night-connection-action", "7", "p", connectionAction{Action: "save", Key: "sa_test_key", CSRF: s.CSRF, Revision: &s.Revision}, nil)
		if code != 403 || strings.Contains(raw, "sa_test_key") || len(store.rows) != 0 {
			t.Fatal(code, raw)
		}
		code, _, _ = connReq(t, r, "POST", "/movie-night-connection-action", "7", "p", connectionAction{Action: "save", Key: "sa_test_key", CSRF: "wrong", Revision: &s.Revision}, nil)
		if code != 403 || len(store.rows) != 0 {
			t.Fatal(code)
		}
	}
}
func TestLoopbackAndArtwork(t *testing.T) {
	for _, raw := range []string{"http://localhost:8080", "https://127.0.0.1:8080", "http://192.168.1.1:8080", "http://127.0.0.1:8080/a", "http://127.0.0.1:8080?q=x", "http://user@127.0.0.1:8080"} {
		if _, err := nativeBase(raw); err == nil {
			t.Fatal(raw)
		}
	}
	for _, raw := range []string{"http://127.0.0.1:8080", "http://[::1]:8080"} {
		if _, err := nativeBase(raw); err != nil {
			t.Fatal(err)
		}
	}
	m := map[string]any{"poster_url": "http://127.0.0.1:8080/api/v2/artwork/id?sig=test", "backdrop_url": "https://external.test/api/v2/artwork/id"}
	normalizeArtwork(m, "http://127.0.0.1:8080", "https://silo.example")
	if m["poster_url"] != "/api/v2/artwork/id?sig=test" || m["backdrop_url"] != nil {
		t.Fatal(m)
	}
}
