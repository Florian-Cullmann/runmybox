#!/bin/bash
# Host only. Share the review reservation, never an existing instance.
set -euo pipefail
if [[ $# -gt 1 || ! ${1-} =~ ^(--larger(-loss-b)?|--loss-b-1144|--live-loss)?$ || $(uname -sm) != 'Darwin arm64' ]] ||
    ! command -v limactl >/dev/null; then
  echo 'Run bash scripts/guest/storage.sh [--larger|--larger-loss-b|--loss-b-1144|--live-loss] on Apple silicon with Lima 2.3+.' >&2
  exit 2
fi
unset SSH SSH_AUTH_SOCK
export LIMA_HOME="$HOME/.runmybox-lima"
# Allow for the entire 16 GiB guest, the image cache and host headroom.
free=$(df -Pk "$HOME" | awk 'END {print $4}')
if [[ ! $free =~ ^[0-9]+$ ]] || (( free < 24 * 1024 * 1024 )); then
  echo 'Keep at least 24 GiB free before starting the storage review.' >&2
  exit 1
fi
mkdir -m 700 "$LIMA_HOME" || { echo 'Review slot unavailable. Leave existing state alone.' >&2; exit 1; }

cleanup() {
  trap '' INT TERM HUP
  if [[ -d "$LIMA_HOME/review" ]]; then
    limactl stop --log-level=warn review
    limactl delete --log-level=warn -y review
  fi
  if [[ -d "$LIMA_HOME/_config" ]]; then
    rm -f "$LIMA_HOME"/_config/{user,user.pub,networks.yaml}
    rmdir "$LIMA_HOME/_config"
  fi
  rmdir "$LIMA_HOME"
  echo 'Storage guest discarded.'
}
trap cleanup EXIT
trap 'exit 130' INT TERM HUP

limactl start --log-level=warn -y --name=review --timeout=3m scripts/guest/debian.yaml
guest=(limactl shell --workdir / review sudo -n)
"${guest[@]}" bash -ec '
  test "$(hostname)" = lima-review
  test "$(uname -m)" = aarch64
  test "$(lsblk -dnro NAME,RO)" = "$(printf "vda 0\nvdb 1")"
  test "$(df -Pk /var/tmp | awk "END {print \$4}")" -gt 12582912
  apt-get -qq -o Acquire::Languages=none -o Acquire::Retries=2 update --error-on=any
  apt-get -y --no-install-recommends --download-only install btrfs-progs mdadm dmsetup
' | tail -1
"${guest[@]}" bash -se < scripts/guest/isolate.sh
# Extract Debian binaries without enabling daemons or automatic array assembly.
"${guest[@]}" unshare --net --mount --propagation private bash -ec '
  mkdir -m 700 /var/tmp/storage-tools
  for archive in /var/cache/apt/archives/*.deb; do
    dpkg-deb -x "$archive" /var/tmp/storage-tools
    dpkg-deb -W "$archive"
  done
  export PATH="/var/tmp/storage-tools/usr/sbin:/var/tmp/storage-tools/usr/bin:$PATH"
  export LD_LIBRARY_PATH=/var/tmp/storage-tools/usr/lib/aarch64-linux-gnu
  btrfs --version
  mdadm --version
  exec timeout 10m python3 -I -u - "$1"
' storage "${1:-default}" < scripts/guest/storage.py
