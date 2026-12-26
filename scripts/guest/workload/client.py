"""Unprivileged clients in the peer namespace. One worker per active identity."""
import base64
from concurrent.futures import ThreadPoolExecutor
import hashlib
import json
import os
from pathlib import Path
import re
import ssl
import sys
import threading
import time
import urllib.error
import urllib.request

from samba import NTSTATUSError, credentials, ntstatus
from samba.samba3 import libsmb_samba_internal as smb, param

if (not __debug__ or os.geteuid() == 0 or len(sys.argv) != 3 or sys.argv[1] not in ("reference", "restarted")
        or sys.argv[2] not in ("safari", "--api-only")):
    sys.exit("Use the unprivileged workload peer with checks enabled.")
first = sys.argv[1] == "reference"
keys = json.loads(input())
server = "192.0.2.1"
origin = f"https://{server}:8443"
cert = "/opt/runmybox-lan/cert.pem"
tls = ssl.create_default_context(cafile=cert)
payload = bytes(range(256)) * 2048
sample = payload[::-1]
extras = ("aspen", "birch", "cedar")


class Session:
    def __init__(self, user):
        self.http = urllib.request.build_opener(urllib.request.ProxyHandler({}),
                urllib.request.HTTPSHandler(context=tls), urllib.request.HTTPCookieProcessor())
        with self.http.open(origin + "/login", timeout=8) as response:
            token = re.search(rb'name="runmybox-login" content="(.*?)"', response.read())[1].decode()
        self.headers = {"Origin": origin, "Content-Type": "application/json", "X-CSRF-Token": token}
        reply = self.call("session", dict(username=user, password=keys["web"][user]))
        assert reply["user"] == user
        self.headers["X-CSRF-Token"] = reply["csrf"]

    def call(self, path, body=None, status=200, method=None):
        data = None if body is None else json.dumps(body).encode()
        request = urllib.request.Request(origin + "/api/v1/" + path, data, self.headers, method=method)
        try:
            response = self.http.open(request, timeout=8)
        except urllib.error.HTTPError as error:
            response = error
        with response:
            assert response.status in (status if isinstance(status, tuple) else (status,)), (path, response.status)
            if response.status != 200:
                return
            if path == "shares":
                assert "X-RunMyBox-Sharing" not in response.headers
            return response.read() if path.endswith("/content") else json.load(response)


def connect(share):
    config = param.get_context()
    config.load("/opt/runmybox-lan/lan.conf")
    auth = credentials.Credentials()
    auth.guess(config)
    auth.set_username("river")
    auth.set_password(keys["smb"]["river"])
    auth.set_domain("WORKGROUP")
    return smb.Conn(server, share, config, auth)


def prepare():
    admin = Session("hazel")
    with admin.http.open(origin + "/", timeout=8) as response:
        assert response.url == origin + "/"
        assets = re.findall(r'(?:src|href)="([^"]+)"', response.read().decode())
    assert any(path.endswith(".js") for path in assets) and any(path.endswith(".css") for path in assets)
    for path in assets:
        assert path.startswith("/assets/")
        with admin.http.open(origin + path, timeout=8) as response:
            assert response.url == origin + path and response.read()
    assert set(admin.call("shares")) == {"hazel", "inbox", "transfers"}
    admin.call("links", status=404)
    admin.call("shares/river/entries", status=404)
    try:
        connect("hazel")
    except NTSTATUSError as error:
        assert error.args[0] in (ntstatus.NT_STATUS_ACCESS_DENIED, ntstatus.NT_STATUS_BAD_NETWORK_NAME)
    else:
        raise AssertionError("Private SMB share exposed")
    if first:
        for name in extras:
            admin.call("access/users", dict(name=name, password=keys["web"][name]))
        admin.call("files/create", dict(share="transfers", name="Desktop.bin",
                                        content=base64.b64encode(sample).decode()))
        connect("inbox").savefile("Peer.bin", payload)
        # SMB can acknowledge close before FUSE releases the writer. Retry
        # only this initial metadata check, never a timed request or write.
        deadline = time.monotonic() + 2
        while not admin.call("shares/inbox/entries/Peer.bin", status=(200, 409)):
            assert time.monotonic() < deadline, "SMB writer still busy"
            time.sleep(.02)
    assert connect("transfers").loadfile("Desktop.bin") == sample
    assert admin.call("shares/inbox/entries/Peer.bin/content") == payload
    sessions = []
    for name in extras:
        session = Session(name)
        assert session.call("shares") == []
        session.call("shares/inbox/entries", status=404)
        layout = session.call("desktop/layout")
        assert not layout.get("canMonitor") and (layout["revision"] == 0) == first
        sessions.append(session)
    return admin, sessions


def elapsed(start):
    return round((time.perf_counter() - start) * 1000, 3)


def desktop():
    assert admin.call("desktop/layout")["canMonitor"]
    start = time.perf_counter()
    files = admin.call("shares/inbox/entries")
    listing = elapsed(start)
    assert any(item["name"] == "Peer.bin" and item["size"] == len(payload) for item in files)
    start = time.perf_counter()
    data = admin.call("shares/inbox/entries/Peer.bin/content")
    download = elapsed(start)
    assert data == payload
    return {"entriesMs": listing, "httpsMs": download}


def transfer():
    # The LAN review creates new files only. Read back the previous write
    # after close, avoiding a race with FUSE Release. Check the last one at EOF.
    global previous
    name = f"{sys.argv[1]}-{sequence}.bin"
    start = time.perf_counter()
    drive.savefile(name, payload)
    write = elapsed(start)
    start = time.perf_counter()
    data = drive.loadfile(previous)
    read = elapsed(start)
    assert data == payload
    previous = name
    return {"writeMs": write, "readMs": read}


def preferences(session):
    start = time.perf_counter()
    layout = session.call("desktop/layout")
    before = layout.get("preferences", {}).get("theme")
    layout["preferences"] = {"theme": "dark" if before != "dark" else "light"}
    session.call("desktop/layout", layout, 204, "PUT")
    current = session.call("desktop/layout")
    assert current["preferences"] == layout["preferences"] and current["revision"] == layout["revision"] + 1
    return elapsed(start)


def measure(pool, users):
    # All logins precede the measurement. Synchronize active requests only.
    gate = threading.Barrier(users, timeout=8)

    def start(task, *args):
        gate.wait()
        return task(*args)

    jobs = [pool.submit(start, desktop)]
    if users > 1:
        jobs.append(pool.submit(start, transfer))
    for session in sessions[:max(0, users - 2)]:
        jobs.append(pool.submit(start, preferences, session))
    result = jobs[0].result()
    if users > 1:
        result.update(jobs[1].result())
    result["layoutMs"] = [job.result() for job in jobs[2:]]
    return result


def snapshot():
    cpu = list(map(int, Path("/proc/stat").read_text().splitlines()[0].split()[1:9]))
    memory = {line.split(":")[0]: int(line.split()[1])
              for line in Path("/proc/meminfo").read_text().splitlines()}
    stalled = int(Path("/proc/pressure/memory").read_text().splitlines()[0].split("total=")[1])
    return {"cpu": [cpu[3] + cpu[4], sum(cpu)], "availableKiB": memory["MemAvailable"],
            "swapKiB": memory["SwapTotal"] - memory["SwapFree"], "stallUs": stalled}


admin, sessions = prepare()
drive = connect("river")
previous = "Initial.bin"
if first:
    drive.savefile(previous, payload)
else:
    assert drive.loadfile(previous) == payload
hello = {"sha256": hashlib.sha256(payload).hexdigest(), "bytes": len(payload)}
if sys.argv[2] == "safari":
    hello.update(login=keys["web"]["hazel"], cert=Path(cert).read_text())
print(json.dumps(hello))
with ThreadPoolExecutor(max_workers=5) as pool:
    sequence = 0
    for line in sys.stdin:
        users = int(line)
        assert 0 <= users <= 5
        if users:
            sequence += 1
        print(json.dumps(measure(pool, users) if users else snapshot()))
assert drive.loadfile(previous) == payload
for session in [admin, *sessions]:
    session.call("session", status=204, method="DELETE")
    session.call("session", status=401)
