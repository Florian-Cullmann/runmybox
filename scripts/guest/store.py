"""Disposable, offline store review. Run only through the guest launcher."""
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
if (mode not in ("store", "store-check") or socket.gethostname() != "lima-review" or os.getuid() != 0
        or sp.check_output(["ip", "route"]) or sp.check_output(["ip", "-6", "route"])
        or Path("/Users").exists() or Path("/Volumes").exists()):
    sys.exit("Use the disposable, isolated Debian guest.")

base = Path("/run/runmybox")
desktop = Path("/srv/desktop")
root = base / "store"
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
    image, layer = sp.check_output(["setpriv", "--reuid=boxhelper", "--regid=boxhelper", "--clear-groups",
                                    "--no-new-privs", "/usr/local/bin/store-fixture"], cwd=root, text=True).split()
    require(all(re.fullmatch(r"sha256:[0-9a-f]{64}", pin) for pin in (image, layer)), "Invalid fixture.")
    (root / "feed").rename(base / "disconnected")
    (base / "disconnected").chmod(0)
    os.chown(base / "disconnected", 0, 0)
    for path in [*root.rglob("*"), root]:
        os.chown(path, 0, helper.pw_gid)
        path.chmod(0o550 if path.is_dir() else 0o440)
    archive = sp.check_output(["tar", "-C", root, "-cf", "-", "manifest.json", "images/" + image[7:],
                               "images/" + layer[7:]])
    docker("image", "load", input=archive)
    info, = json.loads(docker("image", "inspect", image))
    require(info["Id"] == image and info["RootFS"]["Layers"] == [layer]
            and info["Config"]["Labels"]["org.opencontainers.image.version"] == "1.4.2", "Image mismatch.")
    print("Signed sample cache offline. Docker image", image, "with verified layer", layer)
    return image, root / "images" / layer[7:]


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


def check_web(admin, member, app, embed):
    instance = app["instance"]["id"]
    info = "/api/v1/web-apps/" + instance
    member.call(info, expected=403)
    require(app["web"] and admin.call(info) == {"name": app["name"], "embed": embed}, "Wrong web policy.")
    client = http.client.HTTPSConnection("127.0.0.1", 8443, context=admin.tls, timeout=10)
    try:
        client.request("GET", "/web-apps/" + instance, headers={
            "Cookie": admin.cookie, "Sec-Fetch-Site": "same-origin", "Sec-Fetch-Mode": "navigate",
            "Sec-Fetch-Dest": "iframe" if embed else "document"})
        page = client.getresponse()
        policy = page.getheader("Content-Security-Policy")
        require(page.status == 200 and "<title>" + app["name"] + "</title>" in page.read().decode()
                and "sandbox;" in policy and ("frame-ancestors 'self'" if embed else "frame-ancestors 'none'") in policy
                and page.getheader("X-Frame-Options") == (None if embed else "DENY"), "Unsafe web response.")
    finally:
        client.close()


def probe(app, image):
    i = app["instance"]
    details, = json.loads(docker("inspect", "runmybox-" + i["id"]))
    host = details["HostConfig"]
    require(app["version"] == "1.4.2" and app["revision"] == "3" and details["State"]["Running"]
            and host["NetworkMode"] == "none" and not host["Privileged"] and not host["PortBindings"]
            and host["ReadonlyRootfs"] and "ALL" in host["CapDrop"]
            and details["Config"]["User"] == app["identity"] == "{uid}:{uid}".format(**i)
            and details["Image"] == image == i["definition"]["services"]["app"]["image"], "Invalid service.")
    if i["folder"]:
        mount, = details["Mounts"]
        require(mount["Destination"] == "/data/field-notes" and mount["Source"] == str(note.parent)
                and not mount["RW"], "Invalid reader.")
    else:
        require(not details["Mounts"], "Unexpected access.")
    # No host publication and no desktop session inside the service.
    cmd = ["nsenter", "--target", str(details["State"]["Pid"]), "--net", "--", "python3", "-c",
           'import http.client; c=http.client.HTTPConnection("127.0.0.1",8080,timeout=2); '
           'c.request("GET","/health"); print(c.getresponse().read().decode())']
    version, ticks, interval, access = sp.check_output(cmd, timeout=4).decode().split()
    require(version == app["version"] and interval == app["interval"]
            and access == ("read" if i["folder"] else "none"), "Probe mismatch.")
    print(f'{app["name"]} {version} r{app["revision"]}, ticks {ticks}, interval {interval}s, data {access}.')
    return int(ticks)


def verify(keys, image, layer):
    admin = Client("robin", keys["robin"])
    member = Client("morgan", keys["morgan"])
    offers = {item["id"]: item for item in admin.call()["view"]["offers"]}

    def install(name):
        return {"action": "install", "package": name, "offer": offers[name]["key"]}

    def denied(client, command, status, code):
        require(client.call(body=command, expected=status)["code"] == code, "Wrong failure.")

    before = hashlib.sha256(note.read_bytes()).hexdigest()
    denied(member, install("clock"), 403, "ACCESS_DENIED")
    member.logout()
    clock, = admin.call(body=install("clock"))["view"]["installed"]
    first = probe(clock, image)
    denied(admin, install("reader"), 400, "SETTING_REQUIRED")
    reader = dict(install("reader"), interval="5")
    denied(admin, reader, 403, "APPROVAL_REQUIRED")
    denied(admin, install("report"), 409, "PORT_BUSY")
    denied(admin, install("timer"), 409, "MANIFEST_UNAVAILABLE")
    reader["action"] = "review"
    approval = admin.call(body=reader)["review"]
    withheld = layer.with_suffix(".withheld")
    layer.rename(withheld)
    try:
        denied(admin, {"action": "confirm", "token": approval["token"]}, 409, "LAYER_UNAVAILABLE")
    finally:
        withheld.rename(layer)
    require(hashlib.sha256(note.read_bytes()).hexdigest() == before and
            docker("ps", "-a", "--format", "{{.Names}}") == "runmybox-" + clock["instance"]["id"],
            "A denial changed data or the deployment.")
    print("Rights, missing setting, unapproved access, busy port, missing manifest and withheld layer denied.")
    print("Existing reader data unchanged, SHA-256:", before)
    approval = admin.call(body=reader)["review"]
    submit = {"action": "confirm", "token": approval["token"]}
    admin.call(body=submit)
    denied(admin, submit, 409, "REVIEW_EXPIRED")
    member = Client("morgan", keys["morgan"])
    running, granted = admin.call()["view"]["installed"]
    check_web(admin, member, running, True)
    check_web(admin, member, granted, False)
    member.logout()
    admin.logout()
    admin.call("/api/v1/web-apps/" + running["instance"]["id"], expected=401)
    time.sleep(1.1)
    fresh = Client("robin", keys["robin"])
    running, granted = fresh.call()["view"]["installed"]
    require(running["instance"]["id"] == clock["instance"]["id"] and probe(running, image) > first,
            "Original service did not survive logout.")
    probe(granted, image)
    review = fresh.call(body={"action": "withdraw", "package": granted["instance"]["id"]})["review"]
    fresh.call(body={"action": "confirm", "token": review["token"]})
    fresh.call("/api/v1/web-apps/" + granted["instance"]["id"], expected=403)
    require(docker("ps", "-a", "--format", "{{.Names}}") == "runmybox-" + clock["instance"]["id"]
            and hashlib.sha256(note.read_bytes()).hexdigest() == before, "Withdrawal changed existing data.")
    worker = fresh.call(body=install("worker"))["view"]["installed"][-1]
    require(worker["id"] == "worker" and not worker.get("web"), "Unexpected launch action.")
    fresh.call("/api/v1/web-apps/" + worker["instance"]["id"], expected=403)
    probe(worker, image)
    fresh.logout()
    print("Clock frame, tab-only reader, headless worker and denied web access passed.")
    print("Post-logout probes, one-use approval, service isolation and withdrawal passed.")


def run(image, layer):
    web, worker = socket.socketpair()
    helper = sp.Popen(as_user("boxhelper") + ["/usr/local/bin/container-helper", "store"], stdin=worker, stdout=worker)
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
            if mode == "store-check":
                verify(keys, image, layer)
            else:
                print(*lines[:3], "Type check to probe services or press Enter to discard the guest.", sep="\n")
                for line in sys.stdin:
                    if not line.strip():
                        break
                    if line.strip() == "check":
                        client = Client("robin", keys["robin"])
                        for app in client.call()["view"]["installed"]:
                            if app["instance"]["state"] == "running":
                                probe(app, image)
                        client.logout()
        finally:
            service.communicate("\n", timeout=10)
    finally:
        helper.terminate()
        helper.wait(timeout=5)


with (base / "daemon.log").open("x") as log, socket.socket() as busy:
    busy.bind(("127.0.0.1", 18080))
    busy.listen(1)
    daemon = sp.Popen(["dockerd", "--bridge=none", "--iptables=false", "--ip6tables=false",
                       "--ip-forward=false", "--ip-masq=false", "--userland-proxy=false",
                       "--storage-driver=vfs"], stdout=log, stderr=log)
    try:
        run(*prepare(daemon))
    finally:
        daemon.terminate()
        daemon.wait(timeout=20)
