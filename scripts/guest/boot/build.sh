#!/bin/bash
# Non-root, inside the disconnected Debian guest. Never mount an image here.
set -euo pipefail
test "$(hostname)" = lima-review
test "$PWD" = /var/tmp/boot
test "$(id -u)" = 1100
test "$(ip -o link | cut -d: -f2)" = ' lo'
test -z "$(ip route)"
test -z "$(ip -6 route)"
umask 077
mkdir tools
for deb in /var/cache/apt/archives/*.deb; do dpkg-deb -x "$deb" tools; done
export PATH="$PWD/tools/usr/bin:$PATH"
export LD_LIBRARY_PATH="$PWD/tools/usr/lib/aarch64-linux-gnu"
qemu-system-aarch64 --version | head -1
dpkg-deb -W /var/cache/apt/archives/qemu-efi-aarch64_*.deb
dpkg-query -W grub-efi-arm64-bin "linux-image-$(uname -r)"

# The pinned cloud image supplies the kernel, matching modules and userland.
# Keep the client and the credentials outside the boot payload.
mkdir -p root/{bin,dev,sys,proc,run,state,data,app}
cp tools/usr/bin/busybox /usr/bin/{setpriv,socat} root/bin/
ldd /usr/bin/{setpriv,socat} | awk '$2 == "=>" {print $3} $1 ~ /^\/lib/ {print $1}' |
  sort -u | xargs cp -L --parents -t root
for module in virtio_blk virtio_rng; do
  xzcat "$(modinfo -n "$module")" > "root/$module.ko"
done
cp -R ui runmybox root/app/
ln -s /state/local/key.pem root/app/
ln -s /state/local/cert.pem root/app/
install -m 755 init root/init
chmod 755 root root/app root/bin root/bin/socat
chmod -R a+rX root/lib root/app/ui
chmod 755 root/app/runmybox
(
  cd root
  find . -print0 | sort -z | cpio --null -o --quiet -H newc --owner 0:0
) | gzip -n -1 > initramfs.gz

cat > grub.cfg <<'GRUB'
linux (memdisk)/linux console=ttyAMA0 quiet panic=-1
initrd (memdisk)/initramfs.gz
boot
GRUB
grub-mkstandalone -O arm64-efi --locales='' --fonts='' --themes='' \
  --install-modules='normal linux' -o BOOTAA64.EFI \
  "boot/grub/grub.cfg=grub.cfg" "linux=/boot/vmlinuz-$(uname -r)" initramfs.gz
stat -c '%n %s bytes' BOOTAA64.EFI initramfs.gz
sha256sum BOOTAA64.EFI
exec python3 -I -u check.py
