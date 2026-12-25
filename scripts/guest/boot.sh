#!/bin/bash
# Host launcher for the isolated UEFI boot and replacement review.
set -euo pipefail
if [[ $# != 1 || ${1-} != --confirm-disposable-images || $(uname -sm) != 'Darwin arm64' ]]; then
  echo 'Use bash scripts/guest/boot.sh --confirm-disposable-images on Apple silicon.' >&2
  echo 'Creates, formats and discards generated images inside a fresh Debian guest.' >&2
  exit 2
fi
for tool in limactl node go; do command -v "$tool" >/dev/null; done
if [[ ! -f node_modules/vite/bin/vite.js ]]; then
  echo 'Prepare the UI dependencies using the contributor quickstart first.' >&2
  exit 1
fi
# Reserve the same single slot as the other guest reviews.
unset SSH SSH_AUTH_SOCK
export LIMA_HOME="$HOME/.runmybox-lima"
free=$(df -Pk "$HOME" | awk 'END {print $4}')
if [[ ! $free =~ ^[0-9]+$ ]] || (( free < 24 * 1024 * 1024 )); then
  echo 'Keep at least 24 GiB free before starting the boot review.' >&2
  exit 1
fi
mkdir -m 700 "$LIMA_HOME" || { echo 'Review slot unavailable. Leave existing state alone.' >&2; exit 1; }

cleanup() {
  trap '' INT TERM HUP
  rm -f "$LIMA_HOME/runmybox"
  if [[ -d "$LIMA_HOME/review" ]]; then
    limactl stop --log-level=warn review
    limactl delete --log-level=warn -y review
  fi
  if [[ -d "$LIMA_HOME/_config" ]]; then
    rm -f "$LIMA_HOME"/_config/{user,user.pub,networks.yaml}
    rmdir "$LIMA_HOME/_config"
  fi
  rmdir "$LIMA_HOME"
  echo 'Boot guest discarded.'
}
trap cleanup EXIT
trap 'exit 130' INT TERM HUP

git rev-parse HEAD
node node_modules/vite/bin/vite.js build --logLevel warn
GOPROXY=off GOTOOLCHAIN=local GOOS=linux GOARCH=arm64 CGO_ENABLED=0 go build -trimpath -buildvcs=false -ldflags='-s -w' \
  -o "$LIMA_HOME/runmybox" ./server
limactl start --log-level=warn -y --name=review --timeout=3m scripts/guest/debian.yaml
guest=(limactl shell --workdir / review sudo -n)
echo 'Fetching test tools from Debian before isolation.'
"${guest[@]}" bash -ec '
  test "$(hostname)" = lima-review
  test "$(uname -m)" = aarch64
  test "$(lsblk -dnro NAME,RO)" = "$(printf "vda 0\nvdb 1")"
  test "$(df -Pk /var/tmp | awk "END {print \$4}")" -gt 12582912
  apt-get -qq -o Acquire::Languages=none -o Acquire::Retries=2 update --error-on=any
  apt-get -y --no-install-recommends --download-only install qemu-system-arm qemu-efi-aarch64 busybox-static mtools
' | tail -1
"${guest[@]}" bash -se < scripts/guest/isolate.sh
boot=("${guest[@]}" unshare --net -- setpriv --reuid=1100 --regid=1100 --clear-groups --no-new-privs
      env -i PATH=/usr/sbin:/usr/bin:/sbin:/bin HOME=/var/tmp/boot LC_ALL=C)
"${boot[@]}" mkdir -m 700 /var/tmp/boot
COPYFILE_DISABLE=1 tar --no-xattrs -cf - ui/dist -C "$LIMA_HOME" runmybox \
    -C "$PWD/scripts/guest/boot" build.sh init check.py |
  "${boot[@]}" tar -xf - -C /var/tmp/boot --no-same-owner
"${boot[@]}" bash -ec 'cd /var/tmp/boot && exec timeout 10m bash build.sh'
