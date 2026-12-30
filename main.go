// Movie Night plugin: read-only installation and authenticated navigation smoke test.
package main

import (
	"bytes"
	"context"
	_ "embed"
	"html/template"
	"net/http"

	pluginv1 "github.com/Silo-Server/silo-plugin-sdk/pkg/pluginproto/silo/plugin/v1"
	"github.com/Silo-Server/silo-plugin-sdk/pkg/pluginsdk/httproute"
	sdkruntime "github.com/Silo-Server/silo-plugin-sdk/pkg/pluginsdk/runtime"
)

//go:embed manifest.json
var manifestJSON []byte

//go:embed web/index.html
var pageHTML string

const version = "0.1.0"

var page = template.Must(template.New("movie-night").Parse(pageHTML))

type pageData struct {
	Version, Account, Profile, Theme string
	HasProfile, IsPrimary            bool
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
	if req.GetPath() != "/movie-night" {
		return response(http.StatusNotFound, "text/plain; charset=utf-8", []byte("Not found")), nil
	}
	if req.GetMethod() != "GET" {
		return response(http.StatusMethodNotAllowed, "text/plain; charset=utf-8", []byte("Method not allowed")), nil
	}
	viewer, ok := httproute.ViewerOf(req)
	if !ok {
		return response(http.StatusUnauthorized, "text/plain; charset=utf-8", []byte("Sign in through Silo to open Movie Night.")), nil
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
		Version: version, Account: account, Profile: profile, Theme: theme,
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
