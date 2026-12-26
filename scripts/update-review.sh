#!/bin/bash
# Local service restarts for the Safari walkthrough. Use boot.sh for a USB cold boot.
set -euo pipefail
cd "$(dirname "$0")/.."
[[ "$(uname -sm)" == "Darwin arm64" && -f ui/dist/index.html ]] || {
  echo "Run npm run check first on Apple silicon." >&2; exit 1
}
umask 077
work=$(mktemp -d)
trap 'rm -rf "$work"' EXIT
bash scripts/guest/build-releases.sh darwin "$work"
cd "$work/releases"
mkdir ram state state/local
openssl req -x509 -newkey ec -pkeyopt ec_paramgen_curve:prime256v1 -nodes -days 1 -subj /CN=127.0.0.1 \
  -addext subjectAltName=IP:127.0.0.1 -addext basicConstraints=critical,CA:FALSE \
  -keyout state/local/key.pem -out state/local/cert.pem
echo "Generated offline files in $PWD/packages"
echo "Press Enter to end the review and discard the test installation."
mode=initialize
while true; do
  code=0
  ./supervisor "$mode" || code=$?
  [[ $code == 42 ]] || exit "$code"
  mode=resume
done
