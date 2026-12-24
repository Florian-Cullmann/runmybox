# Technical feasibility

**23 December 2026** · Assessment of the [RunMyBox requirements](requirements.md) and [technical direction](technical-direction.md). Debian and the frontend stack are selected. The recommendations below are proposals. The assessment used upstream documentation, a read-only host and tool inventory, and isolated file operations. No RunMyBox software, VM or automation was built or run.

**Follow-up.** The [Debian guest review](development/debian-guest.md#resource-measurements) records later measurements with the proposed settings. The findings below describe the initial assessment.

## Findings

| Question | Assessment | Main uncertainty |
| --- | --- | --- |
| [Backend](#backend) | Go is the recommended starting point for the Debian service. Rust is a viable alternative. | Mapping each caller to the correct filesystem and administrative permissions. |
| [Development on a Mac](#development-on-a-mac) | Run UI checks locally and evaluate a single native Debian ARM64 guest for integration checks. | Idle CPU, disk growth and behavior on physical servers remain unmeasured. |
| [Parallel development](#parallel-development) | Separate worktrees and sequential reviews are practical. Automatic removal is conditional. | Proving that every change is integrated and every user of a checkout has released it. |
| [Browser desktop](#browser-desktop) | Built-in windows and file interactions are feasible with standard browser APIs. | Browser shortcuts, built-in draft recovery and support for embedding Docker web interfaces need separate checks. |

The [local checks](#local-checks) establish what was observed. The [server checks](#server-integration) cover dependencies a desktop demonstration cannot validate. The [open questions](open-questions.md#development-scope) identify choices that still require a decision.

## Backend

**[Q-29](open-questions.md#development-and-testing), [Q-12, Q-13](open-questions.md#files-and-permissions) · CORE-05, CORE-06, ACCESS-02, FILE-01**

Compare Go and Rust for the same workload. The service must deliver a local desktop, serve concurrent requests, stream files and delegate a small set of administrative operations. Neither language determines which user may access a file.

| Criterion | Go | Rust |
| --- | --- | --- |
| HTTP and local assets | [HTTP serving](https://pkg.go.dev/net/http) and [embedding files](https://pkg.go.dev/embed) are available in the standard library. The Vite output could travel with the service. | [Axum](https://docs.rs/axum/latest/axum/) with [Tokio](https://tokio.rs/tokio/tutorial) provides a viable asynchronous service. The project would maintain the framework and runtime dependencies. |
| Memory and latency | The [garbage collector](https://go.dev/doc/gc-guide) trades CPU work against heap use. Large transfers should use bounded buffers. | [Ownership](https://doc.rust-lang.org/book/ch04-01-what-is-ownership.html) manages memory without a tracing collector. Contributors need to understand ownership across concurrent operations. |
| Filesystem safety | [Rooted filesystem operations](https://go.dev/blog/osroot) can constrain paths to an approved directory. Mount and device access still need explicit controls. | The [filesystem documentation](https://doc.rust-lang.org/std/fs/) describes races between validating a path and using it. A directory-relative access strategy still needs selection and tests. |
| Linux deployment | ARM64 and AMD64 appeared in the local target list. Native library bindings introduce [cross-compilation constraints](https://pkg.go.dev/cmd/cgo). | Rust documents both [Linux targets](https://doc.rust-lang.org/rustc/platform-support.html). Neither Linux target was installed on the test host. |

**Recommendation.** Prefer Go for the first service. The standard library covers the core HTTP, asset and file-handling tasks with fewer initial framework choices. That fits the contributor and maintenance goals. This is an engineering judgment. Neither service was benchmarked. Compare peak memory, request latency during transfers, cancellation and contributor setup effort before making performance claims.

### Access boundaries

- **Browser to service.** Serve the UI and API under one local origin. Authenticate the session, [authorize every request](https://cheatsheetseries.owasp.org/cheatsheets/Authorization_Cheat_Sheet.html) and protect state-changing requests against [cross-site request forgery](https://cheatsheetseries.owasp.org/cheatsheets/Cross-Site_Request_Forgery_Prevention_Cheat_Sheet.html). Check both source and destination on moves.
- **Service to files.** Resolve a share identifier to an authorized directory on the server. Use the caller's effective rights. [Go's directory roots](https://pkg.go.dev/os#Root) can cross mounts. An administrative mount inside a permitted directory would defeat a path-only policy.
- **Service to administration.** Run the network-facing service without administrative privileges. Evaluate narrow, separately authorized operations for disk and container management. Keep arbitrary shell execution and the [Docker daemon socket](https://docs.docker.com/engine/security/) out of the web service. Evaluate [systemd isolation](https://www.freedesktop.org/software/systemd/man/latest/systemd.exec.html) on Debian.

**Evidence still needed.** With disposable data, exercise the same private and group folders as two users and one app. Compare allowed and denied reads, moves and search results over SMB and the API. Repeat after access is revoked and with a link crossing the share boundary. Any unauthorized access rules out the tested design.

## Development on a Mac

**[Q-25](open-questions.md#development-and-testing) · TEST-01 to TEST-05, A-12, A-14**

| Check | Proposed environment | What it can establish |
| --- | --- | --- |
| Window behavior and layout | Local frontend in Safari, generated folder entries, VM stopped | Interaction quality and visual alignment with the [reference](vision.md#desktop-reference). |
| Real file operations, SMB and containers | One headless Debian ARM64 VM with disposable guest disks | Linux behavior, app access and server-side effects observable from a second client. |
| Hardware behavior | A representative, isolated target with expendable media | USB boot, physical disk recovery and hardware-dependent features. An ARM guest cannot establish x86 compatibility. |

[Apple's virtualization sample](https://developer.apple.com/documentation/virtualization/running-linux-in-a-virtual-machine) requires the guest kernel to match the host architecture. [Lima's VZ driver](https://lima-vm.io/docs/config/vmtype/vz/) and [Debian ARM64 image definition](https://github.com/lima-vm/lima/blob/master/templates/_images/debian-13.yaml) support that combination. Prefer native ARM64 images and evaluate [multi-platform availability](https://docs.docker.com/build/building/multi-platform/) per app.

**Trial settings.** Start with 2 virtual CPUs, 4 GiB RAM and a 16 GiB virtual system disk for small file tests. Check actual free space before adding images or data disks. [Lima's documented defaults](https://lima-vm.io/docs/config/) include a larger disk and a shared home directory. Disable personal directory mounts. Use guest-local files and a host-reachable guest address such as [vzNAT](https://lima-vm.io/docs/config/network/vznat/) for SMB. Verify that test services are reachable only by the intended clients.

**Resource check to run.** Measure five minutes each with the VM stopped, idle after boot, copying generated files and idle again. Repeat with one representative container. Record total host CPU, guest CPU, memory pressure, swap growth and actual disk allocation separately. Compare the second idle period with the first. Sustained activity after work ends warrants investigation. A vCPU count alone cannot guarantee acceptable idle load.

**Sequential review.** Reserve the guest for one review at a time. Record the revision, fixture set, guest state and result. Reset generated data and app state between changes, then repeat the same check. A shared guest tests isolation only if the second run cannot see the first run's edits.

## Parallel development

**[Q-26 to Q-28](open-questions.md#development-and-testing) · DEV-02 to DEV-04, REVIEW-02, A-12, A-13**

[T3 Code](https://github.com/pingdotgg/t3code/blob/main/docs/user/thread-sidebar.md) offers a separate worktree for a new thread. Threads in the same checkout share its branch. [Git worktrees](https://git-scm.com/docs/git-worktree) share repository data but each checkout can accumulate its own dependencies and build output. Measure disk use with three to four active tasks before assuming it scales.

**Proposed review model.** Associate one task with a thread, worktree path, branch and pull request. Record the reviewed commit, prerequisites, target branch and test result in the request. For example, if a file preview depends on new selection behavior, review selection first. If the preview was based on that branch, [change its base](https://docs.github.com/en/pull-requests/collaborating-with-pull-requests/proposing-changes-to-your-work-with-pull-requests/changing-the-base-branch-of-a-pull-request) after integration, inspect the resulting diff and retest. Independent work can continue.

**Human approval.** Require pull requests for the default branch and keep automatic merging off. [Branch protection](https://docs.github.com/en/repositories/configuring-branches-and-merges-in-your-repository/managing-protected-branches/about-protected-branches) can restrict direct pushes, with administrator bypass behavior to consider. [Authors cannot approve their own pull requests](https://docs.github.com/en/pull-requests/how-tos/review-pull-requests/approving-a-pull-request-with-required-reviews). If the owner and automation share a GitHub identity, a mandatory second approval can block solo work. Reserve the merge action for the owner and keep merge authority out of unattended sessions. A shared credential cannot establish who approved a change.

### Cleanup safety

The [T3 Code cleanup settings](https://github.com/pingdotgg/t3code/blob/main/docs/user/project-settings.md) include a merged-request trigger and protections for active or shared worktrees. The documented default local-change check can discard ignored files. Even **Any local files** excludes `node_modules`. The available controls need verification against the [RunMyBox retention rules](development/workflow.md#worktree-cleanup).

| Case | Evidence required before removal |
| --- | --- |
| Merge preserving commits | Confirm the reviewed tip matches the checkout and is an [ancestor](https://git-scm.com/docs/git-merge-base) of the current target. Also check the recorded merge and any later local work. |
| Squash or rebase | [GitHub can change commit identities](https://docs.github.com/en/repositories/configuring-branches-and-merges-in-your-repository/configuring-pull-request-merges/about-merge-methods-on-github). Require evidence tying the reviewed revision to the integrated changes. Retain the checkout if equivalence is uncertain. |
| Closed, inactive or abandoned task | Keep it. Closing a request or settling a thread cannot establish integration. |
| Any candidate | Recheck active sessions, shared use, locks, tracked changes, untracked and [ignored files](https://git-scm.com/docs/git-status) immediately before removal. Preserve local-only material and uncertain cases. |

**Recommendation.** Leave automatic removal disabled until disposable worktrees pass these cases, including a new edit or session appearing during cleanup. Never force removal. Git pruning clears stale administrative records and cannot decide whether a live checkout is safe to delete.

## Browser desktop

**[Q-06 to Q-08](open-questions.md#desktop-and-sessions), [Q-09 to Q-11](open-questions.md#files-and-permissions), [Q-22](open-questions.md#applications-and-virtualization) · DESK-01 to DESK-06, DESK-08, APP-04, FILE-08, FILE-09, A-03, A-04**

Use the [selected frontend stack](technical-direction.md#browser-desktop) to represent each window as an independent instance inside the page. Give each a stable identity, app, bounds, stacking order, display state and last focused control. The desktop should own window placement and focus. Apps should own document contents and editing state.

| Interaction | Documented capability and limit | Proposed acceptance check in Safari |
| --- | --- | --- |
| Move, resize and snap | [Pointer capture](https://developer.mozilla.org/en-US/docs/Web/API/Element/setPointerCapture) keeps move events directed to the active handle. Compute bounds inside the usable desktop. | Open two instances, drag beyond the title bar, resize, snap, minimize and restore. Verify focus, app state and taskbar selection after each action. |
| Menus and shortcuts | [Context menu events](https://developer.mozilla.org/en-US/docs/Web/API/Element/contextmenu_event) support custom commands. [Non-cancelable events](https://developer.mozilla.org/en-US/docs/Web/API/Event/preventDefault) cannot be overridden. Provide visible alternatives. | Check right-click, keyboard access and [Escape returning focus](https://www.w3.org/WAI/ARIA/apg/patterns/menu/). Ensure text editing and browser shortcuts still work. |
| File drops | [External file drops](https://developer.mozilla.org/en-US/docs/Web/API/HTML_Drag_and_Drop_API/File_drag_and_drop) supply local files. Internal drags can carry server file references. | Move a selection between windows, then drop a local file into the same folder. Verify server contents via SMB. Offer a file picker and ask before resuming an interrupted transfer. |
| Clipboard | [WebKit](https://webkit.org/blog/10855/async-clipboard-api/) requires a secure context and restricts access based on user actions. [Localhost has special treatment](https://developer.mozilla.org/en-US/docs/Web/Security/Secure_Contexts). | Test on the actual local network origin as well as localhost. Verify permitted and refused paste. Keep file copy commands usable inside the desktop if system clipboard access is denied. |

### Session recovery

**Built-in apps.** Separate window layout, saved files and uncommitted drafts. Save revisioned drafts on the server while editing. A device switch can only recover input that reached the server. [Page exit events](https://developer.mozilla.org/en-US/docs/Web/API/Window/beforeunload_event) are unreliable. Mark pending edits and distinguish them from acknowledged revisions. If a second device edits an older revision, [conditional writes](https://developer.mozilla.org/en-US/docs/Web/HTTP/Reference/Headers/If-Match) can detect the conflict. Preserve both drafts until the user or app resolves it.

**Built-in editor check · DESK-06.** Type a sentence without manually saving it. Switch devices once before and once after the server acknowledges the draft. Repeat with both devices editing. Record window, document, cursor, acknowledged text and any missing input independently.

**Docker web interface check · DESK-08, APP-04.** A service can [refuse embedding](https://developer.mozilla.org/en-US/docs/Web/HTTP/Reference/Headers/Content-Security-Policy/frame-ancestors). The [same-origin policy](https://developer.mozilla.org/en-US/docs/Web/Security/Same-origin_policy) limits access to its internal state. Verify that an allowed embedded window reopens at its saved position and size on another device. When embedding is blocked, verify that the user can open a new tab with the service's security headers intact. Close each view and confirm the service remains available. Internal forms and playback belong to the [Docker app](technical-direction.md#app-boundaries) and fall outside this check.

## Server integration

The following constraints affect the desktop and backend recommendations. They do not select a storage architecture, app package format or boot mechanism.

### Shared files and storage

**[Q-09 to Q-13](open-questions.md#files-and-permissions), [Q-14 to Q-17](open-questions.md#storage-and-recovery) · FILE-01, FILE-03, ACCESS-02, DISK-01 to DISK-04, A-05 to A-08**

- **Permissions.** [Samba](https://www.samba.org/samba/docs/current/man-html/smb.conf.5.html) supports mapping connected users to one forced filesystem identity. Avoid that shortcut where distinct permissions matter. Compare case-only names, simultaneous rename and write, group changes and denied reads across clients.
- **Moves.** Linux [rename semantics](https://man7.org/linux/man-pages/man2/rename.2.html) differ across mount boundaries. Propose a same-filesystem move with collision handling. Across filesystems, copy to a temporary destination, verify completion and recheck the source before removing it. Abort on an unexpected change. A full destination or cancellation must leave the original intact.
- **Capacity.** [Btrfs](https://btrfs.readthedocs.io/en/latest/btrfs-device.html) supports adding devices and selecting data and metadata redundancy separately. Mirroring limits usable capacity. [Balancing](https://btrfs.readthedocs.io/en/latest/btrfs-balance.html) can require spare workspace and substantial time. Compare usable capacity before and after adding one unequal drive to a nearly full test pool.
- **Recovery.** [mergerfs](https://github.com/trapexit/mergerfs) can pool independent filesystems. Pairing it with [SnapRAID](https://www.snapraid.it/manual) would leave changes on a failed drive since the last sync at risk. That trade-off needs an explicit loss tolerance under Q-15. An acceptable outage gives no such permission. Test earlier file versions and independent backup restoration separately.

### Boot and applications

**[Q-02](open-questions.md#scope-and-distribution), [Q-20](open-questions.md#operations), [Q-21 to Q-24](open-questions.md#applications-and-virtualization) · HOST-02, APP-05, APP-06, A-01, A-09 to A-11**

The [USB proposal](technical-direction.md#debian-and-usb-boot) is plausible. Debian's [live boot option](https://manpages.debian.org/trixie/live-boot-doc/live-boot.7.en.html) copies the read-only medium into memory, so image size competes with services for RAM. Boot with disposable disks, interrupt an update, replace the stick and verify settings, data and recovery access. Physical USB reliability and [hardware virtualization](https://www.kernel.org/doc/html/latest/virt/kvm/api.html) need separate target-machine evidence.

The [catalog proposal](technical-direction.md#app-store) can distribute metadata separately from images. [Compose applies the privileges requested by its input](https://docs.docker.com/compose/trust-model/). Review permissions per package and again when an upgrade changes them.

| Reference app | Concrete check before offering one-click installation |
| --- | --- |
| [Jellyfin](https://jellyfin.org/docs/general/installation/container/) | Keep writable configuration separate from read-only media. Check playback and denial of access to an unrelated folder. |
| [Home Assistant Container](https://www.home-assistant.io/installation/linux/) | The documented example uses host networking and privileged mode. Evaluate required devices and access for the intended use before approving that scope. |
| [Pi-hole](https://docs.pi-hole.net/docker/) | Check TCP and UDP port 53 for conflicts. Treat DHCP and its additional capability separately. Isolate tests from the live network. |

These are documentation findings. Installation, continued operation after logout, rollback with changed data and in-desktop opening remain unverified for all three apps.

## Local checks

**Observed on an Apple silicon development host.** These checks used installed tools and temporary generated files. No personal files or physical data drives were used as fixtures.

| Check | Result | Limit |
| --- | --- | --- |
| Host and tools | Hardware virtualization reported available. Go 1.27.5 listed both Linux targets. Rust 1.97.1 listed both targets with only macOS targets installed. Lima was absent from the command path. | Capability inventory only. No compilation, VM boot or resource benchmark. |
| File copy and rename | Copied a generated 1 MiB file and compared all bytes before and after renaming. A case-only spelling difference resolved to the same file on this volume. | Local filesystem only. Do not infer Debian or SMB case behavior. |
| Collision and reset | Twice, tried a no-overwrite move into a second folder with an occupied name. Both files retained their contents. Moving to a free name preserved all bytes and removed the source. Both folders were emptied between runs. | Verifies the example and local tools. No RunMyBox code, cross-device copy or concurrent writer was involved. |
| Worktree tooling | Git 2.54 exposed worktree listing, locking, removal and pruning. T3 Code reported no attached worktree in the current workspace. | No parallel sessions, PR transitions or cleanup actions were exercised. |

To reproduce the file checks, use two empty temporary directories on one volume and a fresh 1 MiB reference file. Compare the copy against the reference after each operation, verify the occupied destination against its original contents, then reset both directories and repeat. Keep live storage out of failure tests.
