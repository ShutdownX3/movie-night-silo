<div align="center">
  <img src="docs/images/movie-night.png" width="112" alt="Movie Night Art Deco popcorn icon" />
  <h1>Movie Night for Silo</h1>
  <p><strong>Make every movie night an occasion.</strong></p>
  <p>Family movie rotation, cinematic poster displays, and shared viewing history for your own Silo library.</p>
  <p><a href="https://github.com/ShutdownX3/movie-night-silo/releases">Releases</a> · <a href="#installation">Installation</a> · <a href="#help-test">Help test</a> · <a href="LICENSE">MIT License</a></p>
</div>

![Movie Night with an Art Deco lobby and framed feature poster](docs/images/theater.webp)

*Demonstration screenshot from the running plugin UI with mock catalog data and a fictional movie.*

## Features

- **Family movie night** — rotate picks, browse or live-search your library, and mark a film watched to advance the turn.
- **Your own cinema** — six poster frames, three theater backgrounds, adjustable lighting and saved scene presets.
- **Native playback** — hand off to Silo's player. Granary navigation and playback have also been reported working in a developer test build.
- **Shared picks** — link invited Silo accounts or profiles to a family slot. Remote membership is experimental and needs independent live testing.
- **Persistent history** — selections and viewing history remain separate from Silo playback progress, with a backup export.

![Alternative classic cinema theme](docs/images/classic.webp)

## Installation

**v0.5.1 community-testing candidate** · Linux amd64 Silo server (including TrueNAS). Built against Silo build 4006 and SDK v0.44.0; other versions/platforms are not verified. This is an independent, unsigned community plugin, not an official Silo or Granary project.

1. Back up your Silo database and configuration.
2. Download the intact Linux amd64 ZIP from [Releases](https://github.com/ShutdownX3/movie-night-silo/releases) when the pre-release is available.
3. Open **Admin → Plugins → Catalog → Install from a file** in Silo. Upload the ZIP without extracting it.
4. Enable Movie Night and open it from Silo. Configure your family's turn order.
5. If prompted, create a dedicated, profile-bound Silo API key with **only** `catalog:read`, then use **Save & connect**. Never share your key.
6. Select a film, start native playback, and mark it watched manually afterward.

Upgrading from v0.5.0 uses the same plugin ID and state schema. No new setup or data migration is intended. See the [detailed guide](docs/development-and-release-history.md) for backup, family invitations, and troubleshooting.

## Help test

We're looking for feedback on installation, persistent selections, native playback, theater customization, and linked-profile permissions across different accounts.

Report problems via [Issues](https://github.com/ShutdownX3/movie-night-silo/issues) with the Movie Night version, Silo build, server platform and Granary/browser version. Never post API keys, invitation codes, private server addresses, household names or unredacted logs.

### Known limitations

- Remote family membership is experimental; the organizer still marks watched manually.
- Watch Party creation, scheduling, automatic completion detection, and Home Assistant sync are not implemented.
- Native navigation and playback depend on the host client; custom sidebar icon support is not guaranteed.
- The plugin is unsigned; live installation compatibility must be verified per server build.

## Development

Requires Go 1.27.5, Node.js and Python 3 for packaging.

```sh
go test ./...
go vet ./...
node --test tests/catalog.test.cjs
bash scripts/build-release.sh
```

The last command builds the installable ZIP in `dist/` on a Linux amd64 host. GitHub Actions runs tests and builds an unsigned downloadable artifact; publication is a separate maintainer step.

See the [detailed development guide](docs/development-and-release-history.md#buildvalidate) and [release notes](CHANGELOG.md).

## Credits and license

Movie Night is maintained by ShutdownX3 and licensed under the [MIT License](LICENSE). The bundled Plus Jakarta Sans font is separately distributed under its [SIL Open Font License](web/fonts/LICENSE); third-party dependencies retain their own licenses. The theater imagery, icon and fictional demonstration poster are AI-generated.

Built for the [Silo](https://siloserver.org/) ecosystem using the [Silo plugin SDK](https://github.com/Silo-Server/silo-plugin-sdk). Thanks to JoKeR and [Granary](https://github.com/JoKerIsCraZy/granary) for native client testing.
