#!/bin/bash
# Guest only. Fetch both package sets before disabling the management NIC.
set -euo pipefail
[[ $(uname -m) == aarch64 && $(hostname) == lima-review ]]
test "$(lsblk -dnro NAME,RO)" = $'vda 0\nvdb 1'
packages=(samba smbclient python3-samba docker.io)
if [[ "$1" == fetch ]]; then
  systemctl mask --now --quiet apt-daily.timer apt-daily-upgrade.timer
  systemctl mask --quiet smbd.service nmbd.service samba-ad-dc.service \
    docker.service docker.socket containerd.service unattended-upgrades.service
  apt-get -qq -o Acquire::Languages=none -o Acquire::Retries=2 update --error-on=any
  if apt-cache show docker-cli >/dev/null 2>&1; then packages+=(docker-cli); fi
  apt-get -y --no-install-recommends --download-only install "${packages[@]}"
  exit
fi
[[ "$1" == install && -z $(ip route) && -z $(ip -6 route) && ! -e /usr/sbin/policy-rc.d ]]
if apt-cache show docker-cli >/dev/null 2>&1; then packages+=(docker-cli); fi
printf '#!/bin/sh\nexit 101\n' > /usr/sbin/policy-rc.d
chmod 755 /usr/sbin/policy-rc.d
DEBIAN_FRONTEND=noninteractive apt-get -y --no-download --no-install-recommends install "${packages[@]}"
test "$(ip -o link show up | cut -d: -f2)" = ' lo'
test -c /dev/fuse
for service in smbd dockerd containerd; do if pgrep -x "$service" >/dev/null; then exit 1; fi; done
# As in lan.sh, Lima needs the management NIC on reboot, without a gateway.
cat >/etc/systemd/network/00-runmybox.network <<NETWORK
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
NETWORK
for name in hazel river; do useradd -M -U -s /usr/sbin/nologin "$name"; done
useradd --system --no-create-home --shell /usr/sbin/nologin runmybox
install -d -m 700 -o runmybox /srv/desktop
install -d -m 755 /opt/runmybox-lan /opt/fault /srv/exports
cd /srv/desktop
setpriv --reuid=runmybox --regid=runmybox --init-groups --no-new-privs openssl req \
  -x509 -newkey ec -pkeyopt ec_paramgen_curve:prime256v1 -nodes -days 1 -subj /CN=127.0.0.1 \
  -addext subjectAltName=IP:127.0.0.1,IP:192.0.2.1 -addext basicConstraints=critical,CA:FALSE \
  -keyout key.pem -out cert.pem
install -m 644 cert.pem /opt/runmybox-lan/cert.pem
smbd --version
