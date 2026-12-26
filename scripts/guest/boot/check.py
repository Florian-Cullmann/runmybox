"""One disposable, offline QEMU review. No disk paths are accepted."""
import hashlib
import http.client
import json
import os
from pathlib import Path
import re
import runpy
import secrets
import signal
import socket
import ssl
import subprocess
import time

EFI = Path("BOOTAA64.EFI")
SITE = Path("ui/dist")
SAMPLE = b"RunMyBox boot fixture\n" * 32768
LEDGER = json.dumps({"entries": [12, 1, 3], "total": 16}).encode()
SESSION = "/api/v1/session"
LAYOUT = "/api/v1/desktop/layout"
PREFERENCES = {"theme": "dark", "wallpaper": "iris"}


def run(*args):
    subprocess.run(args, check=True)


def digest(path):
    with open(path, "rb") as stream:
        return hashlib.file_digest(stream, "sha256").hexdigest()


def new_image(name, mib):
    with open(name, "xb") as image:
        image.truncate(mib << 20)


def prepare(updates=False):
    Path("files").mkdir()
    Path("files/sample").write_bytes(SAMPLE)
    if updates:
        Path("files/ledger.json").write_bytes(LEDGER)
        Path("files/drives.json").write_text(json.dumps({"state": "rmb-state", "data": "rmb-data"}))
    if Path("deployment").is_dir():
        Path("files").chmod(0o755)
        for name in ("sample", "ledger.json"):
            Path("files", name).chmod(0o444)
    Path("seed/local").mkdir(parents=True)
    run("openssl", "req", "-x509", "-newkey", "ec", "-pkeyopt", "ec_paramgen_curve:prime256v1",
        "-nodes", "-days", "1", "-subj", "/CN=127.0.0.1", "-addext", "subjectAltName=IP:127.0.0.1",
        "-addext", "basicConstraints=critical,CA:FALSE", "-keyout", "seed/local/key.pem",
        "-out", "seed/local/cert.pem")
    for disk, source in [("data.img", "files"), ("state.img", "seed")]:
        new_image(disk, 32)
        run("mke2fs", "-q", "-t", "ext4", "-d", source, disk)
    Path("seed/local/key.pem").unlink()
    Path("data.img").chmod(0o400)
    print("Sample SHA-256", digest("files/sample"))
    print("Data image SHA-256", digest("data.img"))


def stick(name):
    new_image(name, 64)
    run("mformat", "-i", name, "::")
    run("mmd", "-i", name, "::/EFI", "::/EFI/BOOT")
    run("mcopy", "-i", name, EFI, "::/EFI/BOOT")
    Path(name).chmod(0o400)
    print(name, "SHA-256", digest(name))


def desktop(stream, code, password, previous, checks):
    # The other end of this private serial channel connects to guest loopback.
    tls = ssl.create_default_context(cafile="seed/local/cert.pem")
    stream.settimeout(90 if checks else 30)
    client = http.client.HTTPSConnection("127.0.0.1", 8443, context=tls)
    client.sock = tls.wrap_socket(stream, server_hostname=client.host)
    headers = {"Origin": "https://127.0.0.1:8443", "Content-Type": "application/json"}

    def request(method, path, body=None, expected=200):
        if isinstance(body, bytes):
            client.request(method, path, body, {**headers, "Content-Type": "application/octet-stream"})
        else:
            client.request(method, path, None if body is None else json.dumps(body), headers)
        response = client.getresponse()
        data = response.read()
        allowed = expected if isinstance(expected, tuple) else (expected,)
        assert response.status in allowed, (method, path, response.status)
        for value in response.headers.get_all("Set-Cookie", []):
            cookie = value.split(";")[0]
            if not cookie.endswith("="):
                headers["Cookie"] = cookie
        return data

    if previous:
        headers["Cookie"] = previous
        request("GET", SESSION, expected=401)
    page = request("GET", "/login")
    form = b"setup" if code else b"login"
    token = re.search(rb'name="runmybox-' + form + rb'" content="([^"]+)"', page)
    assert token
    headers["X-CSRF-Token"] = token[1].decode()
    credentials = {"username": "reviewer", "password": password}
    if code:
        credentials["code"] = code
    else:
        request("POST", SESSION + "/setup", credentials, 409)
    auth = json.loads(request("POST", SESSION + ("/setup" if code else ""), credentials))
    assert auth["user"] == "reviewer"
    headers["X-CSRF-Token"] = auth["csrf"]
    assert request("GET", "/") == (SITE / "index.html").read_bytes()
    assets = list((SITE / "assets").iterdir())
    assert any(path.suffix == ".js" for path in assets)
    for path in assets:
        assert request("GET", "/assets/" + path.name) == path.read_bytes()
    access = json.loads(request("GET", "/api/v1/access"))
    if not checks:
        assert access["users"] == [{"name": "reviewer", "active": True, "admin": True}]
        folder, = access["folders"]
        assert folder["private"]
        note = request("GET", "/api/v1/access/folders/" + folder["id"])
        assert json.loads(note)["text"] == "Private notes for reviewer.\n"
    if code:
        request("PUT", LAYOUT, {"version": 1, "revision": 0, "windows": [],
                                "preferences": PREFERENCES}, 204)
    layout = json.loads(request("GET", LAYOUT))
    assert layout["revision"] == 1 and layout["preferences"] == PREFERENCES
    if checks:
        checks.verify(request, headers, access)
    client.close()
    print(f"HTTPS desktop verified, {len(assets)} assets, admin, private note and preferences.")
    return headers["Cookie"]


def counters(control, send, checks):
    # QEMU stays stopped after guest poweroff, retaining firmware-to-shutdown counters.
    with control.makefile("rwb", buffering=0) as qmp:
        def receive():
            return json.loads(qmp.readline())

        def command(name):
            qmp.write(json.dumps({"execute": name}).encode() + b"\n")
            reply = receive()
            while "event" in reply:
                reply = receive()
            assert "return" in reply, name
            return reply["return"]

        assert "QMP" in receive()
        command("qmp_capabilities")
        send("shutdown")
        while True:
            event = receive()
            if event["event"] == "SHUTDOWN":
                assert event["data"]["guest"]
                break
        assert receive()["event"] == "STOP"
        stats = {row["device"]: row["stats"] for row in command("query-blockstats")}
        for name in ("usb", "data", "state"):
            disk = stats[name]
            print(name, "read", disk["rd_bytes"], "written", disk["wr_bytes"], "bytes")
            assert disk["rd_bytes"] > 0
            if name == "data" or (name == "usb" and not checks):
                assert disk["wr_bytes"] == disk["wr_operations"] == 0
            else:
                assert disk["wr_bytes"] > 0
        assert stats["usb"]["rd_bytes"] >= EFI.stat().st_size
        command("quit")


def boot(image, password, previous=None, *, writable=False, missing_state=False, checks=None, fault=None):
    def hashes():
        return (updates["firmware_hash"]() if checks else digest(image)), digest("data.img")
    before = hashes()
    deployment = Path("deployment").is_dir()
    mode = "resume" if previous else "initialize"
    if deployment and checks.restoring:
        mode = "restore"
    if checks and checks.recovery and fault != "trial" and (checks.round in checks.recover_rounds or fault == "accounts"):
        mode = "recover"
    # On a single controlled restart, allow writes to the generated stick to
    # distinguish observed behavior from enforced write protection.
    protection = "off" if writable else "on"
    Path(image).chmod(0o600 if writable else 0o400)
    started = time.monotonic()
    control, qmp = socket.socketpair()
    stream, port = socket.socketpair()
    args = [
        "qemu-system-aarch64", "-machine", "virt,accel=tcg", "-cpu", "max", "-m", "512",
        "-nodefaults", "-nic", "none", "-display", "none", "-serial", "stdio",
        "-bios", "tools/usr/share/qemu-efi-aarch64/QEMU_EFI.fd",
        "-device", "qemu-xhci", "-drive", f"if=none,id=usb,file={image},format=raw,readonly={protection}",
        "-device", "usb-storage,drive=usb,removable=on,bootindex=1",
        "-drive", "if=none,id=data,file=data.img,format=raw,readonly=on",
        "-device", "virtio-blk-pci,drive=data,serial=rmb-data",
        "-device", "virtio-rng-pci", "-device", "virtio-serial-pci",
        "-chardev", f"socket,id=tls,fd={port.fileno()}", "-device", "virtserialport,chardev=tls,name=desktop",
        "-chardev", f"socket,id=qmp,fd={qmp.fileno()}", "-mon", "chardev=qmp,mode=control",
    ]
    if deployment:
        args[args.index("-m") + 1] = "1024"
        args.extend(checks.disks(fault))
    elif not missing_state:
        args.extend(["-no-shutdown", "-drive", "if=none,id=state,file=state.img,format=raw",
                     "-device", "virtio-blk-pci,drive=state,serial=rmb-state"])
    print("Booting", image, "without state" if missing_state else mode, "USB read-only", protection)
    with control, stream, qmp, port, subprocess.Popen(args, pass_fds=(port.fileno(), qmp.fileno()),
            stdin=subprocess.PIPE, stdout=subprocess.PIPE, text=True) as vm:
        qmp.close()
        port.close()
        signal.alarm(360 if deployment else 240 if checks else 120)
        try:
            stage = "firmware"

            def until(marker):
                nonlocal stage
                for line in vm.stdout:
                    if deployment and re.fullmatch(r"Deployment stage: [a-zA-Z ]+", line.strip()):
                        stage = line.strip()

                    if checks and (password in line or checks.member in line):
                        raise RuntimeError("Credential echoed on console")
                    if fault == "accounts" and any(word in line for word in ("Administrator name", "One-time setup code", "Open https://")):
                        raise RuntimeError("Damaged accounts reached sign-in")
                    if checks and any(word in line for word in ("insmod:", "Trial failed", "unavailable", "mount:", "not found", "failed:", "error:", "permission denied", "mdadm:", "cannot ", "No such file", "NT_STATUS_", "Error loading", "invalid option")):
                        print("Boot diagnostic", line.strip()[:160])
                    if marker in line:
                        return line.strip()
                    if "Boot check stopped" in line or "Kernel panic" in line:
                        break
                raise RuntimeError(f"Boot stopped before {marker} ({stage})")

            def send(command):
                print(command, file=vm.stdin, flush=True)

            def interrupt():
                vm.kill()
                assert vm.wait(timeout=5) == -signal.SIGKILL
                checks.stopped = time.monotonic()
                assert before == hashes()
                print("Interrupted", fault, "with unchanged boot and data hashes.")

            if deployment:
                checks.channel(until, send)
            until("UEFI QEMU QEMU USB")
            if missing_state:
                until("Missing or unexpected disks")
                until("Boot check stopped")
                print("Missing state refused before setup.")
                current = None
            else:
                assert until("/data/sample").split()[0] == digest("files/sample")
                if checks:
                    for name in ("ledger.json", "drives.json"):
                        assert until("/data/" + name).split()[0] == digest("files/" + name)
                until("Boot mode?")
                send(mode)
                if fault == "occupied":
                    until("Nonempty member refused before assembly.")
                    until("Boot check stopped.")
                    return
                if mode == "restore":
                    until("Recovery manifest?")
                    if fault == "manifest":
                        send("0" * 64)
                        until("Archive rejected before mounting restore destinations.")
                        until("Boot check stopped.")
                        return
                    send(checks.seal)
                    assert until("/run/inventory").split()[0] == checks.inventory
                    print("Recovered file contents, owner IDs, groups and modes match.")
                if fault == "trial":
                    until("Starting trial 0.0.3")
                    interrupt()
                    return
                if fault == "accounts":
                    until("check the original state directory and permissions locally. Do not initialize again.")
                    until("Repair or restore its account store locally before choosing resume.")
                    until("Boot check stopped.")
                    print("Damaged accounts refused before sign-in or setup.")
                    return
                if mode == "recover":
                    checks.console(until, send, password)
                until("Open https://")
                assert vm.stdout.readline().strip() == digest_cert()
                code = None if previous else until("One-time setup code").split()[-1]
                until("System ready " + checks.current() if checks else "Type restart")
                send("connect")
                until("Client ready")
                current = desktop(stream, code, password, previous, checks)
                if fault == "exhaust":
                    send("exhaust")
                    until("No space left on device")
                    until("Boot volume full. No desktop.")
                    interrupt()
                    return current
                counters(control, send, checks)
                if checks:
                    assert until("Supervisor exit").split()[-1] == ("42" if checks.target() else "0")
                for key in () if checks else ("MemTotal:", "MemAvailable:", "VmHWM:", "VmRSS:"):
                    print(until(key))
                if deployment:
                    checks.finish()
                until("Disks clean")
            assert vm.wait(timeout=5) == 0
        finally:
            signal.alarm(0)
            if vm.poll() is None:
                vm.kill()
    assert before == hashes()
    print("USB firmware" if checks else "USB", f"and data hashes unchanged after {time.monotonic()-started:.1f} s.")
    return current


def digest_cert():
    der = ssl.PEM_cert_to_DER_cert(Path("seed/local/cert.pem").read_text())
    return hashlib.sha256(der).hexdigest().upper()


def timeout(*_):
    raise TimeoutError("Boot exceeded its time limit")


if __name__ == "__main__":
    if not __debug__ or os.getuid() != 1100 or Path.cwd() != Path("/var/tmp/boot"):
        raise SystemExit("Use the disposable boot launcher.")
    signal.signal(signal.SIGALRM, timeout)
    password = secrets.token_urlsafe(24)
    if Path("supervisor").is_file():
        updates = runpy.run_path("updates.py")
        if Path("deployment").is_dir():
            test = runpy.run_path("deployment/review.py", init_globals={"updates": updates})
            test["run_review"](prepare, boot, new_image, run, password)
        else:
            updates["run_review"](prepare, boot, new_image, run, password)
        raise SystemExit(0)
    prepare()
    stick("first.img")
    ticket = boot("first.img", password)
    ticket = boot("first.img", password, ticket, writable=True)
    stick("replacement.img")
    boot("replacement.img", password, ticket, missing_state=True)
    boot("replacement.img", password, ticket)
