"""Unprivileged client for the isolated persistent LAN review."""
import base64
import hashlib
import json
import os
import re
import ssl
import sys
import time
import urllib.error
import urllib.request
import uuid
from urllib.parse import quote

from samba import NTSTATUSError, credentials, ntstatus, version
from samba.samba3 import libsmb_samba_internal as smb, param

if not __debug__ or os.geteuid() == 0:
    sys.exit("Run the client unprivileged with assertions enabled.")
phase = sys.argv[1]
keys = json.load(sys.stdin)
host = "127.0.0.1" if phase == "setup" else "192.0.2.1"
origin = f"https://{host}:8443"
tls = ssl.create_default_context(cafile="/opt/runmybox-lan/cert.pem")
lp = param.get_context()
lp.load("/opt/runmybox-lan/lan.conf")


def client(name, share):
    auth = credentials.Credentials()
    auth.guess(lp)
    auth.set_username(name)
    auth.set_password(keys["smb"][name])
    auth.set_domain("WORKGROUP")
    return smb.Conn(host, share, lp, auth)


def denied(operation):
    try:
        operation()
    except NTSTATUSError as error:
        assert error.args[0] in (ntstatus.NT_STATUS_ACCESS_DENIED, ntstatus.NT_STATUS_OBJECT_NAME_NOT_FOUND,
                                 ntstatus.NT_STATUS_OBJECT_PATH_NOT_FOUND, ntstatus.NT_STATUS_BAD_NETWORK_NAME,
                                 ntstatus.NT_STATUS_NETWORK_NAME_DELETED)
        return
    raise AssertionError("Unexpected SMB access")


class API:
    def __init__(self, user):
        self.http = urllib.request.build_opener(urllib.request.ProxyHandler({}),
                urllib.request.HTTPSHandler(context=tls), urllib.request.HTTPCookieProcessor())
        self.headers = {"Origin": origin, "Content-Type": "application/json"}
        page = self.http.open(origin + "/login", timeout=5).read()
        self.headers["X-CSRF-Token"] = re.search(rb'name="runmybox-(?:login|setup)" content="(.*?)"', page)[1].decode()
        login = dict(username=user, password=keys["web"][user])
        if phase == "setup":
            login["code"] = keys["code"]
        result = self.call("session/setup" if phase == "setup" else "session", login)
        self.headers["X-CSRF-Token"] = result["csrf"]

    def call(self, path, body=None, status=200):
        data = None if body is None else json.dumps(body).encode()
        request = urllib.request.Request(origin + "/api/v1/" + path, data=data, headers=self.headers)
        try:
            response = self.http.open(request, timeout=8)
        except urllib.error.HTTPError as error:
            response = error
        with response:
            assert response.status in (status if isinstance(status, tuple) else (status,)), (path, response.status, status)
            if path == "shares" and status == 200:
                assert response.headers["X-RunMyBox-Upload-Limit"] == str(8 << 20)
                assert "X-RunMyBox-Sharing" not in response.headers
            if response.status == 204:
                return
            if path.endswith("/content") and status == 200:
                return response.read()
            return json.load(response)

    def read(self, share, name, status=200):
        return self.call(f"shares/{share}/entries/{quote(name)}/content", status=status)

    def after_smb_close(self, share, name):
        # FUSE may deliver Release after the SMB close response. Only retry
        # the metadata read while the writer is busy, never a mutation.
        deadline = time.monotonic() + 2
        while True:
            item = self.call(f"shares/{share}/entries/{quote(name)}", status=(200, 409))
            if item.get("code") != "CONFLICT":
                assert item["name"] == name
                return item
            assert time.monotonic() < deadline, "SMB writer still busy after close"
            time.sleep(.02)

    def members(self, names):
        policy = self.call("access")
        group = policy["groups"][0]["folder"]["id"]
        review = self.call("access/review", dict(action="membership", group=group,
                                                 members=names, revision=policy["revision"]))
        self.call("access/confirm", dict(token=review["token"]))
        return group

    def begin(self, name, data):
        file = dict(name=name, size=len(data), sha256=hashlib.sha256(data).hexdigest())
        batch = self.call("files/uploads/transfers", dict(id=str(uuid.uuid4()), files=[file]))
        return "files/uploads/transfers/" + batch["id"]

    def chunk(self, url, data, offset, status=200):
        content = base64.b64encode(data[offset:offset+65536]).decode()
        return self.call(url + "/chunks", dict(index=0, offset=offset, content=content), status)


admin = API("hazel")
if phase == "setup":
    admin.call("access/users", dict(name="river", password=keys["web"]["river"]))
    admin.call("access/groups", dict(name="Studio"))
    print(admin.members(["hazel", "river"]))
    sys.exit(0)

member = API("river")
if phase == "revoked":
    assert member.call("shares") == ["river"]
    member.read("inbox", "Received.bin", 404)
    denied(lambda: client("river", "inbox").loadfile("Received.bin"))
    denied(lambda: client("river", "transfers").loadfile("Transferred.bin"))
    assert client("river", "river").loadfile("Private.txt") == b"private sample"
    assert admin.read("inbox", "Writer.txt") == b"before"
    print("Revocation and the previously acknowledged write survived a service restart.")
    sys.exit(0)
a = client("hazel", "inbox")
b = client("river", "inbox")
target = client("hazel", "transfers")
source = bytes(range(256)) * 8192
upload = bytes(range(255, -1, -1)) * 12288

if phase == "seed":
    assert set(admin.call("shares")) == {"hazel", "inbox", "transfers"}
    assert set(member.call("shares")) == {"river", "inbox", "transfers"}
    client("river", "river").savefile("Private.txt", b"private sample")
    member.after_smb_close("river", "Private.txt")
    a.savefile("From SMB.bin", source)
    info = member.after_smb_close("inbox", "From SMB.bin")
    member.call("files/rename", dict(share="inbox", name=info["name"], newName="Received.bin",
                                     revision=info["revision"]))
    path = member.begin("From web.bin", upload)
    member.chunk(path, upload, 0)
    denied(lambda: target.loadfile("From web.bin"))
    # Drop the HTTP client. A new login can see its own unfinished batch.
    member = API("river")
    partial, = member.call("files/uploads/transfers")
    assert partial["files"][0]["received"] == 65536
    for i in range(65536, len(upload), 65536):
        result = member.chunk(path, upload, i)
    assert result["files"][0]["done"]
    target.rename("From web.bin", "Transferred.bin")
    item = member.call("shares/transfers/entries/Transferred.bin")
    member.call("files/transfer", dict(mode="copy", source=dict(share="transfers"),
                                      destination=dict(share="river"),
                                      items=[dict(name=item["name"], revision=item["revision"])]), 204)
    a.savefile("Client.txt", b"Generated by the LAN client.\n")
    member.after_smb_close("inbox", "Client.txt")
    print("Interrupted HTTPS upload hidden at 64 KiB, continued from a fresh login.")
    pending = member.begin("Pending.bin", upload)
    member.chunk(pending, upload, 0)
    denied(lambda: target.loadfile("Pending.bin"))
elif phase == "restart":
    assert member.call("files/uploads/transfers") == []
    member.read("transfers", "Pending.bin", 404)
    denied(lambda: target.loadfile("Pending.bin"))
    print("Clean restart discarded the second unfinished upload without publishing it.")
elif phase == "full":
    path = member.begin("No room.bin", upload)
    for i in range(0, len(upload), 65536):
        result = member.chunk(path, upload, i, (200, 507))
        if result.get("code") == "INSUFFICIENT_STORAGE":
            break
    else:
        raise AssertionError("Full target accepted upload")
    denied(lambda: target.loadfile("No room.bin"))
    member.read("transfers", "No room.bin", 404)
    member.call(path + "/discard", {})
    admin.call("files/create", dict(share="transfers", name="Complete.bin",
                                    content=base64.b64encode(source).decode()), 507)
    denied(lambda: target.loadfile("Complete.bin"))
    handle = target.create("Interrupted.part", DesiredAccess=2, ShareAccess=7,
                           CreateDisposition=smb.FILE_CREATE)
    try:
        for offset in range(0, len(source), 65536):
            target.write(handle, source[offset:offset+65536], offset)
    except NTSTATUSError as error:
        assert error.args[0] == ntstatus.NT_STATUS_DISK_FULL, error
    else:
        raise AssertionError("Full target accepted SMB upload")
    finally:
        target.close(handle)
    print("Full volume returned HTTP 507 and SMB disk full. HTTP staging stayed private.")
    admin.after_smb_close("transfers", "Interrupted.part")
    partial = target.loadfile("Interrupted.part")
    assert 0 < offset <= len(partial) < len(source)
    assert partial == source[:len(partial)] == admin.read("transfers", "Interrupted.part")
    print("Incomplete SMB file visible on both paths:", len(partial), "bytes,", offset, "acknowledged.")
elif phase == "safari":
    assert a.loadfile("Browser.txt") == b"Generated by the LAN client.\n"
    assert b.loadfile("Safari.bin") == source
    print("Safari rename and 2 MiB upload verified by the independent SMB client.")
elif phase == "revoke":
    held = b.create("Received.bin", DesiredAccess=1, ShareAccess=7, CreateDisposition=smb.FILE_OPEN)
    assert b.read(held, 0, 3) == source[:3]
    writer = b.create("Writer.txt", DesiredAccess=2, ShareAccess=7, CreateDisposition=smb.FILE_CREATE)
    b.write(writer, b"before", 0)
    admin.read("inbox", "Writer.txt", 409)
    admin.members(["hazel"])
    member.read("inbox", "Received.bin", 401)
    denied(lambda: b.read(held, 3, 5))
    denied(lambda: b.write(writer, b"after", 6))
    b.close(writer)
    admin.after_smb_close("inbox", "Writer.txt")
    assert admin.read("inbox", "Writer.txt") == b"before"
    denied(lambda: client("river", "inbox").loadfile("Received.bin"))
    denied(lambda: client("river", "transfers").loadfile("Transferred.bin"))
    member = API("river")
    assert member.call("shares") == ["river"]
    member.read("inbox", "Received.bin", 404)
    assert member.read("river", "Private.txt") == b"private sample"
    assert client("river", "river").loadfile("Transferred.bin") == upload
    print("Revocation denied existing SMB read/write handles, new connections and HTTPS. Private access retained.")
    sys.exit(0)

assert member.read("river", "Private.txt") == client("river", "river").loadfile("Private.txt") == b"private sample"
assert member.read("river", "Transferred.bin") == client("river", "river").loadfile("Transferred.bin") == upload
admin.read("river", "Private.txt", 404)
denied(lambda: client("hazel", "river").loadfile("Private.txt"))
assert a.loadfile("Received.bin") == member.read("inbox", "Received.bin") == source
assert target.loadfile("Transferred.bin") == admin.read("transfers", "Transferred.bin") == upload
print(phase, "Samba client", version, "private and group checks passed")
for data in (source, upload):
    print(len(data), "bytes matched", hashlib.sha256(data).hexdigest())
