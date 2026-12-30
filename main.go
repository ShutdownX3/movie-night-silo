// Movie Night plugin: authenticated, read-only catalog browser.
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

const version = "0.2.0"

var page = template.Must(template.New("movie-night").Parse(pageHTML))

type pageData struct {
	Version, Account, Profile, Theme, AccountID, ProfileID string
	HasProfile, IsPrimary                                  bool
}

type routes struct {
	pluginv1.UnimplementedHttpRoutesServer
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

func (routes) Handle(_ context.Context, req *pluginv1.HandleHTTPRequest) (*pluginv1.HandleHTTPResponse, error) {
	if req.GetPath() != "/movie-night" && req.GetPath() != "/movie-night.js" && req.GetPath() != "/movie-night-context" {
		return response(http.StatusNotFound, "text/plain; charset=utf-8", []byte("Not found")), nil
	}
	if req.GetMethod() != "GET" {
		return response(http.StatusMethodNotAllowed, "text/plain; charset=utf-8", []byte("Method not allowed")), nil
	}
	viewer, ok := httproute.ViewerOf(req)
	if !ok {
		return response(http.StatusUnauthorized, "text/plain; charset=utf-8", []byte("Sign in through Silo to open Movie Night.")), nil
	}
	switch req.GetPath() {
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
