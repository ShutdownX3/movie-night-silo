# Movie Night for Silo — detailed guide

For changes in v0.5.1, see [CHANGELOG](../CHANGELOG.md). This guide retains the v0.5.0 behavioral details.

Native Silo web plugin for household movie rotation, movie selection and viewing history.
Target: Silo build-4006 (server source 99a7e168d6c2af4f7847b566bf4492939e7f22bb), Linux amd64, TrueNAS. Silo SDK v0.44.0, Go 1.27.5.

## v0.5.0 shared family
Existing family members remain local participants until you link a Silo account/profile. Open **Family rotation > Link Silo accounts > Invite** beside a name, then copy the one-time code and send it privately. Codes expire after seven days and regenerating one invalidates the previous code. The recipient signs into Silo on their own account/profile, opens Movie Night, and chooses Join family (or Join an existing family during setup). They paste the code and are bound to the organizer's existing family slot. No administrator key is required. The organizer can cancel invitations or unlink a participant; unlinking keeps the slot, history and selected film intact.

Members see the shared pick and viewing history and can choose or clear movies only when their linked slot is current. The organizer still manages all existing controls, including selecting on behalf of local members, marking watched, undo and scene customization. Each member uses their own profile-bound catalog:read key; the organizer's key is never shared. The app refreshes while visible every 15 seconds and on return to the tab; use Refresh for immediate updates. If the family selection is unavailable in a member's profile, the shared title remains visible but artwork, details and playback cannot be loaded. Invite only profiles with whom you intend to share movie titles and viewing history. Links support separate accounts and household profiles, one linked family per profile; an organizer's private rotation is retained if they join another family, provided they first unlink any invited members. Leaving restores the prior independent rotation (if present). The Movie Night icon is now popcorn on red.

An invite's profile locator grants no access until the family record independently authorizes the linked profile. On a partial join failure, retry the same invitation; a pending different invitation must be retried or canceled by its organizer before joining another. Invitation tokens are random and stored as digests, and raw codes appear only once in an authenticated organizer response. Family actions keep revision checks and CSRF bound to the selected family, including after revocation. No schema migration writes are needed for v0.4.2 data; however, downgrading and then saving with an older release may discard the new membership fields. Back up Silo before upgrading or rolling back.

This release does not create Watch Parties, schedule screenings, send notifications, or automatically advance the rotation. The native Silo player remains the only playback engine.

## v0.4.2 tighter feature spacing
Reduced the feature top padding to 12px at all viewport widths and removed the artificial minimum height so the poster and details sit closer to the picker heading. The full-bleed cinema, frame dimensions, and existing settings are unchanged.

## v0.4.1 full-bleed cinema
The selected theater photo extends edge-to-edge from the top of the page behind the header and feature, with a subtle background-only blur and a bottom fade into the Silo page color. The background height follows responsive content and scene editor changes. Existing scene settings and all household data remain unchanged.

## v0.4.0 theater presentation
The immersive hero replaces the featured card. Customize theater opens live controls for six CSS-rendered frames (Art Deco, Multiplex, Classic marquee, Minimalist, Neon, Walnut), three bundled original AI-generated cinema photographs, background dimming, frame glow, and automatic/fixed/custom/off signage. Choose a built-in preset or save up to 12 named custom combinations. Save scene commits the active scene; Save preset also saves the active scene. Cancel restores the last saved scene. Scenes are stored as optional validated household preferences using the existing revision-checked state API; changing a scene does not invalidate watched undo. Existing data without scene settings uses defaults. Downgrading to an older build and then writing household state may discard the new scene settings; keep the current backup and source.

## v0.3.3 changes
Current picker title, modal family rotation and editing, debounced live search, and poster hover selection (keyboard focus also reveals it; touch users select from movie details). No state schema changes.

## v0.3.2 fix
Supports the actual deterministic Silo movie IDs (movie-tmdb-..., movie-imdb-tt..., movie-tvdb-...) and local- IDs, while retaining compatibility with colon-delimited legacy records. The ID is passed unchanged to catalog details and native playback. No household or saved connection schema change.

## Upgrade
1. Back up Silo's configuration/database. This is unsigned community plugin code; install only if you trust its source.
2. As an administrator, open **Admin > Plugins > Catalog > Install from a file**.
3. Upload the intact movie-night-silo-v0.5.1-linux-amd64.zip. It has the same plugin ID, community.movie-night, and replaces the installed v0.5.0 or v0.4.2 release with backward-readable household data. Do not extract the ZIP or install it via the TrueNAS shell.
4. Enable Movie Night if necessary, return to the main Silo UI and reopen Movie Night using the primary profile.
5. If not already configured, enter family member names, separated by commas, in turn order; save. The first person becomes the current picker. Reorder using Family rotation > Edit family, or use the picker menu when no movie is selected. These names are local participants until linked with an invitation.
6. The saved catalog connection should reconnect automatically. If prompted, connect your existing dedicated catalog:read API key. The same key used in v0.2.0 works. If needed, in Silo Settings > API Keys create a key with only catalog:read, bound to the current profile. Enter it once and click Save & connect. Subsequent reloads automatically connect using the saved server-side credential. Forget saved key removes the saved connection but does not revoke the key in Silo.
7. Hover the search result poster and click Select movie, or open its details and select there. The featured title should appear with its poster, overview and Start movie button. Start movie opens Silo's native web player with restart=1. Mark watched manually after returning to Movie Night; it records the movie, clears the selection and advances the turn. Undo last watched restores the previous selection and picker until any other successful edit.
8. Reload Movie Night and verify that family order, selection and history remain. Check another browser/device using the same primary profile. Try marking watched simultaneously from two devices; one action should succeed, the other should receive a conflict (not create a duplicate).
9. Use Export backup in the history panel to save the household JSON independently. This version does not import/restore JSON or migrate Home Assistant automatically.

## Security and storage
- The primary profile owns its original household record. A linked profile is authorized only by both its persisted locator and the target household membership; uninvited profiles cannot see that household. A linked member can pick only on their turn; owner controls remain organizer-only. An invitation explicitly shares the family names, title/year, history and scene, not catalog credentials or protected artwork. Each profile independently authorizes library reads and playback.
- State is stored using Silo's encrypted, versioned plugin instance state API, scoped to the plugin installation and a hashed account + primary profile identity. Every household write uses compare-and-swap with the revision displayed by the client. Invitation acceptance uses a separately revision-checked locator and the target household revision. The plugin refuses to write if the storage API is unavailable, data is invalid, or the revision is stale. Server replies include a process-bound anti-CSRF token for mutation protection; it is not saved or exported.
- User-entered family names and movie reference (ID, title, year) are persisted. No session credential, signed artwork URL or full catalog metadata is stored in the household record. The dedicated catalog key is stored separately in Silo encrypted plugin state, scoped to the account and profile. The browser receives results through the plugin’s restricted profile-scoped catalog proxy; the server validates the reference format and confirms the movie type for ambiguous local IDs. In shared families every selection is verified against the selecting profile’s native catalog and canonical title; in unlinked local families provider-backed IDs are still validated by syntax. Playback requires a successful detail read. Playback and refreshed artwork require a successful catalog read of the selected item. The Silo player independently enforces playback permissions.
- The Silo login launch cookie authorizes plugin content routes. Native catalog reads are proxied server-side using the host-provided loopback IP URL, dedicated key and X-Profile-Id. Connection setup verifies the account and profile before saving. Saved keys are never returned to the browser or included in exports; the browser does not use localStorage for credentials. The proxy accepts only movie catalog list/detail reads and does not follow redirects. Prefer HTTPS. A non-loopback host URL is rejected.
- Typography uses bundled Plus Jakarta Sans (SIL OFL; license in web/fonts), native dark palette values and the public Silo branding accent, falling back to the default accent if unavailable. This remains a standalone plugin layout; it does not embed or duplicate Silo navigation.
- History is not silently truncated. A single household record is bounded by the host's 256 KiB size limit and an upper bound of 500 history entries; future retention/export/import management will be needed before reaching the limit. Writes at the limit fail without deleting history.
- Silo installations are replaced in place on upload. Back up the database and export the household before upgrades or uninstalling; uninstalling may remove plugin storage. No existing Home Assistant data, playback progress, Silo configuration, or catalog items are modified by the plugin. Actual playback may update Silo's own progress normally.
- No automatic completion detection, scheduling, Watch Party launch, nominations, Home Assistant sync yet. Granary native playback has been reported working in a developer test build.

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
Run `bash scripts/build-release.sh` on Linux amd64 to create the ZIP. It contains the executable named plugin and its generated manifest named manifest.json at the archive root, together with license notices. Do not substitute the embedded manifest with its checksum placeholder.

Optional DOM integration test (install jsdom 26 in a temporary location; no production dependency):
```sh
npm install --prefix /tmp/movie-night-ui-test jsdom@26
MOVIE_NIGHT_TEST_HTML=/tmp/movie-night-test.html go test -run TestRenderBrowserFixture
NODE_PATH=/tmp/movie-night-ui-test/node_modules MOVIE_NIGHT_TEST_HTML=/tmp/movie-night-test.html node tests/household.dom.cjs
NODE_PATH=/tmp/movie-night-ui-test/node_modules MOVIE_NIGHT_TEST_HTML=/tmp/movie-night-test.html node tests/membership.dom.cjs
```
Optional browser catalog test (requires Playwright and Chromium):
```sh
MOVIE_NIGHT_TEST_HTML=/tmp/movie-night-test.html CHROMIUM_PATH=/path/to/chromium node tests/catalog.browser.cjs
MOVIE_NIGHT_TEST_HTML=/tmp/movie-night-test.html CHROMIUM_PATH=/path/to/chromium node tests/theater.browser.cjs
```

Manifest/route and state tests, including authorization, stale revisions, concurrent writes, rotation, undo, and corrupt-state handling, plus client logic and mocked DOM integration tests, were verified. Live Silo storage, server loopback catalog access, saved-key reconnection and playback handoff remain to be tested. The theater stage was visually inspected in Chromium with mocked Silo data at desktop and phone widths. Live Silo playback and storage still require installation testing; the execution environment cannot reliably run the real plugin handshake.

## Upstream references
- https://github.com/Silo-Server/silo-server/tree/99a7e168d6c2af4f7847b566bf4492939e7f22bb
- https://github.com/Silo-Server/silo-plugin-sdk/tree/v0.44.0

## Roadmap
- Confirm storage persistence and native playback in live Silo.
- Add profile-safe multi-profile household interactions, nominations and automatic completion detection.
- Refine theater materials, custom theater branding/background uploads and full-screen portrait marquee mode.
- Migrate from Home Assistant; backup import and optional HA synchronization.
- Verify native Silo embedded navigation and Granary playback handoff across supported builds.
