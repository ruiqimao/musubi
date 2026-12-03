# Musubi

Musubi is a protocol and server ecosystem for syncing and reading manga libraries across devices.

This repository contains the public API specification and a minimal reference server:

- [`proto/`](proto/) — The `musubi.v1` Protobuf/Connect API definitions and [protocol documentation](proto/README.md) (transport, OAuth 2.0 + PKCE authentication, incremental sync, images, and chapter download archives).
- [`minimal-server/`](minimal-server/) — A single-user, YAML-configured Go reference server backed by SQLite and [Komga](https://komga.org/) sources. See [`minimal-server/README.md`](minimal-server/README.md) to get started.

## iOS App

Musubi for iPhone and iPad is coming soon to the App Store. In the meantime, you can [join the public TestFlight beta](https://testflight.apple.com/join/1FnX9CWG). It connects to a Musubi server such as `minimal-server`, syncs your library and reading progress, and downloads chapters for offline reading. It doesn't include or link to any content. See the [privacy policy](PRIVACY.md).

## API Stability

`musubi.v1` is currently pre-1.0 and may still undergo breaking changes before stabilizing.

## Contributions

This repository is published as a one-way mirror for reference and issue tracking; external pull requests are not accepted. Bug reports and feedback via issues are welcome.

## License

[MIT](LICENSE)
