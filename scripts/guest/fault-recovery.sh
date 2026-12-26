#!/bin/bash
# Host only. Each invocation gets its own fresh disk and the shared review slot.
set -euo pipefail
if [[ $# != 1 || ! ${1-} =~ ^(before|expanded|full|versions|backup)$ || $(uname -sm) != 'Darwin arm64' ]]; then
  echo 'Use bash scripts/guest/fault-recovery.sh before|expanded|full|versions|backup on Apple silicon.' >&2
  exit 2
fi
command -v limactl >/dev/null
unset SSH SSH_AUTH_SOCK
export LIMA_HOME="$HOME/.runmybox-lima"
free=$(df -Pk "$HOME" | awk 'END {print $4}')
if [[ ! $free =~ ^[0-9]+$ ]] || (( free < 24 * 1024 * 1024 )); then
  echo 'Keep at least 24 GiB free before starting the fault review.' >&2
  exit 1
fi
mkdir -m 700 "$LIMA_HOME" || { echo 'Review slot unavailable. Leave existing state alone.' >&2; exit 1; }

cleanup() {
  trap '' INT TERM HUP
  rm -f "$LIMA_HOME/fault.test"
  if [[ -d "$LIMA_HOME/review" ]]; then
    limactl stop --log-level=warn review
    limactl delete --log-level=warn -y review
  fi
  if [[ -d "$LIMA_HOME/_config" ]]; then
    rm -f "$LIMA_HOME"/_config/{user,user.pub,networks.yaml}
    rmdir "$LIMA_HOME/_config"
  fi
  rmdir "$LIMA_HOME"
  echo 'Fault guest discarded.'
}
trap cleanup EXIT
trap 'exit 130' INT TERM HUP

git rev-parse HEAD
files=(storage.py fault_recovery.py)
package=''
case "$1" in
  full) package=./server ;;
  versions|backup) package=./server/backup ;;
esac
if [[ -n "$package" ]]; then
  GOPROXY=off GOTOOLCHAIN=local GOOS=linux GOARCH=arm64 CGO_ENABLED=0 \
    go test -trimpath -c -o "$LIMA_HOME/fault.test" "$package"
  files+=(-C "$LIMA_HOME" fault.test)
fi

limactl start --log-level=warn -y --name=review --timeout=3m scripts/guest/debian.yaml
guest=(limactl shell --workdir / review sudo -n)
if [[ "$1" == before || "$1" == expanded ]]; then
  "${guest[@]}" bash -ec '
    test "$(hostname)" = lima-review
    test "$(uname -m)" = aarch64
    test "$(lsblk -dnro NAME,RO)" = "$(printf "vda 0\nvdb 1")"
    test "$(df -Pk /var/tmp | awk "END {print \$4}")" -gt 12582912
    apt-get -qq -o Acquire::Languages=none -o Acquire::Retries=2 update --error-on=any
    apt-get -y --no-install-recommends --download-only install mdadm dmsetup
  ' | tail -1
fi
"${guest[@]}" bash -se < scripts/guest/isolate.sh
"${guest[@]}" mkdir -m 755 /opt/fault
COPYFILE_DISABLE=1 tar --no-xattrs -cf - -C scripts/guest "${files[@]}" |
  "${guest[@]}" tar -xf - -C /opt/fault --no-same-owner
"${guest[@]}" unshare --net --mount --propagation private bash -ec '
  if [[ "$1" == before || "$1" == expanded ]]; then
    # Extract the tools offline without enabling any assembly hooks.
    mkdir -m 700 /var/tmp/storage-tools
    for archive in /var/cache/apt/archives/*.deb; do
      dpkg-deb -x "$archive" /var/tmp/storage-tools
    done
    export PATH="/var/tmp/storage-tools/usr/sbin:/var/tmp/storage-tools/usr/bin:$PATH"
    export LD_LIBRARY_PATH=/var/tmp/storage-tools/usr/lib/aarch64-linux-gnu
    mdadm --version
  fi
  exec timeout 10m python3 -I -u /opt/fault/fault_recovery.py "$1"
' fault "$1"
