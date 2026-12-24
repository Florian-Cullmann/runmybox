#!/bin/bash
# Guest only. Standard input contains the bundled lake image.
set -euo pipefail
trap 'echo "Fixture check failed at line $LINENO." >&2' ERR
test "$(hostname)" = lima-review
test "$(ip -o link show | cut -d: -f2)" = ' lo'
test -z "$(ip route)"
test -z "$(ip -6 route)"
echo 'Review network namespace: loopback only, no IPv4 or IPv6 routes.'

# Create a new tree once. Never clear or reuse an existing directory.
umask 022
mkdir /srv/review
cd /srv/review
groupadd field
useradd -M -U -G field -d /srv/review/Home -s /bin/bash robin
useradd -M -U -G field morgan
useradd -M -U alex
for person in morgan alex; do
  install -d -m 700 -o "$person" -g "$person" "/home/$person"
done
mkdir -m 700 Restricted
mkdir -p Home/{Documents,Photos,'Trip plans',Empty} 'Field team'/{Inbox,Transfers}
cat > Home/Photos/Lake.webp
printf 'Meet at the pier at nine.\n' > Home/Documents/Notes.txt
printf 'The trail is clear.\n' > 'Home/Documents/Field log.txt'
printf 'Blue hour on the lake.\n' > Home/Photos/Caption.txt
printf 'Follow the north shore.\n' > 'Home/Trip plans/Route.txt'
printf 'Item,Quantity\nCamera,1\nBattery,2\n' > 'Home/Packing list.csv'
printf 'Field trip materials.\n' > 'Home/Read me.txt'
printf 'Bring a paper map.\n' > 'Field team/Inbox/Notes.txt'
head -c 1048576 /dev/zero > 'Field team/Transfers/Sample.bin'

chown -R robin:robin Home
chmod -R u=rwX,go= Home
chown -R root:field 'Field team'
chmod -R u=rwX,g=rwX,o= 'Field team'
chmod g+s 'Field team' 'Field team'/*

for person in robin morgan alex; do
  runuser -u "$person" -- test ! -r Restricted
  runuser -u "$person" -- test ! -w Restricted
done
runuser -u robin -- test -w Home/Documents
runuser -u robin -- test ! -r /home/morgan
runuser -u robin -- test -w 'Field team/Inbox'
runuser -u morgan -- test -w /home/morgan
runuser -u morgan -- test ! -r Home
runuser -u alex -- test ! -r Home
runuser -u morgan -- test -w 'Field team/Inbox/Notes.txt'
runuser -u alex -- test ! -r 'Field team'
runuser -u alex -- test ! -w 'Field team'
echo 'Private, team and denied access checks passed.'

# Ignore inode numbers and timestamps, which change between fresh disks.
export LC_ALL=C
digest=$({
  find . -printf '%P %y %m %u %g\n' | sort
  find . -type f -print0 | sort -z | xargs -0 sha256sum
} | sha256sum | cut -d' ' -f1)
echo "Fixture SHA-256: $digest"
test "$digest" = f7840817a320b675a6ff1d9fd0a934bbe3b974f9b5e758726b9270545f79ee9e
