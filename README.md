# 🍿 Movie Night for Silo

A community plugin for organizing family movie nights around your own Silo movie library.

**Early-access release: v0.5.0.** Not an official Silo or Granary project.

## Features

- Rotating family movie picks, live catalog search and shared viewing history.
- A cinematic feature display with six poster-frame styles, three theater backgrounds and saved scene presets.
- Native playback handoff to Silo; Granary playback and sidebar navigation have been reported working in a developer test build.
- Invite-linked Silo accounts and profiles for remote family picks (experimental; independent live testing wanted).
- Profile-scoped catalog access and saved read-only credentials.

## Install

Current target: Silo build 4006, Linux amd64 server (including TrueNAS). Installation on other builds/platforms has not been verified.

1. Back up your Silo database and configuration.
2. Download the Linux amd64 plugin ZIP from this repository's Releases when available.
3. In Silo, open **Admin → Plugins → Catalog → Install from a file** and upload the intact ZIP. This is an unsigned community plugin.
4. Enable Movie Night and open it from Silo. Set up your family's turn order.
5. If prompted, create a dedicated profile-bound Silo API key with only `catalog:read`, then use **Save & connect**. Never share the key or use an administrator key.
6. Search for a movie and select it from its poster or details. Start the movie using native playback; mark it watched manually to advance the rotation.

For upgrade, backup, family invitations, security and troubleshooting, see the [detailed documentation](docs/development-and-release-history.md).

## Help test

Please include your Silo build, server platform, plugin version, and (if applicable) Granary or browser version when reporting an issue. Test setup, persistence after restart, movie picks, native playback, scene presets, and linked-profile permissions. Never post API keys, invite codes, private server addresses, household names, or unredacted logs.

## Roadmap

- Validate shared family permissions and remote picks across separate accounts.
- Native Watch Party launch and optional scheduling.
- Home Assistant dashboard integration and backup import.
- Additional theater customization.

## Development

Requires Go 1.27.5 and Node.js. Run:

```sh
go test ./...
go vet ./...
node --test tests/catalog.test.cjs
```

See the [build and packaging instructions](docs/development-and-release-history.md#buildvalidate). The installable archive must contain the compiled plugin and generated manifest at the ZIP root.

## Credits

Built for the [Silo](https://siloserver.org/) ecosystem with the [Silo plugin SDK](https://github.com/Silo-Server/silo-plugin-sdk). Thanks to JoKeR and the [Granary](https://github.com/JoKerIsCraZy/granary) project for native client testing. Plus Jakarta Sans is distributed under its [SIL Open Font License](web/fonts/LICENSE); bundled theater backgrounds are AI-generated.

Project license is pending the maintainer's decision. No additional license grant is implied by the availability of this source.
