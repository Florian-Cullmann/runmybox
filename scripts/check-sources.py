"""Audit one disposable Linux/ARM64 and desktop build using local dependencies."""

import argparse
from datetime import datetime, timezone
import gzip
from hashlib import sha256
from http.client import HTTPConnection
from http.server import BaseHTTPRequestHandler, HTTPServer
import io
import json
import mimetypes
import os
from pathlib import Path
import re
import subprocess
import tarfile
import tempfile
from threading import Thread

ROOT = Path(__file__).resolve().parents[1]
GO = dict(os.environ, GOWORK="off", GOPROXY="off", GOTOOLCHAIN="local", GOFLAGS="",
          CGO_ENABLED="0", GOOS="linux", GOARCH="arm64")
OFFER = """<style>
#source-offer{position:fixed;top:10px;left:50%;transform:translateX(-50%);z-index:2147483647;
background:#10263fee;color:#afcbe7;padding:8px 14px;border:1px solid #ffffff50;border-radius:10px;
white-space:nowrap;box-shadow:0 2px 8px #0003;font:500 14px system-ui}
#source-offer a{color:white;text-underline-offset:3px}
</style>
<nav id="source-offer" aria-label="Source and notices">
<a href="/source/project.tar.gz" download>Source code</a> ·
<a href="/source/notices.json">Licenses</a> ·
<a href="/source/build.json">Build details</a></nav>"""
PREVIEW = """import { createRoot } from 'react-dom/client'
import { Preview } from './Preview'
import { registry } from './desktop/registry'

const apps = registry.apps.filter(app => !app.requiresSession)
createRoot(document.getElementById('root')!).render(<Preview apps={apps} />)
"""
VITE = """
import { build } from 'vite'
await build({ logLevel: 'error', build: { license: { fileName: 'bundled.json' } } })
"""


def check(condition, message):
    if not condition:
        raise ValueError(message)


def command(folder, *args):
    env = GO if args[0] == "go" else None
    return subprocess.check_output(args, cwd=folder, env=env, text=True).strip()


def encode(value):
    return (json.dumps(value, sort_keys=True, indent=2) + "\n").encode()


def digest(raw):
    return sha256(raw).hexdigest()


def snapshot(folder, revision):
    # Only the named commit, before resolving dependencies. No dot-git,
    # local configuration, account state or untracked working files.
    archive = subprocess.check_output(["git", "archive", "--format=tar", revision], cwd=ROOT)
    with tarfile.open(fileobj=io.BytesIO(archive)) as source:
        check(all(m.isfile() or m.isdir() for m in source), "Unexpected Git entry type")
        source.extractall(folder, filter="data")
    page = folder / "ui/index.html"
    html = page.read_text()
    check(html.count("<body>") == 1, "Cannot place the network source offer")
    changed = datetime.now(timezone.utc).date().isoformat()
    note = f"<!-- Modified {changed} for the local source access review. -->"
    check(html.count('/src/main.tsx') == 1, "Unknown desktop entry")
    entry = folder / "ui/src/source-review.tsx"
    check(not entry.exists(), "Example entry already exists")
    entry.write_text(f"// Added {changed} for the local source access review.\n" + PREVIEW)
    html = html.replace('/src/main.tsx', '/src/source-review.tsx')
    page.write_text(html.replace("<body>", f"<body>\n{note}\n{OFFER}"))
    identity = {"base": revision, "changed": ["ui/index.html", "ui/src/source-review.tsx"], "date": changed,
                "purpose": "Local test of a modified desktop with a source offer"}
    (folder / "SOURCE-REVIEW.json").write_bytes(encode(identity))
    packed = io.BytesIO()
    with gzip.GzipFile(fileobj=packed, mode="wb", mtime=0) as compressed:
        with tarfile.open(fileobj=compressed, mode="w") as tar:
            for path in sorted(folder.rglob("*")):
                if path.is_file():
                    entry = tar.gettarinfo(path, path.relative_to(folder).as_posix())
                    entry.uid = entry.gid = entry.mtime = 0
                    entry.uname = entry.gname = ""
                    with path.open("rb") as stream:
                        tar.addfile(entry, stream)
    return identity, packed.getvalue()


def build(folder):
    modules = folder / "node_modules"
    modules.symlink_to(ROOT / "node_modules", target_is_directory=True)
    try:
        command(folder, "node", "--input-type=module", "-e", VITE)
    finally:
        modules.unlink()
    command(folder, "go", "mod", "verify")
    command(folder, "go", "build", "-mod=readonly", "-trimpath", "-buildvcs=false",
            "-o", "runmybox", "./server")
    files = [folder / "runmybox", *sorted((folder / "ui/dist").rglob("*"))]
    return {p.relative_to(folder).as_posix(): digest(p.read_bytes()) for p in files if p.is_file()}


def notices(folder):
    items = {"RunMyBox": {"license": "AGPL-3.0-only", "text": (folder / "LICENSE").read_text()}}
    packages = json.loads((folder / "package-lock.json").read_text())["packages"]
    bundled = json.loads((folder / "ui/dist/bundled.json").read_text())
    check(bundled, "Missing browser notices")
    for item in bundled:
        name = item["name"]
        key = "node_modules/" + name
        locked = packages[key]
        check((item["version"], item["identifier"]) == (locked["version"], locked["license"]),
              f"Unmatched browser package {name}")
        text = (ROOT / key / "LICENSE").read_text()
        check(text.strip() and text.strip() == item["text"].strip(), f"Check the license for {name}")
        items[name] = {"license": item["identifier"], "version": item["version"], "text": text,
                       "archive": locked["resolved"], "integrity": locked["integrity"]}
        notice = ROOT / key / "NOTICE"
        if notice.is_file():
            items[name]["notice"] = notice.read_text()

    binary = json.loads(command(folder, "go", "version", "-m", "-json", "runmybox"))
    root = Path(command(folder, "go", "env", "GOROOT"))
    license_file = root / "LICENSE"
    if not license_file.exists() and root.name == "libexec":
        license_file = root.parent / "LICENSE"
    items["Go"] = {"version": binary["GoVersion"], "text": license_file.read_text(),
                   "patents": (root / "PATENTS").read_text()}
    sums = set((folder / "go.sum").read_text().splitlines())
    for dep in binary["Deps"]:
        name, version, checksum = dep["Path"], dep["Version"], dep["Sum"]
        check("Replace" not in dep and f"{name} {version} {checksum}" in sums, f"Unmatched module {name}")
        directory = Path(command(folder, "go", "list", "-mod=readonly", "-m", "-f", "{{.Dir}}", name))
        check(directory.is_absolute() and directory.is_dir(), f"Missing module source {name}")
        item = {"version": version, "sum": checksum, "text": (directory / "LICENSE").read_text()}
        for extra in ("PATENTS", "NOTICE"):
            if (directory / extra).is_file():
                item[extra.lower()] = (directory / extra).read_text()
        items[name] = item
    return items


def image_profile(folder):
    text = (folder / "scripts/guest/debian.yaml").read_text()
    images = re.findall(r"^  - location: (https://cloud\.debian\.org/\S+)\n    arch: aarch64\n"
                        r"    digest: (sha512:[0-9a-f]{128})$", text, re.MULTILINE)
    check(len(images) == 1, "Review the Debian image profile")
    url, checksum = images[0]
    return {"role": "Development guest, separate from the test binary", "url": url, "digest": checksum}


def network_copy(artifacts, desktop, interactive):
    assets = {"/" + p.relative_to(desktop).as_posix(): p.read_bytes()
              for p in (desktop / "assets").iterdir() if p.is_file()}
    routes = {**artifacts, **assets, "/": (desktop / "index.html").read_bytes()}
    # Only this in-memory allowlist. No filesystem server, redirects or login.
    class Handler(BaseHTTPRequestHandler):
        def do_GET(self):
            if self.path not in routes or self.headers.get("Host") != address:
                self.send_error(404)
                return
            body = routes[self.path]
            kind = "text/html" if self.path == "/" else mimetypes.guess_type(self.path)[0]
            self.send_response(200)
            self.send_header("Content-Type", kind or "application/octet-stream")
            self.send_header("X-Content-Type-Options", "nosniff")
            self.send_header("Content-Length", str(len(body)))
            self.end_headers()
            self.wfile.write(body)

        def log_message(self, *_):
            pass

    with HTTPServer(("127.0.0.1", 0), Handler) as server:
        address = f"127.0.0.1:{server.server_port}"
        worker = Thread(target=server.serve_forever, daemon=True)
        worker.start()
        connection = HTTPConnection(address, timeout=10)
        try:
            def get(path):
                connection.request("GET", path)
                response = connection.getresponse()
                check(response.status == 200, f"Missing offer at {path}")
                return response.read()

            links = re.findall(r'<a [^>]*href="(/source/[^"]+)"', get("/").decode())
            check(set(links) == set(artifacts), "Missing direct network links")
            for path, content in assets.items():
                check(get(path) == content, f"Wrong asset {path}")
            if interactive:
                print(f"Open http://{address}/ in Safari. Press Enter to end the review.", flush=True)
                input()
            return {path: get(path) for path in links}
        finally:
            connection.close()
            server.shutdown()
            worker.join()


def verify(files, output, identity):
    record = json.loads(files["/source/build.json"])
    check(all(record.get(k) == v for k, v in identity.items()), "Wrong source identity")
    check(record["outputs"] == output, "Build does not match the record")
    for path in ("project.tar.gz", "notices.json"):
        check(digest(files["/source/" + path]) == record[path], f"Wrong {path}")


def recipient_copy(folder, files, source, output):
    # Model the directory handed to a recipient. Re-read it independently
    # of the HTTP offer, including the actual executable and desktop bytes.
    (folder / "source").mkdir(parents=True)
    for path, data in files.items():
        (folder / path.lstrip("/")).write_bytes(data)
    for path in output:
        target = folder / path
        target.parent.mkdir(parents=True, exist_ok=True)
        target.write_bytes((source / path).read_bytes())
    return ({path: (folder / path.lstrip("/")).read_bytes() for path in files},
            {path: digest((folder / path).read_bytes()) for path in output})


def main():
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("--interactive", action="store_true", help="keep the local example open until Enter")
    args = parser.parse_args()
    check((ROOT / "node_modules/vite").is_dir(), "Prepare UI dependencies first")
    revision = command(ROOT, "git", "rev-parse", "HEAD")
    check(not command(ROOT, "git", "status", "--porcelain", "--untracked-files=no"),
          "Use a clean committed revision")
    with tempfile.TemporaryDirectory(prefix="runmybox-source-") as work:
        source, received = Path(work) / "build", Path(work) / "received"
        identity, archive = snapshot(source, revision)
        output = build(source)
        inventory = notices(source)
        licenses = encode(inventory)
        record = {**identity, "target": "linux/arm64", "outputs": output,
                  "node": command(source, "node", "--version"), "debian": image_profile(source),
                  "project.tar.gz": digest(archive), "notices.json": digest(licenses)}
        files = {"/source/project.tar.gz": archive, "/source/notices.json": licenses,
                 "/source/build.json": encode(record)}
        delivered, hashes = recipient_copy(Path(work) / "recipient", files, source, output)
        verify(delivered, hashes, identity)
        fetched = network_copy(files, source / "ui/dist", args.interactive)
        check(fetched == delivered, "Network and recipient copies differ")
        verify(fetched, output, identity)
        with tarfile.open(fileobj=io.BytesIO(fetched["/source/project.tar.gz"])) as tar:
            tar.extractall(received, filter="data")
        check(json.loads((received / "SOURCE-REVIEW.json").read_bytes()) == identity, "Wrong source")
        check(build(received) == output, "Rebuild differs from the original output")
        check(notices(received) == inventory, "Rebuilt component notices differ")
        print("Modified test build based on", revision, "dated", identity["date"])
        for name in ("project.tar.gz", "notices.json"):
            print(name, record[name])
        print("Linux ARM64", output["runmybox"])
        print("Desktop", output["ui/dist/index.html"])
        print("Notices", ", ".join(sorted(inventory)))
        print("Recipient and HTTP copies match. Rebuilt", len(output), "files.")


if __name__ == "__main__":
    main()
