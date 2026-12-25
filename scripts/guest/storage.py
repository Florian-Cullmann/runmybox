"""One offline Debian review. No caller-supplied paths or devices."""

from concurrent.futures import ThreadPoolExecutor
import hashlib
import mmap
import os
from pathlib import Path
import re
import shutil
import stat
import subprocess
import sys
import tempfile
from threading import Event
from time import monotonic, sleep

MIB = 1024**2
SIZES = (512, 640, 1280, 896)
# Fixed payload in MiB and index of the member to lose.
CASES = {"default": (1024, 2), "--larger": (1152, 2), "--larger-loss-b": (1152, 1),
         "--loss-b-1144": (1144, 1), "--live-loss": (1024, 2)}
MD = Path("/dev/md39")
MD_SYS = Path("/sys/block/md39")


def require(ok, reason):
    if not ok:
        raise RuntimeError(reason)


def run(*args):
    result = subprocess.run(args, stdin=subprocess.DEVNULL, stdout=subprocess.PIPE,
                            text=True, check=True, timeout=120)
    return result.stdout.strip()


def preflight():
    require(sys.platform == "linux" and os.geteuid() == 0, "Use the storage guest launcher")
    require(os.uname().nodename == "lima-review" and os.uname().machine == "aarch64"
            and Path("/etc/debian_version").read_text().startswith("13."), "Unexpected guest")
    require(all(os.readlink(f"/proc/self/ns/{ns}") != os.readlink(f"/proc/1/ns/{ns}")
                for ns in ("net", "mnt")), "Private namespaces required")
    require(not run("ip", "route") and not run("ip", "-6", "route")
            and not run("ip", "-o", "link", "show", "up"), "Unexpected network")
    require(run("lsblk", "-dnro", "NAME,RO") == "vda 0\nvdb 1"
            and sorted(run("findmnt", "--real", "-rn", "-o", "TARGET,SOURCE,FSTYPE").splitlines())
            == ["/ /dev/vda1 ext4", "/boot/efi /dev/vda15 vfat", "/mnt/lima-cidata /dev/vdb iso9660"]
            and not run("losetup", "-l", "-n") and not MD.exists() and not MD_SYS.exists(),
            "Unexpected devices or mounts")
    require(run("findmnt", "-rn", "-o", "TARGET,SOURCE", "-T", "/var/tmp") == "/ /dev/vda1"
            and shutil.disk_usage("/var/tmp").free >= 12 * 1024**3, "Insufficient guest space")
    print("Preflight passed", os.uname().release, run("cat", "/etc/debian_version"))


class Disk:
    """Identify a newly allocated file and verify its exact loop binding before use."""

    def __init__(self, directory, index, mib):
        self.file = directory / f"disk-{index}"
        self.size = mib * MIB
        with self.file.open("xb") as stream:
            os.posix_fallocate(stream.fileno(), 0, self.size)
            self.inode = os.fstat(stream.fileno()).st_ino
        self.dev = Path(run("losetup", "--find", "--show", "--nooverlap", self.file))
        self.sys = Path("/sys/block") / self.dev.name
        self.check(unused=True)

    def check(self, unused=False):
        info = self.file.lstat()
        require(stat.S_ISREG(info.st_mode) and info.st_ino == self.inode
                and info.st_size == self.size and info.st_nlink == 1, "Changed backing file")
        require(re.fullmatch(r"/dev/loop[0-9]+", str(self.dev)), "Expected a loop device")
        device = self.dev.lstat()
        require(stat.S_ISBLK(device.st_mode) and os.major(device.st_rdev) == 7
                and (self.sys / "dev").read_text().strip() == f"7:{os.minor(device.st_rdev)}"
                and (self.sys / "loop/backing_file").read_text().strip() == str(self.file)
                and int((self.sys / "size").read_text()) * 512 == self.size,
                "Unexpected loop binding")
        if unused:
            require(not any((self.sys / "holders").iterdir())
                    and not run("lsblk", "-nro", "MOUNTPOINTS", self.dev), "Disk in use")
        return self.dev

    def writes(self):
        return int((self.sys / "stat").read_text().split()[6]) * 512

    def detach(self):
        run("losetup", "--detach", self.check(unused=True))
        run("udevadm", "settle", "--timeout=10")
        require(not (self.sys / "loop/backing_file").exists(), "Loop still attached")


class FaultMember:
    """Expose just one generated loop through a switchable device-mapper target."""

    name = "runmybox-storage-c"

    def __init__(self, disk):
        self.loop = disk
        self.file, self.size = disk.file, disk.size
        disk.check(unused=True)
        require(not list(Path("/sys/block").glob("dm-*")), "Unexpected existing mapping")
        self.table = f"0 {self.size // 512} linear {(disk.sys / 'dev').read_text().strip()} 0"
        run("dmsetup", "create", self.name, "--table", self.table)
        holder, = (disk.sys / "holders").iterdir()
        self.sys = Path("/sys/block") / holder.name
        self.dev = Path("/dev") / holder.name
        self.check(unused=True)

    def check(self, unused=False):
        self.loop.check()
        node = self.dev.lstat()
        require(re.fullmatch(r"dm-[0-9]+", self.dev.name) and stat.S_ISBLK(node.st_mode)
                and (self.sys / "dev").read_text().strip()
                == f"{os.major(node.st_rdev)}:{os.minor(node.st_rdev)}"
                and (self.sys / "dm/name").read_text().strip() == self.name
                and run("dmsetup", "table", self.name) == self.table, "Changed mapping")
        if unused:
            require(not any((self.sys / "holders").iterdir())
                    and not run("lsblk", "-nro", "MOUNTPOINTS", self.dev), "Mapping in use")
        return self.dev

    def writes(self):
        return self.loop.writes()

    def fail(self):
        self.check()
        start = monotonic()
        run("dmsetup", "wipe_table", "--noflush", "--nolockfs", self.name)
        end = monotonic()
        self.table = f"0 {self.size // 512} error"
        self.check()
        return start, end

    def detach(self):
        self.check(unused=True)
        run("dmsetup", "remove", self.name)
        require(not self.sys.exists(), "Mapping still active")
        self.loop.detach()


def mount(device, target, degraded=False):
    options = "nodev,noexec,nosuid" + (",degraded" if degraded else "")
    run("mount", "-o", options, device, target)
    require(target.is_mount(), "Expected mounted test pool")


class Mirror:
    """Btrfs RAID1 for both file contents and metadata."""

    def create(self, pool, disks):
        devices = [d.check(unused=True) for d in disks]
        run("mkfs.btrfs", "-q", "-K", "-d", "raid1", "-m", "raid1", *devices)
        self.sys = Path("/sys/fs/btrfs") / run("blkid", "-s", "UUID", "-o", "value", devices[0])
        mount(devices[0], pool)

    def check(self, pool, disks, missing=0):
        devices = {d.check().name for d in disks}
        require({d.name for d in (self.sys / "devices").iterdir()} == devices,
                "Unexpected Btrfs members")
        infos = list((self.sys / "devinfo").iterdir())
        require(len(infos) == len(disks) + missing
                and sum(int((i / "missing").read_text()) for i in infos) == missing,
                "Unexpected number of missing members")
        groups = run("btrfs", "filesystem", "df", "-b", pool).splitlines()
        require({line.split(":")[0] for line in groups if not line.startswith("GlobalReserve")}
                == {"Data, RAID1", "Metadata, RAID1", "System, RAID1"}, "Unexpected profile")

    def allocated(self):
        return sum(int((self.sys / "allocation" / kind / "disk_total").read_text())
                   for kind in ("data", "metadata", "system"))

    def grow(self, pool, disks, extra):
        run("btrfs", "device", "add", "-K", extra.check(unused=True), pool)

    def stop(self, pool, disks, failed=None):
        if failed:
            stats = (self.sys / "devinfo/3/error_stats").read_text()
            print("Btrfs member C", stats.strip())
            require(re.search(r"write_errs\s+[1-9]", stats), "No Btrfs write error on C")
        run("umount", pool)
        run("btrfs", "device", "scan", "--forget", *(d.check() for d in disks))

    def start(self, pool, disks, degraded=False):
        devices = [d.check(unused=True) for d in disks]
        run("btrfs", "device", "scan", *devices)
        mount(devices[0], pool, degraded)

    def replace(self, pool, spare):
        missing, = (i.name for i in (self.sys / "devinfo").iterdir()
                    if int((i / "missing").read_text()))
        run("btrfs", "replace", "start", "-B", missing, spare.check(unused=True), pool)


class Parity:
    """Linux MD RAID5 with ext4. Restrict every assembly to our explicit members."""

    def valid_node(self):
        return MD.is_block_device() and not MD.is_symlink() and MD.stat().st_rdev == os.makedev(9, 39)

    def ready(self, disks, missing=0):
        expected = {d.check().name for d in disks}
        deadline = monotonic() + 100
        while monotonic() < deadline:
            md = MD_SYS / "md"
            require(self.valid_node()
                    and (md / "level").read_text().strip() == "raid5"
                    and {d.name for d in (MD_SYS / "slaves").iterdir()} == expected,
                    "Unexpected MD array")
            if ((md / "raid_disks").read_text().strip() == str(len(disks) + missing)
                    and int((md / "degraded").read_text()) == missing
                    and (md / "sync_action").read_text().strip() == "idle"
                    and (md / "reshape_position").read_text().strip() == "none"):
                return
            sleep(0.05)
        raise TimeoutError("MD array did not reach expected state")

    def create(self, pool, disks):
        require(not os.path.lexists(MD) and not MD_SYS.exists(), "MD already exists")
        run("mdadm", "--create", MD, "--metadata=1.2", "--level=5", "--raid-devices=3",
            "--chunk=64", "--run", *(d.check(unused=True) for d in disks))
        self.ready(disks)
        run("mkfs.ext4", "-q", "-m", "0", "-E", "nodiscard,lazy_itable_init=0,lazy_journal_init=0", MD)
        mount(MD, pool)

    def check(self, pool, disks, missing=0):
        self.ready(disks, missing)
        require(run("findmnt", "-rn", "-o", "SOURCE,FSTYPE", "-M", pool) == f"{MD} ext4",
                "Unexpected MD mount")

    def grow(self, pool, disks, extra, phase=None):
        def offsets():
            return [int((MD_SYS / "md" / f"dev-{d.dev.name}" / "offset").read_text()) // 2
                    for d in disks + [extra]]

        run("mdadm", "--manage", MD, "--add", extra.check(unused=True))
        prior = offsets()
        if phase:
            phase("reshaping")
        run("mdadm", "--grow", MD, "--raid-devices=4")
        self.ready(disks + [extra])
        print("MD data offsets in KiB", prior, offsets())
        if phase:
            phase("resizing")
        run("resize2fs", MD)

    def stop(self, pool, disks, failed=None):
        run("umount", pool)
        if failed:
            require(self.valid_node() and (MD_SYS / "md/degraded").read_text().strip() == "1"
                    and "faulty" in (MD_SYS / "md" / f"dev-{failed.dev.name}" / "state").read_text(),
                    "MD did not mark C faulty")
            run("mdadm", "--manage", MD, "--remove", failed.check())
            self.ready([d for d in disks if d != failed], missing=1)
            print("MD member C faulty, remaining members verified")
        else:
            self.ready(disks)
        run("mdadm", "--stop", MD)
        run("udevadm", "settle", "--timeout=10")
        # Kernel removal can still be in progress when mdadm returns.
        deadline = monotonic() + 5
        while MD_SYS.exists() and monotonic() < deadline:
            sleep(0.05)
        require(not MD_SYS.exists(), "MD still active")

    def start(self, pool, disks, degraded=False):
        # A device node may outlive the array. Never assemble over an active array.
        require(not MD_SYS.exists() and (not os.path.lexists(MD) or self.valid_node()),
                "Unexpected MD device")
        run("mdadm", "--assemble", "--run", MD, *(d.check(unused=True) for d in disks))
        self.ready(disks, int(degraded))
        mount(MD, pool)

    def replace(self, pool, spare):
        run("mdadm", "--manage", MD, "--add", spare.check(unused=True))


def write(pool, hashes, name, markers, mib=8):
    data = hashlib.shake_128(name.encode()).digest(mib * MIB)
    markers.update(data[i:i + 16] for i in range(0, len(data), 4096))
    begin = monotonic()
    with (pool / name).open("xb") as stream:
        # Keep the allocation unit of the workload the same for the last file.
        for offset in range(0, len(data), 8 * MIB):
            stream.write(data[offset:offset + 8 * MIB])
            stream.flush()
            os.fsync(stream.fileno())
    hashes[name] = hashlib.sha256(data).hexdigest()
    return begin


def matching_blocks(file, markers):
    # Compare 16-byte fingerprints at every 4 KiB boundary in the raw files.
    # No compression or encryption. This may also find stale copies.
    with file.open("rb") as stream, mmap.mmap(stream.fileno(), 0, access=mmap.ACCESS_READ) as data:
        return {(i, tag) for i in range(0, len(data), 4096)
                if (tag := data[i:i + 16]) in markers}


def placement(disks, markers):
    positions = []
    seen = set()
    for disk in disks:
        disk.check()
        found = matching_blocks(disk.file, markers)
        seen.update(tag for _, tag in found)
        positions.append(found)
    require(seen == markers, "Unaccounted payload blocks")
    print("MiB of matching blocks by member", [len(p) / 256 for p in positions])
    return positions


def verify(pool, hashes):
    actual = {}
    for path in sorted(pool.iterdir()):
        if path.name != "lost+found":
            with path.open("rb") as stream:
                os.posix_fadvise(stream.fileno(), 0, 0, os.POSIX_FADV_DONTNEED)
                actual[path.name] = hashlib.file_digest(stream, "sha256").hexdigest()
    require(actual == hashes, "File set or contents changed")
    manifest = "".join(f"{digest}  {name}\n" for name, digest in actual.items())
    print(len(actual), "files verified", hashlib.sha256(manifest.encode()).hexdigest())


def available(pool):
    usage = os.statvfs(pool)
    return usage.f_bavail * usage.f_frsize


def measure_growth(design, pool, disks, extra, hashes, markers):
    run("sync", "-f", pool)
    before = available(pool)
    members = disks + [extra]
    original = placement(members, markers)
    writes = [d.writes() for d in members]
    print("available before", before / MIB)
    samples = []
    done = Event()

    def probe():
        while True:
            with (pool / "probe").open("r+b") as stream:
                require(stream.read() == b"x", "Bad probe read")
                stream.seek(0)
                stream.write(b"x")
                stream.flush()
                os.fsync(stream.fileno())
            samples.append((monotonic(), available(pool), design.allocated() if isinstance(design, Mirror) else 0))
            if done.wait(0.005):
                break

    with ThreadPoolExecutor(max_workers=1) as executor:
        start = monotonic()
        monitor = executor.submit(probe)
        try:
            design.grow(pool, disks, extra)
            design.check(pool, members)
            run("sync", "-f", pool)
        finally:
            done.set()
        monitor.result()
    end = monotonic()
    after = available(pool)
    times = [start] + [s[0] for s in samples] + [end]
    print(f"growth {end - start:.3f}s, {len(samples)} probes, max gap",
          round(max(b - a for a, b in zip(times, times[1:])) * 1000, 1), "ms")
    print("MiB written by member", [(d.writes() - old) / MIB for d, old in zip(members, writes)])
    print("minimum and final available", min(s[1] for s in samples) / MIB, after / MIB)
    if isinstance(design, Mirror):
        print("allocated first peak end", samples[0][2] / MIB, max(s[2] for s in samples) / MIB,
              design.allocated() / MIB)
    require(after > before and len(samples) >= 1, "Growth unverified")
    verify(pool, hashes)
    current = placement(members, markers)
    print("MiB no longer in the same position", [len(a - b) / 256 for a, b in zip(original, current)])


def live_loss(pool, hashes, victim):
    """Bracket the fault with file and directory fsyncs, retaining evidence in memory."""
    intervals = []
    directory = os.open(pool, os.O_DIRECTORY)

    def record(index):
        markers = set()
        begin = write(pool, hashes, f"live-{index}", markers, mib=1)
        os.fsync(directory)
        intervals.append((begin, monotonic(), markers))

    try:
        record(0)
        with ThreadPoolExecutor(max_workers=1) as executor:
            fault = executor.submit(victim.fail)
            for i in range(1, 15):
                record(i)
            start, end = fault.result()
        record(15)
    finally:
        os.close(directory)
    before = [(ack, markers) for _, ack, markers in intervals if ack < start]
    after = sum(begin > end for begin, _, _ in intervals)
    overlap = len(intervals) - len(before) - after
    print("live writes before / overlapping / after switch", len(before), overlap, after)
    require(before and overlap and after, "Writes did not straddle the live fault")
    last_ack, markers = before[-1]
    print(f"last prior acknowledgement to switch {(start - last_ack) * 1000:.2f} ms,"
          f" switch window {(end - start) * 1000:.2f} ms")
    return start, markers


def compare(design, payload, member, live):
    print(type(design).__name__, payload, "MiB")
    root = Path(tempfile.mkdtemp(dir="/var/tmp"))
    pool = root / "pool"
    pool.mkdir()
    disks = [Disk(root, i, size) for i, size in enumerate(SIZES[:3])]
    if live:
        disks[member] = FaultMember(disks[member])
    design.create(pool, disks)
    design.check(pool, disks)
    print("empty available MiB", available(pool) / MIB)
    (pool / "probe").write_bytes(b"x")
    hashes = {"probe": hashlib.sha256(b"x").hexdigest()}
    seed = set()
    for i in range(96):
        write(pool, hashes, f"seed-{i}", seed)
    verify(pool, hashes)

    extra = Disk(root, 3, SIZES[3])
    design.check(pool, disks)
    measure_growth(design, pool, disks, extra, hashes, seed)
    disks.append(extra)
    new = set()
    writes = [d.writes() for d in disks]
    for i in range((payload - 768 - 64) // 8):
        write(pool, hashes, f"added-{i}", new)
    spare = Disk(root, 4, max(SIZES))
    recent = set()
    write(pool, hashes, "recent", recent, mib=64)
    directory = os.open(pool, os.O_DIRECTORY)
    os.fsync(directory)
    os.close(directory)
    ack = monotonic()
    run("sync", "-f", pool)
    print("new MiB written by member", [(d.writes() - old) / MIB for d, old in zip(disks, writes)])
    print("final available", available(pool) / MIB)
    positions = placement(disks, new | recent)
    counts = [sum(tag in recent for _, tag in p) for p in positions]
    print("recent 4 KiB blocks by member", counts)
    if isinstance(design, Mirror):
        print(run("btrfs", "device", "usage", "-b", pool))
        print(run("btrfs", "filesystem", "df", "-b", pool))
    require(counts[member] > 0, "Victim must hold recent data")
    victim = disks[member]
    survivors = [d for d in disks if d != victim]
    print("recent SHA-256", hashes["recent"], "member MiB", victim.size / MIB)
    design.check(pool, disks)
    spare.check(unused=True)
    if live:
        start, last_markers = live_loss(pool, hashes, victim)
        design.stop(pool, disks, failed=victim)
    else:
        sleep(max(0, ack + 2 - monotonic()))
        start = monotonic()
        design.stop(pool, disks)
    victim.detach()
    if not live:
        print(f"loss {monotonic() - ack:.3f}s after file and directory fsync")
    design.start(pool, survivors, degraded=True)
    design.check(pool, survivors, missing=1)
    verify(pool, hashes)
    degraded = monotonic()
    print(f"degraded verified {degraded - start:.3f}s, available {available(pool) / MIB} MiB")
    try:
        design.replace(pool, spare)
    except subprocess.CalledProcessError:
        print(f"Replacement failed at {monotonic() - start:.3f}s. Rechecking reads only.")
        verify(pool, hashes)
        raise
    restored = survivors + [spare]
    design.check(pool, restored)
    rebuilt = monotonic()
    print(f"rebuilt {rebuilt - start:.3f}s")
    design.stop(pool, restored)
    design.start(pool, restored)
    design.check(pool, restored)
    verify(pool, hashes)
    with (pool / "probe").open("wb") as stream:
        stream.write(b"y")
        stream.flush()
        os.fsync(stream.fileno())
    require((pool / "probe").read_bytes() == b"y", "Write after remount failed")
    print(f"read/write verified after remount {monotonic() - start:.3f}s")
    design.stop(pool, restored)
    for disk in restored:
        disk.detach()
    if live:
        # Inspect the failed backing file only after independent recovery is complete.
        found = {tag for _, tag in matching_blocks(victim.file, last_markers)}
        print("last pre-fault write: distinct 4 KiB markers on C", len(found), "/", len(last_markers))
        require(found, "No evidence of the last pre-fault write on C")


if __name__ == "__main__":
    require(len(sys.argv) == 2 and sys.argv[0] == "-" and sys.argv[1] in CASES,
            "Use the storage guest launcher")
    preflight()
    run("modprobe", "raid456")
    run("modprobe", "btrfs")
    live = sys.argv[1] == "--live-loss"
    if live:
        run("modprobe", "dm_mod")
        print(run("dmsetup", "version"))
    compare(Parity(), *CASES[sys.argv[1]], live)
    compare(Mirror(), *CASES[sys.argv[1]], live)
    require(not run("losetup", "-l", "-n") and not MD_SYS.exists(), "Devices left active")
    print("Both comparisons passed")
