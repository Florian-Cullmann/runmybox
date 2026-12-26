#!/bin/bash
# Called with a fresh private destination by the two disposable launchers.
set -euo pipefail
[[ ($# == 2 || ($# == 3 && $1 == linux && $3 == --deployment)) && "$1" =~ ^(darwin|linux)$ && -d "$2" && ! -e "$2/releases" ]]
tags=""
if [[ $# == 3 ]]; then tags=deployment_review; fi
target=$1
out="$2/releases"
mkdir -m 700 "$out" "$out/ui"
cp -R ui/dist "$out/ui/"
export GOPROXY=off GOTOOLCHAIN=local CGO_ENABLED=0
for v in 1 2 3; do
  GOOS=$target GOARCH=arm64 go build -tags "$tags" -trimpath -buildvcs=false -ldflags="-s -w -X main.reviewBuild=$v" \
    -o "$out/service-$v" ./server
done
GOOS=$target GOARCH=arm64 go build -tags "$tags" -trimpath -buildvcs=false -ldflags="-s -w" -o "$out/supervisor" ./cmd/system-review
go build -trimpath -buildvcs=false -o "$out/builder" ./cmd/system-review
cd "$out"
./builder prepare "$target/arm64"
rm builder service-{1,2,3}
