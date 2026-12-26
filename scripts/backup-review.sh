#!/bin/bash
# Serve one isolated desktop. No guest, shares, persistent accounts or devices.
set -euo pipefail
cd "$(dirname "$0")/.."
if (( EUID == 0 || $# != 0 )); then
  echo 'Run as an ordinary user without arguments.' >&2
  exit 1
fi
umask 077
review=$(mktemp -d "${TMPDIR:-/tmp}/runmybox-backups.XXXXXXXX")
trap 'rm -rf -- "$review"' EXIT
npm run precheck
./node_modules/.bin/vite build
if [[ $(uname -s) == Darwin ]]; then
  CGO_ENABLED=0 go build -trimpath -buildvcs=false -o "$review/vault" ./server/backup/sampleapp
  RUNMYBOX_VAULT_SHA256=$(shasum -a 256 "$review/vault" | cut -d ' ' -f 1)
  export RUNMYBOX_VAULT_SHA256
  printf 'Sample Vault SHA-256: %s\n' "$RUNMYBOX_VAULT_SHA256"
fi
go test -c -o "$review/desktop" ./server
TMPDIR="$review" RUNMYBOX_BACKUP_REVIEW=1 "$review/desktop" -test.v -test.run '^TestBackupDesktop$' -test.timeout=0
