"""Isolated guest launcher and independent probes for generated data only."""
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
    # Construct only this static binary and an empty mount point, in Debian.
    (base / "data").mkdir()
    layers = sp.check_output(["tar", "--mtime=@0", "-C", base, "-cf", "-", "sample", "data"])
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
    if instance["folder"]:
        mount, = details["Mounts"]
        require(mount["Destination"] == "/data" and not mount["RW"]
                and mount["Source"] == "/srv/container-data/field-notes", "Unexpected data grant.")
    else:
        require(not details["Mounts"], "Unexpected mount.")
    # Enter the network namespace only. No desktop cookie or host port.
    cmd = ["nsenter", "--target", str(details["State"]["Pid"]), "--net", "--", "python3", "-c",
           'import http.client; c=http.client.HTTPConnection("127.0.0.1",8080,timeout=2); '
           'c.request("GET","/health"); print(c.getresponse().read().decode())']
    ticks, access, interval = sp.check_output(cmd, timeout=4).decode().split()
    require(access == ("read" if instance["folder"] else "none"), "Reader access differs from policy.")
    print(f"Independent probe: running, ticks {ticks}, interval {interval}s, data {access}.", flush=True)
    return int(ticks)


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
    admin.commit("removeGroup", target=group["id"])
    member = Client("morgan", keys["morgan"])
    member.post("install", 403, definition=text)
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
