#!/bin/bash
# Called by desktop.sh after the fresh review guest has passed isolation.
set -euo pipefail
[[ "$LIMA_HOME" == "$HOME/.runmybox-lima" && "$1" =~ ^lan(-check)?$ ]]
guest=(limactl shell --workdir / review sudo -n)
"${guest[@]}" install -d -m 755 /opt/runmybox-lan /srv/exports
COPYFILE_DISABLE=1 tar --no-xattrs -cf - -C scripts/guest lan.py lan_client.py smb.conf |
  "${guest[@]}" tar --no-same-owner -xf - -C /opt/runmybox-lan
"${guest[@]}" bash -eu -c '
  test "$(hostname)" = lima-review
  test -z "$(ip route)"
  test "$(lsblk -dnro NAME,RO)" = "$(printf "vda 0\nvdb 1")"
  # Lima probes its management NIC on cold boot before switching to vsock.
  # Keep only the directly connected subnet. Start no shares on that NIC.
  systemctl mask --quiet smbd.service nmbd.service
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
  for name in hazel river; do useradd -M -U -s /usr/sbin/nologin "$name"; done
  cd /srv/desktop
  setpriv --reuid=runmybox --regid=runmybox --init-groups --no-new-privs openssl req \
    -x509 -newkey ec -pkeyopt ec_paramgen_curve:prime256v1 -nodes -days 1 -subj /CN=127.0.0.1 \
    -addext subjectAltName=IP:127.0.0.1,IP:192.0.2.1 -addext basicConstraints=critical,CA:FALSE \
    -keyout key.pem -out cert.pem
  install -m 644 cert.pem /opt/runmybox-lan/cert.pem
  openssl x509 -in cert.pem -noout -fingerprint -sha256
'
"${guest[@]}" python3 -I -u /opt/runmybox-lan/lan.py prepare
echo 'Restarting Debian without an internet route…'
limactl stop --log-level=warn review
if ! limactl start --log-level=warn -y --timeout=90s review; then
  # The host agent may still be waiting for management SSH on a failed boot.
  limactl stop --log-level=warn --force review
  exit 1
fi
"${guest[@]}" bash -eu -c '
  test -z "$(ip route show default)"
  test -z "$(ip -6 route show default)"
  test -z "$(ip -o route | grep -vE "dev eth0 .*scope link")"
  test -z "$(ss -Hlnt sport = 445)"
'
"${guest[@]}" bash -se < scripts/guest/isolate.sh
if [[ "$1" == lan-check ]]; then
  "${guest[@]}" python3 -I -u /opt/runmybox-lan/lan.py verify
else
  ssh -F "$LIMA_HOME/review/ssh.config" -T -o ControlPath=none -o ExitOnForwardFailure=yes \
    -L 127.0.0.1:8443:127.0.0.1:8443 lima-review 'sudo -n python3 -I -u /opt/runmybox-lan/lan.py interactive'
fi
