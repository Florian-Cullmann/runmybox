"""One fixed fault per disposable, isolated Debian guest."""
from concurrent.futures import ThreadPoolExecutor
import hashlib
import os
from pathlib import Path
import stat
import subprocess
import sys
from threading import Event, Lock
from time import monotonic

if __name__ == "__main__":
    sys.path.insert(0, "/opt/fault")
from storage import (MD_SYS, MIB, SIZES, Disk, FaultMember, Parity, available,
                     live_loss, matching_blocks, mount, preflight, require, run, write)

ROOT = Path("/var/tmp/fault-recovery")
USER = 43043
CASES = ("before", "expanded", "full", "versions", "backup")


def check_data(pool, expected):
    """Count all damaged acknowledgements, including missing files, before failing."""
    names = {p.name for p in pool.iterdir()} - {"lost+found"}
    missing = expected.keys() - names
    extra = names - expected.keys()
    corrupt, metadata = [], []
    for name in sorted(names & expected.keys()):
        path = pool / name
        info = path.lstat()
        if (info.st_uid, info.st_gid, info.st_mode) != (0, 0, stat.S_IFREG | 0o640):
            metadata.append(name)
        if not stat.S_ISREG(info.st_mode):
            corrupt.append(name)
            continue
        with path.open("rb") as stream:
            os.posix_fadvise(stream.fileno(), 0, 0, os.POSIX_FADV_DONTNEED)
            if hashlib.file_digest(stream, "sha256").hexdigest() != expected[name]:
                corrupt.append(name)
    manifest = "".join(f"{expected[name]}  {name}\n" for name in sorted(expected))
    print(f"{len(expected)} files including probe, missing={len(missing)} changed={len(corrupt)} "
          f"metadata={len(metadata)} extra={len(extra)} manifest={hashlib.sha256(manifest.encode()).hexdigest()}")
    require(not (missing or extra or corrupt or metadata), "File set, contents or owner/mode mismatch")


def drive_loss(expand):
    run("modprobe", "raid456")
    run("modprobe", "dm_mod")
    pool = ROOT / "pool"
    pool.mkdir()
    array = Parity()
    disks = [Disk(ROOT, i, size) for i, size in enumerate(SIZES[:3])]
    victim = disks[2] = FaultMember(disks[2])
    array.create(pool, disks)
    array.check(pool, disks)
    empty = available(pool)
    os.umask(0o027)
    probe = pool / "probe"
    probe.write_bytes(b"x")
    hashes = {"probe": hashlib.sha256(b"x").hexdigest()}
    for index in range(116):
        write(pool, hashes, f"seed-{index}", set())
    run("sync", "-f", pool)
    before = available(pool)
    print(f"Seed 928 MiB, empty={empty / MIB:.2f} free={before / MIB:.2f} MiB")
    require(24 * MIB <= before <= empty // 20, "Expected near-full array with room for live writes")
    check_data(pool, hashes)
    if expand:
        extra = Disk(ROOT, 3, SIZES[3])
        array.check(pool, disks)
        began = monotonic()
        array.grow(pool, disks, extra)
        disks.append(extra)
        array.check(pool, disks)
        print(f"Growth {monotonic() - began:.3f}s, free={available(pool) / MIB:.2f} MiB")
        require(available(pool) > before, "No new usable space")
        check_data(pool, hashes)

    spare = Disk(ROOT, 4, max(SIZES))
    spare.check(unused=True)
    array.check(pool, disks)
    survivors = [d for d in disks if d != victim]
    restored = survivors + [spare]
    gate, done = Lock(), Event()
    samples = []

    def sample():
        # Never create a file at a bare mountpoint. Re-open on every probe.
        with probe.open("r+b", buffering=0) as stream:
            require(stream.read() == b"x", "Probe data changed")
            stream.seek(0)
            require(stream.write(b"x") == 1, "Short probe write")
            os.fsync(stream.fileno())
        samples.append(monotonic())

    def poll():
        while not done.wait(0.005):
            with gate:
                sample()

    def restart(old, new, failed=None):
        # Exclude open handles during intentional outages and count the entire gap.
        with gate:
            sample()
            last = samples[-1]
            array.stop(pool, old, failed=failed)
            if failed:
                failed.detach()
            array.start(pool, new, degraded=bool(failed))
            sample()
            return samples[-1] - last, samples[-1] - start

    with ThreadPoolExecutor(max_workers=1) as executor:
        sample()
        reader = executor.submit(poll)
        try:
            # The blank replacement is already available at fault injection.
            start, markers = live_loss(pool, hashes, victim)
            first_gap, first_probe = restart(disks, survivors, victim)
            print(f"Degraded probe {first_probe:.3f}s, restart gap {first_gap:.3f}s")
            array.check(pool, survivors, missing=1)
            check_data(pool, hashes)
            print(f"All degraded reads verified {monotonic() - start:.3f}s")
            array.replace(pool, spare)
            array.check(pool, restored)
            print(f"Protection restored {monotonic() - start:.3f}s")
            last_gap, last_probe = restart(restored, restored)
            print(f"Rebuilt probe {last_probe:.3f}s, restart gap {last_gap:.3f}s")
            array.check(pool, restored)
            check_data(pool, hashes)
        finally:
            done.set()
            reader.result()
    sample()
    recovered = samples[-1] - start
    largest = max(b - a for a, b in zip(samples, samples[1:]))
    print(f"Verified read/write {recovered:.3f}s, {len(samples)} probes, largest gap {largest:.3f}s")
    require(recovered <= 48 * 3600, "Missed replacement deadline")
    array.stop(pool, restored)
    for disk in restored:
        disk.detach()
    found = {tag for _, tag in matching_blocks(victim.file, markers)}
    print(f"Last pre-fault write on failed member: {len(found)}/{len(markers)} distinct markers")
    require(found, "No evidence of the last pre-fault write on C")


def volume(name, target):
    """Create just one 32 MiB filesystem. Refuse occupied or redirected paths."""
    require(target.is_relative_to(ROOT) and target.resolve() == target
            and target.is_dir() and not target.is_mount() and not any(target.iterdir()),
            "Expected an empty private mountpoint")
    disk = Disk(ROOT, name, 32)
    run("mkfs.ext4", "-q", "-m", "0", "-E", "nodiscard", disk.check(unused=True))
    mount(disk.check(unused=True), target)
    check_volume(disk, target)
    (target / "lost+found").rmdir()
    target.chmod(0o700)
    os.chown(target, USER, USER)
    return disk


def check_volume(disk, target):
    fs = os.statvfs(target)
    require(run("findmnt", "-rn", "-o", "SOURCE,FSTYPE", "-M", target) == f"{disk.check()} ext4"
            and disk.size == 32 * MIB and fs.f_blocks * fs.f_frsize <= disk.size,
            "Unexpected mount or size")


def unplug(disk, target):
    check_volume(disk, target)
    run("umount", target)
    disk.detach()


def test_command(phase, test, *settings):
    return ["setpriv", f"--reuid={USER}", f"--regid={USER}", "--clear-groups", "--no-new-privs",
            "env", "-i", f"RUNMYBOX_FAULT_TEST={phase}", *settings, "/opt/fault/fault.test",
            "-test.v", "-test.timeout=1m", f"-test.run=^{test}$"]


def run_test(phase, test, *settings, cwd=ROOT, prepare=None):
    with subprocess.Popen(test_command(phase, test, *settings), cwd=cwd,
                          stdin=subprocess.PIPE, stdout=subprocess.PIPE, text=True) as process:
        passed = False
        for line in process.stdout:
            print(line, end="")
            if line == "Fixture ready\n" and prepare:
                prepare()
                prepare = None
                process.stdin.write("continue\n")
                process.stdin.flush()
            if line.startswith(f"--- PASS: {test} "):
                passed = True
        require(process.wait() == 0 and passed and prepare is None, f"{test} failed or skipped")


def full_move():
    source, target = ROOT / "source", ROOT / "target"
    source.mkdir()
    target.mkdir()
    first = volume("source", source)
    second = volume("target", target)
    check_volume(second, target)
    fill = available(target) - 5 * MIB // 2
    require(0 < fill < second.size, "Unexpected filler size")
    with (target / "filler").open("xb") as stream:
        os.posix_fallocate(stream.fileno(), 0, fill)
    run_test("full", "TestFaultFullMove", f"TMPDIR={source}", f"RUNMYBOX_TEST_TRANSFER_VOLUME={target}")
    unplug(second, target)
    unplug(first, source)


def fingerprint(path):
    info = path.lstat()
    require(stat.S_ISREG(info.st_mode) or stat.S_ISDIR(info.st_mode), "Unexpected file type")
    digest = "directory" if path.is_dir() else hashlib.sha256(path.read_bytes()).hexdigest()
    return digest, info.st_uid, info.st_gid, info.st_mode, info.st_mtime_ns


def show_archives(work):
    for folder in ("source/versions-Reports", "source/versions-Surveys", "A", "B"):
        for point in sorted((work / folder).glob("*.json")):
            print("Point", point)


def overwrite(case):
    original = ROOT / "original"
    original.mkdir()
    first = volume("original", original)
    work = original / "work"
    work.mkdir()
    os.chown(work, USER, USER)
    selected = ["Reports/brief.txt", "Surveys", "Surveys/notes.txt", "Surveys/depth.csv"]
    if case == "backup":
        selected.extend(["settings.json", "ledger.json"])
    expected, targets = {}, {}

    def prepare():
        for name in selected:
            expected[name] = fingerprint(work / "source" / name)
        if case == "backup":
            for name in ("A", "B"):
                targets[name] = volume(name, work / name)

    run_test(case, "TestFaultOverwrite", cwd=work, prepare=prepare)
    show_archives(work)
    if case == "backup":
        # Withhold the entire original (including local versions) and A.
        # Move only B to a new filesystem and a new process, read-only.
        unplug(targets["A"], work / "A")
        second = targets["B"]
        check_volume(second, work / "B")
        run("umount", work / "B")
        unplug(first, original)
        clean = ROOT / "clean"
        clean.mkdir()
        destination = volume("clean", clean)
        work = clean / "work"
        work.mkdir()
        os.chown(work, USER, USER)
        (work / "B").mkdir()
        run("mount", "-o", "ro,nodev,noexec,nosuid", second.check(unused=True), work / "B")
        check_volume(second, work / "B")
        require(os.statvfs(work / "B").f_flag & os.ST_RDONLY, "Expected read-only backup")
        show_archives(work)
        run_test("recover", "TestFaultOverwrite", cwd=work)
        result = work / "recovered"
    else:
        result = work / "source"

    for name in selected:
        actual = fingerprint(result / name)
        require(actual == expected[name], f"Recovery mismatch: {name}, {actual} != {expected[name]}")
        digest, uid, gid, mode, modified = actual
        print(f"Verified {name} {digest} owner={uid}:{gid} mode={stat.S_IMODE(mode):04o} mtime_ns={modified}")
    if case == "backup":
        unplug(second, work / "B")
        unplug(destination, clean)
    else:
        unplug(first, original)


def main():
    require(len(sys.argv) == 2 and sys.argv[1] in CASES, "Use the fault review launcher")
    preflight()
    os.umask(0o077)
    ROOT.mkdir()
    ROOT.chmod(0o711)  # Only the unprivileged test needs traversal, never backing file access.
    case = sys.argv[1]
    if case in ("before", "expanded"):
        drive_loss(case == "expanded")
    elif case == "full":
        full_move()
    else:
        overwrite(case)
    require(not run("losetup", "-l", "-n") and not MD_SYS.exists()
            and not list(Path("/sys/block").glob("dm-*")), "Devices left active")
    print(case, "fault checks passed")


if __name__ == "__main__":
    main()
