#!/bin/sh
set -eu

mode=${1:-auto}
case "$mode" in
    auto|--minimal|--full) ;;
    *) echo "Usage: sh install.sh [--minimal|--full]" >&2; exit 2 ;;
esac
if [ "$#" -gt 1 ]; then echo "Choose one installation mode" >&2; exit 2; fi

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
first_install=yes
if [ -e "$bin/toolbox" ]; then first_install=no; fi
tty_available=no
if [ -t 1 ] && ( : </dev/tty ) 2>/dev/null; then tty_available=yes; fi

require_package() {
    if command -v apt-get >/dev/null; then
        set -- apt-get install -y "$1"
    elif command -v dnf >/dev/null; then
        set -- dnf install -y "$2"
    elif command -v pacman >/dev/null; then
        set -- pacman -S --needed --noconfirm "$3"
    else
        echo "Install $1 for your system and retry." >&2
        exit 1
    fi
    if [ "$(id -u)" != 0 ]; then set -- sudo "$@"; fi
    echo "Required dependency · $*" >&2
    if [ "$mode" != --full ]; then
        if [ "$tty_available" = no ] || [ "$mode" = --minimal ]; then exit 1; fi
        printf 'Install now? [y/N] ' >&2
        read -r answer </dev/tty
        case "$answer" in y|Y|yes|да) ;; *) exit 1 ;; esac
    fi
    "$@" </dev/null
}

for tool in curl tar gzip; do
    if ! command -v "$tool" >/dev/null; then require_package "$tool" "$tool" "$tool"; fi
done
if ! command -v sha256sum >/dev/null && ! command -v shasum >/dev/null; then
    require_package coreutils coreutils coreutils
fi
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
if ! ./toolbox --help >/dev/null 2>startup.log; then
    cat startup.log >&2
    if [ "$os" = linux ] && grep -q 'libsqlite3\.so' startup.log; then
        require_package libsqlite3-0 sqlite-libs sqlite
        ./toolbox --help >/dev/null
    else
        exit 1
    fi
fi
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
cd "$HOME"
if [ "$mode" = --full ]; then
    "$bin/toolbox" setup --full --yes </dev/null
elif [ "$mode" = auto ] && [ "$first_install" = yes ]; then
    if [ "$tty_available" = yes ]; then
        "$bin/toolbox" setup </dev/tty
    else
        "$bin/toolbox" setup </dev/null
    fi
fi
