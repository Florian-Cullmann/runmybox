"""Run the pinned service comparisons only inside a fresh, disconnected Debian guest."""
import contextlib
import hashlib
import http.client
import http.server
import json
import os
from pathlib import Path
import re
import secrets
import shutil
import socket
import sqlite3
import ssl
import struct
import subprocess as sp
import sys
import tempfile
import time
import wave

BASE = Path("/srv/references")
DESKTOP = Path("/srv/desktop")
IMAGES = Path("/var/tmp/reference-images")
APPS = {
    # Two addresses per private subnet. The gateway is the isolated Debian client.
    "jellyfin": ("192.0.2.0/29", "192.0.2.2", 8096, "/web/index.html", "12.3", "12.4"),
    "assistant": ("192.0.2.8/29", "192.0.2.10", 8123, "/onboarding.html", "2026.12.2", "2026.12.3"),
    "pihole": ("192.0.2.16/29", "192.0.2.18", 80, "/admin/login", "2026.11.0", "2026.12.0"),
}


def require(ok, message):
    if not ok:
        raise RuntimeError(message)


def command(*args, timeout=30):
    return sp.check_output(args, timeout=timeout, text=True).strip()


def docker(*args):
    if args[0] == "run":
        # Docker warns about the intentionally disabled routing between bridges.
        started = sp.run(["/usr/bin/docker", *args], capture_output=True, timeout=30, text=True)
        if started.returncode:
            raise RuntimeError(started.stderr.splitlines()[0][:240])
        return started.stdout.strip()
    return command("/usr/bin/docker", *args)


def private(folder, uid):
    folder.mkdir(mode=0o700)
    os.chown(folder, uid, uid)


def digest(path):
    with path.open("rb") as stream:
        return hashlib.file_digest(stream, "sha256").hexdigest()


def contents(root):
    # Quiescent directories only. Do not copy sockets, symlinks or external data.
    files = {}
    for p in sorted(root.rglob("*")):
        require(not p.is_symlink() and (p.is_dir() or p.is_file()), "Unexpected state entry")
        meta = p.stat()
        files[p.relative_to(root)] = (meta.st_mode, meta.st_uid, meta.st_gid, digest(p) if p.is_file() else "")
    return files


def stage(original, candidate):
    before = contents(original)
    require(before and not candidate.exists(), "Missing or occupied trial state")
    def owner(src, dst):
        # Apply before copystat so that chown cannot clear mode bits.
        s = src.stat()
        os.chown(dst, s.st_uid, s.st_gid)
        shutil.copystat(src, dst)
    shutil.copytree(original, candidate)
    for entry in before:
        owner(original / entry, candidate / entry)
    owner(original, candidate)
    require(contents(candidate) == before, "Trial state differs")
    return before


def isolate():
    require(socket.gethostname() == "lima-review" and os.getuid() == 0 and
            os.uname().machine == "aarch64" and not Path("/Users").exists() and
            not Path("/Volumes").exists() and not command("ip", "route") and
            not command("ip", "-6", "route") and
            [r.split(": ")[1] for r in command("ip", "-o", "link", "show", "up").splitlines()] == ["lo"],
            "Use the isolated guest launcher")
    require(not Path("/var/run/docker.sock").exists() and not BASE.exists(), "Use a fresh guest")


def load_image(directory, tag):
    manifest = json.loads((directory / "manifest.json").read_bytes())
    with tempfile.TemporaryDirectory(dir=IMAGES) as work:
        # Docker 26 cannot import zstd layers. Keep the original config ID and
        # uncompressed layer identities while changing only the transport.
        if any(layer["mediaType"].endswith("+zstd") for layer in manifest["layers"]):
            command("skopeo", "copy", "--dest-compress", "--dest-compress-format", "gzip",
                    "--dest-compress-level", "1", "dir:" + str(directory), "dir:" + work, timeout=300)
            directory = Path(work)
        command("skopeo", "copy", "dir:" + str(directory), "docker-daemon:" + tag, timeout=300)
    return manifest["config"]["digest"]


def web_password_file():
    return BASE / "webpass"


def prepare():
    BASE.mkdir(mode=0o700)
    private(BASE / "unrelated", 62000)
    (BASE / "unrelated/private.txt").write_text("Another account\n")
    (BASE / "media").mkdir()
    with wave.open(str(BASE / "media/Silence.wav"), "wb") as track:
        track.setparams((1, 2, 8000, 0, "NONE", ""))
        track.writeframes(bytes(16000))
    secret = web_password_file()
    secret.write_text(secrets.token_hex(24))
    secret.chmod(0o400)
    for number, (app, (subnet, _, _, _, previous, current)) in enumerate(APPS.items()):
        root = BASE / app
        root.mkdir()
        private(root / "state", 61001 + number if app != "pihole" else 0)
        if app == "assistant":
            config = root / "state/configuration.yaml"
            config.write_text("homeassistant:\n  name: Lab\n  time_zone: UTC\nfrontend:\napi:\nhttp:\n")
            os.chown(config, 61002, 61002)
        docker("network", "create", "--internal", "--subnet", subnet, app)
        net, = json.loads(docker("network", "inspect", app))
        require(net["Internal"] and net["Driver"] == "bridge", "Unexpected service network")
        for suffix, version in (("-base", previous), ("", current)):
            directory = IMAGES / (app + suffix)
            image = load_image(directory, "rmb-" + app + suffix + ":test")
            metadata, = json.loads(docker("image", "inspect", image))
            require(metadata["Id"] == image and metadata["Os"] == "linux" and
                    metadata["Architecture"] == "arm64" and
                    metadata["Config"]["Labels"]["org.opencontainers.image.version"] == version,
                    "Unexpected platform or image")
            print(app, version, image)


def definition(app, trial=False):
    root = BASE / app
    directory = IMAGES / (app if trial else app + "-base")
    image = json.loads((directory / "manifest.json").read_bytes())["config"]["digest"]
    state = root / ("trial" if trial else "state")
    args = ["run", "--pull=never", "-d", "--name", app, "--hostname", "lab-" + app,
            "--network", app, "--ip", APPS[app][1],
            "--cap-drop=ALL", "--security-opt=no-new-privileges", "--pids-limit=384",
            "--memory=1g", "--no-healthcheck", "--log-opt=max-size=1m", "--log-opt=max-file=1"]
    def bind(src, target, readonly=False):
        args.extend(["--mount", f"type=bind,src={src},dst={target}" + (",readonly" if readonly else "")])
    if app == "pihole":
        bind(state, "/etc/pihole")
        password_file = web_password_file()
        bind(password_file, f"/run/secrets/{password_file.name}", True)
        for capability in ("CHOWN", "DAC_OVERRIDE", "FOWNER", "KILL", "NET_BIND_SERVICE",
                           "SETFCAP", "SETGID", "SETUID", "SETPCAP"):
            args.append("--cap-add=" + capability)
        for setting in (f"WEBPASSWORD_FILE={password_file.name}", "FTLCONF_dns_hosts=192.0.2.123 sample.test",
                        "FTLCONF_dns_upstreams=127.0.0.1#5300", "FTLCONF_dhcp_active=false",
                        "FTLCONF_ntp_ipv4_active=false", "FTLCONF_ntp_ipv6_active=false",
                        "FTLCONF_ntp_sync_active=false", "FTLCONF_webserver_port=80"):
            args.extend(["--env", setting])
    else:
        bind(state, "/config")
        args += ["--user", "61001:61001" if app == "jellyfin" else "61002:61002"]
        if app == "jellyfin":
            bind(BASE / "media", "/media", True)
            bind(root / ("trial-cache" if trial else "cache"), "/cache")
        else:
            args += ["--entrypoint", "python3", "--env", "HOME=/config"]
    args.append(image)
    if app == "assistant":
        args += ["-m", "homeassistant", "--config", "/config", "--skip-pip"]
    return args


def request(app, path, method="GET", body=None, headers=None):
    _, ip, port, *_ = APPS[app]
    connection = http.client.HTTPConnection(ip, port, timeout=4)
    try:
        connection.request(method, path, json.dumps(body) if body is not None else None,
                           {"Content-Type": "application/json", **(headers or {})})
        response = connection.getresponse()
        return response.status, response.headers, response.read(2 << 20)
    finally:
        connection.close()


def wait_for_page(app):
    for _ in range(90):
        require(docker("inspect", "-f", "{{.State.Running}}", app) == "true", app + " exited during startup")
        try:
            status, headers, raw = request(app, APPS[app][3])
            if status == 200 and b"<html" in raw.lower() and (
                    app != "jellyfin" or request(app, "/health")[2] == b"Healthy"):
                return headers
        except (OSError, http.client.HTTPException):
            pass
        time.sleep(1)
    raise RuntimeError(app + " did not return its web page")


def dns_query(kind):
    # A single generated local name. Never use the host's configured resolver.
    query = struct.pack("!6H", 38, 0x100, 1, 0, 0, 0) + b"\x06sample\x04test\x00\x00\x01\x00\x01"
    with socket.socket(socket.AF_INET, kind) as client:
        client.settimeout(4)
        client.connect((APPS["pihole"][1], 53))
        if kind == socket.SOCK_STREAM:
            client.sendall(struct.pack("!H", len(query)) + query)
            with client.makefile("rb") as stream:
                size, = struct.unpack("!H", stream.read(2))
                answer = stream.read(size)
        else:
            client.send(query)
            answer = client.recv(4096)
    require(answer[:2] == query[:2] and answer[2] & 128 and answer[3] & 15 == 0 and
            answer[6:8] == b"\x00\x01" and answer.endswith(socket.inet_aton("192.0.2.123")),
            "Incorrect local DNS response")


def probe(app):
    status, _, page = request(app, APPS[app][3])
    require(status == 200 and b"<html" in page.lower(), app + " page unavailable")
    private_path = {"jellyfin": "/System/Configuration", "assistant": "/api/config", "pihole": "/api/config"}
    require(request(app, private_path[app])[0] == 401, app + " allowed anonymous configuration access")
    if app == "jellyfin":
        status, _, data = request(app, "/System/Info/Public")
        require(status == 200 and json.loads(data)["Id"], "No Jellyfin server ID")
        return json.loads(data)["Id"]
    if app == "pihole":
        dns_query(socket.SOCK_STREAM)
        dns_query(socket.SOCK_DGRAM)


def check_settings(app, trial, initial):
    state = BASE / app / ("trial" if trial else "state")
    version = APPS[app][-1 if trial else -2]
    if app == "jellyfin":
        path = "/Startup/Configuration"
        if initial:
            config = json.loads(request(app, path)[2])
            config.update(ServerName="Media lab", UICulture="en-US", MetadataCountryCode="DE",
                          PreferredMetadataLanguage="en")
            require(request(app, path, "POST", config)[0] == 204, "Cannot write Jellyfin configuration")
        require(json.loads(request(app, path)[2])["ServerName"] == "Media lab", "Jellyfin name changed")
        require(json.loads(request(app, "/System/Info/Public")[2])["Version"] == version + ".0",
                "Unexpected Jellyfin version")
    elif app == "assistant":
        require((state / ".HA_VERSION").read_text().strip() == version and
                "name: Lab" in (state / "configuration.yaml").read_text() and
                request(app, "/api/onboarding")[0] == 200, "Unexpected Home Assistant state")
    else:
        # The secret never goes into a command argument, environment variable or log.
        status, _, raw = request(app, "/api/auth", "POST", {"password": web_password_file().read_text()})
        require(status == 200, "Pi-hole refused its mounted secret")
        headers = {"X-FTL-SID": json.loads(raw)["session"]["sid"]}
        try:
            for group, key, value in (("dhcp", "active", False), ("dns", "hosts", ["192.0.2.123 sample.test"])):
                status, _, raw = request(app, f"/api/config/{group}/{key}", headers=headers)
                require(status == 200 and json.loads(raw)["config"][group][key] == value,
                        "Unexpected Pi-hole settings")
        finally:
            require(request(app, "/api/auth", "DELETE", headers=headers)[0] == 204, "Pi-hole logout failed")


def check_access(app, pid):
    require(Path("/proc/sys/net/ipv4/ip_forward").read_text().strip() == "0" and
            not command("ip", "route", "show", "default") and not command("ip", "-6", "route", "show", "default"),
            "Guest routes changed")
    ns = ["nsenter", "--target", str(pid), "--net"]
    for family in ("-4", "-6"):
        require(not command(*ns, "ip", family, "route", "show", "default"), "Unexpected external route")
    docker("exec", app, "sh", "-ec",
           "test ! -e /srv/references/unrelated/private.txt && test ! -e /var/run/docker.sock")
    if app == "jellyfin":
        docker("exec", app, "sh", "-ec", """
            test "$(id -u)" = 61001
            test -w /config && test -w /cache
            if touch /media/new-file 2>/dev/null; then exit 1; fi
            /usr/lib/jellyfin-ffmpeg/ffprobe -v error -show_streams /media/Silence.wav | grep -q codec_name=pcm_s16le
        """)
        require(not (BASE / "media/new-file").exists(), "Media unexpectedly writable")
    if app == "pihole":
        # Exercise real bind conflicts in the service namespace only.
        command(*ns, "python3", "-I", "-c", """
import errno, socket
for kind, port in [(socket.SOCK_STREAM, 53), (socket.SOCK_DGRAM, 53),
                   (socket.SOCK_STREAM, 80), (socket.SOCK_DGRAM, 67)]:
    with socket.socket(socket.AF_INET, kind) as sock:
        try:
            sock.bind(("0.0.0.0", port))
        except OSError as exc:
            if port == 67 or exc.errno != errno.EADDRINUSE:
                raise
        else:
            if port != 67:
                raise RuntimeError("Missed port conflict")
""")


def start(app, trial=False, initial=False):
    container = docker(*definition(app, trial))
    details, = json.loads(docker("inspect", container))
    host = details["HostConfig"]
    require(not host["Privileged"] and not host["Devices"] and not host["PortBindings"] and
            host["NetworkMode"] == app and set(host["CapDrop"]) == {"ALL"} and
            "no-new-privileges" in host["SecurityOpt"] and
            not any(c.endswith("NET_ADMIN") for c in host["CapAdd"] or []), "Unexpected container access")
    headers = wait_for_page(app)
    identity = probe(app)
    check_access(app, details["State"]["Pid"])
    check_settings(app, trial, initial)
    policy = headers.get("Content-Security-Policy", "")
    frame = [part.strip() for part in policy.split(";") if part.strip().startswith("frame-ancestors")]
    print(app, APPS[app][-1 if trial else -2], "HTTP 200, X-Frame-Options",
          headers.get("X-Frame-Options", "absent"), "frame-ancestors", frame or "absent")
    return identity


def exercise(app):
    root = BASE / app
    if app == "jellyfin":
        private(root / "cache", 61001)
        private(root / "trial-cache", 61001)
    if app == "pihole":
        # A first launch would otherwise try to fetch a public block list.
        docker("run", "--pull=never", "--rm", "--network=none", "--cap-drop=ALL",
               "--security-opt=no-new-privileges", "--entrypoint=sh",
               "--mount", f"type=bind,src={root}/state,dst=/etc/pihole", definition(app)[-1],
               "-ec", "test ! -e /etc/pihole/gravity.db; "
               "pihole-FTL sqlite3 -ni /etc/pihole/gravity.db </etc/.pihole/advanced/Templates/gravity.db.sql")
        with contextlib.closing(sqlite3.connect(root / "state/gravity.db")) as db:
            db.executemany("INSERT OR REPLACE INTO info (property,value) VALUES (?,0)",
                           [("gravity_count",), ("antigravity_count",)])
            db.commit()
    old = start(app, initial=True)
    docker("stop", "--time=25", app)
    require(docker("wait", app) == "0", "No clean stop before copying application state")
    docker("rm", app)
    before = stage(root / "state", root / "trial")
    # Start a real newer release only on the private trial copy. Fail the trial
    # after its first successful probe and reject promotion of the stopped process.
    require(start(app, True) == old, "Trial identity differs")
    docker("kill", "--signal=KILL", app)
    require(docker("wait", app) == "137" and docker("inspect", "-f", "{{.State.Running}}", app) == "false",
            "The trial did not stop as expected")
    docker("rm", app)
    require(contents(root / "state") == before, "Trial changed original state")
    require(start(app) == old, "Recovered service identity differs")
    print(app, "trial exited 137, verified", len(before), "unchanged entries, prior release serving")


def restricted(*args):
    return ["setpriv", "--reuid=runmybox", "--regid=runmybox", "--init-groups", "--no-new-privs", *args]


def login_page(call):
    # The guest prints its launch instructions just before opening the TLS
    # socket. Retry only a refused, read-only request, never a login or logout.
    for attempt in range(100):
        try:
            return call("GET", 200, "/login").decode()
        except ConnectionRefusedError:
            if attempt == 99:
                raise
            time.sleep(.05)


def desktop_review(secret):
    cookie = token = ""
    tls = ssl.create_default_context(cafile=str(DESKTOP / "cert.pem"))

    def call(method, status, path="/api/v1/session", data=None):
        nonlocal cookie
        client = http.client.HTTPSConnection("127.0.0.1", 8443, context=tls, timeout=5)
        try:
            client.request(method, path, None if data is None else json.dumps(data),
                           {"Origin": "https://127.0.0.1:8443", "Cookie": cookie,
                            "X-CSRF-Token": token, "Content-Type": "application/json"})
            res = client.getresponse()
            body = res.read()
            require(res.status == status, f"Unexpected desktop response {res.status}")
            for name, value in res.getheaders():
                if name.lower() == "set-cookie" and "=;" not in value:
                    cookie = value.split(";")[0]
            return body
        finally:
            client.close()

    token = re.search('name="runmybox-login" content="([^"]+)"', login_page(call))[1]
    token = json.loads(call("POST", 200, data={"username": "robin", "password": secret}))["csrf"]
    call("GET", 200)
    before = running()
    for app in APPS:
        probe(app)
    call("DELETE", 204)
    call("GET", 401)
    reconnect()
    require(before == running(), "Service restarted on desktop logout")
    print("Signed out, session rejected, independent client reconnected to all three unchanged processes.")


def running():
    data = json.loads(docker("inspect", *APPS))
    require(len(data) == len(APPS) and all(c["State"]["Running"] for c in data), "Service stopped")
    return [(c["Id"], c["State"]["StartedAt"], c["RestartCount"]) for c in data]


def reconnect():
    sp.run(["setpriv", "--reuid=nobody", "--regid=nogroup", "--clear-groups", "--no-new-privs",
            "python3", "-I", __file__, "probe"], check=True, timeout=40)


def serve_views():
    # A separate, unprivileged origin only for browser compatibility checks.
    class Views(http.server.BaseHTTPRequestHandler):
        def do_GET(self):
            if self.headers.get("Host") != "127.0.0.1:18038" or self.path != "/":
                self.send_error(404)
                return
            body = b"""<!doctype html><meta charset=utf-8><title>Service views</title>
<style>body{margin:0;background:#17283b;color:white;font:15px system-ui}
nav,div{display:flex;align-items:center;gap:16px}nav{padding:18px 24px;flex-wrap:wrap}
div{padding:0 20px;border-left:1px solid #ffffff44}a{color:#a7e4ff}
iframe{border:0;width:100%;height:calc(100vh - 66px);background:white}</style>
<nav>Service views
<div>Jellyfin <a href="http://127.0.0.1:18096/web/index.html" target="view">Test frame</a>
<a href="http://127.0.0.1:18096/web/index.html" target="_blank" rel="noopener noreferrer">New tab</a></div>
<div>Home Assistant <a href="http://127.0.0.1:18123/" target="view">Test frame</a>
<a href="http://127.0.0.1:18123/" target="_blank" rel="noopener noreferrer">New tab</a></div>
<div>Pi-hole <a href="http://127.0.0.1:18080/admin/login" target="view">Test frame</a>
<a href="http://127.0.0.1:18080/admin/login" target="_blank" rel="noopener noreferrer">New tab</a></div></nav>
<iframe title="Service" name="view" sandbox="allow-scripts allow-forms allow-same-origin"></iframe>"""
            self.send_response(200)
            self.send_header("Content-Type", "text/html; charset=utf-8")
            self.send_header("Content-Security-Policy", "default-src 'none'; style-src 'unsafe-inline'; "
                             "frame-src http://127.0.0.1:18096 http://127.0.0.1:18123 http://127.0.0.1:18080; "
                             "base-uri 'none'; frame-ancestors 'none'")
            self.send_header("Content-Length", str(len(body)))
            self.end_headers()
            self.wfile.write(body)

        def log_message(self, *_):
            pass

    with http.server.ThreadingHTTPServer(("127.0.0.1", 18038), Views) as server:
        server.serve_forever()


@contextlib.contextmanager
def process(args, **kwargs):
    child = sp.Popen(args, **kwargs)
    try:
        yield child
    finally:
        child.terminate()
        child.wait(timeout=30)


def review(interactive):
    isolate()
    with (IMAGES / "daemon.log").open("x") as log, process(
        ["dockerd", "--bridge=none", "--ip-forward=false", "--ip-masq=false", "--iptables=false",
         "--ip6tables=false", "--userland-proxy=false", "--storage-driver=overlay2"],
        stdout=log, stderr=log
    ) as daemon:
        for _ in range(150):
            require(daemon.poll() is None, "Docker daemon exited")
            if sp.run(["docker", "info"], stdout=sp.DEVNULL, stderr=sp.DEVNULL).returncode == 0:
                break
            time.sleep(.1)
        else:
            raise RuntimeError("Docker did not start")
        require(sp.run(restricted("docker", "info"), stdout=sp.DEVNULL, stderr=sp.DEVNULL).returncode != 0,
                "Desktop unexpectedly controls Docker")
        prepare()
        media = digest(BASE / "media/Silence.wav")
        for app in APPS:
            exercise(app)
        require(digest(BASE / "media/Silence.wav") == media, "Media changed")
        print("Read-only media SHA-256", media)
        with process(restricted("./runmybox", "-review", "-mounted-transfers"), cwd=DESKTOP,
                     stdin=sp.PIPE, stdout=sp.PIPE, text=True) as service:
            lines = [service.stdout.readline().strip() for _ in range(4)]
            require(lines[0].startswith("Open ") and lines[-1].startswith("Press Enter"), "Desktop failed")
            desktop_review(lines[1].split()[-1])
            if interactive:
                with process(restricted("python3", "-I", __file__, "views")):
                    print(*lines[:3], "Frame test http://127.0.0.1:18038/",
                          "Type check to reconnect or press Enter to discard the guest.", sep="\n")
                    for line in sys.stdin:
                        if not line.strip():
                            break
                        if line.strip() == "check":
                            reconnect()
        for app in APPS:
            docker("stop", "--time=25", app)


if __name__ == "__main__":
    require(len(sys.argv) == 2 and socket.gethostname() == "lima-review", "Use the guest launcher")
    mode = sys.argv[1]
    if mode == "probe" and os.getuid() != 0:
        for name in APPS:
            probe(name)
            print(name, "HTTP 200" + (", DNS TCP/UDP OK" if name == "pihole" else ""))
    elif mode == "views" and os.getuid() != 0:
        serve_views()
    elif mode in ("references", "references-check"):
        review(mode == "references")
    else:
        sys.exit("Unknown review")
