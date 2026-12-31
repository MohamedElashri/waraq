#!/bin/sh
# Release builds pin both values. The app supplies them from GitHub's release API.
set -eu

fail() {
    printf 'Waraq installer: %s\n' "$*" >&2
    exit 1
}

version_ok() {
    case "$1" in ''|*[!0-9.]*) return 1 ;; esac
    printf '%s\n' "$1" | grep -Eq '^(0|[1-9][0-9]*)\.(0|[1-9][0-9]*)\.(0|[1-9][0-9]*)$'
}

link() {
    if [ -L "$2" ] && [ "$(readlink "$2")" = "$1" ]; then return; fi
    if [ -e "$2" ] || [ -L "$2" ]; then fail "Refusing to overwrite $2"; fi
    mkdir -p "$(dirname "$2")"
    if [ "$3" = install ]; then ln -sT "$1" "$2"; fi
}

links() {
    link "$app/bin/waraq" "$cli" "$1"
    for path in "$desktop" icons/hicolor/scalable/apps/waraq.svg icons/hicolor/256x256/apps/waraq.png; do
        link "$app/share/$path" "$data/$path" "$1"
    done
}

cleanup() {
    if [ -d "$stage/previous" ] && [ ! -e "$app" ]; then
        mv -T "$stage/previous" "$app" || fail "Previous installation saved at $stage/previous"
    fi
    rm -r -- "$stage"
}

main() {
    version='@VERSION@'
    expected='@SHA256@'
    from=
    if [ "$#" -ne 0 ]; then
        if [ "$#" -ne 4 ] || [ "$1" != --update ] || ! version_ok "$4"; then
            fail 'Invalid update arguments.'
        fi
        version=$2
        expected=$3
        from=$4
    fi
    version_ok "$version" || fail 'Invalid release version.'
    case "$expected" in *[!0-9a-f]*) fail 'Invalid checksum.' ;; esac
    [ "${#expected}" -eq 64 ] || fail 'Invalid checksum.'
    [ "$(uname -s)/$(uname -m)" = Linux/x86_64 ] || fail 'Requires Linux x86_64.'
    [ "$(id -u)" -ne 0 ] || fail 'Run as your regular user without sudo.'
    case "$HOME" in /*) ;; *) fail 'HOME must be absolute.' ;; esac
    case "${XDG_DATA_HOME:-}" in /*) data=$XDG_DATA_HOME ;; *) data=$HOME/.local/share ;; esac
    command -v desktop-file-install >/dev/null || fail 'Install desktop-file-utils first.'

    lib=$HOME/.local/lib
    app=$lib/waraq
    cli=$HOME/.local/bin/waraq
    mkdir -p "$lib"
    exec 9<"$lib"
    flock -n 9 || fail 'Another installation is active.'
    if [ -e "$app" ] || [ -L "$app" ] || [ -n "$from" ]; then
        if [ -L "$app" ] || [ ! -f "$app/.version" ] || [ "$(readlink "$cli")" != "$app/bin/waraq" ]; then
            fail "Unmanaged installation at $app"
        fi
        current=$(cat "$app/.version")
        version_ok "$current" || fail 'Invalid installed version.'
        [ -z "$from" ] || [ "$from" = "$current" ] || fail 'Installation changed. Restart Waraq.'
        if [ "$from" = "$version" ]; then fail "Expected a newer release."; fi
        [ "$(printf '%s\n' "$current" "$version" | sort -V | head -1)" = "$current" ] || fail 'Refusing a downgrade.'
    fi

    desktop=applications/waraq.desktop
    links check
    stage=$(mktemp -d "$lib/.waraq.XXXXXX")
    trap cleanup EXIT
    trap 'exit 1' HUP INT TERM
    base=waraq-$version-linux-amd64
    curl -q --proto '=https' --proto-redir '=https' -fsSL --connect-timeout 15 --max-time 120 \
        --max-filesize 67108864 --output "$stage/archive" \
        "https://github.com/MohamedElashri/waraq/releases/download/v$version/$base.tar.gz"
    actual=$(sha256sum < "$stage/archive")
    [ "${actual%% *}" = "$expected" ] || fail 'Checksum mismatch.'
    tar -xzf "$stage/archive" -C "$stage" "$base"
    next=$stage/$base
    for icon in scalable/apps/waraq.svg 256x256/apps/waraq.png; do
        [ -s "$next/share/icons/hicolor/$icon" ] || fail "Missing application icon: $icon"
    done
    [ "$("$next/bin/waraq" --version)" = "Waraq $version" ] ||
        fail 'Cannot run this release. Check your Qt 6 runtime libraries.'
    printf '%s\n' "$version" > "$next/.version"

    # A desktop session may not put ~/.local/bin on PATH.
    escaped=$(printf '%s' "$cli" | sed 's/["`$\\]/\\&/g; s/\\/\\\\/g; s/%/%%/g')
    desktop-file-install --dir="$stage" --set-key=Exec --set-value="\"$escaped\"" "$next/share/$desktop"
    mv "$stage/waraq.desktop" "$next/share/$desktop"
    links install
    if [ -d "$app" ]; then mv -T "$app" "$stage/previous"; fi
    mv -T "$next" "$app"
    # The launcher links stay in place across updates. Invalidate cached icons.
    touch "$data/icons/hicolor" || printf 'Could not refresh the icon theme.\n' >&2
    printf 'Installed Waraq %s at %s\n' "$version" "$cli"
}

main "$@"
