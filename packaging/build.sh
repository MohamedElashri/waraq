#!/usr/bin/env bash
# Build both formats from one allowlisted install tree on Ubuntu 24.04 amd64.
set -euo pipefail

number='(0|[1-9][0-9]*)'
if [[ ! ${VERSION:-} =~ ^$number\.$number\.$number$ ]]; then
    echo "Expected VERSION=X.Y.Z" >&2
    exit 1
fi
if [[ $(dpkg --print-architecture) != amd64 || $(go env GOOS GOARCH) != $'linux\namd64' ]]; then
    echo "Build on Linux amd64 with the native Go toolchain" >&2
    exit 1
fi

work=$(mktemp -d)
trap 'rm -r -- "$work"' EXIT
prefix=$work/debian/waraq/usr
doc=$prefix/share/doc/waraq
export SOURCE_DATE_EPOCH=${SOURCE_DATE_EPOCH:-$(date +%s)}
export LC_ALL=C
umask 022
mkdir -p "$prefix/bin" "$doc"
# Go's -trimpath does not cover __FILE__ in project-local Qt headers.
export CGO_CXXFLAGS="${CGO_CXXFLAGS:-} -O1 -g0 \"-ffile-prefix-map=$PWD=.\""
go build -trimpath -buildvcs=false -ldflags="-s -w -X main.version=$VERSION" \
    -o "$prefix/bin/waraq" ./cmd/waraq
install -Dm644 waraq.desktop "$prefix/share/applications/waraq.desktop"
install -Dm644 cmd/waraq/assets/waraq.svg "$prefix/share/icons/hicolor/scalable/apps/waraq.svg"
install -Dm644 cmd/waraq/assets/waraq.png "$prefix/share/icons/hicolor/256x256/apps/waraq.png"
install -m644 README.md LICENSE "$doc/"

# Include the actual Linux build's Go dependencies. Fail on missing licenses.
go list -deps -f '{{with .Module}}{{if not .Main}}{{.Path}} {{.Version}} {{.Dir}}{{end}}{{end}}' \
    ./cmd/waraq | sort -u > "$work/modules"
{
    echo 'Waraq - Copyright 2026 Waraq contributors'
    echo 'Licensed under GPL-3.0-or-later. See the accompanying LICENSE.'
    echo 'Qt 6 is linked dynamically and provided by the system.'
    echo
    go version
    goroot=$(go env GOROOT)
    if [[ ! -f $goroot/LICENSE ]]; then goroot=$goroot/..; fi
    cat "$goroot/LICENSE"
    while read -r name version dir; do
        printf '\n%s %s\n' "$name" "$version"
        if [[ -f $dir/LICENSE ]]; then cat "$dir/LICENSE"; else cat "$dir/COPYING"; fi
        for file in PATENTS NOTICE; do
            if [[ -f $dir/$file ]]; then cat "$dir/$file"; fi
        done
    done < "$work/modules"
} > "$doc/copyright"

deb=waraq_${VERSION}_amd64.deb
base=waraq-$VERSION-linux-amd64
installer=$PWD/internal/update/install.sh
(
    cd "$work"
    echo 'Source: waraq' > debian/control
    mkdir debian/waraq/DEBIAN
    deps=$(dpkg-shlibdeps -O -e"debian/waraq/usr/bin/waraq")
    [[ $deps == shlibs:Depends=?* ]]
    cat > debian/waraq/DEBIAN/control <<CONTROL
Package: waraq
Version: $VERSION
Architecture: amd64
Section: net
Priority: optional
Maintainer: Mohamed Elashri <waraq@elashri.com>
Depends: ${deps#shlibs:Depends=}, ca-certificates, qt6-qpa-plugins
Recommends: qt6-wayland
Description: Native Qt reader for FreshRSS
 Read cached feeds offline and synchronize read and starred articles
 with a FreshRSS account.
CONTROL
    dpkg-deb --root-owner-group --build debian/waraq "$deb"
    mv debian/waraq/usr "$base"
    tar --sort=name --owner=0 --group=0 --numeric-owner --mtime="@$SOURCE_DATE_EPOCH" \
        -czf "$base.tar.gz" "$base"
    digest=$(sha256sum < "$base.tar.gz")
    sed -e "s/@VERSION@/$VERSION/g" -e "s/@SHA256@/${digest%% *}/g" "$installer" > install.sh
    sha256sum "$deb" "$base.tar.gz" install.sh > SHA256SUMS

    dpkg-deb -x "$deb" unpacked
    tar -xzf "$base.tar.gz" -C unpacked
    diff -r unpacked/usr "unpacked/$base"
    desktop-file-validate unpacked/usr/share/applications/waraq.desktop
    [[ $(unpacked/usr/bin/waraq --version) == "Waraq $VERSION" ]]
)
out=${DIST_DIR:-dist}
mkdir -p "$out"
install -m644 "$work/$deb" "$work/$base.tar.gz" "$work/install.sh" "$work/SHA256SUMS" "$out/"
(cd "$out" && sha256sum --check SHA256SUMS)
