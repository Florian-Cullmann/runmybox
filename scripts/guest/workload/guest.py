"""Supervise the LAN, a generated offline service and one backup in the test guest."""
from contextlib import contextmanager, redirect_stdout
import json
import os
from pathlib import Path
import secrets
import socket
import subprocess as sp
import sys
import time

# Only root installs these modules. Never import from a mounted share.
sys.path[:0] = ["/opt/runmybox-lan", "/opt/fault"]
import lan
import fault_recovery as recovery
from lan import private, require, run

capture = Path("/srv/workload-capture")
restore = Path("/srv/workload-restore")
app = "workload-sample"


def backup(first):
    # Reuse the overwrite fixture across actual Debian boots. Give recovery
    # only a read-only view of B, not the original or the version history.
    work = capture if first else restore
    work.mkdir(mode=0o700)
    os.chown(work, recovery.USER, recovery.USER)
    manifest = private / "expected.json"
    if first:
        def record():
            names = ("Reports/brief.txt", "Surveys", "Surveys/notes.txt", "Surveys/depth.csv",
                     "settings.json", "ledger.json")
            manifest.write_text(json.dumps({key: recovery.fingerprint(work / "source" / key)
                                            for key in names}))

        recovery.run_test("backup", "TestFaultOverwrite", cwd=work, prepare=record)
        recovery.show_archives(work)
        os.chown(work, 0, 0)
    else:
        target = work / "B"
        target.mkdir()
        run("mount", "--bind", capture / "B", target)
        try:
            run("mount", "-o", "remount,bind,ro,nosuid,nodev,noexec", target)
            require(os.statvfs(target).f_flag & os.ST_RDONLY, "Expected read-only B")
            recovery.run_test("recover", "TestFaultOverwrite", cwd=work)
            for key, expected in json.loads(manifest.read_text()).items():
                require(list(recovery.fingerprint(work / "recovered" / key)) == expected,
                        "Restore mismatch: " + key)
        finally:
            run("umount", target)


def probe():
    require(run("docker", "exec", app, "/sample", "health") == "61001 healthy"
            and run("docker", "exec", app, "/sample", "storage") == "61001 mounted",
            "Installed service or private state unavailable")
    return run("docker", "inspect", "-f", "{{.Id}} {{.State.StartedAt}} {{.RestartCount}}", app)


@contextmanager
def installed(first):
    with open("/run/workload-docker.log", "x") as log:
        daemon = sp.Popen(["dockerd", "--bridge=none", "--ip-forward=false", "--ip-masq=false",
                           "--iptables=false", "--ip6tables=false", "--userland-proxy=false",
                           "--storage-driver=vfs"], stdin=sp.DEVNULL, stdout=log, stderr=log)
    try:
        for _ in range(100):
            require(daemon.poll() is None, "Docker daemon stopped")
            if sp.run(["docker", "info"], stdout=sp.DEVNULL, stderr=sp.DEVNULL, timeout=5).returncode == 0:
                break
            time.sleep(.1)
        else:
            raise RuntimeError("Docker did not become ready")
        for user in ("runmybox", "alex"):
            run(*lan.as_user(user), "test", "!", "-w", "/run/docker.sock")
        state = Path("/srv/workload-app")
        identity = private / "installed"
        if first:
            state.mkdir(mode=0o700)
            os.chown(state, 61001, 61001)
            layer = sp.check_output(["tar", "-C", lan.base, "--mtime=@0", "-cf", "-", "sample"])
            image = sp.check_output(["docker", "import", "-"], input=layer, timeout=30).decode().strip()
            require(image.startswith("sha256:"), "Expected local image ID")
            container = run("docker", "create", "--pull=never", "--name", app, "--network=none",
                            "--cap-drop=ALL", "--security-opt=no-new-privileges", "--read-only",
                            "--user=61001:61001", "--env=PRIVATE_STATE=1", "--pids-limit=64",
                            "--mount=type=bind,src=/srv/workload-app,dst=/state", image, "/sample")
            identity.write_text(container)
        info, = json.loads(run("docker", "inspect", app))
        require(info["Id"] == identity.read_text() and not info["State"]["Running"]
                and info["HostConfig"]["NetworkMode"] == "none" and not info["HostConfig"]["PortBindings"],
                "Unexpected Docker installation")
        run("docker", "start", app)
        start = probe()
        # "started" and heartbeats follow the state check in the app log.
        storage = [line for line in run("docker", "logs", app).splitlines()
                   if line in ("created", "retained", "storageError")]
        require(storage == (["created"] if first else ["created", "retained"]),
                "Service failed to retain its state")
        print(run("docker", "--version"), "generated service ready")
        yield start
        require(probe() == start, "Service restarted during workload")
        run("docker", "stop", "-t", "5", app)
    finally:
        daemon.terminate()
        daemon.wait(timeout=20)


def accounts(first):
    boot = Path("/proc/sys/kernel/random/boot_id").read_text()
    if first:
        private.mkdir(mode=0o700)
        (private / "boot").write_text(boot)
    else:
        require(boot != (private / "boot").read_text(), "Cold boot required")
    ids = [lan.prepare_volume(i, path, first) for i, path in enumerate(lan.volumes)]
    require(len(set(ids)) == 2, "Duplicate drives")
    if first:
        keys = lan.provision()
        group = lan.bootstrap(keys)
        lan.registry.write_text(json.dumps(dict(primary=ids[0], secondary=ids[1], group=group, users=lan.users)))
        lan.registry.chmod(0o644)
        for name in ("aspen", "birch", "cedar"):
            keys["web"][name] = secrets.token_hex(16)
        (private / "keys.json").write_text(json.dumps(keys))
        return keys
    return json.loads((private / "keys.json").read_text())


def verify_network():
    for prefix, device in (([], "rmb0"), (["-n", lan.peer], "rmb1")):
        route, = json.loads(run("ip", *prefix, "-j", "route"))
        require(route["dev"] == device and route["dst"] == "192.0.2.0/30"
                and not run("ip", *prefix, "-6", "route", "show", "default"),
                "Unexpected guest network")
    require("UP" not in json.loads(run("ip", "-j", "link", "show", "eth0"))[0]["flags"],
            "Management interface up")


def serve(phase):
    first = phase == "reference"
    keys = accounts(first)
    with installed(first) as start:
        lan.network()
        verify_network()
        with lan.exports():
            # Only the unprivileged peer handles client requests. Keep control
            # messages separate from human-readable results and temporary keys.
            command = ["ip", "netns", "exec", lan.peer, *lan.as_user("alex"),
                       "python3", "-I", "-u", lan.base / "workload/client.py", phase, sys.argv[2]]
            with sp.Popen(command, stdin=sp.PIPE, stdout=sp.PIPE, text=True) as peer:
                def response(data):
                    print(data, file=peer.stdin, flush=True)
                    result = peer.stdout.readline()
                    require(result, "Client exited")
                    print(result, end="", file=sys.__stdout__, flush=True)

                response(json.dumps(keys))
                for line in sys.stdin:
                    require(peer.poll() is None, "Client exited")
                    if line == "verify\n":
                        verify_network()
                        require(probe() == start, "Service interrupted")
                        print('{"verified":true}', file=sys.__stdout__, flush=True)
                    elif line == "backup\n":
                        backup(first)
                        print('{"backup":true}', file=sys.__stdout__, flush=True)
                    else:
                        require(line.strip() in ("0", "1", "2", "3", "4", "5"), "Unexpected step")
                        response(line.strip())
                peer.stdin.close()
                require(peer.wait(timeout=15) == 0, "Workload client failed")
    for volume in reversed(lan.volumes):
        run("umount", volume)


if __name__ == "__main__":
    require(len(sys.argv) == 3 and sys.argv[1] in ("reference", "restarted")
            and sys.argv[2] in ("safari", "--api-only") and os.getuid() == 0
            and socket.gethostname() == "lima-review" and not run("ip", "route") and not run("ip", "-6", "route")
            and run("lsblk", "-dnro", "NAME,RO") == "vda 0\nvdb 1" and not Path("/Users").exists()
            and not Path("/Volumes").exists() and not Path("/run/docker.sock").exists(),
            "Use the isolated Debian workload launcher")
    os.umask(0o077)
    with redirect_stdout(sys.stderr):
        serve(sys.argv[1])
