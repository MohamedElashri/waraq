# Waraq user guide

Waraq is a native Linux reader for one FreshRSS account at a time. It uses Go, Qt 6 Widgets via MIQT, and SQLite. A FreshRSS server manages the subscriptions. On first launch, sign in or choose **Try Demo** to read sample articles without an account.

## Install a release

Use the amd64 Debian package on Ubuntu 24.04. Download the `.deb`, `.tar.gz` and `SHA256SUMS` from the same release into an empty directory. Verify both files before installing.

```sh
sha256sum --check SHA256SUMS
sudo apt install ./waraq_*_amd64.deb
waraq --version
```

For a manual installation, extract the Linux amd64 tarball and run `bin/waraq` inside the extracted directory. The archive uses system libraries. It needs a compatible glibc, Qt 6 Widgets and Qt platform plugins. On Ubuntu 24.04 install `libqt6widgets6t64`, `qt6-qpa-plugins` and `ca-certificates`. For native Wayland support install `qt6-wayland`.

## Build and launch

Use Go 1.26 or later with CGO enabled, a C/C++ toolchain, Make, pkg-config, and Qt 6 Widgets development files. On Ubuntu, the relevant packages are `build-essential`, `pkg-config`, `qt6-base-dev`, and `desktop-file-utils`. Install Go separately if the distribution's version is older.

From the project directory, run

```sh
pkg-config --modversion Qt6Widgets
make build
./waraq
```

## Install for your user

Run `make install` as your desktop user. The target builds the binary and uses `desktop-file-install` from desktop-file-utils. It installs or updates these files, with `$XDG_DATA_HOME` defaulting to `~/.local/share`.

- `~/.local/bin/waraq`
- `$XDG_DATA_HOME/applications/waraq.desktop`
- `$XDG_DATA_HOME/icons/hicolor/scalable/apps/waraq.svg`
- `$XDG_DATA_HOME/icons/hicolor/256x256/apps/waraq.png`

Launch **Waraq** from the desktop application menu or run `~/.local/bin/waraq`. The launcher uses the absolute path to the installed program. To uninstall, remove the four installed files. This leaves your library and any keyring entry in place.

## Connect and read

Enable API access in FreshRSS and set an API password. In the connection dialog, enter the installation URL or full `greader.php` address, username, and API password. Use HTTPS except for a loopback server. Use the final URL because API redirects are blocked.

**Try Demo** opens eight sample articles. Ctrl+R adds one more. Sample articles and their flags last only for this session. Choose **Connect** in the toolbar to sign in from the demo.

Waraq opens the last account offline. Choose **Reconnect** to sign in and send pending changes. Optional credential storage uses the desktop Secret Service. If saving fails, the current session still works. **Menu > Account > Disconnect** returns to the connection dialog and hides the cache until the same account signs in. To remove saved credentials, choose **Forget saved sign-in** in the connection dialog.

A preview leaves the article unread. Opening it marks it read and keeps it open if it leaves Unread. Today uses the publication date in local time. Search covers titles, feed text and saved Reader View text within the selected view. Remote article images are blocked by default.

Choose **Menu > Reader Appearance** (Ctrl+,) to preview a font, text size (10-22 pt), line spacing, paragraph spacing, and maximum column width. The article follows the system theme by default. Light, Dark and Sepia affect only the article pane. The column fits the available space, so try F11 to see wider settings. Choose **OK** to apply changes or **Restore Defaults** and then **OK** to reset all reading preferences. Ctrl+0 resets only text size.

The article header groups the publication and author above the headline and displays the date below. A cached feed icon appears on the right when available. Waraq omits an author that repeats the feed name. When a leading plain paragraph repeats the full byline and date, Waraq hides that paragraph. Timeline excerpts also skip matching credits. The original feed text stays searchable. Older cached articles gain bylines when FreshRSS sends them again.

### Layout and toolbar

Open **Menu > Layout** or right-click the toolbar. **Three Columns** starts with about 17% of the width for the library, 25% for the timeline and 58% for the reader. Narrow windows and large fonts can change those proportions. **Article Below Timeline** stacks the timeline and reader beside the library. **Library on Right** mirrors the three columns. Drag the dividers to resize panes. Waraq keeps your saved sizes for each layout. Choose **Reset Pane Sizes** to apply the new defaults to the current layout.

In **Three Columns**, the default toolbar groups **Library** (F9) and connection controls on the left, the heading and filters above the timeline, and **Next Unread** with the article commands above the reader when space permits. Common reading commands use compact icons. Hover for the command and shortcut. In a narrow window, another layout or a custom button arrangement, the heading and filters stay with the list. Use **Menu > Text Size** or **Reader Appearance** for text size. History and article navigation remain available from the menu and keyboard.

Choose **Menu > Configure Toolbar** to show, hide and reorder commands. Space toggles a checkmark. Use **Move Up** or **Move Down** to change the order. Choose **Adaptive labels** or **Compact icons**, then select **OK**. **Restore Defaults** resets the order, visibility and button style in the dialog.

Search and Menu stay on the right. Buttons without a suitable icon keep a label. On narrow windows, commands that do not fit remain available through the menus and shortcuts. Layout and toolbar preferences are shared across accounts and samples. Waraq upgrades the previous default toolbar automatically and keeps customized orders, hidden commands and compact icons.

**Menu > Account** shows the account status, sync and connection commands. While offline, you can reconnect from the toolbar or press Ctrl+R. The bottom bar appears for activity, errors, pending changes, temporary feedback and recent edits.

### Smart feeds and search

Open **Menu > Configure Smart Feeds** to reorder the sidebar or hide Today, Unread and Starred. All articles stays available. If you hide the selected smart feed, Waraq switches to All articles and keeps the open article. Smart feed settings are shared across accounts and samples.

Press **Ctrl+F** to search the current feed, folder or smart feed. Click the magnifying glass or press **Alt+Down** in the field for **Search Options**. Use **Unread Only** to filter the current view or **Search All Articles** to broaden the same query. Choosing a recent search previews matches. Enter opens the selected result.

Waraq remembers up to ten recent searches in memory. **Clear Recent Searches**, switching accounts, disconnecting and quitting clear this list. The active query is saved separately with the last view. Clear the field before leaving the account if you want to reopen without a search.

### Timeline and feed icons

Open the options button in the timeline heading or choose **Menu > Timeline**. Choose newest or oldest first, compact, normal or spacious rows, and zero to three excerpt lines. Long headlines can take up to two lines from the excerpt, for a maximum of three headline lines. Setting excerpts to **None** keeps headlines to one line. Source, publication time and read and star indicators stay visible. Settings apply immediately and are shared across accounts and samples. **Restore Timeline Defaults** returns to newest first, normal spacing, two excerpt lines and visible feed icons.

**Show Feed Icons** controls the sidebar, timeline and article header. While signed in, Waraq requests missing icons only from the configured FreshRSS installation, without credentials, cookies, referrers or redirects. Waraq never contacts publishers for icons. [FreshRSS itself can refresh missing or stale icons from publishers](https://github.com/FreshRSS/FreshRSS/blob/edge/p/f.php#L38-L64). Cached icons work offline. The sidebar and timeline use up to two local initials for unavailable or unsupported icons. Their color follows the subscription ID. For example, The Go Blog appears as GB. Hide icons to stop requests.

A dot marks unread articles. The funnel button in the timeline heading limits the current view to unread articles until you change feeds. **Menu > Hide Read Feeds** hides subscriptions with no cached unread articles. The selected feed and its folder stay visible until you move away. Both filters reset on restart.

Press **Space** to page through an article or **N** to go straight to the next unread article. At the end, Space also goes to the next unread article. Both actions stay within the current view and search, wrap once, and leave the article open when there are no other unread matches.

Right-click an article in the list to preview it without marking it read. The menu lets you mark it read or unread, star it, open it in a browser, or copy its link. Right-clicking in the reader also keeps the standard text and hyperlink commands.

### Share an article

Choose **Share** in the default toolbar or **Menu > Article > Share** for an article with a web link. The same menu is available from the article context menu. Copy the link, the title and link, or a Markdown link. **Ctrl+Shift+C** still copies just the link.

**Email Link** opens a draft with the article title and URL in your default mail application. Waraq does not send the message. **Open With** asks the Linux desktop portal to let you choose an application for the URL. It requires [OpenURI version 3 or later](https://flatpak.github.io/xdg-desktop-portal/docs/doc-org.freedesktop.portal.OpenURI.html). If the chooser is unavailable, you can still copy the link.

### Multiple selection and undo

In the timeline, Ctrl+click toggles individual articles. Shift+click or Shift+Up/Down selects a range. Ctrl+A selects every cached result in the current view, including matches below the viewport. Selecting a group leaves read flags unchanged. Escape clears the group.

Right-click a selected row or open **Menu > Selection** to mark the group read or unread, star it, or remove stars. The toolbar and M or S also work on the group. For a mixed selection, M marks the group read and S stars it. When every selected article already has that flag, the shortcut clears it.

**Mark All Read in View** applies to all cached matches in the current feed, folder or smart feed, including the active search and filters. The count shows how many unread articles will change. This command is also in the timeline options.

After an explicit read or star change, the bottom bar offers **Undo** for eight seconds. Ctrl+Z and **Menu > Selection > Undo** remain available after the button disappears. Each batch is one step, and undo only affects articles changed by that command. Opening an article adds no undo step. Waraq keeps 20 steps in memory and clears them on disconnect or exit. Changes and reversals are saved locally and sync when connected.

### Reading positions and history

Waraq remembers where you stopped in each cached article, separately for the feed and Reader View. It saves positions for this account on close or disconnect. If the layout changes, Waraq restores the same fraction of the scroll range. A changed article URL clears its Reader View position.

**Back** (Alt+Left) and **Forward** (Alt+Right) revisit up to 100 explicit opens in this session. They restore the article, its version when available, the feed or folder, and the library search without changing read flags. Previews do not enter history. Back from a different preview returns to the last opened article. Opening another article after going back starts a new branch. Disconnecting or closing Waraq clears history.

### Find in article

Press **Ctrl+Shift+F** to search the text currently displayed in the reader. Type a word or phrase to highlight the first case-insensitive match. Enter or F3 moves forward and Shift+Enter or Shift+F3 moves backward. Both directions wrap. Escape closes the bar. The find term stays separate from the library search and clears when you close the bar or leave the article.

### Keyboard shortcuts

| Shortcut | Action |
| --- | --- |
| F1 | Show keyboard shortcuts |
| F10 | Open the application menu |
| Shift+F10 | Open the article or selection menu in the list |
| Shift+Up / Down | Extend the timeline selection |
| Ctrl+A | Select all matching articles when the timeline has focus |
| Ctrl+Z | Undo a read or star change, or undo typing in a text field |
| Ctrl+F | Search cached articles in the current view |
| Alt+Down | Open search options while the search field has focus |
| Ctrl+Shift+F | Find in the open article |
| F3 / Shift+F3 | Next / previous match in the article |
| Alt+Left / Alt+Right | Back / forward in reading history |
| F9 | Show or hide the library sidebar |
| F11 | Toggle reading mode with a centered article and hidden navigation panes |
| Escape | Close find, leave reading mode, clear the group selection, or clear library search |
| Space | Page through the article, then open the next unread match |
| N | Open the next unread match in the current view |
| Left / Right | Move between panes or collapse and expand folders. Pane directions reverse with the library on the right |
| J / K | Next / previous article in the list or reader |
| Down / Up, Enter | Navigate the article list, open the selected result |
| M, S, O | Toggle read state, toggle star, open original in the browser |
| Ctrl+Shift+C | Copy the current article's web link |
| Ctrl+Shift+R | Toggle Reader View or stop loading the page |
| Ctrl+I | Load images for this article or stop the download |
| Ctrl+, | Open Reader Appearance |
| Ctrl++ or Ctrl+=, Ctrl+- | Increase or decrease reading size |
| Ctrl+0 | Reset reading size to 13 pt |
| Ctrl+R | Reconnect, load older articles, or retry the indicated operation |
| F5 | Sync now while signed in |
| Ctrl+Q | Quit Waraq |

Waraq syncs every 15 minutes while signed in. Read and star changes are saved locally and sent immediately when connected. A pending change wins for its flag. Changes to the other flag can still arrive from FreshRSS.

## Reader View

For a feed that only sends a summary, choose **Reader View** (Ctrl+Shift+R) to load the original page while signed in. Press it again to stop loading or switch back to the feed. Switching keeps your position in each version and leaves the read and star flags alone. F11 hides the navigation panes in either version.

**Menu > Article > Prefer Reader View for This Feed** asks for confirmation before enabling automatic requests. While signed in, opening an article from that feed requests its page if a saved copy is missing. Previews, searches, sync and offline startup never request pages. Uncheck the same command to turn off automatic requests. Image permissions are separate.

The website can see your IP address and track visits. Waraq requests public HTTPS pages directly on port 443, without redirects, cookies, referrers, system proxies or FreshRSS credentials. It accepts up to 2 MiB of HTML and uses [Go Readability](https://pkg.go.dev/codeberg.org/readeck/go-readability/v2) locally. Pages requiring JavaScript or sign-in, very short posts and complex layouts may fail. The feed stays available. You can retry or use **Open Original** (O).

New Reader View copies omit recognized lists of related or recommended articles. Previously saved copies keep their original content. Saved text is searchable offline. When only the extracted text matches, Waraq previews that version. Each account keeps its feed preferences and filtered article copies in the local library. A copy expires when its article leaves the cache or the original URL changes.

## Article images

Cached images appear offline. When images are missing, **Load Images** appears in the toolbar beside the reading commands. Use it or Ctrl+I to request images for the open article, even before reconnecting to FreshRSS. The same control can stop a download or retry missing images. The command is also in **Menu > Article**. Click a picture to enlarge it, choose **Actual Size** to inspect details, and press Escape to return.

Image hosts can see your IP address and track requests. To allow automatic downloads, use **Menu > Article > Always Load Images for This Feed** and confirm. While signed in, this applies to articles you open or preview, including images hosted by third parties. Uncheck the same command to revoke permission. Loading images alone leaves read and star flags unchanged.

Waraq requests public HTTPS images directly on port 443, without redirects, cookies, referrers, system proxies or FreshRSS credentials. It supports JPEG, PNG and the first frame of GIF. Each article can load up to 12 distinct images and 16 million pixels in total. Individual images are limited to 5 MiB, 8 million pixels and 8,192 pixels per side. Unavailable images keep their alternative text.

## Local data

The private SQLite library at `$XDG_DATA_HOME/waraq/library.db` is **unencrypted**. It contains server addresses, usernames, article content, flags, pending edits, and view state including search text. API passwords and session tokens are excluded. The cache keeps the latest 1,000 read articles per account plus unread, starred, and unsynced items. Closing the window or disconnecting saves the current view. Reader appearance is shared across accounts and offline samples. Each account keeps its own search and reading position.

The same library stores image permissions, feed icon URLs and downloaded images separately for each account. Feed icons share the image cache limits. Waraq evicts the oldest downloads above 100 MiB of image data or 2,048 images across all accounts. **Menu > Clear Image Cache** removes offline article images and feed icons for all accounts after confirmation. Articles and feed permissions remain. SQLite can reuse the freed space, so the file may stay the same size.

## Development

Run `make check` with golangci-lint v2 and desktop-file-utils installed. This checks the desktop entry, formatting, vet, lint, tests, and race detection. The Qt tests run offscreen with temporary databases and fixtures.

The window icon is embedded as a PNG for Qt installations without the SVG plugin. After editing the SVG, regenerate it with `rsvg-convert -w 256 -h 256 cmd/waraq/assets/waraq.svg -o cmd/waraq/assets/waraq.png`.

## Packaging and releases

On Ubuntu 24.04 amd64 install `dpkg-dev` and `qt6-qpa-plugins` alongside the build dependencies. Run `make package` for a local test build with version `0.0.0`, or supply a numeric version such as `make package VERSION=1.2.3`. The build writes to `dist/`, extracts both packages, compares their contents, checks the desktop entry and verifies the binary version and SHA-256 checksums. Unpackaged builds report `Waraq dev`.

The [GitHub Actions workflow](https://github.com/MohamedElashri/waraq/actions/workflows/release.yml) checks pull requests and branch pushes, builds the packages and tests installation on Ubuntu 24.04. For a release, push a tag in the form `vX.Y.Z` on a reviewed commit. The workflow takes the version from the tag and prepares a [draft GitHub Release](https://cli.github.com/manual/gh_release_create) with both packages and `SHA256SUMS`. Review the tag, source, release notes and attachments before publishing manually.

## License

Copyright 2026 Waraq contributors. Waraq is licensed under the [GNU General Public License](https://github.com/MohamedElashri/waraq/blob/main/LICENSE), version 3 or later (`GPL-3.0-or-later`). The packages include Go dependency notices in `share/doc/waraq/copyright` under the installation prefix.
