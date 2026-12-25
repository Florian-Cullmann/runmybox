# Parallel review exercise

[#7](https://github.com/Florian-Cullmann/runmybox/issues/7) · [DEV-02, DEV-03, TEST-02, REVIEW-02, REVIEW-03](../requirements.md#contribution-and-development) · [Q-26, A-12](../open-questions.md#development-and-testing)

Four T3 Code sessions shared one Mac. The inventory below describes their real checkouts. One session rehearsed the review order with generated changes in a separate local Git repository. The other tasks could continue without supplying code or running a second test server.

## Task map

Snapshot on 25 December 2026 at 17:05 CET. Session and checkout names are local aliases. All four heads started at `a16a2903f606` and the [Debian prerequisite](https://github.com/Florian-Cullmann/runmybox/pull/64) was already on `main`.

| Task | Session | Checkout | Branch | Open PR at snapshot | KiB excluding Git metadata |
| --- | --- | --- | --- | --- | ---: |
| Coordination | C | `./control` | `main` | No change | 193,312 |
| [#7 Review exercise](https://github.com/Florian-Cullmann/runmybox/issues/7) | R | `./review` | `t3/parallel-review-exercise` | None yet | 13,492 |
| [#28 Search](https://github.com/Florian-Cullmann/runmybox/issues/28) | S | `./search` | `t3/offline-content-search` | None yet | 13,492 |
| [#22 Archive and undo](https://github.com/Florian-Cullmann/runmybox/issues/22) | F | `./files` | `t3/zip-undo-delete-actions` | None yet | 13,492 |

Match `git worktree list --porcelain` to the assigned roles and open PR heads. For each selected checkout, subtract `du -sk .git` from `du -sk .`. The four trees totaled 233,788 KiB. Shared Git metadata used 17,292 KiB in the main checkout and each linked tree had a 4 KiB pointer. Only the coordinator had `node_modules` (177,492 KiB) and `ui/dist` (2,324 KiB). These are allocated sizes at one point in time. They exclude the guest and caches outside the checkouts.

Each checkout had its own tracked files. Potential overlaps included the [index](../README.md) and [open questions](../open-questions.md) across tasks, and File Manager for #22 and #28. Check actual changed paths and PR revisions again at handoff. The measured conflict below belongs only to the exercise.

## Review order

The local request labels below identify generated commits. They have no GitHub requests or approvals.

| Label | Worktree and branch | Review and integration |
| --- | --- | --- |
| A | `notes` | Copy the note. Independent of P and D. Review and integrate before or after P, then recheck the overlap. |
| P | `stage` | Copy the field log. Review before D. The prerequisite remains pending on the unchanged exercise base. |
| D | `rename` | Rename the staged log. Development and testing can continue on P. Integration waits for P on the target, a fresh diff and another check. |

A and P both add a command to the empty `copy` file. D adds a separate `rename` file. A clean cherry-pick of D alone therefore says nothing about whether the log exists. The combined candidate starts from P, resolves A’s conflict by keeping both copy commands, then applies D. The [owner reviews and decides](workflow.md#review-and-merge) on each actual PR revision. Passing checks grant no approval.

## How to test

1. Use Git, Python 3 and the [Debian guest prerequisites](debian-guest.md#start-and-stop). From the repository root, record `git rev-parse HEAD` and reserve the shared guest for one review at a time.
2. Run `python3 scripts/rehearse-reviews.py`. The [script](../../scripts/rehearse-reviews.py) creates disposable worktrees without a remote. It sends each revision’s commands to Robin through `npm run dev -- --server`. If sessions use a local queue, append the trusted wrapper command and its arguments to the Python invocation.
3. Expect six fresh guests, matching fixture hashes, a blocked rename without P, one Git conflict and identical final listings on both combined runs. The script checks the guest exit status and discard message before switching. Local commit IDs and elapsed times vary.

## Proof of Done

Run on 25 December 2026 with Git 2.54, Python 3.15, Lima 2.3.1 and the [Debian 13 ARM64 fixture](debian-guest.md#isolation-and-limits) from `a16a2903f606`. All six starts reported SHA-256 `f7840817a320b675a6ff1d9fd0a934bbe3b974f9b5e758726b9270545f79ee9e` and an empty `Home/Empty`. Every successful output matched its original in `Home/Documents` byte for byte. Each guest was discarded.

The temporary repository started at `c9fc17f`. The full run took 194.9 s. Times include the wait for the shared slot, boot, file checks and discard. The queue serialized guest commands across sessions. Queue time was not measured separately.

| Order | Candidate | Local revision | Elapsed | Observed result in `Home/Empty` |
| ---: | --- | --- | ---: | --- |
| 1 | A | `058b450` | 9.9 s | Only `Notes.txt` |
| 2 | P | `3adf53f` | 31.8 s | Only `Field log.txt` |
| 3 | D on base (`alone`) | `bc1cc98` | 29.0 s | `BLOCKED`, exit 42 before rename. No staged log. |
| 4 | P → D | `586cd84` | 10.5 s | Only `Ready.txt` |
| 5 | P → A → D (`combined`) | `bc801b4` | 9.4 s | `Notes.txt` and `Ready.txt` |
| 6 | Repeat combined | `bc801b4` | 103.8 s | Same two names and bytes |

This run showed no carryover between reviews. It did not test sustained parallel builds, the real #22 and #28 changes, live PR transitions or worktree cleanup. Q-26 remains open. The owner has yet to decide whether to automate updates to the task map.
