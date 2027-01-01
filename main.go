// Movie Night plugin: authenticated household movie rotation and catalog browser.
package main

import (
	"bytes"
	"context"
	_ "embed"
	"encoding/json"
	"html/template"
	"net/http"
	"strconv"

	pluginv1 "github.com/Silo-Server/silo-plugin-sdk/pkg/pluginproto/silo/plugin/v1"
	"github.com/Silo-Server/silo-plugin-sdk/pkg/pluginsdk/httproute"
	sdkruntime "github.com/Silo-Server/silo-plugin-sdk/pkg/pluginsdk/runtime"
)

//go:embed manifest.json
var manifestJSON []byte

//go:embed web/index.html
var pageHTML string

//go:embed web/catalog.js
var catalogJS []byte

//go:embed web/fonts/latin.woff2
var fontLatin []byte

//go:embed web/fonts/latin-ext.woff2
var fontExt []byte

//go:embed web/fonts/LICENSE
var fontLicense []byte

//go:embed web/theaters/deco.webp
var theaterDeco []byte

//go:embed web/theaters/modern.webp
var theaterModern []byte

//go:embed web/theaters/palace.webp
var theaterPalace []byte

//go:embed web/branding/movie-night.webp
var iconWebP []byte

const version = "0.5.1"

var page = template.Must(template.New("movie-night").Parse(pageHTML))

type pageData struct {
	Version, Account, Profile, Theme, AccountID, ProfileID string
	HasProfile, IsPrimary                                  bool
}

type routes struct {
	pluginv1.UnimplementedHttpRoutesServer
	store   versionedStore
	catalog localCatalog
}

func response(status int, mime string, body []byte) *pluginv1.HandleHTTPResponse {
	return &pluginv1.HandleHTTPResponse{
		StatusCode: int32(status),
		Headers: map[string]string{
			"Content-Type":           mime,
			"Cache-Control":          "no-store, private",
			"X-Content-Type-Options": "nosniff",
		},
		Body: body,
	}
}

func (r routes) Handle(ctx context.Context, req *pluginv1.HandleHTTPRequest) (*pluginv1.HandleHTTPResponse, error) {
	method := routeMethod(req.GetPath())
	if method == "" {
		return response(http.StatusNotFound, "text/plain; charset=utf-8", []byte("Not found")), nil
	}
	if req.GetMethod() != method {
		return response(http.StatusMethodNotAllowed, "text/plain; charset=utf-8", []byte("Method not allowed")), nil
	}
	viewer, ok := httproute.ViewerOf(req)
	if !ok {
		return response(http.StatusUnauthorized, "text/plain; charset=utf-8", []byte("Sign in through Silo to open Movie Night.")), nil
	}
	switch req.GetPath() {
	case "/movie-night-icon.webp":
		return response(http.StatusOK, "image/webp", iconWebP), nil
	case "/movie-night-theater-deco.webp":
		return response(http.StatusOK, "image/webp", theaterDeco), nil
	case "/movie-night-theater-modern.webp":
		return response(http.StatusOK, "image/webp", theaterModern), nil
	case "/movie-night-theater-palace.webp":
		return response(http.StatusOK, "image/webp", theaterPalace), nil
	case "/movie-night-connection", "/movie-night-connection-action", "/movie-night-catalog":
		return r.handleConnection(ctx, req, viewer), nil
	case "/movie-night-font.woff2":
		return response(http.StatusOK, "font/woff2", fontLatin), nil
	case "/movie-night-font-license.txt":
		return response(http.StatusOK, "text/plain; charset=utf-8", fontLicense), nil
	case "/movie-night-font-ext.woff2":
		return response(http.StatusOK, "font/woff2", fontExt), nil
	case "/movie-night-state", "/movie-night-action":
		return r.handleState(ctx, req, viewer), nil
	case "/movie-night.js":
		return response(http.StatusOK, "text/javascript; charset=utf-8", catalogJS), nil
	case "/movie-night-context":
		body, _ := json.Marshal(struct {
			AccountID string `json:"account_id"`
			ProfileID string `json:"profile_id"`
		}{strconv.Itoa(viewer.UserID), viewer.ProfileID})
		return response(http.StatusOK, "application/json; charset=utf-8", body), nil
	}
	theme := "dark"
	if viewer.Theme == "light" {
		theme = "light"
	}
	account := viewer.UserName
	if account == "" {
		account = "Authenticated account"
	}
	profile := viewer.ProfileName
	if profile == "" && viewer.ProfileID != "" {
		profile = "Authenticated profile"
	}
	if viewer.ProfileID == "" {
		profile = "No profile selected"
	}
	data := pageData{
		Version: version, Account: account, Profile: profile, Theme: theme, AccountID: strconv.Itoa(viewer.UserID), ProfileID: viewer.ProfileID,
		HasProfile: viewer.ProfileID != "", IsPrimary: viewer.ProfileID != "" && viewer.ProfilePrimary,
	}
	var content bytes.Buffer
	if err := page.Execute(&content, data); err != nil {
		return response(http.StatusInternalServerError, "text/plain; charset=utf-8", []byte("Movie Night page could not be rendered.")), nil
	}
	return response(http.StatusOK, "text/html; charset=utf-8", content.Bytes()), nil
}

func main() {
	sdkruntime.ServeManifest(manifestJSON, version, sdkruntime.CapabilityServers{HttpRoutes: routes{}})
}
