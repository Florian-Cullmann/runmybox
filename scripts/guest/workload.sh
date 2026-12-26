#!/bin/bash
# Host only. Hold the same exclusive slot as review.sh across both boots.
set -euo pipefail
[[ $(uname -sm) == 'Darwin arm64' && $# -le 1 ]]
mode=${1:-safari}
case "$mode" in
  safari|--api-only|--quick) ;;
  *) echo 'Usage: ./scripts/guest/workload.sh [--api-only|--quick]' >&2; exit 2 ;;
esac
for tool in limactl node npm go; do command -v "$tool" >/dev/null; done
free=$(df -Pk "$HOME" | awk 'END {print $4}')
if [[ ! $free =~ ^[0-9]+$ ]] || (( free < 24 * 1024 * 1024 )); then
  echo 'Keep at least 24 GiB free before starting this review.' >&2
  exit 1
fi
unset SSH SSH_AUTH_SOCK
export LIMA_HOME="$HOME/.runmybox-lima"
mkdir -m 700 "$LIMA_HOME" || { echo 'Review slot unavailable. Leave existing state alone.' >&2; exit 1; }
cleanup() {
  trap '' INT TERM HUP
  rm -f "$LIMA_HOME"/{runmybox,sample,fault.test}
  if [[ -d "$LIMA_HOME/review" ]]; then
    limactl stop --log-level=warn review
    limactl delete --log-level=warn -y review
  fi
  if [[ -d "$LIMA_HOME/_config" ]]; then
    rm -f "$LIMA_HOME"/_config/{user,user.pub,networks.yaml}
    rmdir "$LIMA_HOME/_config"
  fi
  rmdir "$LIMA_HOME"
  echo 'Workload guest discarded.'
}
trap cleanup EXIT
trap 'exit 130' INT TERM HUP

git rev-parse HEAD
if [[ "$mode" != --api-only ]]; then
  safaridriver --version
  node scripts/guest/workload/host.mjs preflight
else
  echo 'API only. No Safari interaction or window measurements.'
fi
npm_config_offline=true npm run precheck
node node_modules/vite/bin/vite.js build --logLevel warn
export GOPROXY=off GOTOOLCHAIN=local GOOS=linux GOARCH=arm64 CGO_ENABLED=0
go build -trimpath -o "$LIMA_HOME/runmybox" ./server
go build -trimpath -o "$LIMA_HOME/sample" ./server/containers/sample
go test -trimpath -c -o "$LIMA_HOME/fault.test" ./server/backup

guest=(limactl shell --workdir / review sudo -n)
work=scripts/guest/workload
limactl start --log-level=warn -y --name=review --timeout=3m scripts/guest/debian.yaml
"${guest[@]}" bash -se -- fetch < "$work/packages.sh" | tail -1
"${guest[@]}" bash -se < scripts/guest/isolate.sh
"${guest[@]}" bash -se -- install < "$work/packages.sh" | tail -1
"${guest[@]}" unshare --net -- bash -ec "$(cat scripts/guest/fixtures.sh)" < ui/src/desktop/lake.webp
COPYFILE_DISABLE=1 tar --no-xattrs -cf - ui/dist -C "$LIMA_HOME" runmybox |
  "${guest[@]}" setpriv --reuid=runmybox --regid=runmybox --init-groups --no-new-privs tar -xf - -C /srv/desktop
COPYFILE_DISABLE=1 tar --no-xattrs -cf - -C scripts/guest lan.py lan_client.py smb.conf workload/{guest,client}.py \
  -C "$LIMA_HOME" sample | "${guest[@]}" tar -xf - -C /opt/runmybox-lan --no-same-owner
COPYFILE_DISABLE=1 tar --no-xattrs -cf - -C scripts/guest fault_recovery.py storage.py \
  -C "$LIMA_HOME" fault.test | "${guest[@]}" tar -xf - -C /opt/fault --no-same-owner

node "$work/host.mjs" reference "$mode"
echo 'Restarting Debian without an internet route…'
limactl stop --log-level=warn review
if ! limactl start --log-level=warn -y --timeout=90s review; then
  limactl stop --log-level=warn --force review
  exit 1
fi
"${guest[@]}" bash -eu -c '
  test -z "$(ip route show default)"
  test -z "$(ip -6 route show default)"
  test -z "$(ip -o route | grep -vE "dev eth0 .*scope link")"
  test -z "$(ss -Hlnt sport = 445)"
  test ! -e /run/docker.sock
'
"${guest[@]}" bash -se < scripts/guest/isolate.sh
node "$work/host.mjs" restarted "$mode"
