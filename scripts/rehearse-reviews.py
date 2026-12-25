"""Rehearse file reviews in a temporary Git repository and fresh Debian guests."""
import os
from pathlib import Path
import subprocess
import sys
import tempfile
import time


# Keep all Git operations local, even when called with a Git environment.
env = {k: v for k, v in os.environ.items() if not k.startswith("GIT_")}
env.update(GIT_CONFIG_NOSYSTEM="1", GIT_CONFIG_GLOBAL=os.devnull, GIT_EDITOR="true")


def git(folder, *args, expect=0):
    result = subprocess.run(["git", *args], cwd=folder, env=env, text=True,
                            stdout=subprocess.PIPE, stderr=subprocess.STDOUT)
    if result.returncode != expect:
        sys.exit(f"Unexpected git {args[0]} result in {folder.name}\n{result.stdout}")
    return result.stdout.strip()


def commit(folder, name, contents):
    (folder / name).write_text(contents)
    git(folder, "add", name)
    git(folder, "commit", "-m", folder.name)


def review(folder, expected, exit_code=0):
    revision = git(folder, "rev-parse", "--short", "HEAD")
    actions = git(folder, "show", "HEAD:copy")
    if git(folder, "ls-tree", "--name-only", "HEAD", "rename"):
        actions += "\n" + git(folder, "show", "HEAD:rename")
    # Run as Robin. Compare every output with its original and check the full listing.
    commands = f"""bash -eu -c '
cd /srv/review/Home
test -d Empty
test -z "$(ls -A Empty)"
{actions}
for file in Empty/*; do
    source=${{file#Empty/}}
    if test "$source" = Ready.txt; then source="Field log.txt"; fi
    cmp "Documents/$source" "$file"
done
echo "Files: $(LC_ALL=C ls -A Empty | paste -sd,)"
'
exit $?
"""
    started = time.monotonic()
    # A local queue command can prefix npm when several sessions share the guest.
    result = subprocess.run([*sys.argv[1:], "npm", "run", "dev", "--", "--server"],
                            input=commands, text=True, stdout=subprocess.PIPE, stderr=subprocess.STDOUT)
    lines = result.stdout.splitlines()
    hashes = [s for s in lines if s.startswith("Fixture SHA-256: ")]
    discarded = any(s.startswith("Guest discarded.") for s in lines)
    if result.returncode != exit_code or len(hashes) != 1 or f"Files: {expected}" not in lines or not discarded:
        sys.exit(f"Check failed for {folder.name} {revision}\n{result.stdout}")
    digests.update(hashes)
    if len(digests) != 1:
        sys.exit("Starting fixtures differ")
    print(f"{folder.name} {revision} {time.monotonic() - started:.1f}s {expected} {hashes[0]}", flush=True)


with tempfile.TemporaryDirectory() as temp:
    digests = set()
    root = Path(temp)
    base = root / "base"
    base.mkdir()
    git(base, "init", "-b", "base")
    git(base, "config", "user.name", "Reviewer")
    git(base, "config", "user.email", "reviewer@example.invalid")
    commit(base, "copy", "")
    print("base", git(base, "rev-parse", "--short", "HEAD"), flush=True)

    def branch(name, start="base"):
        git(base, "worktree", "add", "-q", "-b", name, str(root / name), start)
        return root / name

    notes, stage = branch("notes"), branch("stage")
    copy_notes = "cp Documents/Notes.txt Empty/\n"
    copy_log = 'cp "Documents/Field log.txt" Empty/\n'
    commit(notes, "copy", copy_notes)
    commit(stage, "copy", copy_log)
    rename = branch("rename", "stage")
    commit(rename, "rename", 'test -f "Empty/Field log.txt" || { echo "Files: BLOCKED"; exit 42; }\n'
                             'mv "Empty/Field log.txt" Empty/Ready.txt\n')
    review(notes, "Notes.txt")
    review(stage, "Field log.txt")
    alone = branch("alone")
    git(alone, "cherry-pick", "rename")
    review(alone, "BLOCKED", exit_code=42)
    review(rename, "Ready.txt")

    combined = branch("combined", "stage")
    git(combined, "cherry-pick", "notes", expect=1)
    if git(combined, "diff", "--name-only", "--diff-filter=U") != "copy":
        sys.exit("Expected a conflict in copy")
    print("Conflict in copy. Keeping both copies.", flush=True)
    (combined / "copy").write_text(copy_notes + copy_log)
    git(combined, "add", "copy")
    git(combined, "cherry-pick", "--continue")
    git(combined, "cherry-pick", "rename")
    review(combined, "Notes.txt,Ready.txt")
    review(combined, "Notes.txt,Ready.txt")
