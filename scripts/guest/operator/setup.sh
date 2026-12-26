#!/bin/bash
# The desktop and the shell have different, unprivileged identities. Only the
# supervisor prepares mounts. Never copy folders, certificates or account state.
set -euo pipefail
[[ $(hostname) == lima-review && $(uname -m) == aarch64 && $(id -u) == 0 ]]
[[ -z $(ip route) && -z $(ip -6 route) && ! -e /var/run/docker.sock ]]
cd /opt/operator-review
chmod 755 . operator.test
chmod -R a+rX ui
chmod 600 launch.py worker.py setup.sh
useradd --user-group -u 15100 --no-create-home --shell /usr/sbin/nologin desktop-review
useradd --user-group -u 15102 --no-create-home --shell /usr/sbin/nologin shell-review
mkdir -m 755 box
mount -t tmpfs -o size=32m,nosuid,nodev,mode=755 tmpfs "$PWD/box"
# Only these executables and their loader dependencies enter the box.
programs=(/usr/bin/{dash,cat,id,ls})
ldd "${programs[@]}" > dependencies
if grep 'not found' dependencies; then exit 1; fi
cp --parents -L "${programs[@]}" box
awk '$2 == "=>" {print $3} $1 ~ /^\/lib/ {print $1}' dependencies | sort -u |
  while read -r lib; do
    [[ $lib == /lib/* || $lib == /usr/lib/* ]]
    cp --parents -L "$lib" box
  done
mkdir -m 755 box/samples
printf 'Generated sample only.\n' > box/samples/note.txt
chmod 444 box/samples/note.txt
mount -o remount,ro,nosuid,nodev "$PWD/box"
install -d -o desktop-review -g desktop-review -m 700 /srv/desktop-review
setpriv --reuid=desktop-review --regid=desktop-review --clear-groups --no-new-privs bash -ec '
  cd /srv/desktop-review
  umask 077
  openssl req -x509 -newkey ec -pkeyopt ec_paramgen_curve:prime256v1 -nodes -days 1 \
    -subj /CN=127.0.0.1 -addext subjectAltName=IP:127.0.0.1 -addext basicConstraints=critical,CA:FALSE \
    -keyout key.pem -out cert.pem
'
