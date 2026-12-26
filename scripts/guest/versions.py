"""Disposable, offline version review. Run only through the guest launcher."""
import hashlib
import http.client
import json
import os
from pathlib import Path
import pwd
import re
import socket
import ssl
import subprocess as sp
import sys
import time

mode = sys.argv[1]
if (mode not in ("versions", "versions-check") or socket.gethostname() != "lima-review" or os.getuid() != 0
        or sp.check_output(["ip", "route"]) or sp.check_output(["ip", "-6", "route"])
        or Path("/Users").exists() or Path("/Volumes").exists()):
    sys.exit("Use the disposable, isolated Debian guest.")

base = Path("/run/runmybox")
desktop = Path("/srv/desktop")
root = base / "versions"
volume = Path("/srv/container-data/journal")
note = Path("/srv/container-data/field-notes/note.txt")
origin = "https://127.0.0.1:8443"
api = "/api/v1/store"
session = "/api/v1/session"


def require(condition, message):
    if not condition:
        raise RuntimeError(message)


def as_user(name):
    return ["setpriv", "--reuid=" + name, "--regid=" + name, "--init-groups", "--no-new-privs"]


def docker(*args, **kwargs):
    return sp.check_output(["/usr/bin/docker", *args], timeout=15, **kwargs).decode().strip()


def prepare(daemon):
    for _ in range(150):
        require(daemon.poll() is None, "Docker daemon exited.")
        if sp.run(["docker", "info"], stdout=sp.DEVNULL, stderr=sp.DEVNULL).returncode == 0:
            break
        time.sleep(.1)
    else:
        raise RuntimeError("Docker did not become ready.")
    require(not sp.check_output(["ip", "route"]) and not sp.check_output(["ip", "-6", "route"])
            and [line.split(b": ")[1] for line in sp.check_output(
                ["ip", "-o", "link", "show", "up"]).splitlines()] == [b"lo"], "Guest network changed.")
    require(sp.run(as_user("runmybox") + ["docker", "info"], stdout=sp.DEVNULL,
                   stderr=sp.DEVNULL).returncode != 0, "Desktop has Docker access.")
    helper = pwd.getpwnam("boxhelper")
    note.parents[1].mkdir()
    os.chown(note.parents[1], 0, helper.pw_gid)
    note.parents[1].chmod(0o710)
    note.parent.mkdir()
    note.write_text("Field notes.\n")
    note.chmod(0o444)
    note.parent.chmod(0o555)
    sp.run(as_user("runmybox") + ["test", "!", "-r", note], check=True)

    # Generate with no Docker group. Freeze the trusted cache, remove its
    # delivery directory from reach and load only the matching image bytes.
    root.mkdir(mode=0o700)
    os.chown(root, helper.pw_uid, helper.pw_gid)
    sp.run(["setpriv", "--reuid=boxhelper", "--regid=boxhelper", "--clear-groups", "--no-new-privs",
            "/usr/local/bin/versions-fixture"], check=True, cwd=root)
    (root / "feed").rename(base / "disconnected")
    os.chown(base / "disconnected", 0, 0)
    (base / "disconnected").chmod(0)
    volume.mkdir(mode=0o700)
    os.chown(volume, helper.pw_uid, helper.pw_gid)
    live = volume / "slot-0"
    live.mkdir()
    initial = live / "journal.json"
    initial.write_bytes((root / "initial.json").read_bytes())
    (root / "initial.json").unlink()
    os.chown(live, helper.pw_uid, 61001)
    live.chmod(0o770)
    os.chown(initial, helper.pw_uid, 61001)
    initial.chmod(0o660)
    sp.run(as_user("runmybox") + ["test", "!", "-r", initial], check=True)

    for path in [*root.rglob("*"), root]:
        os.chown(path, 0, helper.pw_gid)
        path.chmod(0o550 if path.is_dir() else 0o440)
    archives = json.loads((root / "manifest.json").read_text())
    paths = [p for a in archives for p in (a["Config"], *a["Layers"])]
    require(len(archives) == 5 and all(re.fullmatch("images/[0-9a-f]{64}", p) for p in paths),
            "Invalid fixture.")
    archive = sp.check_output(["tar", "-C", root, "-cf", "-", "manifest.json", *paths])
    docker("image", "load", input=archive)
    images = {}
    for rev, a in enumerate(archives, 1):
        image = "sha256:" + a["Config"][7:]
        info, = json.loads(docker("image", "inspect", image))
        require(info["Id"] == image and info["RootFS"]["Layers"] == ["sha256:" + a["Layers"][0][7:]],
                "Unexpected Docker image.")
        images[str(rev)] = image
    print("Five signed revisions offline. Initial SHA-256:", hashlib.sha256(initial.read_bytes()).hexdigest())
    return images


class Client:
    def __init__(self, user, password):
        self.cookie = self.csrf = ""
        self.tls = ssl.create_default_context(cafile=str(desktop / "cert.pem"))
        page = self.call("/login")
        self.csrf = re.search('name="runmybox-login" content="([^"]+)"', page)[1]
        self.csrf = self.call(session, {"username": user, "password": password})["csrf"]

    def call(self, path=api, body=None, expected=200, method=None):
        client = http.client.HTTPSConnection("127.0.0.1", 8443, context=self.tls, timeout=18)
        try:
            client.request(method or ("GET" if body is None else "POST"), path,
                           None if body is None else json.dumps(body),
                           {"Origin": origin, "Cookie": self.cookie, "Content-Type": "application/json",
                            "X-CSRF-Token": self.csrf})
            res = client.getresponse()
            raw = res.read().decode()
            require(res.status == expected, f"{path} returned {res.status}, expected {expected}")
            for header, value in res.getheaders():
                if header.lower() == "set-cookie" and "=;" not in value:
                    self.cookie = value.split(";")[0]
            return json.loads(raw) if raw.startswith("{") else raw
        finally:
            client.close()

    def logout(self):
        self.call(session, expected=204, method="DELETE")
        self.call(expected=401)


def probe(view, images, write=False):
    """Independently compare Docker, actual HTTP readiness and persistent bytes."""
    item = view["current"]
    revision = item["revision"]
    name = "runmybox-" + view["id"]
    details, = json.loads(docker("inspect", name))
    host = details["HostConfig"]
    require(docker("ps", "-a", "--format", "{{.Names}}") == name and details["State"]["Running"]
            and host["NetworkMode"] == "none" and not host["Privileged"] and not host["PortBindings"]
            and host["ReadonlyRootfs"] and "ALL" in host["CapDrop"]
            and details["Config"]["User"] == item["identity"] == "61001:61001"
            and details["Image"] == images[revision], "Unexpected service.")
    mounts = {m["Destination"]: m for m in details["Mounts"]}
    state = mounts.pop("/state")
    location = Path(state["Source"])
    require(state["RW"] and location.parent == volume and re.fullmatch("slot-[0-9]+", location.name),
            "Unexpected private volume.")
    if revision == "3":
        reader = mounts.pop("/data/field-notes")
        require(not reader["RW"] and reader["Source"] == str(note.parent), "Wrong access.")
    require(not mounts and note.read_bytes() == b"Field notes.\n", "Unexpected grant or changed field note.")
    cmd = ["nsenter", "--target", str(details["State"]["Pid"]), "--net", "--", "python3", "-c",
           'import http.client,sys; c=http.client.HTTPConnection("127.0.0.1",8080,timeout=2); '
           'c.request(sys.argv[1],sys.argv[2]); r=c.getresponse(); print(r.status,r.read().decode())']
    if write:
        require(sp.check_output([*cmd, "POST", "/record"], timeout=4).strip() == b"204", "Write failed.")
        return
    health = sp.check_output([*cmd, "GET", "/health"], timeout=4).decode().split()
    raw = (location / "journal.json").read_bytes()
    digest = hashlib.sha256(raw).hexdigest()
    data = view["data"]
    count, interval = data["count"], data["interval"]
    texts = [f"Reading {n+1}" for n in range(count)]
    expected = {"records": texts, "interval": interval}
    schema = 2 if revision == "5" else 1
    if schema == 2:
        expected = {"entries": [{"number": n+1, "text": t} for n, t in enumerate(texts)], "intervalMs": interval*1000}
    require(view["healthy"] and data["hash"] == digest and data["schema"] == schema and json.loads(raw) == expected
            and health == ["200", revision, str(schema), str(count), str(interval), digest,
                           "true" if revision == "3" else "false"], "Service and journal disagree.")
    print(f'HTTP 200, r{revision}, {count} records, {interval}s, {location}, SHA-256 {digest}')
    return raw


def validate_reader(image, raw, expected):
    result = sp.run(["/usr/bin/docker", "run", "--rm", "--pull=never", "--network=none", "--ipc=none",
                     "--user=61001:61001", "--read-only", "--cap-drop=ALL", "--security-opt=no-new-privileges",
                     "--pids-limit=64", "--cpus=0.5", "--memory=128m", "--memory-swap=128m",
                     "-i", image, "validate"], input=raw, timeout=8)
    require(result.returncode == expected, "Unexpected result from the isolated reader.")


def verify(keys, images):
    admin = Client("robin", keys["robin"])
    member = Client("morgan", keys["morgan"])

    def current():
        return admin.call()["view"]["versions"]

    def review(rev):
        choice, = [c for c in current()["choices"] if c["revision"] == str(rev)]
        return admin.call(body={"action": "change", "offer": choice["key"]})["view"]["versions"]["review"]

    def change(rev):
        request = review(rev)
        cmd = {"action": request["target"]["action"], "token": request["token"]}
        return admin.call(body=cmd)["view"]["versions"]

    def denied(client, command, status=409):
        require(client.call(body=command, expected=status)["code"] == (
            "ACCESS_DENIED" if status == 403 else "REVIEW_EXPIRED"), "Wrong denial.")

    before = current()
    initial = probe(before, images)
    require(before["current"]["revision"] == "1" and len(before["choices"]) == 4, "Missing base.")
    require("versions" not in member.call()["view"], "Installation disclosed.")
    denied(member, {"action": "change", "offer": before["choices"][1]["key"]}, 403)
    member.logout()
    request = review(3)
    require(request["target"]["action"] == "grantUpgrade" and request["target"]["version"] == before["current"]["version"]
            and request["target"]["access"][0]["mode"] == "read-only", "Missing access diff.")
    denied(admin, {"action": "upgrade", "token": request["token"]})
    request = review(3)
    admin.call(body={"action": "cancel", "token": request["token"]})
    require(probe(current(), images) == initial, "Unapproved change.")
    require(probe(change(3), images) == initial and probe(change(1), images) == initial, "Access affected state.")
    upgraded = change(2)
    require(probe(upgraded, images) == initial, "Compatible upgrade changed data.")
    probe(upgraded, images, write=True)
    after = probe(current(), images)
    require(after != initial and probe(change(1), images) == after, "Direct rollback lost later writes.")
    started = int(time.time()) - 1
    interrupted = change(4)
    require(interrupted["outcome"] == "unchanged" and probe(interrupted, images) == after,
            "Interrupted start changed the deployment.")
    exits = docker("events", "--since", str(started), "--until", str(int(time.time())+1),
                   "--filter", "type=container", "--filter", "event=die",
                   "--filter", "container=runmybox-" + before["id"], "--format", '{{.Actor.Attributes.exitCode}}')
    require("42" in exits.splitlines(), "No interrupted process exit.")
    print("Interrupted process exited with status 42.")
    migrated = change(5)
    point = volume / "slot-0" / "journal.json"
    require(migrated["point"]["data"] == interrupted["data"] and point.read_bytes() == after
            and migrated["choices"][0]["action"] == "restore" and len(migrated["choices"]) == 1
            and probe(migrated, images) != after, "Inconsistent migration.")
    validate_reader(images["1"], after, 0)
    validate_reader(images["1"], (volume / "slot-1" / "journal.json").read_bytes(), 22)
    print("Old image accepted format 1 and rejected format 2. Verified restore point:", point)
    denied(admin, {"action": "rollback", "token": review(1)["token"]})
    stale = review(1)
    probe(migrated, images, write=True)
    denied(admin, {"action": "restore", "token": stale["token"]})
    later = probe(current(), images)
    admin.call(body={"action": "cancel", "token": review(1)["token"]})
    require(probe(current(), images) == later, "Cancel replaced the migration.")
    restore = {"action": "restore", "token": review(1)["token"]}
    recovered = admin.call(body=restore)["view"]["versions"]
    denied(admin, restore)
    require(recovered["outcome"] == "restore" and probe(recovered, images) == after
            and (volume / "slot-1" / "journal.json").read_bytes() == later, "Recovery lost data.")
    reader = change(3)
    require(probe(reader, images) == after, "Reader lost recovered contents.")
    review = admin.call(body={"action": "withdraw", "package": reader["id"]})["review"]
    stopped = admin.call(body={"action": "confirm", "token": review["token"]})["view"]["versions"]
    require(stopped["outcome"] == "withdrawn" and not docker("ps", "-aq") and point.read_bytes() == after,
            "The reader or its descriptors survived withdrawal, or data changed.")
    admin.logout()
    print("Access, withdrawal, rollback, interruption, migration, stale review, cancellation and confirmed recovery passed.")


def run(images):
    web, worker = socket.socketpair()
    helper = sp.Popen(as_user("boxhelper") + ["/usr/local/bin/container-helper", "versions"], stdin=worker, stdout=worker)
    worker.close()
    try:
        service = sp.Popen(as_user("runmybox") + ["./runmybox", "-review", "-mounted-transfers",
                           "-store-fd", str(web.fileno())], cwd=desktop, pass_fds=(web.fileno(),),
                           stdin=sp.PIPE, stdout=sp.PIPE, text=True)
        web.close()
        try:
            lines = [service.stdout.readline().strip() for _ in range(4)]
            require(lines[0].startswith("Open ") and lines[-1].startswith("Press Enter"), "Desktop failed.")
            keys = {user: line.split()[-1] for user, line in zip(["robin", "morgan"], lines[1:])}
            tls = ssl.create_default_context(cafile=str(desktop / "cert.pem"))
            for _ in range(50):
                try:
                    with socket.create_connection(("127.0.0.1", 8443), timeout=1) as sock:
                        with tls.wrap_socket(sock, server_hostname="127.0.0.1"):
                            break
                except ConnectionRefusedError:
                    time.sleep(.05)
            if mode == "versions-check":
                verify(keys, images)
            else:
                print(*lines[:3], "Type check to probe, write for one new record and interval, or Enter to discard the guest.", sep="\n")
                for line in sys.stdin:
                    if not line.strip():
                        break
                    if line.strip() in ("check", "write"):
                        client = Client("robin", keys["robin"])
                        if line.strip() == "write":
                            probe(client.call()["view"]["versions"], images, write=True)
                        probe(client.call()["view"]["versions"], images)
                        client.logout()
        finally:
            service.communicate("\n", timeout=10)
    finally:
        helper.terminate()
        helper.wait(timeout=5)


with (base / "daemon.log").open("x") as log:
    daemon = sp.Popen(["dockerd", "--bridge=none", "--iptables=false", "--ip6tables=false",
                       "--ip-forward=false", "--ip-masq=false", "--userland-proxy=false",
                       "--storage-driver=vfs"], stdout=log, stderr=log)
    try:
        run(prepare(daemon))
    finally:
        daemon.terminate()
        daemon.wait(timeout=20)
