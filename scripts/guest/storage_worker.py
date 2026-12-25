"""One disposable RAID5 expansion. The only possible targets are freshly allocated loops."""
import grp
import json
import os
from pathlib import Path
import pwd
import re
import secrets
import socket
import sys
import tempfile
from threading import Lock, Thread
from time import monotonic, sleep, time

if __name__ == "__main__":
    sys.path.insert(0, "/run/runmybox")
from storage import MD, MD_SYS, MIB, SIZES, Disk, Parity, preflight, require, run, verify, write

md = MD_SYS / "md"


def field(name):
    return (md / name).read_text().strip()


def health():
    if int(field("degraded")):
        return "reduced"
    if field("sync_action") != "idle" or field("reshape_position") != "none":
        return "busy"
    return "healthy"


def access(pool):
    for user, shared, private in (("robin", True, True), ("morgan", True, False),
                                   ("alex", False, False), ("runmybox", False, False)):
        for name, allowed in (("seed-0", shared), ("seed-1", private)):
            for flag, grant in (("-r", allowed), ("-w", user == "robin")):
                run("setpriv", "--reuid=" + user, "--regid=" + user, "--init-groups",
                    "--no-new-privs", "test", *([] if grant else ["!"]), flag, pool / name)
    print("Owner, group, outsider and desktop read/write boundaries verified.")


class Pool:
    def __init__(self):
        self.lock = Lock()
        self.pending = {}
        self.job = None
        self.phase = "ready"
        self.duration = 0
        self.array = Parity()
        root = Path(tempfile.mkdtemp(dir="/var/tmp"))
        root.chmod(0o711)  # Traverse for the access probes. Backing files remain root-only.
        self.pool = root / "pool"
        self.pool.mkdir()
        self.members = [Disk(root, i, size) for i, size in enumerate(SIZES[:3])]
        self.array.create(self.pool, self.members)
        self.pool.chmod(0o755)
        self.hashes = {}
        for i in range(96):
            write(self.pool, self.hashes, f"seed-{i}", set())
        for name, mode in (("seed-0", 0o640), ("seed-1", 0o600)):
            os.chown(self.pool / name, pwd.getpwnam("robin").pw_uid, grp.getgrnam("field").gr_gid)
            (self.pool / name).chmod(mode)
        self.metadata = self.attributes()
        self.check_files()
        run("sync", "-f", self.pool)
        self.measure()
        self.projected = self.capacity * 3 // 2
        # The second candidate fits the component but leaves no room for its data offset.
        self.drives = {letter + "-" + secrets.token_hex(3).upper(): disk for letter, disk in
                       zip("ABCDE", self.members + [Disk(root, 3, SIZES[3]), Disk(root, 4, self.component // MIB)])}
        # sync(2) flushes ext4, but MD may still update its own member metadata.
        # Take the immutable review baseline only after the array becomes clean.
        start = monotonic()
        initial = tuple(d.writes() for d in self.drives.values())
        while field("array_state") != "clean":
            require(monotonic() - start < 15, "Test array did not become clean")
            sleep(0.05)
        self.baseline = self.snapshot()
        print("MD clean after ms", round((monotonic() - start) * 1000),
              "setup write delta", [end - begin for begin, end in zip(initial, self.baseline[-1])])

    def attributes(self):
        attributes = {}
        for name in self.hashes:
            info = (self.pool / name).lstat()
            attributes[name] = (info.st_uid, info.st_gid, info.st_mode, info.st_size)
        return attributes

    def check_files(self):
        verify(self.pool, self.hashes)
        require(self.attributes() == self.metadata, "File attributes changed")
        access(self.pool)

    def geometry(self):
        component = int((MD_SYS / "size").read_text()) * 512 // (len(self.members) - 1)
        offsets = {int(field(f"dev-{d.dev.name}/offset")) * 512 for d in self.members}
        require(len(offsets) == 1, "Inconsistent data offsets")
        return component, offsets.pop()

    def measure(self):
        self.array.check(self.pool, self.members)
        self.component, self.offset = self.geometry()
        usage = os.statvfs(self.pool)
        self.capacity = usage.f_blocks * usage.f_frsize
        self.available = usage.f_bavail * usage.f_frsize
        print("Capacity, available, component and offset (bytes)", self.capacity, self.available,
              self.component, self.offset)

    def snapshot(self):
        require(health() == "healthy" and self.array.valid_node() and field("level") == "raid5"
                and int(field("raid_disks")) == len(self.members)
                and {p.name for p in (MD_SYS / "slaves").iterdir()} == {d.check().name for d in self.members}
                and run("findmnt", "-rn", "-o", "SOURCE,FSTYPE", "-M", self.pool) == f"{MD} ext4",
                "Changed pool")
        uuid = run("blkid", "-s", "UUID", "-o", "value", MD)
        array_id = re.search(r"^MD_UUID=(.+)$", run("mdadm", "--detail", "--export", MD), re.M)
        require(array_id and uuid and self.attributes() == self.metadata, "Changed filesystem")
        return (array_id[1], uuid, self.geometry(), tuple(d.writes() for d in self.drives.values()))

    def role(self, disk):
        if disk in self.members:
            return "member"
        return "candidate" if disk.size >= self.component + self.offset else "small"

    def view(self):
        view = dict(phase=self.phase, health=health(), capacity=self.capacity, available=self.available,
                    projected=self.projected, component=self.component, offset=self.offset,
                    payload=sum(values[3] for values in self.metadata.values()),
                    drives=[dict(id=label, bytes=d.size, role=self.role(d)) for label, d in self.drives.items()])
        if self.phase == "reshaping":
            match = re.fullmatch(r"(\d+)\s*/\s*(\d+)", field("sync_completed"))
            if match and int(match[2]):
                view["progress"] = min(100, 100 * int(match[1]) // int(match[2]))
        if self.phase == "done":
            view.update(verified=len(self.hashes), durationMs=self.duration)
        if self.phase == "failed" and view["health"] != "reduced":
            view["health"] = "unknown"
        return view

    def change(self, phase):
        with self.lock:
            self.phase = phase

    def expand(self, disk):
        start = monotonic()
        try:
            self.array.grow(self.pool, self.members, disk, self.change)
            with self.lock:
                self.members.append(disk)
                self.phase = "checking"
            self.check_files()
            with self.lock:
                before = self.capacity
                self.measure()
                require(self.capacity > before, "No growth")
                self.duration = round(1000 * (monotonic() - start))
                self.phase = "done"
                print("Verified expansion in ms", self.duration)
        except Exception as error:
            print("Expansion stopped", type(error).__name__, file=sys.stderr)
            self.change("failed")

    def request(self, req):
        action, data = req["action"], req["input"]
        session, target = req["session"], data["target"]
        if (req["actor"] != "robin" or not re.fullmatch("[a-f0-9]{64}", session)
                or req["expires"] <= time() or req["policy"] < 1):
            return dict(code="ACCESS_DENIED")
        if action == "status":
            return dict(view=self.view())
        binding = (req["actor"], session, req["policy"], target)
        if action in ("cancel", "confirm"):
            review = self.pending.pop(session, None)
            if (not review or review[0] != binding or monotonic() >= review[1]
                    or not secrets.compare_digest(review[2], data["token"])):
                return dict(code="REVIEW_EXPIRED")
        elif action != "review":
            return dict(code="ACCESS_DENIED")
        disk = self.drives.get(target)
        if (self.phase != "ready" or not disk or disk in self.members or health() != "healthy"
                or self.snapshot() != self.baseline or disk.writes()
                or run("wipefs", "--no-act", "--noheadings", "--output", "TYPE", disk.check(unused=True))):
            return dict(code="STORAGE_CHANGED")
        if self.role(disk) == "small":
            return dict(code="INSUFFICIENT_WORKSPACE")
        if action == "review":
            self.pending = {key: value for key, value in self.pending.items() if value[1] > monotonic()}
            token = secrets.token_urlsafe(24)
            self.pending[session] = (binding, monotonic() + 120, token)
            return dict(view=self.view(), token=token)
        if action == "cancel":
            print("Cancelled. All five write counters unchanged.")
            return dict(view=self.view())
        if data.get("acknowledge") is not True or req["expires"] <= time():
            return dict(code="ACCESS_DENIED")
        if monotonic() >= review[1]:
            return dict(code="REVIEW_EXPIRED")
        self.pending.clear()
        self.phase = "adding"
        self.job = Thread(target=self.expand, args=(disk,))
        self.job.start()
        return dict(view=self.view())

    def close(self):
        if self.job:
            self.job.join()
        if self.phase in ("ready", "done"):
            self.array.stop(self.pool, self.members)
            for disk in self.drives.values():
                disk.detach()


if __name__ == "__main__":
    os.umask(0o077)
    preflight()
    run("modprobe", "raid456")
    with socket.socket(fileno=int(sys.argv[1])) as channel, channel.makefile("rb") as stream:
        pool = Pool()
        channel.sendall(b"READY\n")
        while line := stream.readline(2049):
            if len(line) > 2048 or not line.endswith(b"\n"):
                break
            try:
                with pool.lock:
                    result = pool.request(json.loads(line))
            except Exception as error:
                print("Storage request stopped", type(error).__name__, file=sys.stderr)
                result = dict(code="STORAGE_UNAVAILABLE")
            channel.sendall(json.dumps(result).encode() + b"\n")
        pool.close()
