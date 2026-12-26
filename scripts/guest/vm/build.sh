#!/bin/bash
# Reuse the pinned cloud image's kernel and matching modules. Only extract
# Debian packages. Never install a hypervisor service or mount a guest disk.
set -euo pipefail
[[ "$PWD" == /var/tmp/vm-review && $(id -u) == 1100 && $(hostname) == lima-review ]]
[[ -z $(ip route) && -z $(ip -6 route) && ! -e /dev/kvm ]]
umask 077
mkdir tools machines
for file in /var/cache/apt/archives/*.deb; do dpkg-deb -x "$file" tools; done
LD_LIBRARY_PATH="$PWD/tools/usr/lib/aarch64-linux-gnu" tools/usr/bin/qemu-system-aarch64 --version | head -1
./desktop.test -test.run '^TestVM(API|Arguments)' -test.timeout=1m
openssl req -x509 -newkey ec -pkeyopt ec_paramgen_curve:prime256v1 -nodes -days 1 \
  -subj /CN=127.0.0.1 -addext subjectAltName=IP:127.0.0.1 -addext basicConstraints=critical,CA:FALSE \
  -keyout key.pem -out cert.pem
mkdir -p root/{bin,dev,etc,proc,sys,volume}
cp tools/usr/bin/busybox root/bin/
cp /etc/debian_version /usr/lib/os-release root/etc/
install -m 755 init root/init
cp "/boot/vmlinuz-$(uname -r)" kernel
for module in virtio_pci virtio_blk virtio_net ext4; do
  modprobe --show-depends "$module"
done | awk '$1=="insmod" && !seen[$2]++ {print $2}' >modules
touch root/drivers
while read -r module; do
  name=$(basename "$module" .xz)
  case "$module" in
    *.xz) xzcat "$module" > "root/$name" ;;
    *.ko) cp "$module" "root/$name" ;;
    *) exit 1 ;;
  esac
  echo "insmod /$name" >>root/drivers
done <modules
(
  cd root
  find . -print0 | sort -z | cpio --null -o --quiet -H newc --owner 0:0
) | gzip -n -1 > guest.gz
sha256sum kernel guest.gz
