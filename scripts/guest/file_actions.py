"""ZIP, undo and deletion checks for the disposable SMB review only."""
import hashlib
import io
import zipfile


def check_file_actions(admin, inbox, transfers, denied):
    def item(name):
        return next(row for row in admin.call("shares/transfers/entries") if row["name"] == name)

    def selection(row):
        return [{"name": row["name"], "revision": row["revision"]}]

    def undo(mode, status):
        admin.call("shares")
        kind, token = admin.undo.split()
        assert kind == mode
        admin.call("files/undo", {"token": token}, status)

    # Read the ZIP with a second implementation as well as both file clients.
    payload = bytes(range(256)) * 17
    nested = r"Documents\Empty\Sample.bin"
    transfers.savefile(nested, payload)
    create = {"mode": "create", "location": {"share": "transfers"}, "name": "Trip.zip",
              "items": selection(item("Documents"))}
    admin.call("files/archive", create, 204)
    data = transfers.loadfile("Trip.zip")
    assert admin.read("transfers", "Trip.zip") == data
    with zipfile.ZipFile(io.BytesIO(data)) as archive:
        assert archive.testzip() is None
        assert archive.read(nested.replace("\\", "/")) == payload
    extract = {**create, "mode": "extract", "name": "Restored", "items": selection(item("Trip.zip"))}
    admin.call("files/archive", extract, 204)
    admin.call("files/archive", {**extract, "name": "RESTORED"}, 409)
    for name in [nested, r"Documents\Field log.txt", r"Documents\Changed.txt"]:
        assert transfers.loadfile(name) == transfers.loadfile("Restored\\" + name)
    assert transfers.loadfile("Restored\\" + nested) == payload
    print("ZIP via HTTPS, Python ZIP and SMB agree after conflicting extraction.",
          len(payload), "bytes, SHA-256", hashlib.sha256(payload).hexdigest())

    inbox.savefile("Undo.bin", payload)
    original = admin.call("shares/inbox/entries/Undo.bin")
    move = {"mode": "move", "source": {"share": "inbox"}, "destination": {"share": "transfers"},
            "items": selection(original)}
    admin.call("files/transfer", move, 204)
    undo("move", 204)
    assert inbox.loadfile("Undo.bin") == payload
    denied(lambda: transfers.loadfile("Undo.bin"))
    move["items"] = selection(admin.call("shares/inbox/entries/Undo.bin"))
    admin.call("files/transfer", move, 204)
    admin.call("shares")
    kind, token = admin.undo.split()
    assert kind == "move"
    transfers.rename("Undo.bin", "Later.bin")
    admin.call("files/undo", {"token": token}, 409)
    denied(lambda: inbox.loadfile("Undo.bin"))
    assert transfers.loadfile("Later.bin") == payload
    print("Cross-mount move undone, then undo refused after SMB rename. Later bytes intact")

    def review():
        row = item("Later.bin")
        result = admin.call("files/delete/review", {"share": "transfers", "id": row["id"], **selection(row)[0]})
        assert result["path"] == "transfers / Later.bin" and result["shared"]
        return {"token": result["token"]}

    pending = review()
    admin.call("files/delete/cancel", pending, 204)
    admin.call("files/delete/confirm", pending, 409)
    assert transfers.loadfile("Later.bin") == payload
    pending = review()
    transfers.rename("Later.bin", "Updated.bin")
    transfers.rename("Updated.bin", "Later.bin")
    admin.call("files/delete/confirm", pending, 409)
    assert transfers.loadfile("Later.bin") == payload
    pending = review()
    admin.call("files/delete/confirm", pending, 204)
    admin.call("files/delete/confirm", pending, 409)
    denied(lambda: transfers.loadfile("Later.bin"))
    admin.read("transfers", "Later.bin", 404)
    print("Cancel and stale confirmation preserved SMB bytes. Fresh confirmation deleted only the reviewed file")
