"""Private in-guest extension of the USB review for signed test releases."""
import hashlib
import json
from pathlib import Path
import re
import secrets
import struct
import time

MIB = 1024**2
USB = "system.img"
ACCESS = "/api/v1/access"
UPDATES = "/api/v1/system/updates"


def firmware_hash():
    checksum = hashlib.sha256()
    with open(USB, "rb") as image:
        for _ in range(65):
            block = image.read(MIB)
            assert len(block) == MIB
            checksum.update(block)
    return checksum.hexdigest()


def stick(new_image, run):
    # A single removable disk with an EFI partition and a separate slot store.
    new_image("efi.img", 64)
    run("mformat", "-i", "efi.img", "::")
    run("mmd", "-i", "efi.img", "::/EFI", "::/EFI/BOOT")
    run("mcopy", "-i", "efi.img", "BOOTAA64.EFI", "::/EFI/BOOT")
    new_image("slots.img", 64)
    run("mke2fs", "-q", "-t", "ext4", "-d", "media", "slots.img")
    new_image(USB, 129)
    with open(USB, "r+b") as image:
        for i, (name, kind, start) in enumerate([("efi.img", 0xef, 1), ("slots.img", 0x83, 65)]):
            image.seek(446 + 16 * i)
            image.write(struct.pack("<B3sB3sII", 0, bytes(3), kind, bytes(3), start * 2048, 64 * 2048))
            image.seek(start * MIB)
            with open(name, "rb") as part:
                while data := part.read(MIB):
                    image.write(data)
            Path(name).unlink()
        image.seek(510)
        image.write(bytes.fromhex("55aa"))


class Checks:
    def __init__(self):
        self.member = secrets.token_hex(18)
        self.baseline = None
        self.stopped = None
        self.round = 0

    def current(self):
        return "0.0." + str(min(self.round + 1, 3))

    def verify(self, request, headers, access):
        state = json.loads(request("GET", UPDATES))
        assert state["current"] == self.current() and state["health"] == "ready"
        if self.round in (1, 2):
            assert state["previous"] == "0.0." + str(self.round)
        if self.round == 3:
            assert state["failed"] == "0.0.4"
        if self.stopped:
            print("Approval to verified desktop", round(time.monotonic() - self.stopped, 3), "s")
        print("Healthy", state["current"], "prior", state.get("previous"), "failed", state.get("failed"))

        if not self.round:
            request("POST", ACCESS + "/users", {"name": "member", "password": self.member})
            request("POST", ACCESS + "/groups", {"name": "Studio"})
            policy = json.loads(request("GET", ACCESS))
            review = json.loads(request("POST", ACCESS + "/review", {
                "action": "membership", "revision": policy["revision"], "group": policy["groups"][0]["folder"]["id"],
                "members": ["reviewer", "member"]}))
            request("POST", ACCESS + "/confirm", {"token": review["token"]})
            access = json.loads(request("GET", ACCESS))
            self.baseline = access
        assert access == self.baseline
        private = next(f for f in access["folders"] if f["private"])
        group = access["groups"][0]["folder"]["id"]
        assert json.loads(request("GET", ACCESS + "/folders/" + private["id"]))["text"] == "Private notes for reviewer.\n"
        shared = request("GET", ACCESS + "/folders/" + group)
        admin = headers.copy()
        headers.pop("Cookie")
        page = request("GET", "/login")
        headers["X-CSRF-Token"] = re.search(rb'name="runmybox-login" content="([^"]+)"', page)[1].decode()
        auth = json.loads(request("POST", "/api/v1/session", {"username": "member", "password": self.member}))
        headers["X-CSRF-Token"] = auth["csrf"]
        assert request("GET", ACCESS + "/folders/" + group) == shared
        request("GET", ACCESS + "/folders/" + private["id"], expected=404)
        request("GET", UPDATES, expected=403)
        request("POST", UPDATES + "/install", {"token": "unauthorized"}, 403)
        headers.update(admin)
        print("Both accounts, grant, private denial and admin-only installation verified.")
        if self.round == 3:
            return

        def review(name, status):
            raw = Path("packages", name + ".rmb").read_bytes()
            return json.loads(request("POST", UPDATES + "/review", raw, status))

        if not self.round:
            assert review("damaged", 400)["code"] == "INVALID_SIGNATURE"
            assert review("migration", 409)["code"] == "INCOMPATIBLE"
            assert json.loads(request("GET", UPDATES)) == state
            print("Bad signature and incompatible migration refused. Running system unchanged.")
        target = "0.0." + str(self.round + 2)
        proposal = review(target, 200)
        assert proposal["target"] == target
        raw = Path("packages", target + ".rmb").read_bytes()
        assert proposal["sha256"] == hashlib.sha256(raw).hexdigest()
        self.stopped = time.monotonic()
        result = json.loads(request("POST", UPDATES + "/install", {"token": proposal["token"]}))
        assert result["restarting"]
        print("Approved", target, "bytes", len(raw), proposal["sha256"])


def run_review(prepare, boot, new_image, run, password):
    prepare(updates=True)
    stick(new_image, run)
    checks = Checks()
    previous = None
    for checks.round in range(4):
        previous = boot(USB, password, previous, writable=True, checks=checks)
    print("Two signed upgrades and automatic return to the last healthy release passed.")
