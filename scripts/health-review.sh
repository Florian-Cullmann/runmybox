#!/bin/sh
# Build the interactive test outside the checkout. All accounts and signals are disposable.
set -eu
cd "$(dirname "$0")/.."
test -f ui/dist/index.html || { echo "Run npm run check first." >&2; exit 1; }
work=$(mktemp -d)
trap 'rm -rf "$work"' EXIT
go test -c -o "$work/health" ./server
export RUNMYBOX_HEALTH_REVIEW=1 TMPDIR="$work"
if [ "$(uname -s)" = Darwin ] && [ -x /usr/bin/sandbox-exec ]; then
  /usr/bin/sandbox-exec -p '(version 1)(allow default)(deny network-outbound)' "$work/health" -test.run '^TestHealthReview$'
else
  "$work/health" -test.run '^TestHealthReview$'
fi
