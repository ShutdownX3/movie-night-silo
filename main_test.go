package main

import (
	"context"
	"os"
	"strings"
	"testing"

	pluginv1 "github.com/Silo-Server/silo-plugin-sdk/pkg/pluginproto/silo/plugin/v1"
	"github.com/Silo-Server/silo-plugin-sdk/pkg/pluginsdk/manifest"
)

func TestManifest(t *testing.T) {
	m, err := manifest.Load(manifestJSON)
	if err != nil {
		t.Fatal(err)
	}
	if len(m.GetHttpRoutes()) != 15 || len(m.GetCapabilities()) != 1 {
		t.Fatal("unexpected manifest routes/capabilities")
	}
	d := m.GetHttpRoutes()[0]
	if d.GetPath() != "/movie-night" || d.GetAccess() != "authenticated" || !d.GetNavigable() || d.GetNavigationKind() != "user" || d.GetMethod() != "GET" {
		t.Fatal("unexpected navigation descriptor")
	}
	for _, route := range m.GetHttpRoutes() {
		if route.GetAccess() != "authenticated" || route.GetMethod() != routeMethod(route.GetPath()) {
			t.Fatal("route does not match its authenticated method")
		}
	}
	if m.GetCapabilities()[0].GetType() != "http_routes.v1" {
		t.Fatal("unexpected capability")
	}
}

func TestRoute(t *testing.T) {
	for _, tc := range []struct {
		name, method, path string
		headers            map[string]string
		status             int32
		want, notWant      string
	}{
		{"anonymous", "GET", "/movie-night", nil, 401, "Sign in", "Authenticated plugin page"},
		{"fake-id", "GET", "/movie-night", map[string]string{"X-Silo-User-Id": "broken"}, 401, "Sign in", "Authenticated plugin page"},
		{"account-only", "GET", "/movie-night", map[string]string{"X-Silo-User-Id": "7", "X-Silo-User-Name": "Alex"}, 200, "No profile selected", "(primary)"},
		{"profile", "GET", "/movie-night", map[string]string{"X-Silo-User-Id": "7", "X-Silo-Profile-Id": "p1", "X-Silo-Profile-Name": "Jamie", "X-Silo-Theme": "light"}, 200, "Jamie", "No profile selected"},
		{"primary-profile", "GET", "/movie-night", map[string]string{"X-Silo-User-Id": "7", "X-Silo-Profile-Id": "p1", "X-Silo-Profile-Name": "Alex", "X-Silo-Profile-Primary": "true"}, 200, "(primary)", "No profile selected"},
		{"escape", "GET", "/movie-night", map[string]string{"X-Silo-User-Id": "7", "X-Silo-User-Name": "<script>alert(1)</script>"}, 200, "&lt;script&gt;", "<script>alert(1)</script>"},
		{"script", "GET", "/movie-night.js", map[string]string{"X-Silo-User-Id": "7"}, 200, "catalogParams", "Sign in"},
		{"anonymous-context", "GET", "/movie-night-context", nil, 401, "Sign in", "account_id"},
		{"context", "GET", "/movie-night-context", map[string]string{"X-Silo-User-Id": "7", "X-Silo-Profile-Id": "p1"}, 200, `"profile_id":"p1"`, "Sign in"},
		{"unknown", "GET", "/else", nil, 404, "Not found", "Authenticated plugin page"},
		{"write", "POST", "/movie-night", map[string]string{"X-Silo-User-Id": "7"}, 405, "Method not allowed", "Authenticated plugin page"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			res, err := (routes{}).Handle(context.Background(), &pluginv1.HandleHTTPRequest{Method: tc.method, Path: tc.path, Headers: tc.headers})
			if err != nil || res.GetStatusCode() != tc.status {
				t.Fatalf("status: %v; err: %v", res.GetStatusCode(), err)
			}
			body := string(res.GetBody())
			if !strings.Contains(body, tc.want) || strings.Contains(body, tc.notWant) {
				t.Fatal("unexpected response content")
			}
			if res.GetHeaders()["Cache-Control"] != "no-store, private" {
				t.Fatal("response may be cached")
			}
		})
	}
}

// Optional artifact for mocked browser integration tests.
func TestRenderBrowserFixture(t *testing.T) {
	path := os.Getenv("MOVIE_NIGHT_TEST_HTML")
	if path == "" {
		t.Skip("set MOVIE_NIGHT_TEST_HTML")
	}
	res, err := (routes{}).Handle(context.Background(), &pluginv1.HandleHTTPRequest{Method: "GET", Path: "/movie-night", Headers: map[string]string{
		"X-Silo-User-Id": "7", "X-Silo-User-Name": "Alex", "X-Silo-Profile-Id": "p1", "X-Silo-Profile-Name": "Alex", "X-Silo-Profile-Primary": "true",
	}})
	if err != nil || res.GetStatusCode() != 200 {
		t.Fatalf("fixture response: %v", err)
	}
	if err := os.WriteFile(path, res.GetBody(), 0600); err != nil {
		t.Fatal(err)
	}
}

func TestIconRoute(t *testing.T) {
	for _, tc := range []struct {
		method  string
		headers map[string]string
		status  int32
	}{
		{"GET", nil, 401},
		{"POST", map[string]string{"X-Silo-User-Id": "7"}, 405},
		{"GET", map[string]string{"X-Silo-User-Id": "7"}, 200},
	} {
		res, err := (routes{}).Handle(context.Background(), &pluginv1.HandleHTTPRequest{Method: tc.method, Path: "/movie-night-icon.webp", Headers: tc.headers})
		if err != nil || res.GetStatusCode() != tc.status {
			t.Fatalf("icon status: %v; error: %v", res.GetStatusCode(), err)
		}
		if tc.status == 200 && (res.GetHeaders()["Content-Type"] != "image/webp" || len(res.GetBody()) < 12 || string(res.GetBody()[:4]) != "RIFF" || string(res.GetBody()[8:12]) != "WEBP") {
			t.Fatal("invalid embedded icon")
		}
	}
}
