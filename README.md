<h1 align="center">
  <img src="cmd/waraq/assets/waraq.svg" width="56" align="middle" alt=""> Waraq
</h1>
<p align="center"><strong>Your FreshRSS feeds, ready to read offline.</strong></p>
<p align="center">A native Linux reader built with Go and Qt 6. Free and open source.</p>
<p align="center">
  <a href="https://github.com/MohamedElashri/waraq/releases/latest"><img src="https://img.shields.io/github/v/release/MohamedElashri/waraq?label=Download%20stable&amp;style=for-the-badge&amp;color=196f55" alt="Download the latest stable release"></a>
  <a href="https://ko-fi.com/melashri"><img src="https://img.shields.io/badge/Ko--fi-Leave%20a%20tip-913F51?style=for-the-badge&amp;logo=ko-fi&amp;logoColor=white" alt="Leave a tip on Ko-fi"></a>
</p>
<p align="center">
  <a href="https://github.com/MohamedElashri/waraq/actions/workflows/ci.yml?query=branch%3Amain"><img src="https://github.com/MohamedElashri/waraq/actions/workflows/ci.yml/badge.svg?branch=main" alt="CI on main"></a>
  <a href="LICENSE"><img src="https://img.shields.io/badge/license-GPL--3.0--or--later-196f55" alt="GPL-3.0-or-later license"></a>
</p>
<p align="center">
  <a href="#install">Install</a> &middot;
  <a href="#quick-start">Quick start</a> &middot;
  <a href="#looks">Looks</a> &middot;
  <a href="#build-from-source">Build from source</a> &middot;
  <a href="https://github.com/MohamedElashri/waraq/releases">Release notes</a>
</p>

<p align="center">
  <picture>
    <source media="(prefers-color-scheme: dark)" srcset="docs/reader.png">
    <img src="docs/reader-light.png" width="1000" alt="Waraq showing feed folders, the article list and Listening to the lake open in the reading pane">
  </picture>
</p>

Waraq remembers your place in each article. You can search your library,
star articles and mark them as read offline. Choose **Reconnect** to sync
your changes with [FreshRSS](https://freshrss.org/).

## Install

Waraq runs on **Linux x86-64**. On Ubuntu 24.04, install the dependencies first.

```sh
sudo apt install curl ca-certificates desktop-file-utils libqt6widgets6t64 qt6-qpa-plugins qt6-wayland
```

Run the installer as your regular user. It verifies the release tarball's
SHA-256 checksum and installs Waraq under `~/.local`.

```sh
curl -fsSL https://github.com/MohamedElashri/waraq/releases/latest/download/install.sh | sh
```

Prefer a system package? Download the [Ubuntu 24.04 amd64 .deb](https://github.com/MohamedElashri/waraq/releases/latest)
and run `sudo apt install ./waraq_*_amd64.deb` in the download directory.

## Quick start

Open **Waraq** from the desktop menu or run `~/.local/bin/waraq`. Choose
**Try Demo** to explore the reader without an account.

To sign in, enable API access in FreshRSS and enter your server URL, username
and **API password**. Save your sign-in in the desktop keyring and enable
**Settings > Sync & Offline > Reconnect automatically** to connect at startup
and try signing in again if FreshRSS rejects an active session. By default,
Waraq starts offline. The local article cache is unencrypted.

An article stays unread while you read it. Waraq marks it read when you
move to another article or leave the view. Previews, closing Waraq and
disconnecting leave it unread. Press **M** to change the current state
immediately. For manual marking only, turn off **Settings > Reading > Mark read
when leaving an article**.

Open **Settings** with **Ctrl+,**. Appearance includes 10 light and 10 dark
theme presets, interface font and size, accent color, and workspace layout.
Choose **Configure Toolbar** in Appearance or right-click the toolbar to
set its width, reorder its commands, and choose which controls to show,
including the Add Feeds control in the Library.
Reading controls article typography, alignment, details, and link behavior.
You can also prefer saved Reader View text when it is available. Use **Sync & Offline** to choose a
refresh interval and notification threshold per account, and **Shortcuts**
to edit key bindings or restore the defaults. On desktops that report wake
events, Waraq catches up after sleep when an automatic refresh was due.

Read and star changes are saved locally right away. Waraq waits one minute
from each change before uploading it, even with **Sync Now**. Reverse it during that
minute or open **Pending Changes** to cancel unsent edits, including automatic reads.

Choose **+ > Subscribe to Feed...** at the top right of the Library pane. Enter
the feed URL, or paste a public HTTPS website and choose **Preview** to find its
advertised feeds. From a terminal, `waraq --subscribe https://example.org/feed.xml`
opens the same dialog with the URL filled in. Right-click a subscribed feed and
choose **Unsubscribe...** to remove it. Both commands are also available in the
**Account** menu, along with
the connection status and last successful sync.

The timeline groups articles by publication day. In a narrow window, use
**Feeds** to choose a source and **Back to Articles** to return from an article
to the same place in the timeline. **Timeline > Show Article Thumbnails** uses
images already saved on this device.

Waraq downloads all available articles in the background by default. Choose
**Article History** at sign-in or under **Settings > Sync & Offline** to limit read history
by article count or days. The setting applies to all accounts. Syncing or
restarting removes older read articles locally. Waraq always keeps unread,
starred, unsynced and **Read Later** articles. **Continue Reading** shows
partially read articles. Both lists are local to this device.

| To | Use |
| --- | --- |
| Scroll or open the next unread article | **Space** |
| Toggle read or starred status | **M** or **S** |
| Search your library | **Ctrl+F** |
| Save a search in the sidebar | **Search Options > Advanced Search** |
| Load the full article in Reader View | **Ctrl+Shift+R** |
| Load images for this article (blocked by default) | **Ctrl+I** |
| Open Settings | **Ctrl+,** |
| Show keyboard shortcuts | **F1** |

Select articles and choose **Prepare for Offline Reading** to download text
from their publishers without loading images. Right-click a feed and enable
**Download Full Text Automatically** to prepare new articles from that feed
after a sync.

Use **Article > Save Article as HTML** or **Save Article as PDF** to save the
article you're viewing with its cached images. Click an image to enlarge it
and use the arrow keys to browse other loaded images in the article. Audio
and video links supplied by a feed appear under
**Media** and open in your browser when selected. **Settings > Sync & Offline >
Cache Storage** shows local cache sizes and can compact the database.

Drag a feed onto a folder in the library or use **Move to Folder** in its
context menu. Right-click a folder and choose **Add Feed to This Folder** to
prefill the destination. Use **Mute Notifications** in a feed's context menu
to silence its desktop alerts. Use **Account > Manage Feeds** to subscribe,
rename or unsubscribe.
The feed details include its RSS URL and publisher website when available.
Use **Import OPML** or **Export OPML** in **Account** to transfer a feed list
with folders. Import shows a preview before adding feeds to FreshRSS.

Use **Article > Labels** to apply or remove FreshRSS labels. The **Selection**
menu can label multiple articles at once. Browse labeled articles in the
library's **Labels** section.

Find your version under **Menu > About Waraq**. Waraq checks GitHub daily
while signed in. You can also use **Menu > Check for Updates**.
If you installed with curl, approve the update and choose **Restart** or
**Cancel**. Cancel keeps Waraq running until you reopen it. Other installations
open the release page.

## Looks

| Find text in Reading Mode | Adjust reading settings |
| :---: | :---: |
| [![Reading Mode with the word offline highlighted and a match count](docs/reading-mode.png)](docs/reading-mode.png) | [![Settings open to Reading, with typography controls and an article preview](docs/appearance.png)](docs/appearance.png) |
| **F11** to focus on the article, **Ctrl+Shift+F** to find text | **Ctrl+,** opens Settings for appearance, reading, library, sync, and shortcuts |

## Build from source

With Go 1.26+ and CGO enabled, run these commands on Ubuntu.

```sh
sudo apt install build-essential pkg-config qt6-base-dev desktop-file-utils
make build
./waraq
```

Use `make check` with golangci-lint v2 to run the tests. Use `make package` with dpkg-dev to build local packages.

[CI on main](https://github.com/MohamedElashri/waraq/actions/workflows/ci.yml?query=branch%3Amain)
provides staging packages and checksums for testing. Pushing a `vX.Y.Z` tag
creates a draft release for manual publication.
