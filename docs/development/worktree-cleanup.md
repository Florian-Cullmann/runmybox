# Worktree cleanup

[#8](https://github.com/Florian-Cullmann/runmybox/issues/8) · [DEV-04](../requirements.md#contribution-and-development) · [CORE-05](../requirements.md#project-principles-and-operating-context) · [Q-27, A-13](../open-questions.md#development-and-testing)

**Keep automatic cleanup off for live worktrees.** The [guard](../../scripts/worktree_cleanup.py) can remove only a task checkout in a temporary repository it creates. The [exercise](../../scripts/rehearse-cleanup.py) owns every writer and session there. The [parallel review exercise](parallel-reviews.md#task-map) identified real checkouts at one point in time. That snapshot cannot establish a safe deletion window.

## Assessment of T3 Code

We checked the [documented controls](https://github.com/pingdotgg/t3code/blob/main/docs/user/project-settings.md#storage-cleanup) and the read-only project and environment information before implementing the guard. No settings changed.

- Cleanup defaults to off. Inactivity, settlement or a closed request cannot prove integration. The merged-PR trigger supports squash and rebase into the default branch. The documentation describes protection for active and shared worktrees.
- **Uncommitted changes** permits removal of ignored files. Even **Any local files** excludes ignored `node_modules` directories, which can be deleted in retained worktrees.
- The inspected interfaces did not provide a complete register of releases or a way to exclude new users and writes during removal. We did not verify effective overrides or run T3 cleanup. Leave uncertain cases for the owner under the [workflow](workflow.md#worktree-cleanup).

## Checks at removal

Each task starts from a recorded fork point, adds two files in separate commits and has an independent change on `main`. The coordinator records the reviewed tip, target, method and target tips immediately before and after integration. All events are local to the generated repository.

1. Match the original directories, Git pointers, [worktree registration](https://git-scm.com/docs/git-worktree), branch and reviewed tip. Reject a lock, an unexpected Git operation or an ambiguous association.
2. Require a completed integration into `main`, the unchanged resulting tip and the original [merge base](https://git-scm.com/docs/git-merge-base). Compare the [raw changes](https://git-scm.com/docs/git-diff-tree) from fork to review against those from pre-integration to result. Paths, modes and full old and new object IDs must match. A merge must have the two recorded parents in order. A squash must have only the previous target as parent. For rebase, compare each nonempty change in both [linear histories](https://git-scm.com/docs/git-rev-list) in order. [Rewriting commits](https://docs.github.com/en/repositories/configuring-branches-and-merges-in-your-repository/configuring-pull-request-merges/about-merge-methods-on-github) can change their IDs.
3. Check [Git status](https://git-scm.com/docs/git-status) including staged, tracked, untracked and ignored files. Compare actual entries and bytes with the reviewed tree. Only flat, regular, non-executable files are supported in these fixtures.
4. Require a separate release for every attachment, a nonempty, unchanged set of participants and no overlap between sessions. A writer and a reviewer hand off sequentially. The same lock guards admission, release, the full recheck and `git worktree remove`. Only a passing dry review followed by a passing recheck permits removal. There is no force, prune or branch deletion.

This process lock cannot stop external writers. Live cleanup would need authoritative integration records, complete session ownership and exclusion of other users and writes through removal. Conflicts, overlapping edits or later target changes can make the comparison inconclusive. Keep those worktrees.

## How to test

From the repository root with Git and Python 3.10 or later, run the two commands separately.

```sh
python3 -B scripts/rehearse-cleanup.py
python3 -B scripts/rehearse-cleanup.py --exercise
```

The first command only reviews generated candidates. The second creates fresh repositories, reviews each candidate, introduces the late changes below and rechecks before cleanup. Neither accepts a checkout path. Expect 33 verified cases and only three `REMOVED` rows in the second run. Each temporary repository, including any retained fixture, is discarded after its assertions.

## Proof of Done

On 25 December 2026 with Git 2.54.0 and Python 3.15.2, 11 candidates passed dry review. Eight lost eligibility at the final check. Three checkout directories, their Git registrations and their administrative directories disappeared. All branch references stayed unchanged. The other 30 checkouts retained their entries, file bytes and registrations. These observations precede temporary repository teardown.

| Case | Dry review | Final decision and evidence |
| --- | --- | --- |
| `merge` | Eligible | Removed. Both parents and the full change matched. |
| `squash` | Eligible | Removed. The single new commit contained the full change. |
| `rebase` | Eligible | Removed. Both rewritten commits matched in order. |
| `ours` | Keep | The reviewed tip was a parent but the merge discarded its content. |
| `partial-squash` | Keep | Only the first change reached the target. |
| `earlier-squash` | Keep | An earlier squash supplied the first change. The recorded integration supplied only the second. |
| `reordered` | Keep | The combined change matched but the replay order differed. |
| `wrong-method` | Keep | A reported squash had two parents. |
| `closed` | Keep | Closed without integration. |
| `abandoned` | Keep | Task abandoned despite matching Git history. |
| `wrong-target` | Keep | The record named another target. |
| `missing-object` | Keep | Git could not read the recorded previous tip. |
| `locked` | Keep | Git reported a worktree lock. |
| `detached` | Keep | The checkout lost its task branch. |
| `index-lock` | Keep | An index lock appeared in Git metadata. |
| `shared` | Keep | Two attachments overlapped, even though both later released. |
| `active` | Keep | Only the writer released the checkout. |
| `unknown` | Keep | One registration was missing from the release evidence. |
| `staged` | Keep | The index contained a new edit. |
| `untracked` | Keep | An extra local file remained. |
| `ignored` | Keep | A generated `.env` remained. |
| `dependencies` | Keep | Ignored `node_modules` contained a file. |
| `test-data` | Keep | An ignored test directory contained a sample. |
| `empty-folder` | Keep | The directory listing exposed an extra empty folder. |
| `hidden-edit` | Keep | Bytes differed under Git's assume-unchanged flag. |
| `late-edit` | Eligible | Kept a new tracked edit. |
| `late-data` | Eligible | Kept ignored data added after squash. |
| `late-commit` | Eligible | Kept a new commit on the reviewed branch after rebase. |
| `late-target` | Eligible | Kept after another commit advanced `main`. |
| `late-lock` | Eligible | Kept after Git locked the worktree. |
| `late-replacement` | Eligible | Kept after replacement of the `.git` pointer with identical bytes. |
| `late-session` | Eligible | Kept when a new session attached. |
| `late-release` | Eligible | Kept when a new session attached and released after review. |
