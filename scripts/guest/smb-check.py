"""Paired SMB3 and HTTPS checks. Run only with temporary guest credentials."""
import base64
import hashlib
import json
import os
import re
import ssl
import subprocess as sp
import sys
import urllib.error
import urllib.request
from urllib.parse import quote

from samba import NTSTATUSError, credentials, ntstatus
from samba.samba3 import libsmb_samba_internal as smb, param

from file_actions import check_file_actions

if not __debug__ or os.geteuid() == 0:
    sys.exit("Run the checks unprivileged with assertions enabled.")
keys = json.load(sys.stdin)
lp = param.get_context()
lp.load("/run/runmybox/smb.conf")
origin = "https://127.0.0.1:8443"
tls = ssl.create_default_context(cafile="/run/runmybox/cert.pem")


def client(name, share):
    creds = credentials.Credentials()
    creds.guess(lp)
    creds.set_username(name)
    creds.set_password(keys["smb"][name])
    creds.set_domain("WORKGROUP")
    return smb.Conn("127.0.0.1", share, lp, creds)


def denied(operation, *other):
    try:
        operation()
    except NTSTATUSError as e:
        if e.args[0] in (ntstatus.NT_STATUS_ACCESS_DENIED, ntstatus.NT_STATUS_OBJECT_NAME_NOT_FOUND,
                         ntstatus.NT_STATUS_OBJECT_PATH_NOT_FOUND, ntstatus.NT_STATUS_BAD_NETWORK_NAME,
                         ntstatus.NT_STATUS_NETWORK_NAME_DELETED, *other):
            return
        raise
    raise AssertionError("Unexpected SMB success")


class API:
    def __init__(self, name):
        self.http = urllib.request.build_opener(urllib.request.ProxyHandler({}),
                urllib.request.HTTPSHandler(context=tls), urllib.request.HTTPCookieProcessor())
        self.headers = {"Origin": origin, "Content-Type": "application/json"}
        if name == "viewer":
            self.headers["Authorization"] = "Bearer " + keys["viewer"]
            return
        page = self.http.open(origin + "/login", timeout=5).read()
        self.headers["X-CSRF-Token"] = re.search(rb'name="runmybox-login" content="(.*?)"', page)[1].decode()
        auth = self.call("session", {"username": name, "password": keys[name]})
        self.headers["X-CSRF-Token"] = auth["csrf"]

    def call(self, path, body=None, status=200):
        data = None if body is None else json.dumps(body).encode()
        request = urllib.request.Request(origin + "/api/v1/" + path, data=data, headers=self.headers)
        try:
            response = self.http.open(request, timeout=5)
        except urllib.error.HTTPError as error:
            response = error
        with response:
            assert response.status == status, (path, response.status, status)
            if path == "shares":
                self.undo = response.headers.get("X-RunMyBox-Undo", "")
            if status == 204:
                return None
            if path.endswith("/content") and status == 200:
                return response.read()
            return json.load(response)

    def read(self, share, name, status=200):
        return self.call(f"shares/{share}/entries/{quote(name)}/content", status=status)

    def create(self, share, name, data, status=200):
        return self.call("files/create", {"share": share, "name": name,
                         "content": base64.b64encode(data).decode()}, status)

    def rename(self, info, target, status=200):
        return self.call("files/rename", {"share": "inbox", "name": info["name"],
                         "newName": target, "revision": info["revision"]}, status)


def membership(members):
    policy = admin.call("access")
    change = {"action": "membership", "group": policy["groups"][0]["folder"]["id"],
              "revision": policy["revision"], "members": members}
    preview = admin.call("access/review", change)
    assert preview["lose"] + preview["gain"] == ["morgan"]
    admin.call("access/confirm", {"token": preview["token"]})


admin, user, app = API("robin"), API("morgan"), API("viewer")
if sys.argv[1] == "boundaries":
    client_a = client("robin", "inbox")
    visible = {entry["name"] for entry in client_a.list("")}
    api_names = {entry["name"] for entry in admin.call("shares/inbox/entries")}
    assert "Log.txt" in visible & api_names
    for name in ("linked.txt", "multiple.txt", "Read me.txt"):
        assert name not in visible | api_names
        denied(lambda: client_a.loadfile(name))
        denied(lambda: client_a.savefile(name, b"blocked"), ntstatus.NT_STATUS_OBJECT_NAME_COLLISION)
        admin.read("inbox", name, 404)
        app.read("inbox", name, 404)
        admin.create("inbox", name, b"blocked", 404)
    group = admin.call("access")["groups"][0]["folder"]["id"]
    admin.call("access/folders/" + group, status=404)
    print("Symlink, hard link and file bind mount hidden and blocked on both paths")
    sys.exit(0)

guest = sp.run(["smbclient", "//127.0.0.1/inbox", "-N", "-c", "ls"],
               stdout=sp.PIPE, stderr=sp.STDOUT, timeout=5)
assert guest.returncode != 0 and b"NT_STATUS_ACCESS_DENIED" in guest.stdout
print("Anonymous SMB access denied")
robin, morgan = client("robin", "inbox"), client("morgan", "inbox")
viewer = client("inboxviewer", "inbox")
payload = b"North shore\x00\xff\n"
robin.savefile("Log.txt", payload)
assert user.read("inbox", "Log.txt") == app.read("inbox", "Log.txt") == payload
info = user.call("shares/inbox/entries/Log.txt")
user.rename(info, "log.txt")
assert robin.loadfile("log.txt") == viewer.loadfile("log.txt") == payload
denied(lambda: robin.loadfile("Log.txt"))
user.create("inbox", "Log.txt", b"distinct")
assert robin.loadfile("Log.txt") == b"distinct"
assert robin.loadfile("log.txt") == payload
print("SMB create -> HTTPS read and case-only rename -> original SMB client and viewer",
      hashlib.sha256(payload).hexdigest())
print("HTTPS create -> distinct SMB names Log.txt and log.txt, exact bytes")

# Another writer moves the file away and back. The original revision is stale.
info = admin.call("shares/inbox/entries/log.txt")
morgan.rename("log.txt", "elsewhere.txt")
morgan.rename("elsewhere.txt", "log.txt")
admin.rename(info, "stale.txt", 409)
admin.rename(user.call("shares/inbox/entries/log.txt"), "Log.txt", 409)
assert user.read("inbox", "log.txt") == payload
assert user.read("inbox", "Log.txt") == b"distinct"
writer = morgan.create("busy.txt", DesiredAccess=2, ShareAccess=7, CreateDisposition=smb.FILE_CREATE)
morgan.write(writer, b"still open", 0)
admin.read("inbox", "busy.txt", 409)
admin.create("inbox", "busy.txt", b"collision", 409)
morgan.close(writer)
assert admin.read("inbox", "busy.txt") == b"still open"
print("Active write, duplicate name, stale revision and replacement rejected without overwrite")

for name, own, other in [("robin", admin, user), ("morgan", user, admin)]:
    home = client(name, name)
    home.savefile("private.txt", payload)
    assert own.read(name, "private.txt") == payload
    own.create(name, "home.txt", b"mine")
    assert home.loadfile("home.txt") == b"mine"
    for stranger in (other, app):
        stranger.read(name, "private.txt", 404)
        stranger.create(name, "hidden.txt", payload, 403 if stranger == app else 404)
    denied(lambda: client("robin" if name == "morgan" else "morgan", name))
    denied(lambda: client("inboxviewer", name))
    print(name, "private read/write on both clients, other user and viewer denied")

assert app.call("shares") == ["inbox"]
app.create("inbox", "denied.txt", payload, 403)
app.rename(info, "denied.txt", 403)
denied(lambda: viewer.savefile("denied.txt", payload))
denied(lambda: viewer.rename("log.txt", "denied.txt"))
denied(lambda: client("inboxviewer", "transfers"))
app.call("shares/transfers/entries", status=404)
admin.create("transfers", "transfer.txt", payload)
assert client("morgan", "transfers").loadfile("transfer.txt") == payload
print("Viewer reads Inbox only, denied writes, renames and Transfers")

home = client("robin", "robin")
assert not home.list(r"Documents\Empty")
home.savefile(r"Documents\Proof.txt", payload)
root = admin.call("shares/robin/entries")
folder = next(item["id"] for item in root if item["name"] == "Documents")
children = admin.call("shares/robin/entries?folder=" + folder)
proof = next(item for item in children if item["name"] == "Proof.txt")
admin.call("files/rename?folder=" + folder, {"share": "robin", "name": proof["name"],
           "newName": "Renamed.txt", "revision": proof["revision"]})
assert home.loadfile(r"Documents\Renamed.txt") == payload
denied(lambda: home.loadfile(r"Documents\Proof.txt"))
print("SMB nested file -> HTTPS rename -> identical SMB bytes and empty sibling directory")

term = b"buoy-428"
home.savefile("Personal.txt", term)
robin.savefile("Shared.txt", term)
robin.savefile("Depth.csv", b"station,depth\n" + term + b",4\n")


def search(account, share="inbox", fmt="", status=200):
    return account.call("files/search", {"share": share, "query": term.decode(), "format": fmt}, status)


def match(share, name):
    row = admin.call(f"shares/{share}/entries/{name}")
    return {"id": row["id"], "revision": row["revision"]}


assert search(admin, "robin") == [match("robin", "Personal.txt")]
search(user, "robin", status=404)
for account in (admin, user):
    assert search(account) == [match("inbox", "Depth.csv"), match("inbox", "Shared.txt")]
    assert search(account, fmt="csv") == [match("inbox", "Depth.csv")]
morgan.rename("Shared.txt", "Beacon.txt")
assert search(admin) == search(user) == [match("inbox", "Beacon.txt"), match("inbox", "Depth.csv")]
print("Content search isolated the private match, filtered CSV and followed an SMB rename")

destination = client("morgan", "transfers")
robin.savefile("transfer.txt", b"source" + payload)
item = admin.call("shares/inbox/entries/transfer.txt")
transfer = {"mode": "copy", "source": {"share": "inbox"}, "destination": {"share": "transfers"},
            "items": [{"name": item["name"], "revision": item["revision"]}]}
assert admin.call("files/transfer", transfer, 409) == {"conflicts": ["transfer.txt"]}
assert destination.loadfile("transfer.txt") == payload
assert robin.loadfile("transfer.txt") == b"source" + payload
transfer["items"][0]["keepBoth"] = True
admin.call("files/transfer", transfer, 204)
assert destination.loadfile("transfer - 2.txt") == robin.loadfile("transfer.txt") == b"source" + payload
transfer["mode"] = "move"
morgan.rename("transfer.txt", "Intervening.txt")
morgan.rename("Intervening.txt", "transfer.txt")
admin.call("files/transfer", transfer, 409)
item = admin.call("shares/inbox/entries/transfer.txt")
transfer["items"][0]["revision"] = item["revision"]
admin.call("files/transfer", transfer, 204)
assert destination.loadfile("transfer - 3.txt") == b"source" + payload
assert destination.loadfile("transfer.txt") == payload
denied(lambda: robin.loadfile("transfer.txt"))
app.call("files/transfer", transfer, 403)
print("HTTPS copy and move visible over SMB, conflicts and stale revisions preserve source and target bytes")

documents = next(item for item in admin.call("shares/robin/entries") if item["name"] == "Documents")
folder_move = {"mode": "move", "source": {"share": "robin"}, "destination": {"share": "transfers"},
               "items": [{"name": documents["name"], "revision": documents["revision"]}]}
home.rename(r"Documents\Renamed.txt", r"Documents\Changed.txt")
admin.call("files/transfer", folder_move, 409)
assert home.loadfile(r"Documents\Changed.txt") == payload
assert not any(item["name"] == "Documents" for item in destination.list(""))
documents = next(item for item in admin.call("shares/robin/entries") if item["name"] == "Documents")
folder_move["items"][0]["revision"] = documents["revision"]
admin.call("files/transfer", folder_move, 204)
assert destination.loadfile(r"Documents\Changed.txt") == payload
assert not destination.list(r"Documents\Empty")
denied(lambda: home.loadfile(r"Documents\Changed.txt"))
print("SMB sees the moved folder, nested bytes and empty subdirectory across filesystems")

check_file_actions(admin, robin, destination, denied)

upload_path = "files/uploads/inbox"


def begin_upload(identifier, fixtures):
    files = [{"name": name, "size": len(data), "sha256": hashlib.sha256(data).hexdigest()}
             for name, data in fixtures]
    result = admin.call(upload_path, {"id": identifier, "files": files})
    assert result["id"] == identifier
    return upload_path + "/" + identifier


def append_upload(account, path, index, offset, data, status=200):
    return account.call(path + "/chunks", {"index": index, "offset": offset,
                        "content": base64.b64encode(data).decode()}, status)


previous = begin_upload("00000000-0000-4000-8000-000000000021", [
    ("Upload complete.bin", payload), ("Upload conflict.bin", b"original bytes")])
append_upload(admin, previous, 0, 0, payload)
append_upload(admin, previous, 1, 0, b"original")
denied(lambda: robin.loadfile("Upload conflict.bin"))
morgan.savefile("Upload conflict.bin", b"SMB destination")
reopened = API("robin")
assert reopened.call(upload_path)[0]["changed"]
append_upload(reopened, previous, 1, len(b"original"), b" bytes", 412)
reopened.call(previous + "/discard", {})
assert not reopened.call(upload_path)
assert robin.loadfile("Upload complete.bin") == payload
assert robin.loadfile("Upload conflict.bin") == b"SMB destination"

resumable = begin_upload("00000000-0000-4000-8000-000000000022", [("Upload resumed.bin", payload)])
append_upload(admin, resumable, 0, 0, payload[:4])
assert reopened.call(upload_path)[0]["files"][0]["received"] == 4
append_upload(reopened, resumable, 0, 4, payload[4:])
append_upload(reopened, resumable, 0, 4, payload[4:])
assert robin.loadfile("Upload resumed.bin") == payload
assert not reopened.call(upload_path)
print("Upload resume preserved binary bytes. Decline after an SMB change kept the completed upload and the occupied target")

held = morgan.create("log.txt", DesiredAccess=1, ShareAccess=7, CreateDisposition=smb.FILE_OPEN)
assert morgan.read(held, 0, 3) == payload[:3]
held_write = morgan.create("draft.txt", DesiredAccess=2, ShareAccess=7, CreateDisposition=smb.FILE_CREATE)
morgan.write(held_write, b"before", 0)
membership(["robin"])
search(user, status=401)
assert search(admin, fmt="txt") == [match("inbox", "Beacon.txt")]
user.read("inbox", "log.txt", 401)
denied(lambda: morgan.read(held, 3, 5))
denied(lambda: morgan.write(held_write, b"after", 6))
morgan.close(held_write)
assert admin.read("inbox", "draft.txt") == b"before"
denied(lambda: morgan.loadfile("log.txt"))
denied(lambda: morgan.savefile("lost.txt", payload))
denied(lambda: client("morgan", "inbox").loadfile("log.txt"))
denied(lambda: client("morgan", "transfers").loadfile("transfer.txt"))
user = API("morgan")
search(user, status=404)
user.read("inbox", "log.txt", 404)
user.create("inbox", "lost.txt", payload, 404)
user.call("files/transfer", transfer, 404)
assert user.read("morgan", "private.txt") == client("morgan", "morgan").loadfile("private.txt") == payload
assert viewer.loadfile("log.txt") == robin.loadfile("log.txt") == payload
membership(["morgan", "robin"])
denied(lambda: morgan.read(held, 3, 5))
assert client("morgan", "inbox").loadfile("log.txt") == user.read("inbox", "log.txt") == payload
print("Removal blocked held read/write handles, old and new clients. Private access retained. Fresh access restored.")

admin.create("inbox", "linked.txt", b"fixture")
admin.create("inbox", "multiple.txt", b"fixture")
for invalid in ("../escape", "/absolute", "sub/file", "sub\\file", "..", "stream:other"):
    admin.create("inbox", invalid, b"blocked", 400)
denied(lambda: robin.loadfile("..\\robin\\private.txt"), ntstatus.NT_STATUS_OBJECT_PATH_SYNTAX_BAD)
