#!/usr/bin/env bash
set -euo pipefail

[[ $VERSION =~ ^v[0-9]+\.[0-9]+\.[0-9]+$ ]]
version=${VERSION#v}-1
arch=$(dpkg --print-architecture)
work=$(mktemp -d)
trap 'rm -rf "$work"' EXIT
install -Dm755 kitpick-apt "$work/pkg/usr/bin/kitpick"
mkdir -p "$work/pkg/DEBIAN" "$work/debian"
printf 'Source: kitpick\n\nPackage: kitpick\nArchitecture: any\n' > "$work/debian/control"
deps=$(cd "$work" && dpkg-shlibdeps -O pkg/usr/bin/kitpick | sed -n 's/^shlibs:Depends=//p')
[[ $deps == *libsqlite3-0* ]]
cat > "$work/pkg/DEBIAN/control" <<CONTROL
Package: kitpick
Version: $version
Architecture: $arch
Maintainer: Bafomet111 <Bafomet111@users.noreply.github.com>
Homepage: https://github.com/Bafomet111/kitpick
Depends: $deps
Description: Find, install and remove command-line tools
CONTROL
dpkg-deb --root-owner-group --build "$work/pkg" "kitpick_${version}_${arch}.deb"
