#!/bin/bash
# Run only in the disposable Debian guest. Never start daemons during installation.
set -euo pipefail
test "$(hostname)" = lima-review
test "$(uname -m)" = aarch64
case "$2" in
  storage) packages=(mdadm) ;;
  smb) packages=(samba smbclient python3-samba) ;;
  containers) packages=(docker.io) ;;
  *) exit 2 ;;
esac
case "$1" in
  fetch)
    apt-get -qq -o Acquire::Languages=none -o Acquire::Retries=2 update --error-on=any
    if [[ "$2" == containers ]] && apt-cache show docker-cli >/dev/null 2>&1; then
      packages+=(docker-cli)
    fi
    apt-get -y --no-install-recommends --download-only install "${packages[@]}"
    ;;
  install)
    test -z "$(ip route)"
    test -z "$(ip -6 route)"
    if [[ "$2" == storage ]]; then
      # No post-install scripts, assembly hooks or daemons in a storage review.
      mkdir -m 700 /var/tmp/storage-tools
      for archive in /var/cache/apt/archives/*.deb; do
        dpkg-deb -x "$archive" /var/tmp/storage-tools
      done
      exit
    fi
    test ! -e /usr/sbin/policy-rc.d
    printf '#!/bin/sh\nexit 101\n' > /usr/sbin/policy-rc.d
    chmod 755 /usr/sbin/policy-rc.d
    if [[ "$2" == containers ]] && apt-cache show docker-cli >/dev/null 2>&1; then
      packages+=(docker-cli)
    fi
    DEBIAN_FRONTEND=noninteractive apt-get -y --no-download --no-install-recommends install "${packages[@]}"
    if pgrep -x smbd >/dev/null; then exit 1; fi
    test "$(ip -o link show up | cut -d: -f2)" = ' lo'
    if [[ "$2" == smb ]]; then
      test -c /dev/fuse
      smbd --version
    else
      if pgrep -x dockerd >/dev/null || pgrep -x containerd >/dev/null; then exit 1; fi
      docker --version
    fi
    ;;
  *) exit 2 ;;
esac
