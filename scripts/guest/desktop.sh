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
if [[ "$2" == lan || "$2" == lan-check ]]; then
  bash scripts/guest/lan.sh "$2"
  exit
fi
if [[ "$2" != storage* ]]; then
  volume_size=16m
  if [[ "$1" == auth.test ]]; then volume_size=2m; fi
  service_uid=$("${guest[@]}" id -u runmybox)
  "${guest[@]}" install -d -m 700 /srv/desktop/transfer-volume
  "${guest[@]}" mount -t tmpfs -o "size=$volume_size,uid=$service_uid,mode=0700,nodev,nosuid,noexec" tmpfs /srv/desktop/transfer-volume
fi
if [[ "$1" == auth.test ]]; then
  "${guest[@]}" install -d -o runmybox -m 700 /srv/desktop/test-tmp /srv/desktop/bind-source /srv/desktop/transfer-bind
  "${guest[@]}" mount --bind /srv/desktop/bind-source /srv/desktop/transfer-bind
  "${service[@]}" bash -ec '
    cd /srv/desktop
    export TMPDIR=/srv/desktop/test-tmp RUNMYBOX_TEST_SITE=ui/dist
    export RUNMYBOX_TEST_TRANSFER_VOLUME=transfer-volume RUNMYBOX_TEST_BIND_VOLUME=transfer-bind
    ./auth.test -test.v
  '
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
if [[ "$2" == references || "$2" == references-check ]]; then
  "${guest[@]}" install -d -m 755 /run/runmybox
  "${guest[@]}" tee /run/runmybox/references.py < scripts/guest/references/run.py >/dev/null
  if [[ "$2" == references-check ]]; then
    "${guest[@]}" python3 -I -u /run/runmybox/references.py references-check
  else
    # Forward only web views over the VM socket. DNS and DHCP stay inside Debian.
    ssh -F "$LIMA_HOME/review/ssh.config" -T -o ControlPath=none -o ExitOnForwardFailure=yes \
      -L 127.0.0.1:8443:127.0.0.1:8443 -L 127.0.0.1:18038:127.0.0.1:18038 \
      -L 127.0.0.1:18096:192.0.2.2:8096 -L 127.0.0.1:18123:192.0.2.10:8123 \
      -L 127.0.0.1:18080:192.0.2.18:80 lima-review 'sudo -n python3 -I -u /run/runmybox/references.py references'
  fi
  exit
fi
command='sudo -n setpriv --reuid=runmybox --regid=runmybox --init-groups --no-new-privs sh -ec "cd /srv/desktop && exec ./runmybox -review -mounted-transfers"'
if [[ "$2" == accounts ]]; then
  command='sudo -n setpriv --reuid=runmybox --regid=runmybox --init-groups --no-new-privs sh -ec "cd /srv/desktop && exec ./runmybox -review -state accounts -initialize"'
fi
if [[ "$2" == smb || "$2" == smb-check ]]; then
  "${guest[@]}" useradd --system --no-create-home --shell /usr/sbin/nologin inboxviewer
  "${guest[@]}" install -d -m 755 /run/runmybox /run/samba /srv/exports
  COPYFILE_DISABLE=1 tar --no-xattrs -cf - -C scripts/guest smb.conf smb-review.py smb-check.py file_actions.py |
    "${guest[@]}" tar --no-same-owner -xf - -C /run/runmybox
  "${guest[@]}" chmod 644 /run/runmybox/{smb.conf,smb-review.py,smb-check.py,file_actions.py}
  "${guest[@]}" install -m 644 /srv/desktop/cert.pem /run/runmybox/cert.pem
  if [[ "$2" == smb-check ]]; then
    "${guest[@]}" python3 /run/runmybox/smb-review.py smb-check
    exit
  fi
  command='sudo -n python3 /run/runmybox/smb-review.py smb'
fi

if [[ "$2" == containers || "$2" == containers-check ]]; then
  "${guest[@]}" useradd --system --no-create-home --shell /usr/sbin/nologin -G docker boxhelper
  "${guest[@]}" install -d -m 755 /run/runmybox
  COPYFILE_DISABLE=1 tar --no-xattrs -cf - -C scripts/guest containers.py -C "$LIMA_HOME" container-helper sample |
    "${guest[@]}" tar --no-same-owner -xf - -C /run/runmybox
  "${guest[@]}" install -m 755 /run/runmybox/container-helper /usr/local/bin/container-helper
  "${guest[@]}" chmod 755 /run/runmybox/sample
  if [[ "$2" == containers-check ]]; then
    "${guest[@]}" python3 /run/runmybox/containers.py containers-check
    exit
  fi
  command='sudo -n python3 /run/runmybox/containers.py containers'
fi

if [[ "$2" == store || "$2" == store-check ]]; then
  "${guest[@]}" useradd --system --no-create-home --shell /usr/sbin/nologin -G docker boxhelper
  "${guest[@]}" install -d -m 755 /run/runmybox
  COPYFILE_DISABLE=1 tar --no-xattrs -cf - -C scripts/guest store.py -C "$LIMA_HOME" container-helper store-fixture sample |
    "${guest[@]}" tar --no-same-owner -xf - -C /run/runmybox
  "${guest[@]}" install -m 755 /run/runmybox/{container-helper,store-fixture} /usr/local/bin/
  "${guest[@]}" chmod 644 /run/runmybox/sample
  if [[ "$2" == store-check ]]; then
    "${guest[@]}" python3 -I -u /run/runmybox/store.py store-check
    exit
  fi
  command='sudo -n python3 -I -u /run/runmybox/store.py store'
fi

if [[ "$2" == versions || "$2" == versions-check ]]; then
  "${guest[@]}" groupadd -g 61001 journal
  "${guest[@]}" useradd --system --no-create-home --shell /usr/sbin/nologin -G docker,journal boxhelper
  "${guest[@]}" install -d -m 755 /run/runmybox
  COPYFILE_DISABLE=1 tar --no-xattrs -cf - -C scripts/guest versions.py -C "$LIMA_HOME" container-helper versions-fixture journal-{1,2,3,4,5} |
    "${guest[@]}" tar --no-same-owner -xf - -C /run/runmybox
  "${guest[@]}" install -m 755 /run/runmybox/{container-helper,versions-fixture} /usr/local/bin/
  "${guest[@]}" chmod 644 /run/runmybox/journal-{1,2,3,4,5}
  if [[ "$2" == versions-check ]]; then
    "${guest[@]}" python3 -I -u /run/runmybox/versions.py versions-check
    exit
  fi
  command='sudo -n python3 -I -u /run/runmybox/versions.py versions'
fi

if [[ "$2" == storage || "$2" == storage-check ]]; then
  "${guest[@]}" install -d -m 700 /run/runmybox
  COPYFILE_DISABLE=1 tar --no-xattrs -cf - -C scripts/guest storage.py storage_worker.py storage_desktop.py |
    "${guest[@]}" tar --no-same-owner -xf - -C /run/runmybox
  if [[ "$2" == storage-check ]]; then
    "${guest[@]}" python3 -I -u /run/runmybox/storage_desktop.py storage-check
    exit
  fi
  command='sudo -n python3 -I -u /run/runmybox/storage_desktop.py storage'
fi

# SSH reaches the VM socket without bringing the virtual NIC back up.
ssh -F "$LIMA_HOME/review/ssh.config" -T -o ControlPath=none -o ExitOnForwardFailure=yes \
  -L 127.0.0.1:8443:127.0.0.1:8443 lima-review "$command"
