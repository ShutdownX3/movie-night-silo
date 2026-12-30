# Movie Night for Silo — v0.1.0 developer preview

A minimal native server plugin proving authenticated navigation before implementing the family movie-night workflow.

Target: Silo build-4006 (server source 99a7e168d6c2af4f7847b566bf4492939e7f22bb), Linux amd64, TrueNAS. Silo SDK v0.44.0, Go 1.27.5.

## Installation
1. Back up your Silo configuration/database as usual. This is unsigned community plugin code; install only if you trust its source.
2. From Silo's web interface as an administrator, open Admin > Plugins > Catalog > Install from a file.
3. Upload the intact movie-night-silo-v0.1.0-linux-amd64.zip. Do not install this through TrueNAS Apps or Home Assistant.
4. Confirm installation and enable the plugin if necessary.
5. Return to the main Silo interface, refresh if necessary, and open Movie Night under Apps (possibly grouped under Family).
6. Confirm the page loads and identifies the current account and active profile. Switch profiles and open the page again to confirm it changes.

If the page or installation fails, capture the error and relevant Silo logs, removing tokens. Disable or uninstall Movie Night to roll back. This release has no persistent data and no changes to your existing Home Assistant setup.

## Scope
One authenticated GET route; no external network requests, no API key, no library mutations, no movie search, selection, history, rotation, or undo yet. The frontend displays only diagnostic account/profile context (provided by Silo's authenticated proxy) and adapts to its light/dark theme. This is a native plugin page for the Silo web client, not a Granary extension.

## Build
Run with Go 1.27.5:
```sh
go test ./...
go vet ./...
CGO_ENABLED=0 GOOS=linux GOARCH=amd64 GOAMD64=v1 go build -buildvcs=false -trimpath -ldflags='-s -w' -o plugin .
./plugin manifest > manifest-release.json
MOVIE_NIGHT_BINARY=./plugin go test -run TestPluginHandshake -v
```
The Silo ZIP package contains the executable named `plugin` and its generated manifest named `manifest.json` at the archive root. Do not substitute the embedded manifest with the checksum placeholder.

Manifest/route unit tests, compile, vet, executable manifest and archive checksum verified. The subprocess handshake test is included but could not run here because the environment denies listening on Unix sockets. Live Silo compatibility is unverified.

## Upstream references
- https://github.com/Silo-Server/silo-server/tree/99a7e168d6c2af4f7847b566bf4492939e7f22bb
- https://github.com/Silo-Server/silo-plugin-sdk/tree/v0.44.0

## Next milestones
Native movie search and artwork; shared household state; configurable family rotation; watched and undo; migration from Home Assistant; backup/export and optional Home Assistant synchronization.
