#!/bin/bash
# Host launcher, called after the disposable guest has passed isolation checks.
set -euo pipefail
[[ "$LIMA_HOME" == "$HOME/.runmybox-lima" && "$1" =~ ^(runmybox|auth\.test)$ ]]
guest=(limactl shell --workdir / review sudo -n)
"${guest[@]}" useradd --system --no-create-home --shell /usr/sbin/nologin runmybox
"${guest[@]}" install -d -o runmybox -m 700 /srv/desktop
service=("${guest[@]}" setpriv --reuid=runmybox --regid=runmybox --init-groups --no-new-privs)
COPYFILE_DISABLE=1 tar --no-xattrs -cf - ui/dist -C "$LIMA_HOME" "$1" |
  "${service[@]}" tar -xf - -C /srv/desktop

"${service[@]}" bash -ec '
  cd /srv/desktop
  test "$(id -u)" != 0
  test ! -r /srv/review/Home
  test ! -r "/srv/review/Field team"
  test ! -e /var/run/docker.sock
  test -z "$(ip route)"
  test -z "$(ip -6 route)"
  grep -Eq "^CapEff:[[:space:]]+0+$" /proc/self/status
  echo "Service checks passed: no effective capabilities, share access, Docker socket or network routes."
'
if [[ "$1" == auth.test ]]; then
  "${service[@]}" bash -ec 'cd /srv/desktop && RUNMYBOX_TEST_SITE=ui/dist ./auth.test -test.v'
  exit
fi

"${service[@]}" bash -ec '
  cd /srv/desktop
  umask 077
  openssl req -x509 -newkey ec -pkeyopt ec_paramgen_curve:prime256v1 -nodes -days 1 \
    -subj /CN=127.0.0.1 -addext subjectAltName=IP:127.0.0.1 -addext basicConstraints=critical,CA:FALSE \
    -keyout key.pem -out cert.pem
  openssl x509 -in cert.pem -noout -fingerprint -sha256
'
# SSH reaches the VM socket without bringing the virtual NIC back up.
ssh -F "$LIMA_HOME/review/ssh.config" -T -o ControlPath=none -o ExitOnForwardFailure=yes \
  -L 127.0.0.1:8443:127.0.0.1:8443 lima-review \
  'sudo -n setpriv --reuid=runmybox --regid=runmybox --init-groups --no-new-privs sh -ec "cd /srv/desktop && exec ./runmybox -review"'
