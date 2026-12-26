#!/bin/bash
# Called only by review.sh with the shared slot reserved and Debian isolated.
set -euo pipefail
[[ "$LIMA_HOME" == "$HOME/.runmybox-lima" && "$1" =~ ^--lifecycle(-check)?$ ]]
guest=(limactl shell --workdir / review sudo -n)
limited=("${guest[@]}" setpriv --reuid=1100 --regid=1100 --clear-groups --no-new-privs
  env -i PATH=/usr/sbin:/usr/bin:/sbin:/bin LC_ALL=C HOME=/var/tmp/vm-review)
git rev-parse HEAD
"${limited[@]}" mkdir -m 700 /var/tmp/vm-review
COPYFILE_DISABLE=1 tar --no-xattrs -cf - ui/dist -C "$LIMA_HOME" desktop.test \
    -C "$PWD/scripts/guest/vm" build.sh check.py init |
  "${limited[@]}" tar -xf - -C /var/tmp/vm-review --no-same-owner
"${limited[@]}" bash -ec 'cd /var/tmp/vm-review && exec bash build.sh'
verify() {
  "${limited[@]}" bash -ec 'cd /var/tmp/vm-review && exec timeout 6m python3 -I -u check.py "$1"' vm "$1"
}
verify before
# Keep the boot-time Lima management interface route-free, as in lan.sh.
"${guest[@]}" bash -seu <<'NETWORK'
test "$(hostname)" = lima-review
test -z "$(ip route)"
test ! -e /etc/systemd/network/00-runmybox.network
cat >/etc/systemd/network/00-runmybox.network <<EOF
[Match]
Name=eth0
[Network]
DHCP=ipv4
LinkLocalAddressing=no
IPv6AcceptRA=no
[DHCPv4]
UseGateway=no
UseRoutes=no
UseDNS=no
UseNTP=no
EOF
NETWORK
echo 'Restarting the isolated Debian host.'
limactl stop --log-level=warn review
if ! limactl start --log-level=warn -y --timeout=90s review; then
  limactl stop --log-level=warn --force review
  exit 1
fi
"${guest[@]}" bash -eu -c '
  test -z "$(ip route show default)"
  test -z "$(ip -6 route show default)"
  test -z "$(ip -o route | grep -vE "dev eth0 .*scope link")"
'
"${guest[@]}" bash -se < scripts/guest/isolate.sh
verify after
if [[ $1 == --lifecycle ]]; then
  ssh -F "$LIMA_HOME/review/ssh.config" -T -o ControlPath=none -o ExitOnForwardFailure=yes \
    -L 127.0.0.1:8443:127.0.0.1:8443 lima-review \
    'cd /var/tmp/vm-review && exec setpriv --no-new-privs env -i PATH=/usr/sbin:/usr/bin:/sbin:/bin LC_ALL=C HOME=/var/tmp/vm-review python3 -I -u check.py interactive'
fi
