"""Guarded cleanup for a process-owned, disposable Git repository only."""
from dataclasses import dataclass
import os
from pathlib import Path
import subprocess
import tempfile
from threading import Lock


@dataclass(frozen=True)
class Integration:
    """Local review and integration record, captured by the fixture coordinator."""

    head: str
    before: str
    after: str
    method: str
    state: str
    target: str


@dataclass(frozen=True)
class Review:
    change: Integration
    sessions: frozenset
    reason: str | None


class Keep(Exception):
    """A missing or failed proof blocks removal."""


class Sandbox:
    """One generated task, one writer and a complete register of its sessions."""

    def __init__(self):
        self.storage = tempfile.TemporaryDirectory(prefix="runmybox-cleanup-")
        root = Path(self.storage.name).resolve(strict=True)
        self.main = root / "main"
        self.task = root / "task"
        self.admin = self.main / ".git/worktrees/task"
        self.env = dict(PATH=os.environ["PATH"], HOME=str(root), LC_ALL="C",
                        GIT_CONFIG_NOSYSTEM="1", GIT_CONFIG_GLOBAL=os.devnull,
                        GIT_CEILING_DIRECTORIES=str(root), GIT_OPTIONAL_LOCKS="0")
        self.main.mkdir()
        self.git("init", "--template=", "-b", "main")
        (self.main / ".gitignore").write_text("node_modules/\n.env\ntest-data/\n")
        self.git("add", ".gitignore")
        self.git("commit", "-m", "Base")
        self.base = self.rev("main")
        self.git("worktree", "add", "-b", "task", str(self.task))
        self.identity = self._identity()
        # A normal commit adds its message file. Preserve any other new state.
        self.metadata = self._admin_entries() | {Path("COMMIT_EDITMSG")}
        self.gate = Lock()
        self.sessions = set()
        self.released = set()
        self.shared = False
        self.removed = False

    def git(self, *args, in_task=False):
        cmd = ["git", "--no-replace-objects", "-c", "user.name=Reviewer",
               "-c", "user.email=reviewer@example.invalid", *args]
        result = subprocess.run(cmd, cwd=self.task if in_task else self.main, env=self.env,
                                capture_output=True, check=True)
        return result.stdout

    def rev(self, ref):
        return self.git("rev-parse", "--verify", ref).decode("ascii").strip()

    def attach(self):
        with self.gate:
            if self.removed:
                raise RuntimeError("Removed checkout")
            if self.sessions != self.released:
                self.shared = True
            token = object()
            self.sessions.add(token)
            return token

    def release(self, token):
        with self.gate:
            if token not in self.sessions or token in self.released:
                raise ValueError("No matching attachment")
            self.released.add(token)

    def _identity(self):
        paths = (self.main, self.main / ".git", self.admin, self.task, self.task / ".git")
        return [(s.st_dev, s.st_ino) for s in (p.lstat() for p in paths)]

    def _admin_entries(self):
        return {p.relative_to(self.admin) for p in self.admin.rglob("*")}

    def registration(self):
        records = self.git("worktree", "list", "--porcelain", "-z").split(b"\0\0")
        task = b"worktree " + os.fsencode(self.task)
        return [r.split(b"\0")[1:] for r in records if r.split(b"\0", 1)[0] == task]

    def _check_checkout(self, head):
        if self._identity() != self.identity:
            raise Keep("checkout replaced")
        rows = self.registration()
        if any(field.startswith(b"locked") for row in rows for field in row):
            raise Keep("locked")
        if rows != [[b"HEAD " + head.encode("ascii"), b"branch refs/heads/task"]]:
            raise Keep("checkout or reviewed head changed")
        if ((self.admin / "commondir").read_bytes() != b"../..\n"
                or (self.task / ".git").read_bytes() != b"gitdir: " + os.fsencode(self.admin) + b"\n"
                or (self.admin / "gitdir").read_bytes() != os.fsencode(self.task / ".git") + b"\n"):
            raise Keep("uncertain Git association")
        if self._admin_entries() != self.metadata:
            raise Keep("unexpected Git state")

    def _delta(self, old, new):
        # Compare paths, old/new modes and full object IDs, including binary data.
        return self.git("diff-tree", "-r", "--raw", "--no-renames", "--no-abbrev",
                        "--no-commit-id", "-z", old, new)

    def _series(self, start, end):
        history = self.git("rev-list", "--reverse", "--parents", f"{start}..{end}")
        previous = start
        changes = []
        for line in history.decode("ascii").splitlines():
            revision, *parents = line.split()
            if parents != [previous]:
                raise Keep("nonlinear history")
            delta = self._delta(previous, revision)
            if not delta:
                raise Keep("empty step")
            changes.append(delta)
            previous = revision
        if previous != end or not changes:
            raise Keep("missing history")
        return changes

    def _check_integration(self, change):
        if change.state != "merged" or change.target != "main":
            raise Keep("no confirmed merge to main")
        if self.rev("refs/heads/main") != change.after:
            raise Keep("target moved")
        bases = self.git("merge-base", "--all", change.before, change.head)
        if bases.splitlines() != [self.base.encode("ascii")]:
            raise Keep("unexpected fork point")
        expected = self._delta(self.base, change.head)
        if not expected or self._delta(change.before, change.after) != expected:
            raise Keep("incomplete or different integration")
        if change.method == "rebase":
            if self._series(self.base, change.head) != self._series(change.before, change.after):
                raise Keep("different replay")
        elif change.method in ("merge", "squash"):
            parents = self.git("show", "-s", "--format=%P", change.after).decode("ascii").split()
            wanted = [change.before, change.head] if change.method == "merge" else [change.before]
            if parents != wanted:
                raise Keep("unexpected integration parents")
        else:
            raise Keep("unknown merge method")

    def _check_files(self, head):
        status = self.git("status", "--porcelain=v1", "-z", "--untracked-files=all",
                          "--ignored", "--ignore-submodules=none", in_task=True)
        if status.startswith(b"!! "):
            raise Keep("ignored files")
        if status.startswith(b"?? "):
            raise Keep("untracked files")
        if status:
            raise Keep("tracked or staged changes")

        # Status can miss empty directories and edits hidden by index flags.
        # These fixtures only admit plain, non-executable files at the root.
        names = {".git"}
        for item in self.git("ls-tree", "-z", head).split(b"\0")[:-1]:
            info, name = item.split(b"\t", 1)
            mode, kind, oid = info.split()
            path = self.task / os.fsdecode(name)
            if (mode != b"100644" or kind != b"blob" or path.is_symlink()
                    or not path.is_file() or path.stat().st_mode & 0o111
                    or path.read_bytes() != self.git("cat-file", "blob", oid.decode("ascii"))):
                raise Keep("unsupported or changed file")
            names.add(path.name)
        if names != {p.name for p in self.task.iterdir()}:
            raise Keep("extra entry")

    def _reason(self, change, sessions):
        try:
            self._check_checkout(change.head)
            self._check_integration(change)
            self._check_files(change.head)
        except Keep as reason:
            return str(reason)
        except (OSError, ValueError, subprocess.CalledProcessError):
            return "incomplete Git or filesystem evidence"
        if self.shared:
            return "shared checkout"
        if not self.sessions or self.sessions != self.released:
            return "missing session release"
        if sessions != self.sessions:
            return "session roster changed"
        return None

    def review(self, change):
        with self.gate:
            sessions = frozenset(self.sessions)
            return Review(change, sessions, self._reason(change, sessions))

    def cleanup(self, review):
        # Serialize admission with the entire recheck and non-forced removal.
        with self.gate:
            problem = self._reason(review.change, review.sessions)
            if problem is not None:
                return problem
            if review.reason is not None:
                return review.reason
            self.git("worktree", "remove", "--", str(self.task))
            self.removed = True
            return None
