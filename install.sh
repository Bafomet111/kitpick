#!/bin/sh
set -eu

base=https://github.com/Bafomet111/toolbox/releases/latest/download
case $(uname -s) in
    Darwin) os=darwin ;;
    Linux) os=linux ;;
    *) echo "Unsupported system: $(uname -s)" >&2; exit 1 ;;
esac
case $(uname -m) in
    x86_64|amd64) arch=amd64 ;;
    arm64|aarch64) arch=arm64 ;;
    *) echo "Unsupported architecture: $(uname -m)" >&2; exit 1 ;;
esac

archive=toolbox-$os-$arch.tar.gz
bin=$HOME/.local/bin
mkdir -p "$bin"
tmp=$(mktemp -d "$bin/.toolbox.XXXXXXXX")
trap 'rm -rf "$tmp"' EXIT
cd "$tmp"
curl -fsSL "$base/$archive" -o "$archive"
curl -fsSL "$base/SHA256SUMS" -o SHA256SUMS
awk -v file="$archive" '$2 == file { print }' SHA256SUMS > checksum
if command -v sha256sum >/dev/null 2>&1; then
    sha256sum -c checksum
else
    shasum -a 256 -c checksum
fi

tar -xzf "$archive" toolbox
./toolbox --help >/dev/null
if [ -d "$bin/toolbox" ]; then
    echo "$bin/toolbox is a directory" >&2
    exit 1
fi
mv -f toolbox "$bin/toolbox"
echo "Installed $bin/toolbox"
case ":$PATH:" in
    *":$bin:"*) ;;
    *) echo 'Add export PATH="$HOME/.local/bin:$PATH" to your shell profile.' ;;
esac
