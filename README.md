# <img src="cmd/waraq/assets/waraq.svg" width="48" alt=""> Waraq

A native [FreshRSS](https://freshrss.org/) reader for Linux, built with Go and Qt 6.

[![CI](https://github.com/MohamedElashri/waraq/actions/workflows/release.yml/badge.svg?branch=main)](https://github.com/MohamedElashri/waraq/actions/workflows/release.yml)
[![Leave a tip on Ko-fi](https://img.shields.io/badge/Ko--fi-Leave%20a%20tip-913F51?logo=ko-fi&logoColor=white)](https://ko-fi.com/melashri)

![Waraq in dark mode with feeds, the article list and an open article](docs/reader.png)

Read and search articles offline. Waraq syncs read and starred articles when you reconnect. Reader View loads the full article on request, and remote images stay blocked by default.

## Build and run

Requires Go 1.26 or later with CGO enabled. On Ubuntu, install the build dependencies and run the following from the project directory.

```sh
sudo apt install build-essential pkg-config qt6-base-dev desktop-file-utils
make build
./waraq
```

Sign in with your FreshRSS server URL, username and API password, or choose **Try Demo**. Run `make install` to add Waraq to your desktop menu.

[User guide](docs/usage.md) | [Keyboard shortcuts](docs/usage.md#keyboard-shortcuts) | [GPL-3.0-or-later](LICENSE)
