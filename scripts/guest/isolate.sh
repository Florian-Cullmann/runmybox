#!/bin/bash
# Runs inside the new guest, before any review commands.
set -euo pipefail
trap 'echo "Guest isolation check failed at line $LINENO." >&2' ERR
test "$(uname -m)" = aarch64
grep -q '^13\.' /etc/debian_version
test "$(hostname)" = lima-review
test "$(nproc)" = 2
systemctl is-active --quiet sshd-vsock.socket

# Lima uses a virtual network during boot. Keep only the VM socket for management.
systemctl stop systemd-networkd.socket systemd-networkd.service
ip link set eth0 down
ip addr flush dev eth0
test "$(ip -o link show up | cut -d: -f2)" = ' lo'
test -z "$(ip route show)"
test -z "$(ip -6 route show)"

# Accept only the guest system disk and Lima's read-only cloud-init ISO.
test "$(lsblk -dnro NAME,RO)" = $'vda 0\nvdb 1'
test "$(findmnt --real -rn -o TARGET,SOURCE,FSTYPE | sort)" = \
  $'/ /dev/vda1 ext4\n/boot/efi /dev/vda15 vfat\n/mnt/lima-cidata /dev/vdb iso9660'
test ! -e /Users
test ! -e /Volumes
echo 'Debian ARM64: only guest disk and read-only boot ISO, no host shares or network routes.'
