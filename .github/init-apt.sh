#!/usr/bin/env bash
set -euo pipefail
export GNUPGHOME
GNUPGHOME=$(mktemp -d)
trap 'rm -rf "$GNUPGHOME"' EXIT
gpg --batch --pinentry-mode loopback --passphrase '' --quick-generate-key \
  'Kitpick Archive <Bafomet111@users.noreply.github.com>' rsa4096 sign 0
gpg --armor --export-secret-keys | gh secret set APT_SIGNING_KEY --repo "$GITHUB_REPOSITORY" --env apt
gpg --fingerprint
