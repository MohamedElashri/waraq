# <img src="cmd/waraq/assets/waraq.svg" width="48" alt=""> Waraq

A native [FreshRSS](https://freshrss.org/) reader for Linux, built with Go and Qt 6.

[![CI](https://github.com/MohamedElashri/waraq/actions/workflows/release.yml/badge.svg?branch=main)](https://github.com/MohamedElashri/waraq/actions/workflows/release.yml)
[![Leave a tip on Ko-fi](https://img.shields.io/badge/Ko--fi-Leave%20a%20tip-913F51?logo=ko-fi&logoColor=white)](https://ko-fi.com/melashri)

![Waraq in dark mode with feeds, the article list and an open article](docs/reader.png)

Read and search articles offline. Waraq syncs read and starred articles when you reconnect. Reader View loads full articles on request. Remote images are blocked by default.

## Install

On **Linux x86-64**, install Qt 6 Widgets, the Qt platform plugins, curl and desktop-file-utils. On Ubuntu 24.04 run

```sh
sudo apt install curl ca-certificates desktop-file-utils libqt6widgets6t64 qt6-qpa-plugins qt6-wayland
```

Run the installer as your regular user. It verifies the latest release tarball against its pinned SHA-256 checksum and installs Waraq under `~/.local`.

```sh
curl -fsSL https://github.com/MohamedElashri/waraq/releases/latest/download/install.sh | sh
```

Launch **Waraq** from the desktop menu or run `~/.local/bin/waraq`. Alternatively, download the Ubuntu 24.04 amd64 `.deb` from [Releases](https://github.com/MohamedElashri/waraq/releases/latest) and run `sudo apt install ./waraq_*_amd64.deb` in the download directory.

## Quick start

Enable API access in FreshRSS and sign in with your server URL, username and **API password**, or choose **Try Demo**. Waraq opens your cached library offline. Choose **Reconnect** to sync. The local cache is unencrypted. You can save your sign-in in the desktop keyring.

Press **Space** to scroll or open the next unread article, **M** to toggle read, **S** to star, **Ctrl+F** to search and **F1** for all shortcuts.

While signed in, Waraq checks GitHub daily. Use **Menu > Check for Updates** anytime. Curl installs ask before updating and use the new version on restart. Other installs link to the release page.

## Build from source

With Go 1.26+ and CGO enabled, run these commands on Ubuntu.

```sh
sudo apt install build-essential pkg-config qt6-base-dev desktop-file-utils
make build
./waraq
```

Use `make check` with golangci-lint v2 to run the tests. Use `make package` with dpkg-dev to build local packages.

[GPL-3.0-or-later](LICENSE)
