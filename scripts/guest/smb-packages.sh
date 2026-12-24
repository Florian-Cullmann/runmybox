#!/bin/bash
# Run only in the disposable Debian guest. Never start daemons during installation.
set -euo pipefail
test "$(hostname)" = lima-review
test "$(uname -m)" = aarch64
packages=(samba smbclient python3-samba)
case "$1" in
  fetch)
    apt-get -qq -o Acquire::Languages=none -o Acquire::Retries=2 update --error-on=any
    apt-get -y --no-install-recommends --download-only install "${packages[@]}"
    ;;
  install)
    test -z "$(ip route)"
    test -z "$(ip -6 route)"
    test ! -e /usr/sbin/policy-rc.d
    printf '#!/bin/sh\nexit 101\n' > /usr/sbin/policy-rc.d
    chmod 755 /usr/sbin/policy-rc.d
    DEBIAN_FRONTEND=noninteractive apt-get -y --no-download --no-install-recommends install "${packages[@]}"
    if pgrep -x smbd >/dev/null; then exit 1; fi
    test "$(ip -o link show up | cut -d: -f2)" = ' lo'
    test -c /dev/fuse
    smbd --version
    ;;
  *) exit 2 ;;
esac
