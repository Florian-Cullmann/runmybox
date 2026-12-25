"""Start the isolated storage review. Only the helper sees the private test mount."""
import json
import os
from pathlib import Path
import re
import socket
import ssl
import subprocess as sp
import sys
import time
import urllib.error
import urllib.request

base = Path("/run/runmybox")
desktop = Path("/srv/desktop")
origin = "https://127.0.0.1:8443"


def require(condition, message):
    if not condition:
        raise RuntimeError(message)


def wait_for_desktop():
    # The console banner precedes ListenAndServeTLS. Never retry a mutation.
    tls = ssl.create_default_context(cafile=str(desktop / "cert.pem"))
    deadline = time.monotonic() + 5
    while True:
        try:
            with socket.create_connection(("127.0.0.1", 8443), timeout=3) as sock:
                with tls.wrap_socket(sock, server_hostname="127.0.0.1"):
                    return tls
        except ConnectionRefusedError:
            if time.monotonic() >= deadline:
                raise
            time.sleep(0.05)


def sign_in(user, password, tls):
    http = urllib.request.build_opener(urllib.request.ProxyHandler({}),
            urllib.request.HTTPSHandler(context=tls), urllib.request.HTTPCookieProcessor())
    headers = {"Origin": origin, "Content-Type": "application/json"}

    def call(path="storage", body=None, status=200):
        data = None if body is None else json.dumps(body).encode()
        request = urllib.request.Request(origin + "/api/v1/" + path, data=data, headers=headers)
        try:
            response = http.open(request, timeout=5)
        except urllib.error.HTTPError as error:
            response = error
        with response:
            require(response.status == status, f"{path} returned {response.status}, expected {status}")
            return json.load(response)

    page = http.open(origin + "/login", timeout=5).read()
    headers["X-CSRF-Token"] = re.search(rb'name="runmybox-login" content="(.*?)"', page)[1].decode()
    headers["X-CSRF-Token"] = call("session", dict(username=user, password=password))["csrf"]
    return call


def check(lines, tls):
    admin = sign_in("robin", lines[1].split()[-1], tls)
    sign_in("morgan", lines[2].split()[-1], tls)(status=403)
    before = admin()["view"]
    target, small = before["drives"][3:]
    require(before["health"] == "healthy" and target["role"] == "candidate" and small["role"] == "small",
            "Unexpected starting drives")
    error = admin("storage/review", dict(target=small["id"]), 409)
    require(error["code"] == "INSUFFICIENT_WORKSPACE", "Wrong capacity refusal")

    def review():
        token = admin("storage/review", dict(target=target["id"]))["token"]
        return dict(target=target["id"], token=token)

    approval = review()
    # Leave the review open across delayed member metadata writes.
    time.sleep(5)
    admin("storage/cancel", approval)
    admin("storage/confirm", dict(**approval, acknowledge=True), 409)
    require(admin()["view"] == before, "Cancellation changed the array")
    stale = review()
    admin("access/groups", dict(name="Reviewers"))
    admin("storage/confirm", dict(**stale, acknowledge=True), 409)
    approval = dict(**review(), acknowledge=True)
    admin("storage/confirm", dict(approval, target=small["id"]), 409)
    print("Member, workspace, cancellation, replay, policy and target checks passed.")
    approval = dict(**review(), acknowledge=True)
    view = admin("storage/confirm", approval)["view"]
    admin("storage/confirm", approval, 409)
    phases = set()
    deadline = time.monotonic() + 150
    while view["phase"] != "done":
        require(view["phase"] != "failed" and time.monotonic() < deadline, "Expansion failed or timed out")
        phases.add(view["phase"])
        time.sleep(0.1)
        view = admin()["view"]
    require("adding" in phases and "reshaping" in phases and view["health"] == "healthy"
            and view["verified"] == 96 and view["capacity"] > before["capacity"]
            and view["available"] > before["available"] and view["drives"][3]["role"] == "member",
            "Expansion not verified")
    admin("storage/review", dict(target=target["id"]), 409)
    print("Observed stages", sorted(phases), "projected bytes", before["projected"], "actual", view["capacity"])


def run(mode):
    tools = "/var/tmp/storage-tools/usr"
    env = {"PATH": f"{tools}/sbin:{tools}/bin:/usr/sbin:/usr/bin",
           "LD_LIBRARY_PATH": tools + "/lib/aarch64-linux-gnu"}
    web, worker = socket.socketpair()
    helper = sp.Popen(["unshare", "--net", "--mount", "--propagation", "private",
                       "python3", "-I", "-u", base / "storage_worker.py", str(worker.fileno())],
                      pass_fds=(worker.fileno(),), stdin=sp.DEVNULL, env=env)
    worker.close()
    try:
        web.settimeout(180)
        require(web.recv(6, socket.MSG_WAITALL) == b"READY\n", "Storage setup failed")
        web.settimeout(None)
        service = sp.Popen(["setpriv", "--reuid=runmybox", "--regid=runmybox", "--init-groups",
                            "--no-new-privs", "./runmybox", "-review", "-storage-fd", str(web.fileno())],
                           cwd=desktop, pass_fds=(web.fileno(),), stdin=sp.PIPE, stdout=sp.PIPE, text=True)
        web.close()
        try:
            lines = [service.stdout.readline().strip() for _ in range(4)]
            require(lines[0].startswith("Open ") and lines[-1].startswith("Press Enter"), "Desktop failed")
            tls = wait_for_desktop()
            if mode == "storage-check":
                check(lines, tls)
            else:
                print(*lines, sep="\n", flush=True)
                sys.stdin.readline()
        finally:
            service.communicate("\n", timeout=10)
        require(service.returncode == 0, "Desktop failed")
    finally:
        web.close()
        require(helper.wait(timeout=180) == 0, "Storage helper failed")


if __name__ == "__main__":
    require(sys.argv[1:] in (["storage"], ["storage-check"]) and os.getuid() == 0
            and socket.gethostname() == "lima-review" and not sp.check_output(["ip", "route"])
            and not sp.check_output(["ip", "-6", "route"]) and not Path("/Users").exists()
            and not Path("/Volumes").exists(), "Use the isolated Debian guest")
    os.umask(0o077)
    run(sys.argv[1])
