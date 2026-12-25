"""Verify cleanup decisions on generated Git histories, without a remote."""
import argparse
from dataclasses import dataclass
import os

from worktree_cleanup import Integration, Sandbox


@dataclass(frozen=True)
class Case:
    name: str
    expected: str | None = None
    method: str = "merge"
    late: bool = False


DIFFERENT = "incomplete or different integration"
CASES = (
    Case("merge"),
    Case("squash", method="squash"),
    Case("rebase", method="rebase"),
    Case("ours", DIFFERENT),
    Case("partial-squash", DIFFERENT, "squash"),
    Case("earlier-squash", DIFFERENT, "squash"),
    Case("reordered", "different replay", "rebase"),
    Case("wrong-method", "unexpected integration parents", "squash"),
    Case("closed", "no confirmed merge to main"),
    Case("abandoned", "no confirmed merge to main"),
    Case("wrong-target", "no confirmed merge to main"),
    Case("missing-object", "incomplete Git or filesystem evidence"),
    Case("locked", "locked"),
    Case("detached", "checkout or reviewed head changed"),
    Case("index-lock", "unexpected Git state"),
    Case("shared", "shared checkout"),
    Case("active", "missing session release"),
    Case("unknown", "missing session release"),
    Case("staged", "tracked or staged changes"),
    Case("untracked", "untracked files"),
    Case("ignored", "ignored files"),
    Case("dependencies", "ignored files"),
    Case("test-data", "ignored files"),
    Case("empty-folder", "extra entry"),
    Case("hidden-edit", "unsupported or changed file"),
    Case("late-edit", "tracked or staged changes", late=True),
    Case("late-data", "ignored files", "squash", late=True),
    Case("late-commit", "checkout or reviewed head changed", "rebase", late=True),
    Case("late-target", "target moved", late=True),
    Case("late-lock", "locked", late=True),
    Case("late-replacement", "checkout replaced", late=True),
    Case("late-session", "missing session release", late=True),
    Case("late-release", "session roster changed", late=True),
)


def commit(box, name, in_task=False):
    root = box.task if in_task else box.main
    (root / name).write_text(name + "\n")
    box.git("add", name, in_task=in_task)
    box.git("commit", "-m", name, in_task=in_task)


def integrate(box, case):
    writer = box.attach()
    commit(box, "first", in_task=True)
    if case.name == "shared":
        box.release(box.attach())
    box.release(writer)
    reviewer = box.attach()
    commit(box, "second", in_task=True)
    head = box.rev("task")
    commit(box, "independent")
    if case.name == "earlier-squash":
        box.git("merge", "--squash", head + "^")
        box.git("commit", "-m", "Earlier partial squash")
    before = box.rev("main")
    if case.name == "closed":
        box.release(reviewer)
        return Integration(head, before, before, case.method, "closed", "main")
    if case.name == "ours":
        box.git("merge", "-s", "ours", "--no-edit", head)
    elif case.name == "reordered":
        # Same final delta, wrong replay order.
        box.git("cherry-pick", head, head + "^")
    elif case.method == "rebase":
        box.git("switch", "-c", "replayed", head)
        box.git("rebase", "main")
        box.git("switch", "main")
        box.git("merge", "--ff-only", "replayed")
    elif case.method == "squash" and case.name != "wrong-method":
        box.git("merge", "--squash", head + "^" if case.name == "partial-squash" else head)
        box.git("commit", "-m", "Squash")
    else:
        box.git("merge", "--no-ff", "--no-edit", head)
    if case.name != "active":
        box.release(reviewer)
    if case.name == "missing-object":
        before = "0" * len(head)
    target = "other" if case.name == "wrong-target" else "main"
    state = "abandoned" if case.name == "abandoned" else "merged"
    return Integration(head, before, box.rev("main"), case.method, state, target)


def disturb(box, name):
    if name in ("locked", "late-lock"):
        box.git("worktree", "lock", str(box.task))
    elif name == "detached":
        box.git("switch", "--detach", in_task=True)
    elif name == "index-lock":
        (box.admin / "index.lock").touch()
    elif name == "unknown":
        box.sessions.pop()  # Lose one participant while another still appears released.
    elif name == "staged":
        (box.task / "first").write_text("staged\n")
        box.git("add", "first", in_task=True)
    elif name == "untracked":
        (box.task / "extra").write_text("local\n")
    elif name == "ignored":
        (box.task / ".env").write_text("generated\n")
    elif name in ("dependencies", "test-data", "late-data"):
        folder = box.task / ("node_modules" if name == "dependencies" else "test-data")
        folder.mkdir()
        (folder / "sample").write_text("fixture\n")
    elif name == "empty-folder":
        (box.task / "empty").mkdir()
    elif name in ("hidden-edit", "late-edit"):
        if name == "hidden-edit":
            box.git("update-index", "--assume-unchanged", "first", in_task=True)
        (box.task / "first").write_text("local edit\n")
    elif name == "late-commit":
        commit(box, "extra", in_task=True)
    elif name == "late-target":
        commit(box, "later")
    elif name == "late-replacement":
        pointer = box.task / ".git"
        replacement = box.task / "replacement"
        replacement.write_bytes(pointer.read_bytes())
        replacement.replace(pointer)
    elif name == "late-session":
        box.attach()
    elif name == "late-release":
        box.release(box.attach())


def snapshot(box):
    entries = {p.relative_to(box.task): p.read_bytes() if p.is_file() else None
               for p in box.task.rglob("*")}
    return box.registration(), entries


def check(case, exercise):
    box = Sandbox()
    with box.storage:
        change = integrate(box, case)
        if not case.late:
            disturb(box, case.name)
        initial = snapshot(box)
        review = box.review(change)
        if review.reason != (None if case.late else case.expected) or snapshot(box) != initial:
            raise RuntimeError(f"{case.name}: unexpected dry review {review.reason}")
        dry = review.reason or "eligible"
        if not exercise:
            print(f"{case.name:18} {dry}")
            return

        if case.late:
            disturb(box, case.name)
        prior = snapshot(box)
        branches = box.git("show-ref", "--heads")
        reason = box.cleanup(review)
        if reason != case.expected or box.git("show-ref", "--heads") != branches:
            raise RuntimeError(f"{case.name}: unexpected cleanup {reason}")
        if reason:
            if snapshot(box) != prior:
                raise RuntimeError(f"{case.name}: retained checkout changed")
        elif os.path.lexists(box.task) or box.registration() or box.admin.exists():
            raise RuntimeError(f"{case.name}: checkout still present")
        print(f"{case.name:18} {dry:40} {reason or 'REMOVED'}")


if __name__ == "__main__":
    parser = argparse.ArgumentParser(description=__doc__, allow_abbrev=False)
    parser.add_argument("--exercise", action="store_true",
                        help="also recheck and remove eligible generated worktrees")
    exercise = parser.parse_args().exercise
    print(f"{'Case':18} {'Dry review':40} {'Final recheck' if exercise else ''}")
    for case in CASES:
        check(case, exercise)
    print(f"Verified {len(CASES)} disposable cases.")
