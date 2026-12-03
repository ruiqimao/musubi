<p align="center"><img src="docs/images/icon.png" width="120" alt="Musubi app icon"></p>

<h1 align="center">Musubi</h1>

<p align="center"><a href="https://testflight.apple.com/join/1FnX9CWG"><img src="https://img.shields.io/badge/TestFlight-Join_the_iOS_beta-0D96F6?style=for-the-badge&logo=apple&logoColor=white" alt="Join the iOS beta on TestFlight"></a></p>

Musubi is an iOS reader for the manga and comic library you host yourself. It's built on an open sync protocol and a reference server that keep your library, reading progress, and history in sync across devices.

This repository contains the protocol and the server:

- [`proto/`](proto/) — The `musubi.v1` Protobuf/Connect API definitions and [protocol documentation](proto/README.md) (transport, OAuth 2.0 + PKCE authentication, incremental sync, images, and chapter download archives).
- [`minimal-server/`](minimal-server/) — A single-user, YAML-configured Go reference server backed by SQLite and [Komga](https://komga.org/) sources. See [`minimal-server/README.md`](minimal-server/README.md) to get started.

## iOS App

Musubi for iPhone and iPad is coming soon to the App Store. In the meantime, you can [join the public TestFlight beta](https://testflight.apple.com/join/1FnX9CWG). It connects to a Musubi server such as `minimal-server`, syncs your library and reading progress, and downloads chapters for offline reading. It doesn't include or link to any content. See the [privacy policy](PRIVACY.md).

<p align="center">
  <img src="docs/images/ios-library.jpg" width="180" alt="Library">
  <img src="docs/images/ios-series.jpg" width="180" alt="Series details">
  <img src="docs/images/ios-reader.jpg" width="180" alt="Reader">
  <img src="docs/images/ios-history.jpg" width="180" alt="Reading history">
</p>

## API Stability

`musubi.v1` is currently pre-1.0 and may still undergo breaking changes before stabilizing.

## Contributions

This repository is published as a one-way mirror for reference and issue tracking; external pull requests are not accepted. Bug reports and feedback via issues are welcome.

## License

[MIT](LICENSE)

## Acknowledgements

- **[izzie](https://izziecao.com)**: For early bug squashing and the app icon
