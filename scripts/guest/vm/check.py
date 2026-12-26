"""Exercise the local HTTPS desktop and a private guest from inside Lima."""
from contextlib import contextmanager
import hashlib
import http.client
import json
import os
from pathlib import Path
import re
import secrets
import socket
import ssl
import subprocess as sp
import sys
import time

ORIGIN = "https://127.0.0.1:8443"
VM = "/api/v1/vm"
SESSION = "/api/v1/session"


class Client:
    def __init__(self, name, password):
        self.tls = ssl.create_default_context(cafile="cert.pem")
        self.headers = {"Origin": ORIGIN, "Content-Type": "application/json"}
        page = self.call("GET", "/login")
        csrf = re.search(rb'name="runmybox-login" content="([^"]+)"', page)
        assert csrf
        self.headers["X-CSRF-Token"] = csrf[1].decode()
        auth = self.call("POST", SESSION, dict(username=name, password=password))
        assert auth["user"] == name
        self.headers["X-CSRF-Token"] = auth["csrf"]

    def call(self, method="GET", path=VM, payload=None, expected=200):
        con = http.client.HTTPSConnection("127.0.0.1", 8443, timeout=10, context=self.tls)
        try:
            con.request(method, path, None if payload is None else json.dumps(payload), self.headers)
            response = con.getresponse()
            body = response.read()
            assert response.status == expected, (method, path, response.status)
            for value in response.headers.get_all("Set-Cookie", []):
                cookie = value.split(";")[0]
                if not cookie.endswith("="):
                    self.headers["Cookie"] = cookie
            return body if path == "/login" or not body else json.loads(body)
        finally:
            con.close()

    def wait(self, state):
        deadline = time.monotonic() + 95
        while time.monotonic() < deadline:
            view = self.call()
            if view["state"] == state:
                return view
            assert view["state"] in ("starting", "stopping", "creating"), view["state"]
            time.sleep(.25)
        raise TimeoutError("Missing VM state " + state)


@contextmanager
def desktop(profile, first):
    path = Path(profile + ".keys")
    if first:
        with path.open("x") as f:
            print(secrets.token_urlsafe(24), secrets.token_urlsafe(24), file=f)
    keys = path.read_text().split()
    env = dict(os.environ, LD_LIBRARY_PATH=str(Path.cwd() / "tools/usr/lib/aarch64-linux-gnu"),
               RUNMYBOX_VM_REVIEW=profile, RUNMYBOX_VM_NEW="yes" if first else "no")
    with sp.Popen(["./desktop.test", "-test.run=^TestVMDebian$", "-test.timeout=25m"],
                  stdin=sp.PIPE, stdout=sp.PIPE, text=True, env=env) as server:
        try:
            line = server.stdout.readline().strip()
            if line != "VM test desktop ready":
                raise RuntimeError("The test desktop did not start: " + line[:120])
            yield keys
        finally:
            server.communicate("\n", timeout=40)
            assert server.returncode == 0


def check(profile, network, first, foreign):
    with desktop(profile, first) as keys:
        actor = Client(profile, keys[0])
        member = Client("member", keys[1])
        member.call(expected=403)
        member.call("POST", payload=dict(action="create", network="off"), expected=403)
        actor.call("POST", payload=dict(action="create", network="bridged"), expected=400)
        actor.call("POST", payload=dict(action="create", network="off", path="/dev/vda"), expected=400)
        status = actor.call()
        assert status["kvm"] == "KVM_UNAVAILABLE"
        if first:
            assert status["state"] == "empty"
            assert actor.call("POST", payload=dict(action="create", network=network))["state"] == "creating"
            status = actor.wait("stopped")
        assert status["state"] == "stopped" and status["network"] == network
        identity = status["id"]
        expected = hashlib.sha256(f"Debian ARM64 test file\n{identity}\n".encode()).hexdigest()
        actor.call("POST", payload=dict(action="create", network=network), expected=409)
        for action in ("inspect", "start", "stop"):
            member.call("POST", payload=dict(action=action, id=identity), expected=403)
            if foreign:
                actor.call("POST", payload=dict(action=action, id=foreign), expected=403)
        op = dict(action="start", id=identity)
        assert actor.call("POST", payload=op)["state"] == "starting"
        actor.call("POST", payload=op, expected=409)
        running = actor.wait("running")
        assert running["digest"] == expected and running["network"] == network
        assert running.get("retained", False) == (not first)
        stop = dict(action="stop", id=identity)
        member.call("POST", payload=stop, expected=403)
        actor.call("DELETE", SESSION, expected=204)
        actor.call("POST", payload=stop, expected=401)
        actor = Client(profile, keys[0])
        assert actor.call() == running
        assert actor.call("POST", payload=stop)["state"] == "stopping"
        assert actor.wait("stopped")["digest"] == expected
        actor.call("POST", payload=stop, expected=409)
        print("TCG", profile, network, "written" if first else "retained", expected, "clean stop")
        return identity


def exercise(first):
    boot = Path("/proc/sys/kernel/random/boot_id").read_text()
    record = Path("expected.json")
    before = {} if first else json.loads(record.read_text())
    if not first:
        assert before["boot"] != boot
    owner = check("owner", "off", first, before.get("other"))
    other = check("other", "isolated", first, owner)
    assert owner != other
    if first:
        with record.open("x") as f:
            json.dump(dict(boot=boot, owner=owner, other=other), f)
    else:
        assert (owner, other) == (before["owner"], before["other"])
        print("Host boot changed. Both VM identities, files and access decisions matched.")


def interactive():
    cert = ssl.PEM_cert_to_DER_cert(Path("cert.pem").read_text())
    with desktop("demo", True) as keys:
        Client("demo", keys[0]).call()
        print("Open", ORIGIN, "in Safari. Check certificate SHA-256", hashlib.sha256(cert).hexdigest().upper())
        print("Temporary administrator demo", keys[0])
        print("Temporary member member", keys[1])
        print("Press Enter to discard the test host and all generated disks.")
        sys.stdin.readline()


if __name__ == "__main__":
    if not __debug__ or os.getuid() != 1100 or Path.cwd() != Path("/var/tmp/vm-review") or socket.gethostname() != "lima-review":
        raise SystemExit("Use the disposable VM launcher.")
    os.umask(0o077)
    assert os.popen("ip route; ip -6 route").read() == ""
    if sys.argv[1:] == ["interactive"]:
        interactive()
    else:
        assert sys.argv[1:] in (["before"], ["after"])
        exercise(sys.argv[1] == "before")
