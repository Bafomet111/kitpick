#!/usr/bin/env bash
set -euo pipefail
export GNUPGHOME
GNUPGHOME=$(mktemp -d)
trap 'rm -rf "$GNUPGHOME"' EXIT
printf '%s' "$APT_SIGNING_KEY" | gpg --batch --import
unset APT_SIGNING_KEY
fingerprint=$(gpg --batch --list-secret-keys --with-colons | awk -F: '$1=="fpr" {print $10; exit}')
[[ -n $fingerprint ]]
gpg --batch --armor --export-options export-minimal --export "$fingerprint" > site/kitpick.asc
gpg --batch --local-user "$fingerprint" --clearsign --output site/dists/stable/InRelease site/dists/stable/Release
gpg --verify site/dists/stable/InRelease
printf 'Kitpick APT fingerprint · `%s`\n' "$fingerprint" >> "$GITHUB_STEP_SUMMARY"
