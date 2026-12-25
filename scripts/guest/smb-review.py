"""Run as guest root in the isolated review VM. No privileged HTTP daemon."""
import ctypes
import json
import os
import pwd
import secrets
import socket
import subprocess as sp
import sys
import time
from pathlib import Path

service_user = "runmybox"
config = "/run/runmybox/smb.conf"
mount = "/srv/exports"
desktop = "/srv/desktop"
mode = sys.argv[1]
if (mode not in ("smb-check", "smb") or socket.gethostname() != "lima-review"
        or sp.check_output(["ip", "route"]) or sp.check_output(["ip", "-6", "route"])):
    sys.exit("Use the disposable, isolated Debian guest.")


def unprivileged(name):
    return ["setpriv", "--reuid=" + name, "--regid=" + name, "--init-groups", "--no-new-privs"]


def start_service():
    # Mount an empty projection and pass its device to the unprivileged Go
    # service. The service never needs CAP_SYS_ADMIN or a setuid helper.
    account = pwd.getpwnam(service_user)
    fd = os.open("/dev/fuse", os.O_RDWR)
    if fd != 3:
        os.dup2(fd, 3)
        os.close(fd)
    options = f"fd=3,rootmode=40000,user_id={account.pw_uid},group_id={account.pw_gid},allow_other,default_permissions"
    libc = ctypes.CDLL(None, use_errno=True)
    # MS_NOSUID | MS_NODEV | MS_NOEXEC
    if libc.mount(b"runmybox", mount.encode(), b"fuse", 2 | 4 | 8, options.encode()):
        raise OSError(ctypes.get_errno(), "Cannot mount the file view")
    try:
        return sp.Popen(unprivileged(service_user) + ["./runmybox", "-review", "-shares", "-mounted-transfers"],
                        pass_fds=(3,), cwd=desktop, stdin=sp.PIPE, stdout=sp.PIPE, text=True)
    finally:
        os.close(3)


def check(keys, phase):
    sp.run(unprivileged("alex") + ["python3", "/run/runmybox/smb-check.py", phase],
           input=json.dumps(keys), text=True, check=True, timeout=90)


def check_boundaries(keys):
    # Alter only generated fixtures, after the normal clients have stopped.
    # Overlay a registered note so a simple allowlist alone cannot pass.
    inbox, = [p.parent for p in Path(desktop, "folders").glob("*/linked.txt")]
    outside = Path(desktop, "outside.txt")
    outside.write_bytes(b"Not exported")
    linked = inbox / "linked.txt"
    linked.unlink()
    linked.symlink_to(outside)
    os.link(inbox / "multiple.txt", Path(desktop, "second-link"))
    target = inbox / "Read me.txt"
    sp.run(["mount", "--bind", outside, target], check=True)
    try:
        check(keys, "boundaries")
        if outside.read_bytes() != b"Not exported":
            sys.exit("Unexpected change outside share.")
    finally:
        sp.run(["umount", target], check=True)


def run():
    smb = {}
    for name in ("robin", "morgan", "inboxviewer"):
        secret = secrets.token_hex(16)
        sp.run(["smbpasswd", "-s", "-a", "-c", config, name], input=(secret + "\n") * 2,
               text=True, check=True, stdout=sp.DEVNULL)
        smb[name] = secret
    service = start_service()
    daemon = None
    try:
        lines = [service.stdout.readline().strip() for _ in range(5)]
        if not lines[0].startswith("Viewer token: ") or not lines[4].startswith("Press Enter"):
            sys.exit("Share service did not start.")
        daemon = sp.Popen(["smbd", "--foreground", "--no-process-group", "--configfile", config],
                          start_new_session=True, stdin=sp.DEVNULL)
        for _ in range(100):
            if daemon.poll() is not None or service.poll() is not None:
                sys.exit("A review service stopped.")
            if sp.check_output(["ss", "-Hln", "sport", "=", "445"]).strip():
                break
            time.sleep(.05)
        else:
            sys.exit("No SMB listener.")
        listeners = sp.check_output(["ss", "-Hlnt", "sport", "=", "445"], text=True).splitlines()
        if not listeners or any(line.split()[3] != "127.0.0.1:445" for line in listeners):
            sys.exit("SMB loopback check failed.")
        print("SMB ready on guest loopback.", flush=True)
        if mode == "smb":
            print(*lines[1:4], sep="\n")
            for name in ("robin", "morgan"):
                print(f"SMB {name} · Temporary password:", smb[name])
            print(lines[4], flush=True)
            sys.stdin.readline()
        else:
            keys = {"smb": smb, "viewer": lines[0].split()[-1],
                    "robin": lines[2].split()[-1], "morgan": lines[3].split()[-1]}
            check(keys, "clients")
            check_boundaries(keys)
    finally:
        if daemon and daemon.poll() is None:
            daemon.terminate()
            daemon.wait(timeout=10)
        service.communicate("\n", timeout=10)
        sp.run(["umount", mount], check=True)


run()
