package main

import (
	"bytes"
	"context"
	"crypto/hmac"
	"encoding/json"
	"errors"
	"io"
	"mime"
	"net"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"time"

	pluginv1 "github.com/Silo-Server/silo-plugin-sdk/pkg/pluginproto/silo/plugin/v1"
	"github.com/Silo-Server/silo-plugin-sdk/pkg/pluginsdk/httproute"
	sdkruntime "github.com/Silo-Server/silo-plugin-sdk/pkg/pluginsdk/runtime"
	"github.com/Silo-Server/silo-plugin-sdk/pkg/pluginsdk/runtimehost"
)

// Credentials stay in Silo's encrypted instance state and never appear in
// credential status, catalog results, household backups or browser storage.
type storedConnection struct {
	Key string `json:"key"`
}
type connectionStatus struct {
	Configured bool   `json:"configured"`
	Revision   int64  `json:"revision"`
	CSRF       string `json:"csrf"`
}
type connectionAction struct {
	Action   string `json:"action"`
	Key      string `json:"key,omitempty"`
	Revision *int64 `json:"revision"`
	CSRF     string `json:"csrf"`
}
type localCatalog interface {
	Read(context.Context, httproute.Viewer, string, string, url.Values) (map[string]any, error)
}
type hostCatalog struct{}
type nativeError struct{ Status int }

func (n nativeError) Error() string { return "Silo catalog request failed" }

func connectionKey(v httproute.Viewer) string {
	return "movie-night.catalog.v1." + strings.TrimPrefix(stateKey(v), "movie-night.household.v1.")
}
func validKey(key string) bool {
	return strings.HasPrefix(key, "sa_") && len(key) > 3 && len(key) <= 1024 && !strings.ContainsAny(key, " \t\r\n")
}
func decodeConnection(v runtimehost.VersionedState) (storedConnection, error) {
	if !v.Found {
		return storedConnection{}, nil
	}
	var result storedConnection
	if err := json.Unmarshal(v.Value, &result); err != nil {
		return result, err
	}
	if result.Key != "" && !validKey(result.Key) {
		return result, errors.New("invalid stored credential")
	}
	return result, nil
}
func nativeBase(raw string) (*url.URL, error) {
	u, err := url.Parse(raw)
	if err != nil || u.Scheme != "http" || u.User != nil || u.RawQuery != "" || u.Fragment != "" || (u.Path != "" && u.Path != "/") {
		return nil, errors.New("unsafe loopback address")
	}
	ip := net.ParseIP(u.Hostname())
	if ip == nil || !ip.IsLoopback() || u.Port() == "" {
		return nil, errors.New("host did not supply a loopback listener")
	}
	return u, nil
}

var nativeHTTP = &http.Client{Timeout: 10 * time.Second, Transport: &http.Transport{Proxy: nil, DialContext: (&net.Dialer{Timeout: 4 * time.Second}).DialContext, MaxIdleConns: 8, IdleConnTimeout: 30 * time.Second, DisableCompression: false}, CheckRedirect: func(_ *http.Request, _ []*http.Request) error { return http.ErrUseLastResponse }}

func (hostCatalog) Read(ctx context.Context, v httproute.Viewer, key, path string, query url.Values) (map[string]any, error) {
	host := sdkruntime.Host()
	if host == nil {
		return nil, nativeError{503}
	}
	info, err := host.GetHostInfo(ctx)
	if err != nil {
		return nil, nativeError{503}
	}
	base, err := nativeBase(info.InternalBaseURL)
	if err != nil {
		return nil, nativeError{503}
	}
	// Call only explicit native read paths; neither client URL nor host headers can override destination.
	if path != "/api/v2/account/me" && path != "/api/v2/catalog" && (!strings.HasPrefix(path, "/api/v2/catalog/items/") || !validMovieID.MatchString(strings.TrimPrefix(path, "/api/v2/catalog/items/"))) {
		return nil, nativeError{400}
	}
	base.Path = path
	base.RawQuery = query.Encode()
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, base.String(), nil)
	if err != nil {
		return nil, nativeError{503}
	}
	req.Header.Set("Authorization", "Bearer "+key)
	req.Header.Set("X-Profile-Id", v.ProfileID)
	req.Header.Set("Accept", "application/json")
	resp, err := nativeHTTP.Do(req)
	if err != nil {
		return nil, nativeError{503}
	}
	defer resp.Body.Close()
	if resp.StatusCode != 200 {
		return nil, nativeError{resp.StatusCode}
	}
	raw, err := io.ReadAll(io.LimitReader(resp.Body, 8<<20+1))
	if err != nil || len(raw) > 8<<20 {
		return nil, nativeError{502}
	}
	var data map[string]any
	if json.Unmarshal(raw, &data) != nil || data == nil {
		return nil, nativeError{502}
	}
	// Normalize only known Silo artwork paths from the loopback or configured public origin.
	if path == "/api/v2/catalog" {
		if items, ok := data["items"].([]any); ok {
			for _, row := range items {
				if m, ok := row.(map[string]any); ok {
					normalizeArtwork(m, info.InternalBaseURL, info.PublicBaseURL)
				}
			}
		}
	} else {
		normalizeArtwork(data, info.InternalBaseURL, info.PublicBaseURL)
	}
	return data, nil
}
func normalizeArtwork(m map[string]any, bases ...string) {
	for _, field := range []string{"poster_url", "backdrop_url"} {
		raw, ok := m[field].(string)
		if !ok {
			continue
		}
		u, err := url.Parse(raw)
		if err != nil || u.User != nil || u.Fragment != "" || !strings.HasPrefix(u.Path, "/api/v2/artwork/") {
			delete(m, field)
			continue
		}
		if u.Host != "" || u.Scheme != "" {
			match := false
			for _, rawBase := range bases {
				b, e := url.Parse(rawBase)
				if e == nil && b.Host != "" && strings.EqualFold(u.Host, b.Host) && u.Scheme == b.Scheme {
					match = true
					break
				}
			}
			if !match {
				delete(m, field)
				continue
			}
		}
		m[field] = u.RequestURI()
	}
}
func catalogFields(m map[string]any) map[string]any {
	out := map[string]any{}
	for _, key := range []string{"type", "content_id", "title", "year", "runtime", "content_rating", "genres", "overview", "poster_url", "backdrop_url"} {
		if value, ok := m[key]; ok {
			out[key] = value
		}
	}
	return out
}
func (r routes) getStore() versionedStore {
	if r.store != nil {
		return r.store
	}
	if host := sdkruntime.Host(); host != nil {
		return host
	}
	return nil
}
func (r routes) getCatalog() localCatalog {
	if r.catalog != nil {
		return r.catalog
	}
	return hostCatalog{}
}
func nativeFailure(err error) *pluginv1.HandleHTTPResponse {
	var e nativeError
	if errors.As(err, &e) {
		switch e.Status {
		case 401, 403:
			return stateError(403, "Silo refused the catalog key or profile. Reconnect with a valid catalog:read key.")
		case 404:
			return stateError(404, "The requested movie is not available to this profile.")
		case 429:
			return stateError(429, "Silo is rate limiting catalog requests. Try again shortly.")
		}
	}
	return stateError(503, "Movie Night could not reach the Silo catalog through its local API. No credential was changed.")
}
func (r routes) handleConnection(ctx context.Context, req *pluginv1.HandleHTTPRequest, v httproute.Viewer) *pluginv1.HandleHTTPResponse {
	if v.ProfileID == "" {
		return stateError(403, "Select a Silo profile first.")
	}
	store := r.getStore()
	if store == nil {
		return stateError(503, "Silo encrypted storage is unavailable.")
	}
	ctx, cancel := context.WithTimeout(ctx, 20*time.Second)
	defer cancel()
	key := connectionKey(v)
	stored, err := store.ReadInstanceStateVersion(ctx, key)
	if err != nil {
		return stateError(503, "Silo encrypted storage is unavailable.")
	}
	current, err := decodeConnection(stored)
	if err != nil {
		return stateError(500, "The saved connection is invalid. No data was overwritten.")
	}
	switch req.GetPath() {
	case "/movie-night-connection":
		return jsonResponse(200, connectionStatus{current.Key != "", stored.Version, csrfFor(v)})
	case "/movie-night-connection-action":
		mt, _, err := mime.ParseMediaType(httproute.Header(req, "Content-Type"))
		if err != nil || mt != "application/json" {
			return stateError(415, "Expected JSON.")
		}
		if len(req.GetBody()) > 4096 {
			return stateError(400, "Invalid request.")
		}
		dec := json.NewDecoder(bytes.NewReader(req.GetBody()))
		dec.DisallowUnknownFields()
		var a connectionAction
		if dec.Decode(&a) != nil || dec.Decode(new(any)) != io.EOF || a.Revision == nil {
			return stateError(400, "Invalid connection request.")
		}
		if !hmac.Equal([]byte(a.CSRF), []byte(csrfFor(v))) {
			return stateError(403, "Connection session changed. Refresh Movie Night.")
		}
		if *a.Revision != stored.Version {
			return stateError(409, "Connection changed on another device. Refresh Movie Night.")
		}
		switch a.Action {
		case "save":
			if !validKey(a.Key) {
				return stateError(422, "Enter a valid Silo catalog:read key.")
			}
			native := r.getCatalog()
			account, err := native.Read(ctx, v, a.Key, "/api/v2/account/me", nil)
			if err != nil {
				return nativeFailure(err)
			}
			accountID, ok := account["id"].(string)
			if !ok {
				if id, ok := account["id"].(float64); ok && id == float64(v.UserID) {
					accountID = strconv.Itoa(v.UserID)
				}
			}
			if accountID != strconv.Itoa(v.UserID) {
				return stateError(403, "This key belongs to a different Silo account.")
			}
			payload, err := native.Read(ctx, v, a.Key, "/api/v2/catalog", url.Values{"type": {"movie"}, "limit": {"1"}})
			if err != nil {
				return nativeFailure(err)
			}
			if _, ok := payload["items"].([]any); !ok {
				return stateError(502, "Unexpected catalog reply. The key was not saved.")
			}
			current.Key = a.Key
		case "forget":
			current.Key = ""
		default:
			return stateError(400, "Unknown connection action.")
		}
		data, _ := json.Marshal(current)
		version, err := store.WriteInstanceStateIf(ctx, key, data, stored.Version)
		if errors.Is(err, runtimehost.ErrInstanceStateConflict) {
			return stateError(409, "Connection changed on another device. Refresh Movie Night.")
		}
		if err != nil {
			return stateError(503, "Could not confirm connection save. Refresh before trying again.")
		}
		return jsonResponse(200, connectionStatus{current.Key != "", version, csrfFor(v)})
	case "/movie-night-catalog":
		if current.Key == "" {
			return stateError(403, "Connect your Silo catalog first.")
		}
		q := req.GetQuery().GetFields()
		get := func(name string) string { return q[name].GetStringValue() }
		native := r.getCatalog()
		if id := get("id"); id != "" {
			if len(id) > 180 || !validMovieID.MatchString(id) {
				return stateError(400, "Invalid movie identifier.")
			}
			result, err := native.Read(ctx, v, current.Key, "/api/v2/catalog/items/"+id, nil)
			if err != nil {
				return nativeFailure(err)
			}
			if result["type"] != "movie" || result["content_id"] != id {
				return stateError(404, "Silo did not return the requested movie.")
			}
			return jsonResponse(200, catalogFields(result))
		}
		query := url.Values{"type": {"movie"}, "limit": {"48"}}
		if search := get("q"); len(search) <= 480 && search != "" {
			query.Set("q", search)
		}
		if sort := get("sort"); sort == "title" || sort == "-added_at" || sort == "-year" || sort == "-rating" {
			query.Set("sort", sort)
		}
		if cursor := get("cursor"); len(cursor) <= 8192 && cursor != "" {
			query.Set("cursor", cursor)
		}
		result, err := native.Read(ctx, v, current.Key, "/api/v2/catalog", query)
		if err != nil {
			return nativeFailure(err)
		}
		items, ok := result["items"].([]any)
		if !ok {
			return stateError(502, "Unexpected catalog reply.")
		}
		clean := make([]map[string]any, 0, len(items))
		for _, row := range items {
			if m, ok := row.(map[string]any); ok && m["type"] == "movie" {
				clean = append(clean, catalogFields(m))
			}
		}
		return jsonResponse(200, map[string]any{"items": clean, "page": result["page"], "total": result["total"], "total_exact": result["total_exact"]})
	}
	return stateError(404, "Unknown connection route.")
}
