#!/bin/bash
# Test the probe or the separately enabled, emulated Debian fixture.
set -euo pipefail
if [[ $# != 1 || ! ${1-} =~ ^--(check-debian|lifecycle|lifecycle-check)$ || $(uname -sm) != 'Darwin arm64' ]]; then
  echo 'Use bash scripts/guest/vm/review.sh --check-debian, --lifecycle-check or --lifecycle on Apple silicon.' >&2
  exit 2
fi
cd "$(dirname "$0")/../../.."
for tool in limactl go; do command -v "$tool" >/dev/null; done
if [[ $1 != --check-debian ]]; then
  [[ -f node_modules/vite/bin/vite.js ]] || { echo 'Prepare the UI dependencies in CONTRIBUTING.md.' >&2; exit 1; }
  node node_modules/vite/bin/vite.js build --logLevel warn
fi
free=$(df -Pk "$HOME" | awk 'END {print $4}')
if [[ ! $free =~ ^[0-9]+$ ]] || (( free < 24 * 1024 * 1024 )); then
  echo 'Keep at least 24 GiB free for the Debian review.' >&2
  exit 1
fi

# Use the same exclusive reservation as scripts/guest/review.sh.
unset SSH SSH_AUTH_SOCK
export LIMA_HOME="$HOME/.runmybox-lima"
mkdir -m 700 "$LIMA_HOME" || { echo 'Review slot unavailable. Leave existing state alone.' >&2; exit 1; }
cleanup() {
  trap '' INT TERM HUP
  rm -f "$LIMA_HOME"/{vm,device.test,cli.test,desktop.test}
  if [[ -d "$LIMA_HOME/review" ]]; then
    limactl stop --log-level=warn review
    limactl delete --log-level=warn -y review
  fi
  if [[ -d "$LIMA_HOME/_config" ]]; then
    rm -f "$LIMA_HOME"/_config/{user,user.pub,networks.yaml}
    rmdir "$LIMA_HOME/_config"
  fi
  rmdir "$LIMA_HOME"
  echo 'Debian review discarded.'
}
trap cleanup EXIT
trap 'exit 130' INT TERM HUP

(
  export GOOS=linux GOARCH=arm64 CGO_ENABLED=0 GOTOOLCHAIN=local GOPROXY=off
  go build -trimpath -buildvcs=false -o "$LIMA_HOME/vm" ./scripts/guest/vm
  go test -trimpath -c -o "$LIMA_HOME/device.test" ./server/vm
  go test -trimpath -c -o "$LIMA_HOME/cli.test" ./scripts/guest/vm
  if [[ $1 != --check-debian ]]; then
    go test -trimpath -c -o "$LIMA_HOME/desktop.test" ./server
  fi
)
limactl start --log-level=warn -y --name=review --timeout=3m scripts/guest/debian.yaml
guest=(limactl shell --workdir / review sudo -n)
if [[ $1 != --check-debian ]]; then
  echo 'Fetching Debian test tools before isolation.'
  "${guest[@]}" bash -seu <<'FETCH' | tail -1
test "$(hostname)" = lima-review
test "$(lsblk -dnro NAME,RO)" = $'vda 0\nvdb 1'
apt-get -qq -o Acquire::Languages=none -o Acquire::Retries=2 update --error-on=any
apt-get -y --no-install-recommends --download-only install qemu-system-arm busybox-static
FETCH
fi
"${guest[@]}" bash -se < scripts/guest/isolate.sh
review=("${guest[@]}" unshare --net -- setpriv --reuid=1100 --regid=1100 --clear-groups --no-new-privs
        env -i PATH=/usr/sbin:/usr/bin:/sbin:/bin HOME=/var/tmp/vm-check LC_ALL=C)
"${review[@]}" mkdir -m 700 /var/tmp/vm-check
COPYFILE_DISABLE=1 tar --no-xattrs -cf - -C "$LIMA_HOME" vm device.test cli.test |
  "${review[@]}" tar -xf - -C /var/tmp/vm-check --no-same-owner
"${review[@]}" bash -seu <<'CHECK'
cd /var/tmp/vm-check
test "$(id -u)" = 1100
test ! -e /dev/kvm
./device.test -test.timeout=30s
./cli.test -test.timeout=30s
status=0
report=$(./vm check) || status=$?
echo "$report"
test "$status" = 1
grep -Fq '"code":"KVM_UNAVAILABLE"' <<< "$report"
grep -Fq '"managementEnabled":false' <<< "$report"
CHECK
if [[ $1 != --check-debian ]]; then
  bash scripts/guest/vm/lifecycle.sh "$1"
fi
