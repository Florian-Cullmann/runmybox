"""PID 1 in the disposable test namespace. Never interpret client-provided text."""
import codecs
import ctypes as c
import errno
import json
import os
from pathlib import Path
import resource
import select
import signal
import socket
import subprocess as sp
import sys
import time

# Only these bytes can reach dash. Keep shape and output bounds matched to
# server/terminal. The local sample and all executable files are read-only.
COMMANDS = {
    "identity": b"/usr/bin/id -u",
    "location": b"pwd",
    "list": b"/usr/bin/ls -1",
    "samples": b"cd /samples",
    "root": b"cd /",
    "note": b"/usr/bin/cat /samples/note.txt",
}
STATES = {"R": "running", "S": "sleeping", "T": "stopped"}


def require(ok):
    if not ok:
        raise RuntimeError("Sandbox invariant failed")


def no_sockets():
    # The private control channel already exists. The shell inherits only
    # standard pipes. Also refuse creating sockets in this network namespace.
    lib = c.CDLL("libseccomp.so.2")
    lib.seccomp_init.restype = c.c_void_p
    policy = c.c_void_p(lib.seccomp_init(0x7fff0000))  # SCMP_ACT_ALLOW
    require(bool(policy))
    for name in (b"socket", b"socketpair", b"connect", b"unshare", b"setns", b"ptrace"):
        number = lib.seccomp_syscall_resolve_name(name)
        require(number >= 0)
        require(lib.seccomp_rule_add(policy, 0x00050000 | errno.EPERM, number, 0) == 0)
    require(lib.seccomp_load(policy) == 0)
    lib.seccomp_release(policy)
    for family in (socket.AF_INET, socket.AF_INET6, socket.AF_UNIX):
        try:
            socket.socket(family).close()
        except OSError as error:
            require(error.errno == errno.EPERM)
        else:
            raise RuntimeError("Unexpected socket access")


def status(proc, pid):
    fd = os.open(f"{pid}/status", os.O_RDONLY, dir_fd=proc)
    with os.fdopen(fd, encoding="ascii") as stream:
        return {key: value.strip() for key, value in (line.split(":", 1) for line in stream)
                if key in ("State", "CapEff", "NoNewPrivs", "Uid", "Gid", "Seccomp")}


def check_identity(proc, pid):
    fields = status(proc, pid)
    require(fields["Uid"].split() == ["15102"] * 4 and fields["Gid"].split() == ["15102"] * 4)
    require(int(fields["CapEff"], 16) == 0 and fields["NoNewPrivs"] == "1" and fields["Seccomp"] == "2")


def isolate():
    require(os.getpid() == 1 and os.getuid() == 0 and os.uname().nodename == "lima-review")
    require(Path.cwd() == Path("/opt/operator-review"))
    require(sp.check_output(["/usr/sbin/ip", "-o", "link", "show", "up"]) == b"")
    require(sp.check_output(["/usr/sbin/ip", "route"]) == b"")
    require(sp.check_output(["/usr/sbin/ip", "-6", "route"]) == b"")
    require(os.statvfs("box").f_flag & os.ST_RDONLY)
    # This descriptor addresses only PID 1 and its children. It stays in the
    # supervisor and is closed on exec. The shell has no /proc mount.
    proc = os.open("/proc", os.O_RDONLY | os.O_DIRECTORY | os.O_CLOEXEC)
    os.umask(0o077)
    resource.setrlimit(resource.RLIMIT_CORE, (0, 0))
    resource.setrlimit(resource.RLIMIT_NOFILE, (64, 64))
    resource.setrlimit(resource.RLIMIT_NPROC, (32, 32))
    libc = c.CDLL(None)
    require(libc.prctl(38, 1, 0, 0, 0) == 0)  # PR_SET_NO_NEW_PRIVS
    no_sockets()
    codecs.lookup("ascii")
    os.chroot("box")
    os.chdir("/")
    os.setgroups([])
    os.setgid(15102)
    os.setuid(15102)
    check_identity(proc, 1)
    require(not os.getgroups() and set(os.listdir("/")) <= {"usr", "lib", "lib64", "samples"})
    require(os.listdir("/samples") == ["note.txt"])
    return proc


def execute(shell, action):
    shell.stdin.write(COMMANDS[action] + b"\nprintf '\\nresult %s\\n' \"$?\"\n")
    shell.stdin.flush()
    output = b""
    while len(output) <= 512:
        line = shell.stdout.readline(514)
        if line == b"result 0\n":
            return output.rstrip(b"\n").decode("ascii")
        require(line and not line.startswith(b"result "))
        output += line
    raise RuntimeError("Unexpected diagnostic output")


def stop(shell):
    if shell.poll() is None:
        shell.kill()
    shell.wait(timeout=1)
    shell.stdout.close()
    shell.stdin.close()


def start(proc):
    shell = sp.Popen(["/usr/bin/dash", "-s"], env={"PATH": "/usr/bin", "HOME": "/"},
                     stdin=sp.PIPE, stdout=sp.PIPE, stderr=sp.STDOUT, close_fds=True, start_new_session=True)
    try:
        require(execute(shell, "identity") == "15102")
        check_identity(proc, shell.pid)
        fd = os.open(f"{shell.pid}/fd", os.O_RDONLY | os.O_DIRECTORY, dir_fd=proc)
        try:
            require(set(os.listdir(fd)) == {"0", "1", "2"})
        finally:
            os.close(fd)
        return shell
    except BaseException:
        stop(shell)
        raise


def timeout(*_):
    raise TimeoutError("Test shell timed out")


def main():
    proc = isolate()
    signal.signal(signal.SIGALRM, timeout)
    next_id, shells = 0, {}
    sys.stdout.buffer.write(b"+")
    try:
        while True:
            ready, _, _ = select.select([0], [], [], 1)
            for key, (shell, until) in list(shells.items()):
                if shell.poll() is not None or time.monotonic() >= until:
                    stop(shell)
                    del shells[key]
            if not ready:
                continue
            signal.alarm(3)
            line = sys.stdin.buffer.readline(1024)
            if not line:
                break
            require(line.endswith(b"\n"))
            query = json.loads(line)
            op, key = query["op"], query["key"]
            reply = {"ok": True}
            if op == "processes":
                pids = [1] + [shell.pid for shell, _ in shells.values()]
                reply["rows"] = [{"pid": pid, "state": STATES[status(proc, pid)["State"][0]]} for pid in pids]
            elif op == "open" and len(shells) < 8:
                next_id += 1
                shells[next_id] = (start(proc), time.monotonic() + 60)
                reply["key"] = next_id
            elif op == "close":
                if key in shells:
                    stop(shells.pop(key)[0])
            elif key in shells and op in ("check", "run"):
                shell, _ = shells[key]
                if op == "run":
                    reply["output"] = execute(shell, query["action"])
                shells[key] = (shell, time.monotonic() + 60)
            else:
                reply = {"ok": False}
            print(json.dumps(reply), flush=True)
            signal.alarm(0)
    finally:
        for shell, _ in shells.values():
            stop(shell)
        os.close(proc)


if __name__ == "__main__":
    main()
