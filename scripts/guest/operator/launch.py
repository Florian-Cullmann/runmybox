"""Run only in the isolated guest. Neither child receives the other's environment."""
import os
from pathlib import Path
import socket
import subprocess as sp
import sys

ROOT = Path("/opt/operator-review")
WORK = Path("/srv/desktop-review")


def main():
    if (os.getuid() != 0 or os.uname().nodename != "lima-review" or
            len(sys.argv) != 2 or sys.argv[1] not in ("check", "desktop") or
            sp.check_output(["ip", "route"]) or sp.check_output(["ip", "-6", "route"])):
        raise SystemExit("Use the disposable operator launcher.")
    server, sandbox = socket.socketpair()
    with server, sandbox:
        # unshare and this launcher only supervise child lifetime. No protocol
        # operation runs with elevated permissions.
        worker = sp.Popen(["unshare", "--pid", "--mount-proc", "--ipc", "--uts", "--net",
                           "--fork", "--kill-child", "--", "/usr/bin/python3", "-I", "-u",
                           ROOT / "worker.py"], stdin=sandbox, stdout=sandbox, cwd=ROOT, env={})
        sandbox.close()
        try:
            server.settimeout(10)
            if server.recv(1) != b"+":
                raise RuntimeError("Sandbox failed preflight")
            server.settimeout(None)
            print("Isolated worker ready. No network, privileges, credentials or desktop files.", flush=True)
            result = sp.run(["/usr/bin/setpriv", "--reuid=desktop-review", "--regid=desktop-review",
                             "--clear-groups", "--no-new-privs", ROOT / "operator.test",
                             "-test.run", "^TestOperatorDesktop$", "-test.v", "-test.timeout=1h"],
                            pass_fds=(server.fileno(),), cwd=WORK,
                            env={"RUNMYBOX_OPERATOR_MODE": sys.argv[1],
                                 "RUNMYBOX_OPERATOR_FD": str(server.fileno()), "TMPDIR": str(WORK)})
            server.close()
            if worker.wait(timeout=5) or result.returncode:
                raise RuntimeError("Operator test failed")
        finally:
            if worker.poll() is None:
                worker.kill()
                worker.wait()


if __name__ == "__main__":
    main()
