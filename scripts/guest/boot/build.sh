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
if [[ -d deployment ]]; then
  ./shares.test -test.run '^(TestLAN|TestDeployment|TestPoolAndInterruptedUpdate)' -test.v -test.timeout=1m
fi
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
if [[ -f supervisor ]]; then
  mkdir root/{media,ram}
  install -m 755 supervisor recover root/
  if [[ -f recovery-test ]]; then install -m 444 recovery-test root/; fi
  install -m 444 boot.pub root/
  # The cloud kernel omits USB host drivers. Use Debian's matching generic
  # kernel and modules inside QEMU only, without installing them in Lima.
  kernels=(tools/boot/vmlinuz-*+deb13-arm64)
  [[ ${#kernels[@]} == 1 && -f ${kernels[0]} ]]
  image=${kernels[0]}
  version=${image#tools/boot/vmlinuz-}
  echo "Update test kernel $version"
  [[ -e tools/lib ]] || ln -s usr/lib tools/lib
  depmod -b "$PWD/tools" "$version"
  drivers=(virtio_pci virtio_console virtio_blk virtio_rng ext4 xhci_pci sd_mod usb_storage)
  if [[ -d deployment ]]; then
    drivers+=(nvme raid456 fuse)
    bash deployment/build.sh
  fi
  for module in "${drivers[@]}"; do
    modprobe -d "$PWD/tools" -S "$version" --show-depends "$module"
  done | awk '$1=="insmod" && !seen[$2]++ {print $2}' >modules
  while read -r module; do
    name=$(basename "$module" .xz)
    xzcat "$module" > "root/$name"
    echo "insmod /$name" >>root/usb-drivers
  done <modules
else
  image=/boot/vmlinuz-$(uname -r)
  for module in virtio_blk virtio_rng; do
    xzcat "$(modinfo -n "$module")" > "root/$module.ko"
  done
  cp -R ui runmybox root/app/
  ln -s /state/local/key.pem root/app/
  ln -s /state/local/cert.pem root/app/
  chmod -R a+rX root/app/ui
  chmod 755 root/app/runmybox
fi
install -m 755 init root/init
chmod 755 root root/app root/bin root/bin/socat
chmod -R a+rX root/lib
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
  "boot/grub/grub.cfg=grub.cfg" "linux=$image" initramfs.gz
stat -c '%n %s bytes' BOOTAA64.EFI initramfs.gz
sha256sum BOOTAA64.EFI
exec python3 -I -u check.py
