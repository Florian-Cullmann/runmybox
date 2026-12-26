#!/bin/bash
# Host launcher for the isolated process and terminal review. No host files enter the test shell.
set -euo pipefail
cd "$(dirname "$0")/../.."
mode=${1:---check}
if [[ $# -gt 1 || ( $mode != --check && $mode != --desktop ) || $(uname -sm) != 'Darwin arm64' ]]; then
  echo 'Use bash scripts/guest/operator-tools.sh [--check|--desktop] on Apple silicon.' >&2
  exit 2
fi
for tool in limactl node go; do command -v "$tool" >/dev/null; done
test -e node_modules/vite/bin/vite.js || { echo 'Prepare the UI with npm run check.' >&2; exit 1; }
unset SSH SSH_AUTH_SOCK
export LIMA_HOME="$HOME/.runmybox-lima"
mkdir -m 700 "$LIMA_HOME" || { echo 'Review slot in use. Leave existing state alone.' >&2; exit 1; }
cleanup() {
  trap '' INT TERM HUP
  rm -f "$LIMA_HOME/operator.test"
  if [[ -d "$LIMA_HOME/review" ]]; then
    limactl stop --log-level=warn review
    limactl delete --log-level=warn -y review
  fi
  if [[ -d "$LIMA_HOME/_config" ]]; then
    rm -f "$LIMA_HOME"/_config/{user,user.pub,networks.yaml}
    rmdir "$LIMA_HOME/_config"
  fi
  rmdir "$LIMA_HOME"
  echo 'Operator guest discarded.'
}
trap cleanup EXIT
trap 'exit 130' INT TERM HUP
node node_modules/vite/bin/vite.js build --logLevel warn
GOPROXY=off GOTOOLCHAIN=local GOOS=linux GOARCH=arm64 CGO_ENABLED=0 go test -c -trimpath \
  -o "$LIMA_HOME/operator.test" ./server
limactl start --log-level=warn -y --name=review --timeout=3m scripts/guest/debian.yaml
guest=(limactl shell --workdir / review sudo -n)
"${guest[@]}" bash -se < scripts/guest/isolate.sh
"${guest[@]}" mkdir -m 755 /opt/operator-review
COPYFILE_DISABLE=1 tar --no-xattrs -cf - ui/dist -C "$PWD/scripts/guest/operator" setup.sh launch.py worker.py \
  -C "$LIMA_HOME" operator.test | "${guest[@]}" tar -xf - --no-same-owner -C /opt/operator-review
"${guest[@]}" bash -e /opt/operator-review/setup.sh
if [[ $mode == --check ]]; then
  "${guest[@]}" python3 -I /opt/operator-review/launch.py check
else
  ssh -F "$LIMA_HOME/review/ssh.config" -T -o ControlPath=none -o ExitOnForwardFailure=yes \
    -L 127.0.0.1:8443:127.0.0.1:8443 lima-review 'sudo -n python3 -I /opt/operator-review/launch.py desktop'
fi
