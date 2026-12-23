#!/usr/bin/env bash
# Run in a clean directory containing the two release packages and SHA256SUMS.
set -euo pipefail
[[ $VERSION =~ ^v[0-9]+\.[0-9]+\.[0-9]+$ ]]
mkdir -p site/pool
for arch in amd64 arm64; do
  file="kitpick_${VERSION#v}-1_${arch}.deb"
  awk -v file="$file" '$2 == file' SHA256SUMS | sha256sum --check -
  [[ $(dpkg-deb -f "$file" Package) == kitpick ]]
  [[ $(dpkg-deb -f "$file" Architecture) == "$arch" ]]
  [[ $(dpkg-deb -f "$file" Version) == "${VERSION#v}-1" ]]
  cp "$file" site/pool/
done

cd site
for arch in amd64 arm64; do
  dir="dists/stable/main/binary-$arch"
  mkdir -p "$dir"
  dpkg-scanpackages --arch "$arch" pool /dev/null > "$dir/Packages"
  grep -Fx "Architecture: $arch" "$dir/Packages"
  gzip -n -9 -c "$dir/Packages" > "$dir/Packages.gz"
done
cd dists/stable
apt-ftparchive -o APT::FTPArchive::Release::Origin=Kitpick \
  -o APT::FTPArchive::Release::Suite=stable \
  -o APT::FTPArchive::Release::Codename=stable \
  -o APT::FTPArchive::Release::Architectures='amd64 arm64' \
  -o APT::FTPArchive::Release::Components=main \
  release . > ../Release.new
mv ../Release.new Release
