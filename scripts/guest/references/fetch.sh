#!/bin/bash
# Runs only in the image download phase of the disposable ARM64 guest.
set -euo pipefail
test "$(hostname)" = lima-review
test "$(uname -m)" = aarch64
test ! -e /var/run/docker.sock
test ! -e /usr/sbin/policy-rc.d
trap 'rm -f /usr/sbin/policy-rc.d' EXIT
printf '#!/bin/sh\nexit 101\n' > /usr/sbin/policy-rc.d
chmod 755 /usr/sbin/policy-rc.d
DEBIAN_FRONTEND=noninteractive apt-get -y --no-install-recommends install skopeo >/dev/null
test ! -e /var/run/docker.sock
base=/var/tmp/reference-images
mkdir -m 700 "$base"
fetch() {
  local name=$1 source=$2 digest=$3
  echo "Downloading $name for linux/arm64 at $digest"
  skopeo copy --retry-times 2 --preserve-digests "docker://$source@sha256:$digest" "dir:$base/$name" >/dev/null
  printf '%s  %s\n' "$digest" "$base/$name/manifest.json" | sha256sum --check
}
(
  fetch pihole docker.io/pihole/pihole 9834e31efea17a83073ad093cea1b5065610c2144738d7e64a01527baebc30c3
  fetch jellyfin docker.io/jellyfin/jellyfin c9f6c6d162f8eedc7344a7c66fb4a2f1fe5c871322794ba477a38ca04add9405
  fetch assistant ghcr.io/home-assistant/home-assistant 59973221d31e6d6f1b59212011a7eb3b35b566806b194378e9900c025b35b010
) &
candidates=$!
fetch pihole-base docker.io/pihole/pihole 13089e5c4d33c5cd8eb7b011949a380145f3ff1405dea24c81dd54dcb255b792
fetch jellyfin-base docker.io/jellyfin/jellyfin 2fe4523231dee34a7144d6fcd0313a60730c25695fa4e9f6ae09f98d4dbe9370
fetch assistant-base ghcr.io/home-assistant/home-assistant 4003b64579a9a0a585f141ae49a4213d92fa808af47813c8ea7f40bffeba824f
wait "$candidates"
