#!/bin/sh
# Exercise the release installer and in-app entry point without contacting GitHub.
set -eu
dist=$(realpath "$1")
work=$(mktemp -d)
trap 'rm -r -- "$work"' EXIT
HOME="$work/home with spaces"
XDG_DATA_HOME="$work/data with spaces"
export HOME XDG_DATA_HOME
mkdir -p "$HOME" "$work/stubs"
export PATH="$work/stubs:$PATH"
cat > "$work/stubs/curl" <<'STUB'
#!/bin/sh
set -eu
[ "$1" = -q ]
while [ "$1" != --output ]; do shift; done
[ "$3" = "https://github.com/MohamedElashri/waraq/releases/download/v$version/waraq-$version-linux-amd64.tar.gz" ]
cp "$archive" "$2"
STUB
chmod +x "$work/stubs/curl"

reject() {
    if "$@" > "$work/error" 2>&1; then
        echo 'Unexpected installation success' >&2
        exit 1
    fi
}

version=$(sed -n "s/^    version='\([.0-9]*\)'$/\1/p" "$dist/install.sh")
archive="$dist/waraq-$version-linux-amd64.tar.gz"
export version archive
test -s "$archive"
cli=$HOME/.local/bin/waraq
app=$HOME/.local/lib/waraq
desktop=$XDG_DATA_HOME/applications/waraq.desktop
theme=$XDG_DATA_HOME/icons/hicolor

check_icons() {
    grep -Fxq 'Icon=waraq' "$desktop"
    cmp cmd/waraq/assets/waraq.svg "$theme/scalable/apps/waraq.svg"
    cmp cmd/waraq/assets/waraq.png "$theme/256x256/apps/waraq.png"
}

# Refuse to replace an unrelated binary.
mkdir -p "$HOME/.local/bin"
echo original > "$cli"
reject sh "$dist/install.sh"
grep -qx original "$cli"
mkdir -p "$(dirname "$desktop")"
mv "$cli" "$desktop"
reject sh "$dist/install.sh"
grep -qx original "$desktop"
test ! -L "$cli"
mv "$desktop" "$work/original"

sh "$dist/install.sh"
test "$(readlink "$cli")" = "$app/bin/waraq"
test "$("$cli" --version)" = "Waraq $version"
test "$(cat "$app/.version")" = "$version"
desktop-file-validate "$desktop"
grep -Fxq "Exec=\"$cli\"" "$desktop"
check_icons

# Reinstalling from the public command is safe.
sh "$dist/install.sh"
test "$("$cli" --version)" = "Waraq $version"
check_icons
previous=$version
version=$((${version%%.*} + 1)).0.0
base=waraq-$version-linux-amd64
cp -R "$app" "$work/$base"
printf '#!/bin/sh\necho "Waraq %s"\n' "$version" > "$work/$base/bin/waraq"
archive=$work/$base.tar.gz
svg=$work/$base/share/icons/hicolor/scalable/apps/waraq.svg
mv "$svg" "$work/icon.svg"
tar -czf "$archive" -C "$work" "$base"
digest=$(sha256sum < "$archive")
reject sh internal/update/install.sh --update "$version" "${digest%% *}" "$previous"
grep -q 'Missing application icon' "$work/error"
test "$("$cli" --version)" = "Waraq $previous"
check_icons
mv "$work/icon.svg" "$svg"
tar -czf "$archive" -C "$work" "$base"
digest=$(sha256sum < "$archive")
digest=${digest%% *}
reject sh internal/update/install.sh --update "$version" "$(printf '%064d' 0)" "$previous"
grep -q 'Checksum mismatch' "$work/error"
test "$("$cli" --version)" = "Waraq $previous"
reject sh internal/update/install.sh --update "$version" "$digest" "$version"
grep -q 'Installation changed' "$work/error"
# Simulate failure after moving aside the old installation.
cat > "$work/stubs/mv" <<'STUB'
#!/bin/sh
if [ "$1" = -T ] && [ "${2##*/}" = "waraq-$version-linux-amd64" ]; then exit 1; fi
exec /usr/bin/mv "$@"
STUB
chmod +x "$work/stubs/mv"
reject sh internal/update/install.sh --update "$version" "$digest" "$previous"
test "$("$cli" --version)" = "Waraq $previous"
test "$(cat "$app/.version")" = "$previous"
mv "$work/stubs/mv" "$work/disabled"
# Existing launcher links must see the replacement artwork after the swap.
echo old > "$theme/scalable/apps/waraq.svg"
echo old > "$theme/256x256/apps/waraq.png"
touch -d '2000-01-01' "$theme"
touch -d '2001-01-01' "$work/cache"
sh -c "$(cat internal/update/install.sh)" waraq-update --update "$version" "$digest" "$previous"
test "$("$cli" --version)" = "Waraq $version"
test "$(cat "$app/.version")" = "$version"
desktop-file-validate "$desktop"
check_icons
test "$theme" -nt "$work/cache"
reject sh internal/update/install.sh --update "$version" "$digest" "$version"
grep -q 'Expected a newer release' "$work/error"
reject sh "$dist/install.sh"
grep -q 'Refusing a downgrade' "$work/error"
