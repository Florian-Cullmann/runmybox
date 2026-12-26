"""Isolated guest launcher and independent probes for generated data only."""
import hashlib
import http.client
import json
import os
import pwd
import re
import socket
import ssl
import subprocess as sp
import sys
import time
from pathlib import Path

mode = sys.argv[1]
if (mode not in ("containers", "containers-check") or socket.gethostname() != "lima-review"
        or os.getuid() != 0 or sp.check_output(["ip", "route"]) or sp.check_output(["ip", "-6", "route"])
        or Path("/Users").exists() or Path("/Volumes").exists()):
    sys.exit("Use the disposable, isolated Debian guest.")

base = Path("/run/runmybox")
desktop = Path("/srv/desktop")
origin = "https://127.0.0.1:8443"
api = "/api/v1/containers"


def require(condition, message):
    if not condition:
        raise RuntimeError(message)


def docker(*args, **kwargs):
    return sp.check_output(["/usr/bin/docker", *args], timeout=15, **kwargs).decode().strip()


def as_user(name):
    return ["setpriv", "--reuid=" + name, "--regid=" + name, "--init-groups", "--no-new-privs"]


def prepare(daemon):
    for _ in range(150):
        require(daemon.poll() is None, "Docker daemon exited.")
        if sp.run(["docker", "info"], stdout=sp.DEVNULL, stderr=sp.DEVNULL).returncode == 0:
            break
        time.sleep(.1)
    else:
        raise RuntimeError("Docker did not become ready.")
    sp.run(as_user("runmybox") + ["test", "!", "-w", "/run/docker.sock"], check=True)
    require(sp.run(as_user("runmybox") + ["docker", "info"], stdout=sp.DEVNULL,
                   stderr=sp.DEVNULL).returncode != 0, "Desktop has Docker access.")
    links = sp.check_output(["ip", "-o", "link", "show", "up"]).splitlines()
    require(not sp.check_output(["ip", "route"]) and not sp.check_output(["ip", "-6", "route"])
            and [line.split(b": ")[1] for line in links] == [b"lo"], "Guest routes or interfaces changed.")
    # Only the helper can traverse the parent. The app sees just the leaf
    # through its approved read-only bind, never the guest directory tree.
    root = Path("/srv/container-data")
    root.mkdir(mode=0o700)
    os.chown(root, 0, pwd.getpwnam("boxhelper").pw_gid)
    root.chmod(0o710)
    notes = root / "field-notes"
    notes.mkdir()
    (notes / "note.txt").write_text("Field notes.\n")
    (notes / "note.txt").chmod(0o444)
    notes.chmod(0o555)
    sp.run(as_user("runmybox") + ["test", "!", "-r", notes / "note.txt"], check=True)
    # The parent stays root-owned. Only the matching service can traverse
    # a private leaf. Installation identities are never reused in this guest.
    for uid in range(61001, 61009):
        private = root / f"private-{uid}"
        private.mkdir(mode=0o700)
        os.chown(private, uid, uid)
    # Construct only this static binary and empty mount points, in Debian.
    (base / "data").mkdir()
    (base / "state").mkdir()
    layers = sp.check_output(["tar", "--mtime=@0", "-C", base, "-cf", "-", "sample", "data", "state"])
    image = docker("image", "import", "--change", 'ENTRYPOINT ["/sample"]', "-", input=layers)
    require(re.fullmatch(r"sha256:[0-9a-f]{64}", image), "Local import failed.")
    if mode == "containers-check":
        # Docker would create an anonymous writable mount for this image.
        volume = docker("image", "import", "--change", 'VOLUME ["/extra"]', "-", input=layers)
        require(re.fullmatch(r"sha256:[0-9a-f]{64}", volume), "Volume fixture failed.")
        (base / "volume-id").write_text(volume)
    print("Docker isolated. Desktop denied daemon access. Generated ARM64 image imported.", flush=True)
    return image


class Client:
    def __init__(self, user, password):
        self.cookie = self.csrf = ""
        self.tls = ssl.create_default_context(cafile=str(desktop / "cert.pem"))
        page = self.request("GET", "/login")
        self.csrf = re.search('name="runmybox-login" content="([^"]+)"', page)[1]
        self.csrf = self.request("POST", "/api/v1/session", {"username": user, "password": password})["csrf"]

    def request(self, method="GET", path=api, body=None, expected=200):
        client = http.client.HTTPSConnection("127.0.0.1", 8443, context=self.tls, timeout=18)
        try:
            client.request(method, path, None if body is None else json.dumps(body),
                           {"Origin": origin, "Cookie": self.cookie, "Content-Type": "application/json",
                            "X-CSRF-Token": self.csrf})
            res = client.getresponse()
            raw = res.read().decode()
            require(res.status == expected, f"{method} {path} returned {res.status}, expected {expected}")
            for header, value in res.getheaders():
                if header.lower() == "set-cookie" and "=;" not in value:
                    self.cookie = value.split(";")[0]
            return json.loads(raw) if raw.startswith("{") else raw
        finally:
            client.close()

    def post(self, action, expected=200, **values):
        return self.request("POST", api, {"action": action, **values}, expected)

    def commit(self, action, **values):
        approval = self.post(action, **values)["review"]
        return self.post("confirm", token=approval["token"])["view"]


def probe(instance):
    name = "runmybox-" + instance["id"]
    details, = json.loads(docker("inspect", name))
    host = details["HostConfig"]
    require(details["State"]["Running"] and host["NetworkMode"] == "none" and not host["Privileged"]
            and not host["PortBindings"] and host["ReadonlyRootfs"] and "ALL" in host["CapDrop"]
            and details["Config"]["User"] == "{uid}:{uid}".format(**instance)
            and details["Image"] == instance["definition"]["services"]["app"]["image"], "Unexpected runtime scope.")
    mounts = {m["Destination"]: m for m in details["Mounts"]}
    if instance["folder"]:
        mount = mounts.pop("/data")
        require(mount["Destination"] == "/data" and not mount["RW"]
                and mount["Source"] == "/srv/container-data/field-notes", "Unexpected data grant.")
    if instance["mappings"]["volume"]:
        private = mounts.pop("/state")
        require(private["RW"] and private["Source"] == "/srv/container-data/private-{uid}".format(**instance),
                "Unexpected private volume.")
    require(not mounts, "Unexpected mount.")
    # Enter the network namespace only. No desktop cookie or host port.
    cmd = ["nsenter", "--target", str(details["State"]["Pid"]), "--net", "--", "python3", "-c",
           'import http.client; c=http.client.HTTPConnection("127.0.0.1",8080,timeout=2); '
           'c.request("GET","/health"); print(c.getresponse().read().decode())']
    ticks, access, interval = sp.check_output(cmd, timeout=4).decode().split()
    require(access == ("read" if instance["folder"] else "none"), "Reader access differs from policy.")
    print(f"Independent probe: running, ticks {ticks}, interval {interval}s, data {access}.", flush=True)
    return int(ticks)


def readiness(port, expected=204, path="/health"):
    client = http.client.HTTPConnection("127.0.0.1", port, timeout=4)
    try:
        client.request("GET", path)
        response = client.getresponse()
        require(response.status == expected and not response.read(), "Unexpected guest health response.")
    finally:
        client.close()


def marker(instance):
    path = Path("/srv/container-data/private-{uid}/identity".format(**instance))
    data = path.read_bytes()
    require(data == "Service {uid}\n".format(**instance).encode() and path.stat().st_uid == instance["uid"]
            and path.stat().st_mode & 0o777 == 0o600, "Unexpected private data or permissions.")
    return hashlib.sha256(data).hexdigest()


def verify_management(admin, member, app, text):
    first = {"target": app["id"]}
    member.post("configure", 403, **first, mappings={"volume": "private", "port": 18080})
    admin.commit("grant", **first, folder="field-notes")
    admin.commit("configure", **first, mappings={"volume": "private", "port": 18080})
    second = {"target": admin.commit("install", definition=text)["instances"][1]["id"]}
    admin.commit("configure", **second, mappings={"volume": "private", "port": 18081})
    member.commit("start", **first)
    a, b = admin.commit("start", **second)["instances"]
    for service in (a, b):
        probe(service)
        readiness(service["mappings"]["port"])
    readiness(18080, 404, "/")
    before = (marker(a), marker(b))
    require(before[0] != before[1], "Shared private data.")
    print("Two running services, different mounts. Before: TCP 18080 / 18081, private SHA-256", *before)

    member.post("inspect", 403, **second)
    member.post("console", 403, **second, operation="storage")
    for operation in ("sh", "health; env", "storage /data", "cat /proc/1/environ"):
        member.post("console", 400, **first, operation=operation)
    for client, target in ((member, first), (admin, second)):
        details = client.post("inspect", **target)["diagnostics"]
        require(details["processes"] > 0 and details["cpu"] >= 0 and 0 < details["memoryMiB"] <= 128
                and {"started", "created"} <= {line["event"] for line in details["logs"]},
                "Missing app metrics or filtered logs.")
        require(client.post("console", **target, operation="health") == {"console": "healthy"}
                and client.post("console", **target, operation="storage") == {"console": "mounted"},
                "Incorrect scoped response.")
        print("Verified CPU %, MiB and processes:", details["cpu"], details["memoryMiB"], details["processes"])
    print("Other service inspection and console 403, extra commands 400. Console identity and storage verified.")

    a, stopped = admin.commit("stop", **second)["instances"]
    admin.post("configure", 400, **second, mappings={"volume": "/etc", "port": 18082})
    admin.post("configure", 400, **second, mappings={"volume": "../private-61001", "port": 18082})
    admin.post("configure", 400, **second, mappings={"volume": "private", "port": 8443})
    admin.post("configure", 409, **second, mappings={"volume": "", "port": 18080})
    candidate = {"volume": "private", "port": 18082}
    token = admin.post("configure", **second, mappings=candidate)["review"]["token"]
    with socket.create_server(("127.0.0.1", 18082)):
        require(admin.post("confirm", 409, token=token)["code"] == "PORT_BUSY", "Unverified port conflict.")
    token = admin.post("configure", **second, mappings=candidate)["review"]["token"]
    folder = Path("/srv/container-data/private-{uid}".format(**b))
    folder.chmod(0o755)
    try:
        require(admin.post("confirm", 409, token=token)["code"] == "STORAGE_UNAVAILABLE",
                "Changed mount permissions were accepted.")
    finally:
        folder.chmod(0o700)
    with socket.create_server(("127.0.0.1", 18081)):
        token = admin.post("start", **second)["review"]["token"]
        require(admin.post("confirm", 409, token=token)["code"] == "PORT_BUSY", "Start ignored a conflict.")
    require(admin.request()["view"]["instances"] == [a, stopped] and (marker(a), marker(b)) == before,
            "Failed change modified configuration or data.")
    readiness(18080)
    print("Forbidden paths and ports 400. Duplicate, late bind, unsafe permissions and busy start 409.")
    _, restarted = admin.commit("start", **second)["instances"]
    probe(restarted)
    readiness(18081)
    logs = admin.post("inspect", **second)["diagnostics"]["logs"]
    require(restarted == b and any(line["event"] == "retained" for line in logs),
            "Service did not reopen its data.")
    print("After rejected changes and restart: TCP 18080 / 18081, private SHA-256", marker(a), marker(b))

    admin.commit("stop", **second)
    admin.commit("configure", **second, mappings={"volume": "", "port": 0})
    _, detached = admin.commit("start", **second)["instances"]
    probe(detached)
    require(admin.post("console", **second, operation="storage") == {"console": "detached"},
            "Detached data still visible.")
    admin.commit("stop", **second)
    admin.commit("configure", **second, mappings=b["mappings"])
    _, restored = admin.commit("start", **second)["instances"]
    probe(restored)
    require(restored == b and (marker(a), marker(b)) == before, "Data lost across detach and reattach.")
    admin.commit("stop", **second)
    admin.commit("revoke", **first, folder="field-notes")
    with socket.create_server(("127.0.0.1", 18080)), socket.create_server(("127.0.0.1", 18081)):
        require(not docker("ps", "-aq"), "Reader or port survived removal.")
    print("Private files intact across detach and reattach. Both ports released after stop and withdrawal.")


def verify(keys, sample):
    admin = Client("robin", keys["robin"])
    member = Client("morgan", keys["morgan"])
    definition = {"services": {"app": {"image": sample, "platform": "linux/arm64",
                                        "environment": {"INTERVAL_SECONDS": "1"}}}}
    text = json.dumps(definition)
    member.post("install", 403, definition=text)
    member.post("allowUser", 403, target="morgan")
    bad = json.loads(text)
    bad["services"]["app"]["volumes"] = ["/:/data:ro"]
    admin.post("install", 400, definition=json.dumps(bad))
    with_volume = text.replace(sample, (base / "volume-id").read_text())
    admin.post("install", 409, definition=with_volume)
    require(not docker("ps", "-aq"), "Denied request ran a container.")
    require(admin.post("validate", definition=text)["definition"] == definition, "Definition changed.")
    print("Unauthorized install, self-grant, host mount and image volume denied before execution.")
    group, = [p for p in admin.request()["view"]["principals"] if p["group"]]
    admin.commit("allowGroup", target=group["id"])
    app, = member.commit("install", definition=text)["instances"]
    require(app["state"] == "stopped" and not app["folder"] and not docker("ps", "-aq"),
            "Installation started a workload or granted data.")
    target = {"target": app["id"]}
    grant = {**target, "folder": "field-notes"}
    member.post("grant", 403, **grant)
    admin.post("grant", 400, **target, folder="../private")
    admin.commit("grant", **grant)
    member.commit("start", **target)
    member.request("DELETE", "/api/v1/session", expected=204)
    member.request(expected=401)
    other = Client("robin", keys["robin"])
    running, = other.request()["view"]["instances"]
    before = probe(running)
    time.sleep(1.2)
    require(probe(running) > before, "Workload did not progress after logout.")
    admin.commit("revoke", **grant)
    require(not docker("ps", "-aq"), "Revoked container survived.")
    reopened, = other.commit("start", **target)["instances"]
    probe(reopened)
    other.commit("stop", **target)
    member = Client("morgan", keys["morgan"])
    verify_management(admin, member, app, text)
    admin.commit("removeGroup", target=group["id"])
    member = Client("morgan", keys["morgan"])
    member.post("install", 403, definition=text)
    admin.commit("start", **target)
    member.post("inspect", 403, **target)
    member.post("console", 403, **target, operation="health")
    admin.commit("stop", **target)
    print("Former installer denied metrics, logs and console for own running service (403).")
    admin.commit("allowUser", target="morgan")
    require(member.request()["view"]["installer"], "User grant unavailable.")
    admin.commit("removeUser", target="morgan")
    member.request(expected=401)
    require(not docker("ps", "-aq"), "Unexpected container.")
    print("Direct and group rights, separate data approval, logout, removal and restart without data passed.")


def run(sample):
    web, worker = socket.socketpair()
    helper = sp.Popen(as_user("boxhelper") + ["/usr/local/bin/container-helper", sample], stdin=worker, stdout=worker)
    worker.close()
    try:
        service = sp.Popen(as_user("runmybox") + ["./runmybox", "-review", "-mounted-transfers",
                           "-containers-fd", str(web.fileno())], cwd=desktop, pass_fds=(web.fileno(),),
                           stdin=sp.PIPE, stdout=sp.PIPE, text=True)
        web.close()
        try:
            lines = [service.stdout.readline().strip() for _ in range(4)]
            require(lines[0].startswith("Open ") and lines[-1].startswith("Press Enter"), "Desktop failed.")
            keys = {user: line.split()[-1] for user, line in zip(["robin", "morgan"], lines[1:])}
            if mode == "containers-check":
                verify(keys, sample)
            else:
                print(*lines[:3], "Type check to probe running samples or press Enter to discard the guest.",
                      sep="\n", flush=True)
                for line in sys.stdin:
                    if not line.strip():
                        break
                    if line.strip() == "check":
                        client = Client("robin", keys["robin"])
                        running = [app for app in client.request()["view"]["instances"] if app["state"] == "running"]
                        if not running:
                            print("No running services.", flush=True)
                        for app in running:
                            probe(app)
                        client.request("DELETE", "/api/v1/session", expected=204)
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
