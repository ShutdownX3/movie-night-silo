# Movie Night for Silo — v0.2.0 library preview

Native Silo plugin for browsing the active household profile's movie catalog.
Target: Silo build-4006 (server source 99a7e168d6c2af4f7847b566bf4492939e7f22bb), Linux amd64, TrueNAS. Silo SDK v0.44.0, Go 1.27.5.

## Upgrade from v0.1.0
1. Back up your Silo configuration/database as usual. This is unsigned community plugin code; install only if you trust its source.
2. As an administrator, open **Admin > Plugins > Catalog > Install from a file**.
3. Upload the intact movie-night-silo-v0.2.0-linux-amd64.zip. The same plugin ID, community.movie-night, replaces the installed preview. Do not extract the ZIP or install it via the TrueNAS shell.
4. Enable Movie Night if necessary, return to Silo, refresh, choose the intended household profile, and reopen Movie Night under Apps.
5. Create a dedicated read-only key from the Silo web **Settings > API Keys** screen while acting through your primary profile. Label it Movie Night, select the intended profile in **Acts as**, and choose only the **catalog:read** scope. Save the key privately; Silo shows it once. Prefer HTTPS, or a trusted local network.
6. Paste the key into the Movie Night connection form. Do not send the key in a chat or screenshot. Reopening or refreshing Movie Night requires entering the key again.
7. Verify movie browsing, search, sorting, poster images, pagination, and movie details. Try a key bound to a different profile as a negative test: Silo must refuse it. Use that profile's own separate catalog-read key when testing a restricted household profile.

If catalog calls are refused, check the scope and account/profile selection. If the UI opens but artwork is absent, report the page and browser/network status without sharing signed URLs or credentials. If the installation fails, capture the error and relevant Silo logs (redact secrets). Roll back by reinstalling the v0.1.0 ZIP or disabling/uninstalling Movie Night.

## Scope and architectural decision
- No state storage, no movie nominations, no mutation, no playback or Home Assistant changes.
- Read-only native Silo catalog API, using GET /api/v2/account/me, GET /api/v2/catalog and GET /api/v2/catalog/items/{id}. Account verification plus X-Profile-Id on every API request allow the native service to enforce its profile policy.
- The build-4006 plugin launch cookie is scoped to plugin content, not the native catalog API. Its RuntimeHostServer implements ListLibraries and CheckMediaPresence, but not the SDK's ListLibraryMedia or ResolveCatalogImageURLs methods. The ordinary host catalog SDK also has no profile filter. Thus this release uses an explicitly supplied catalog:read key rather than reading browser token storage or exposing an unfiltered server-side catalog.
- The API key stays in the tab's memory: never in a URL, persistent storage, plugin RPC, or artwork request. A dedicated, profile-bound catalog:read key is recommended. The UI cannot independently verify the key's declared scopes or whether it is profile-bound; Silo enforces the supplied credential and profile on each API read. An account key is not recommended because it may act as other profiles outside Movie Night.
- A read-only authenticated context endpoint validates launch identity before and after API calls. If the current plugin launch account/profile changes or expires, results and the key are cleared; the client checks again periodically and on returning to the tab.
- Artwork only uses host-generated, same-origin /api/v2/artwork/ URLs. Missing or expired artwork falls back to title cards.
- Native plugin page for the Silo web client, not a Granary extension.

## Build/validate
Run with Go 1.27.5 and Node:
```sh
go test ./...
go vet ./...
node --test tests/catalog.test.cjs
CGO_ENABLED=0 GOOS=linux GOARCH=amd64 GOAMD64=v1 go build -buildvcs=false -trimpath -ldflags='-s -w' -o plugin .
./plugin manifest > manifest-release.json
MOVIE_NIGHT_BINARY=./plugin go test -run TestPluginHandshake -v
```

The Silo ZIP contains the executable named plugin and its generated manifest named manifest.json at the archive root. Do not substitute the embedded manifest with the checksum placeholder.

Optional mocked browser integration test (requires Playwright and an installed Chromium):
```sh
MOVIE_NIGHT_TEST_HTML=/tmp/movie-night-test.html go test -run TestRenderBrowserFixture
MOVIE_NIGHT_TEST_HTML=/tmp/movie-night-test.html CHROMIUM_PATH=/path/to/chromium node tests/catalog.browser.cjs
```

Manifest/route tests, JavaScript logic tests, vet, Linux amd64 compilation, executable manifest and archive checksum were verified. Subprocess handshake could not run because this environment denies listening on Unix sockets. Browser integration could not run because the Chromium executable was unavailable. Live Silo catalog and artwork compatibility remain to be confirmed on the user's server.

## Upstream references
- https://github.com/Silo-Server/silo-server/tree/99a7e168d6c2af4f7847b566bf4492939e7f22bb
- https://github.com/Silo-Server/silo-plugin-sdk/tree/v0.44.0

## Next milestones
Seamless profile-scoped catalog access when supported by Silo; shared household state; configurable family rotation; movie selection, watched and undo; migration from Home Assistant; backup/export and optional Home Assistant synchronization.
