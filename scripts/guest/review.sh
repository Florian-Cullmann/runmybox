#!/bin/bash
# Host launcher. Every checkout reserves the same private Lima home for one run.
set -euo pipefail
mode=${1:-shell}
usage() {
  echo 'Usage: npm run dev -- --server [check|measure|desktop|accounts|auth-check|smb|smb-check|containers|containers-check|store|store-check|versions|versions-check|references|references-check|storage|storage-check|lan|lan-check]' >&2
  exit 2
}
if [[ $# -gt 1 ]]; then usage; fi
case "$mode" in
  shell|check|measure) desktop=false; download=false ;;
  desktop|accounts|auth-check) desktop=true; download=false ;;
  smb|smb-check|containers|containers-check|store|store-check|versions|versions-check|references|references-check|storage|storage-check|lan|lan-check) desktop=true; download=true ;;
  *) usage ;;
esac
if [[ $(uname -sm) != 'Darwin arm64' ]] || ! command -v limactl >/dev/null; then
  echo 'Use an Apple silicon Mac with Lima 2.3 or later (brew install lima).' >&2
  exit 1
fi

if [[ "$mode" == storage* || "$mode" == lan* || "$mode" == references* ]]; then
  free=$(df -Pk "$HOME" | awk 'END {print $4}')
  if [[ ! $free =~ ^[0-9]+$ ]] || (( free < 24 * 1024 * 1024 )); then
    echo 'Keep at least 24 GiB free before starting this review.' >&2
    exit 1
  fi
fi
unset SSH SSH_AUTH_SOCK
export LIMA_HOME="$HOME/.runmybox-lima"
if ! mkdir -m 700 "$LIMA_HOME"; then
  echo 'Cannot reserve the review guest. Check for an active review or interrupted cleanup.' >&2
  exit 1
fi

cleanup() {
  trap '' INT TERM HUP
  rm -f "$LIMA_HOME"/{runmybox,auth.test,container-helper,sample,store-fixture,versions-fixture,journal-{1,2,3,4,5}}
  if [[ -d "$LIMA_HOME/review" ]]; then
    limactl stop --log-level=warn review
    limactl delete --log-level=warn -y review
  fi
  # Never remove a pre-existing directory or recursively delete unexpected files.
  if [[ -d "$LIMA_HOME/_config" ]]; then
    rm -f "$LIMA_HOME"/_config/{user,user.pub,networks.yaml}
    rmdir "$LIMA_HOME/_config"
  fi
  rmdir "$LIMA_HOME"
  echo 'Guest discarded. The next review starts from a fresh disk.'
}
trap cleanup EXIT
trap 'exit 130' INT TERM HUP

measure() {
  node scripts/guest/measure.mjs "$1"
}

if [[ "$mode" == measure ]]; then measure stopped; fi
if "$desktop"; then
  command -v go >/dev/null || { echo 'Install Go 1.25 or newer to build the service.' >&2; exit 1; }
  node scripts/ensure-dependencies.mjs
  node node_modules/vite/bin/vite.js build
  if [[ "$mode" == containers* ]]; then
    GOOS=linux GOARCH=arm64 CGO_ENABLED=0 go build -trimpath -o "$LIMA_HOME/container-helper" ./server/containers/helper
    GOOS=linux GOARCH=arm64 CGO_ENABLED=0 go build -trimpath -o "$LIMA_HOME/sample" ./server/containers/sample
  fi
  if [[ "$mode" == store* ]]; then
    GOOS=linux GOARCH=arm64 CGO_ENABLED=0 go build -trimpath -o "$LIMA_HOME/container-helper" ./server/containers/helper
    GOOS=linux GOARCH=arm64 CGO_ENABLED=0 go build -trimpath -o "$LIMA_HOME/sample" ./scripts/guest/store-sample
    GOOS=linux GOARCH=arm64 CGO_ENABLED=0 go build -trimpath -o "$LIMA_HOME/store-fixture" ./scripts/guest/store-fixture
  fi
  if [[ "$mode" == versions* ]]; then
    GOOS=linux GOARCH=arm64 CGO_ENABLED=0 go build -trimpath -o "$LIMA_HOME/container-helper" ./server/containers/helper
    GOOS=linux GOARCH=arm64 CGO_ENABLED=0 go build -trimpath -o "$LIMA_HOME/versions-fixture" ./scripts/guest/versions-fixture
    for revision in 1 2 3 4 5; do
      GOOS=linux GOARCH=arm64 CGO_ENABLED=0 go build -trimpath -ldflags "-s -w -X main.revision=$revision" \
        -o "$LIMA_HOME/journal-$revision" ./scripts/guest/versions-sample
    done
  fi
  if [[ "$mode" != auth-check ]]; then
    binary=runmybox
    GOOS=linux GOARCH=arm64 CGO_ENABLED=0 go build -trimpath -o "$LIMA_HOME/$binary" ./server
  else
    binary=auth.test
    GOOS=linux GOARCH=arm64 CGO_ENABLED=0 go test -trimpath -c -o "$LIMA_HOME/$binary" ./server
  fi
fi
echo 'Starting disposable Debian. Changes disappear when this command exits.'
limactl start --log-level=warn -y --name=review --timeout=3m scripts/guest/debian.yaml
guest=(limactl shell --workdir / review sudo -n)
# Fetch packages before isolation. Install or extract offline before launching services.
packages() {
  local purpose="${mode%-check}"
  if [[ "$purpose" == lan ]]; then purpose=smb; fi
  if [[ "$purpose" == store || "$purpose" == versions || "$purpose" == references ]]; then purpose=containers; fi
  "${guest[@]}" bash -s -- "$1" "$purpose" < scripts/guest/packages.sh | tail -1
}
if "$download"; then
  echo "Downloading ${mode%-check} packages from the Debian repositories…"
  packages fetch
  if [[ "$mode" == references* ]]; then
    "${guest[@]}" bash -se < scripts/guest/references/fetch.sh
  fi
fi
"${guest[@]}" bash -se < scripts/guest/isolate.sh
if "$download"; then packages install; fi
"${guest[@]}" unshare --net -- bash -ec "$(cat scripts/guest/fixtures.sh)" < ui/src/desktop/lake.webp

robin=("${guest[@]}" unshare --net -- runuser -u robin --)
if "$desktop"; then
  bash scripts/guest/desktop.sh "$binary" "$mode"
  exit
fi
case "$mode" in
  shell)
    echo 'Reviewing /srv/review as robin. Type exit to stop and discard the guest.'
    "${robin[@]}" bash -c 'cd /srv/review && umask 0007 && exec bash -i'
    ;;
  check)
    "${robin[@]}" bash -ec '
      cd /srv/review
      source="Home/Documents/Field log.txt"
      target="Field team/Inbox/Field log.txt"
      test ! -e "$target"
      mv "$source" "$target"
      test ! -e "$source"
      # A same-disk move retains the original permissions.
      chgrp field "$target"
      chmod 660 "$target"
      printf "The trail is clear.\n" | cmp - "$target"
    '
    target='/srv/review/Field team/Inbox/Field log.txt'
    "${guest[@]}" unshare --net -- runuser -u morgan -- test -r "$target"
    "${guest[@]}" unshare --net -- runuser -u alex -- test ! -r "$target"
    echo 'Move, byte comparison and destination permissions passed.'
    ;;
  measure)
    echo 'Allowing 30 seconds for the guest to settle…'
    sleep 30
    measure idle
    measure busy
    measure recovered
    ;;
esac
