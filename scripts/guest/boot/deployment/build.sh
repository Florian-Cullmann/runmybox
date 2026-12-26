#!/bin/bash
# Add only the offline tools needed by the inner ARM64 machine. Never run
# package maintainer scripts or install a service in the outer guest.
set -euo pipefail
[[ $PWD == /var/tmp/boot && $(id -u) == 1100 && $(hostname) == lima-review ]]
[[ -d root && ! -e root/deployment && -z $(ip route) ]]
install -m 444 deployment/init root/deployment
mkdir -p root/{etc/samba,usr/lib,usr/sbin,srv/{rmb-a,rmb-b,exports},tmp,vault}
rmdir root/state
ln -s /srv/rmb-a root/state
# Executables from Debian's verified packages and the pinned image.
samba=usr/lib/aarch64-linux-gnu/samba
export LD_LIBRARY_PATH="$LD_LIBRARY_PATH:$PWD/tools/$samba"
install -m 755 tools/usr/sbin/{mdadm,smbd} tools/usr/bin/{smbclient,smbpasswd} root/bin/
# Use explicit paths to avoid BusyBox applets with different option sets.
install -m 755 /usr/sbin/{blkid,mke2fs} root/usr/sbin/
install -Dm755 /usr/bin/cmp root/usr/bin/cmp
install -m 755 /usr/bin/{tar,stat,fallocate} root/usr/bin/
mkdir -p root/usr/lib/aarch64-linux-gnu
cp -a "tools/$samba" root/usr/lib/aarch64-linux-gnu/
# Samba loads charset converters on demand. They are absent from ldd output.
cp -a /usr/lib/aarch64-linux-gnu/gconv root/usr/lib/aarch64-linux-gnu/
for helper in tools/usr/libexec/samba/{samba-dcerpcd,rpcd_*}; do
  [[ -f $helper ]] || continue
  install -Dm755 "$helper" "root/${helper#tools/}"
done
find root/bin root/usr -type f ! -name busybox ! -path '*/gconv/*' -exec ldd {} \; >dependencies
if grep 'not found' dependencies; then exit 1; fi
# Include loader aliases as seen by ldd. Resolve package paths inside tools/.
awk '$2 == "=>" {print $3} $1 ~ /^\/lib/ {print $1}' dependencies | sort -u |
  while read -r lib; do
    dest=${lib#"$PWD/tools"}
    [[ $dest == /lib/* || $dest == /usr/lib/* ]]
    [[ -e root$dest ]] || install -D -m 755 "$lib" "root$dest"
  done
cp /etc/mke2fs.conf root/etc/
printf '127.0.0.1 localhost lab\n' >root/etc/hosts
printf 'passwd: files\ngroup: files\nhosts: files\n' >root/etc/nsswitch.conf
for pair in root:0 nobody:65534 runmybox:1100 transport:1101 client:1102 reviewer:1200 member:1201; do
  name=${pair%:*} uid=${pair#*:}
  printf '%s:x:%s:%s::/:/bin/false\n' "$name" "$uid" "$uid" >>root/etc/passwd
  printf '%s:x:%s:\n' "$name" "$uid" >>root/etc/group
done
# Keep the signed, loopback-only SMB policy from the file review.
sed '/^\[robin\]/,$d' smb.conf >root/etc/samba/smb.conf
grep -qx '    interfaces = 127.0.0.1' root/etc/samba/smb.conf
grep -qx '    server signing = mandatory' root/etc/samba/smb.conf
for name in reviewer member transfers; do
  users=$name
  if [[ $name == transfers ]]; then users='reviewer member'; fi
  printf '[%s]\n    path = /srv/exports/%s\n    valid users = %s\n    write list = %s\n' \
    "$name" "$name" "$users" "$users" >>root/etc/samba/smb.conf
done
chmod -R a+rX root/{usr,etc,srv}
chmod 1777 root/tmp
for archive in /var/cache/apt/archives/{samba,mdadm,smbclient}_*.deb; do dpkg-deb -W "$archive"; done
