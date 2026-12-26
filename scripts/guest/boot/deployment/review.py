"""One offline USB system, two client protocols, a failed member and a clean restore."""
import base64
import hashlib
import json
from pathlib import Path
import re
import time

MEMBERS = {"A": 48, "B": 64, "C": 80, "D": 80}
WEB = bytes(range(256)) * 1024
AFTER = b"Confirmed with one missing member.\n"
FILES = "/api/v1/shares/transfers/entries/"
HEALTH = "/api/v1/health"
UPLOADS = "/api/v1/files/uploads/transfers"


def disk_args(restoring, saving, occupied=False):
    assert sum((restoring, saving, occupied)) <= 1
    family = "clean" if restoring else "source"
    state = "clean.img" if restoring else "state.img"
    serial = "rmb-new" if restoring else "rmb-state"
    args = ["-no-shutdown", "-drive", f"if=none,id=state,file={state},format=raw",
            "-device", f"nvme,drive=state,serial={serial}"]
    for name in MEMBERS:
        image = "occupied.img" if occupied and name == "A" else f"{family}-{name}.img"
        args += ["-drive", f"if=none,id={name},file={image},format=raw",
                 "-device", f"virtio-blk-pci,drive={name},serial={family}-{name}"]
    if saving or restoring:
        ro = "on" if restoring else "off"
        args += ["-drive", f"if=none,id=vault,file=vault.img,format=raw,readonly={ro}",
                 "-device", "virtio-blk-pci,drive=vault,serial=rmb-vault"]
    return args


def levels(request):
    view = json.loads(request("GET", HEALTH))
    assert view["source"] == "pool"
    assert all(not c.get("stale") for c in view["checks"])
    return {c["resource"]: c["level"] for c in view["checks"]}


def await_close(request, name):
    # SMB may have acknowledged close while FUSE is still releasing the
    # writer. Only retry this metadata read, never the mutation.
    deadline = time.monotonic() + 2
    while True:
        item = json.loads(request("GET", FILES + name, expected=(200, 409)))
        if item.get("code") != "CONFLICT":
            assert item["name"] == name
            return
        assert time.monotonic() < deadline, "SMB writer remained open"
        time.sleep(.02)


class Deployment(updates["Checks"]):
    recover_rounds = (3,)
    seal = None

    @property
    def restoring(self):
        return self.round == 4

    def disks(self, fault):
        # The interrupted trial has no backup device attached. Supply a
        # blank target only to the succeeding console recovery boot.
        return disk_args(self.restoring, self.round == 3 and fault is None, fault == "occupied")

    def channel(self, until, send):
        self.until, self.send = until, send

    def current(self):
        return "0.0.1" if self.round < 2 else "0.0.2"

    def target(self):
        return {1: 2, 2: 3}.get(self.round)

    def release(self, request, state):
        if self.round == 2:
            assert state["previous"] == "0.0.1"
        if self.round >= 3:
            assert state["interrupted"] and state["failed"] == "0.0.3"

    def command(self, name):
        self.send(name)
        if name == "fill":
            free = int(self.until("Available transfer bytes ").split()[-1])
            assert 0 <= free < len(WEB)
            print(f"{free} available bytes for a {len(WEB)}-byte request")
        if name == "verify":
            assert self.until("SMB web digest ").split()[-1] == hashlib.sha256(WEB).hexdigest()
        if name == "verify_more":
            assert self.until("SMB degraded digest ").split()[-1] == hashlib.sha256(AFTER).hexdigest()
        self.until("Completed " + name)

    def compare(self, request, *, include_degraded=True):
        assert request("GET", FILES + "web.bin/content") == WEB
        assert request("GET", FILES + "client.bin/content") == Path("files/sample").read_bytes()
        self.command("verify")
        if include_degraded:
            assert request("GET", FILES + "after.txt/content") == AFTER
            assert request("GET", FILES + "journal.json/content") == Path("files/ledger.json").read_bytes()
            self.command("verify_more")
        print(4 if include_degraded else 2, "files match on SMB and HTTPS. Private SMB access denied.")

    def clients(self, request, headers):
        if self.round == 0:
            return
        self.until("Signed SMB ready")
        health = levels(request)
        assert health["drive"] == health["space"] == health["service"] == "ok", health
        assert health["update"] == ("warning" if self.round >= 3 else "ok")
        assert set(json.loads(request("GET", "/api/v1/shares"))) == {"reviewer", "inbox", "transfers"}
        request("GET", "/api/v1/shares/member/entries", expected=404)
        assert json.loads(request("GET", UPLOADS)) == []
        request("GET", FILES + "partial.bin/content", expected=404)
        if self.round == 1:
            self.command("write")
            await_close(request, "client.bin")
            payload = dict(name="web.bin", share="transfers", content=base64.b64encode(WEB).decode())
            request("POST", "/api/v1/files/create", payload)
            self.compare(request, include_degraded=False)
            started = time.monotonic()
            self.command("fail")
            assert levels(request)["drive"] == "critical"
            self.compare(request, include_degraded=False)
            self.command("degraded")
            await_close(request, "journal.json")
            request("POST", "/api/v1/files/create",
                    dict(payload, name="after.txt", content=base64.b64encode(AFTER).decode()))
            self.compare(request)
            self.command("rebuild")
            assert levels(request)["drive"] == "recovered"
            self.compare(request)
            elapsed = time.monotonic() - started
            assert elapsed <= 48 * 3600
            print(f"Drive alert, rebuild and both client checks in {elapsed:.3f} s")
            self.command("fill")
            assert levels(request)["space"] == "critical"
            request("POST", "/api/v1/files/create", dict(payload, name="full.bin"), 507)
            request("GET", FILES + "full.bin/content", expected=404)
            self.command("clear")
            assert levels(request)["space"] == "recovered"
            print("Full array alert, HTTP 507, no partial upload and recovery verified.")
            # Leave one unfinished batch for the orderly update shutdown.
            batch = "00000000-0000-4000-8000-000000000001"
            meta = dict(name="partial.bin", size=len(WEB), sha256=hashlib.sha256(WEB).hexdigest())
            request("POST", UPLOADS, dict(id=batch, files=[meta]))
            part = dict(index=0, offset=0, content=base64.b64encode(WEB[:4096]).decode())
            pending = json.loads(request("POST", UPLOADS + "/" + batch + "/chunks", part))
            assert pending["files"][0]["received"] == 4096 and not pending["files"][0]["done"]
            request("GET", FILES + "partial.bin/content", expected=404)
        self.compare(request)
        self.send("close")
        self.until("SMB stopped")

    def finish(self):
        if self.round == 3:
            self.inventory = self.until("/run/inventory").split()[0]
            assert re.fullmatch("[0-9a-f]{64}", self.inventory)
            self.seal = self.until("/vault/snapshot.tar").split()[0]
            assert re.fullmatch("[0-9a-f]{64}", self.seal)
            print("Offline recovery archive SHA-256", self.seal)


def digest(path):
    with open(path, "rb") as image:
        return hashlib.file_digest(image, "sha256").digest()


def run_review(prepare, boot, new_image, run, password):
    prepare(updates=True)
    updates["stick"](new_image, run)
    checks = Deployment(recovery=True)
    started = time.monotonic()
    previous = None
    for checks.round in range(5):
        if checks.round in (0, 4):
            family = "clean" if checks.restoring else "source"
            for name, size in MEMBERS.items():
                new_image(f"{family}-{name}.img", size)
        if checks.round == 0:
            # One nonzero byte at the very end. No filesystem signature.
            new_image("occupied.img", MEMBERS["A"])
            with open("occupied.img", "r+b") as image:
                image.seek(-1, 2)
                image.write(b"x")
            targets = ["state.img", "occupied.img", "source-B.img", "source-C.img", "source-D.img"]
            before = list(map(digest, targets))
            boot(updates["USB"], password, writable=True, checks=checks, fault="occupied")
            assert list(map(digest, targets)) == before
            print("Nonempty member refused. All five targets unchanged.")
        if checks.round == 3:
            boot(updates["USB"], password, previous, writable=True, checks=checks, fault="trial")
            new_image("vault.img", 32)
            run("mke2fs", "-q", "-t", "ext4", "vault.img")
        if checks.restoring:
            Path("vault.img").chmod(0o400)
            vault_hash = digest("vault.img")
            new_image("clean.img", 32)
            run("mke2fs", "-q", "-t", "ext4", "clean.img")
            targets = ["clean.img", *(f"clean-{name}.img" for name in MEMBERS)]
            before = list(map(digest, targets))
            boot(updates["USB"], password, previous, writable=True, checks=checks, fault="manifest")
            assert list(map(digest, targets)) == before
            print("Wrong archive digest refused. All five restore targets unchanged.")
        previous = boot(updates["USB"], password, previous, writable=True, checks=checks)
    assert digest("vault.img") == vault_hash
    print(f"Deployment rehearsal complete in {time.monotonic()-started:.1f} s. Recovery image unchanged.")
