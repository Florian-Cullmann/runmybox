"""Private two-endpoint LAN and two initially empty ext4 images in a disposable guest."""
import contextlib
import ctypes
import hashlib
import json
import os
from pathlib import Path
import pwd
import secrets
import socket
import ssl
import subprocess as sp
import sys
import time

base = Path("/opt/runmybox-lan")
desktop = Path("/srv/desktop")
private = Path("/var/lib/runmybox-lan")
registry = Path("/etc/runmybox-lan.json")
config = base / "lan.conf"
volumes = (Path("/srv/rmb-a"), Path("/srv/rmb-b"))
sizes = (96 * 1024**2, 48 * 1024**2)
users = ("hazel", "river")
peer = "rmb-client"
server = "192.0.2.1"
service_user = "runmybox"


def require(ok, reason):
    if not ok:
        raise RuntimeError(reason)


def run(*args, **kwargs):
    return sp.check_output(args, timeout=45, text=True, **kwargs).strip()


def as_user(name):
    return ["setpriv", "--reuid=" + name, "--regid=" + name, "--init-groups", "--no-new-privs"]


def network():
    run("ip", "netns", "add", peer)
    run("ip", "link", "add", "rmb0", "type", "veth", "peer", "name", "rmb1", "netns", peer)
    endpoints = (([], "rmb0", server), (["-n", peer], "rmb1", "192.0.2.2"))
    for prefix, device, ip in endpoints:
        run("ip", *prefix, "link", "set", device, "addrgenmode", "none")
        run("ip", *prefix, "addr", "add", ip + "/30", "dev", device)
        run("ip", *prefix, "link", "set", device, "up")
    for prefix, device, ip in endpoints:
        routes = json.loads(run("ip", *prefix, "-j", "route"))
        require(len(routes) == 1 and routes[0].get("dev") == device
                and routes[0].get("prefsrc") == ip and routes[0].get("dst") == "192.0.2.0/30"
                and not run("ip", *prefix, "-6", "route", "show", "default"), "Unexpected route")
    print("Two isolated network namespaces. No default routes or host bridge.")


def prepare_volume(i, mount, first):
    image = private / f"volume-{i}.img"
    size = sizes[i]
    if first:
        mount.mkdir(mode=0)
        with image.open("xb") as file:
            os.posix_fallocate(file.fileno(), 0, size)
        run("mkfs.ext4", "-q", "-m", "0", "-E", "nodiscard,lazy_itable_init=0,lazy_journal_init=0", image)
    info = image.lstat()
    require(image.is_file() and not image.is_symlink() and info.st_nlink == 1 and info.st_uid == 0
            and info.st_size == size and not mount.is_mount() and not list(mount.iterdir()), "Changed image or mount")
    identity = run("blkid", "-p", "-s", "UUID", "-o", "value", image)
    if not first:
        require(identity == json.loads(registry.read_text())[("primary", "secondary")[i]], "Wrong drive")
    run("mount", "-t", "ext4", "-o", "loop,nodev,nosuid,noexec", image, mount)
    device = Path(run("findmnt", "-rn", "-o", "SOURCE", "-M", mount))
    require(device.name.startswith("loop") and
            Path("/sys/block", device.name, "loop/backing_file").read_text().strip() == str(image),
            "Wrong loop source")
    if first:
        mount.chmod(0o755)
        (mount / "volume.id").write_text(identity)
        (mount / "volume.id").chmod(0o444)
        run("install", "-d", "-m", "700", "-o", service_user, mount / "private")
        if i:
            run("install", "-d", "-m", "700", "-o", service_user, mount / "private/transfers")
    require((mount / "volume.id").read_text() == identity, "Changed volume ID")
    return identity


def client(keys, phase, isolated=True):
    prefix = ["ip", "netns", "exec", peer] if isolated else []
    result = run(*prefix, *as_user("alex"), "python3", "-I", "-u", base / "lan_client.py", phase,
                 input=json.dumps(keys))
    if phase == "setup":
        return result
    print(result)


def bootstrap(keys):
    service = sp.Popen(as_user(service_user) + ["./runmybox", "-review", "-state",
                       str(volumes[0] / "private/accounts"), "-initialize"],
                       cwd=desktop, stdin=sp.PIPE, stdout=sp.PIPE, text=True)
    try:
        lines = [service.stdout.readline().strip() for _ in range(4)]
        require(lines[0].startswith("Open ") and lines[2].startswith("One-time setup code"), "Setup failed")
        fingerprint = hashlib.sha256(ssl.PEM_cert_to_DER_cert((base / "cert.pem").read_text())).hexdigest()
        require(fingerprint == lines[1].lower(), "Certificate changed")
        return client(dict(keys, code=lines[2].split()[-1]), "setup", False)
    finally:
        service.communicate("\n", timeout=10)
        require(service.returncode == 0, "Setup did not stop cleanly")


def provision():
    global_part = (base / "smb.conf").read_text().split("[robin]")[0]
    require("interfaces = 127.0.0.1" in global_part and "bind interfaces only = yes" in global_part,
            "Expected loopback-only SMB template")
    lines = [global_part.replace("interfaces = 127.0.0.1", "interfaces = " + server)]
    for share in (*users, "inbox", "transfers"):
        allowed = share if share in users else " ".join(users)
        lines.append(f"[{share}]\n    path = /srv/exports/{share}\n    valid users = {allowed}\n    write list = {allowed}\n")
    config.write_text("\n".join(lines))
    config.chmod(0o644)
    keys = {kind: {name: secrets.token_hex(16) for name in users} for kind in ("web", "smb")}
    (private / "keys.json").write_text(json.dumps(keys))
    for name, secret in keys["smb"].items():
        run("smbpasswd", "-s", "-a", "-c", config, name, input=(secret+"\n") * 2)
    return keys


@contextlib.contextmanager
def exports():
    # Only the supervisor mounts FUSE. Neither the web service nor the client
    # has privileges or access to a Samba credential store.
    account = pwd.getpwnam(service_user)
    fd = os.open("/dev/fuse", os.O_RDWR)
    require(fd == 3, "Unexpected FUSE descriptor")
    opts = f"fd=3,rootmode=40000,user_id={account.pw_uid},group_id={account.pw_gid},allow_other,default_permissions"
    libc = ctypes.CDLL(None, use_errno=True)
    if libc.mount(b"runmybox", b"/srv/exports", b"fuse", 2 | 4 | 8, opts.encode()):
        raise OSError(ctypes.get_errno(), "Cannot mount the file view")
    try:
        service = sp.Popen(as_user(service_user) + ["./runmybox", "-review", "-lan-review"],
                           pass_fds=(fd,), cwd=desktop, stdin=sp.PIPE, stdout=sp.PIPE, text=True)
    finally:
        os.close(fd)
    try:
        require(service.stdout.readline().strip() == "LAN review ready", "Persistent shares unavailable")
        daemon = sp.Popen(["smbd", "--foreground", "--no-process-group", "--configfile", config],
                          start_new_session=True, stdin=sp.DEVNULL)
        try:
            for _ in range(100):
                if daemon.poll() is not None or service.poll() is not None:
                    raise RuntimeError("Share service stopped")
                if run("ss", "-Hlnt", "sport", "=", "445"):
                    break
                time.sleep(.05)
            for port, expected in (("445", {server}), ("8443", {server, "127.0.0.1"})):
                actual = {line.split()[3] for line in run("ss", "-Hlnt", "sport", "=", port).splitlines()}
                require(actual == {ip + ":" + port for ip in expected}, "Unexpected listener")
            yield
        finally:
            daemon.terminate()
            daemon.wait(timeout=10)
    finally:
        service.communicate("\n", timeout=10)
        run("umount", "/srv/exports")
        require(service.returncode == 0, "File service failed")


def missing_drive(i, mount):
    run("umount", mount)
    require(not list(mount.iterdir()), "Unexpected files below mount")
    attempt = sp.run(as_user(service_user) + ["./runmybox", "-review", "-lan-review"], cwd=desktop,
                     capture_output=True, timeout=8, text=True)
    require(attempt.returncode != 0 and "Registered drives unavailable" in attempt.stdout
            and not list(mount.iterdir()), "Missing drive did not block startup")
    print("Missing", ("primary", "secondary")[i], "refused. Underlying directory still empty.")
    prepare_volume(i, mount, False)


def full_disk(keys):
    # Bound the fault to the small secondary image. Keep the primary and OS free.
    filler = volumes[1] / "fill"
    with filler.open("xb") as file:
        stats = os.fstatvfs(file.fileno())
        require(stats.f_blocks * stats.f_frsize <= sizes[1] and stats.f_bavail > 180,
                "Unexpected size for the bounded full-volume check")
        os.posix_fallocate(file.fileno(), 0, (stats.f_bavail - 180) * stats.f_frsize)
    try:
        client(keys, "full")
    finally:
        filler.unlink()


def review(phase):
    first = phase == "prepare"
    boot = Path("/proc/sys/kernel/random/boot_id").read_text()
    if first:
        private.mkdir(mode=0o700)
        (private / "boot").write_text(boot)
    else:
        require(boot != (private / "boot").read_text(), "Expected an offline cold restart")
    ids = [prepare_volume(i, mount, first) for i, mount in enumerate(volumes)]
    require(len(set(ids)) == len(volumes), "Duplicate drive identity")
    if first:
        keys = provision()
        group = bootstrap(keys)
        registry.write_text(json.dumps(dict(primary=ids[0], secondary=ids[1], group=group, users=users)))
        registry.chmod(0o644)
    else:
        keys = json.loads((private / "keys.json").read_text())
        require(not list((volumes[1] / "private").glob(".runmybox-transfer-*")), "Upload staging left on disk")
    network()
    if not first:
        for i, mount in enumerate(volumes):
            missing_drive(i, mount)
    print(run("smbd", "--version"), "on Debian", Path("/etc/debian_version").read_text().strip())
    with exports():
        if first:
            client(keys, "seed")
        else:
            client(keys, "restart")
            full_disk(keys)
            if phase == "interactive":
                print("Open https://127.0.0.1:8443/ in Safari after verifying the console fingerprint.")
                for name, secret in keys["web"].items():
                    print(f"{name} · Temporary password:", secret)
                print("Type check to verify a Safari upload or press Enter to finish.")
                for line in sys.stdin:
                    if line.strip() != "check":
                        break
                    client(keys, "safari")
            client(keys, "revoke")
    if not first:
        with exports():
            client(keys, "revoked")
    for mount in reversed(volumes):
        run("umount", mount)


if __name__ == "__main__":
    require(sys.argv[1:] in (["prepare"], ["verify"], ["interactive"]) and os.getuid() == 0
            and socket.gethostname() == "lima-review" and not run("ip", "route") and not run("ip", "-6", "route")
            and run("lsblk", "-dnro", "NAME,RO") == "vda 0\nvdb 1" and not Path("/Users").exists()
            and not Path("/Volumes").exists(), "Use the isolated Debian review")
    os.umask(0o077)
    review(sys.argv[1])
