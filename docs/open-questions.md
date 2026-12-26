# Open questions

The [requirements](requirements.md) describe what people want to achieve. **Q** entries identify decisions that require human judgment. **A** entries are unverified assumptions paired with a way to investigate them. See the [technical direction](technical-direction.md) for the Debian and frontend decisions and the proposals under consideration.

An investigation can establish what is possible. Only an explicit decision can establish what the project will support. Record the evidence, its limits and any remaining uncertainty before changing the affected requirements.

## Development scope

The [development plan](development/plan.md) assigns open questions and unverified assumptions to tasks. The [feasibility findings](technical-feasibility.md#findings) describe the available evidence. The examples below show which decisions affect each kind of work.

| What the task should demonstrate | What needs clarification |
| --- | --- |
| Open two file manager windows, move and resize them and switch focus from the taskbar | The [first Safari review](development/desktop-review.md) covers two desktop sizes. The [phone review](development/phone.md) defines initial tasks. Supported devices remain open (Q-06). |
| Move generated files between folders and verify the result on disk | Define the permitted test directories, the copy or move behavior and the conflict policy (Q-09, Q-12). Test the [proposed file checks](development/server-access.md#file-operations) in isolation (Q-25, Q-29). |
| Review changes from parallel sessions | Identify the repository, task ownership, review checks and dependencies (Q-26, Q-28). Leave worktrees intact while cleanup evidence is uncertain (Q-27). |

USB boot, recovery after drive failure and app catalog publication are separate questions. They need no decision for a desktop interaction test.

## Scope and distribution

Related [project and operating requirements](requirements.md#project-principles-and-operating-context)

**Open decisions**

- **Q-01** The project license is [AGPLv3](../LICENSE). Are any additional contributor terms needed, and how should a distribution provide the corresponding source and third-party notices? See the [licensing examples](#licensing-trade-off).
- **Q-02** Given [Debian on USB](technical-direction.md#debian-and-usb-boot), which hardware must support boot and recovery? Should the system image run from RAM? Where should settings survive restarts, updates and stick replacement? Acceptance of empty disks gives no permission to erase populated ones.
- **Q-03** The [offline catalog policy](development/package-trust.md#catalog-refresh-and-offline-use) preserves local services and allows fully cached, previously verified packages with a warning after freshness evidence expires, unless revoked. How should the desktop handle other unavailable dependencies such as an app's external service, system updates or a remote backup destination?
- **Q-04** What workload, response times and resource use would demonstrate good performance on the agreed hardware? How should SMB-only activity count in tests?
- **Q-05** The [localization guide](development/localization.md) defines how to contribute, review and maintain bundled translations in the preview. Which languages should a release support, and who will review them for completeness?

**Unverified assumptions**

| ID | Assumption | Evidence needed |
| --- | --- | --- |
| A-01 | A USB-bootable system can be recovered on the intended hardware without putting existing data at risk. | The [emulated USB test](development/usb-boot.md) covers generated disks. The [console test](development/console-recovery.md) also uses virtual media. Check target hardware documentation and repeat boot and recovery with approved expendable media, recording which data is affected. |
| A-02 | Local functionality remains available through a prolonged internet outage. | Identify external dependencies and check sign-in, restart, file access and local services with internet access disconnected. |

### Licensing trade-off

**Decided for CORE-09.** RunMyBox uses the [GNU Affero General Public License](../LICENSE), version 3 only ([SPDX identifier](https://spdx.org/licenses/AGPL-3.0-only.html)). The project will offer its own software free of charge. Others may charge for copies, hosting or devices with RunMyBox preinstalled, subject to the [license terms](https://opensource.org/license/agpl-3.0).

| Scenario | Relevant obligation |
| --- | --- |
| Sell a modified copy | Preserve reciprocal licensing and provide access to the corresponding source under sections 4–6. |
| Host a modified version | Under section 13, prominently offer all users who interact with that version remotely over a network access to its corresponding source at no charge. |
| Sell a device with RunMyBox preinstalled | Follow the source distribution rules. Section 6 can also require information needed to install modified versions on qualifying consumer devices. |

**Still open under Q-01.** The [source access rehearsal](development/source-access.md) matches a modified test build to its archive and notices. Release packaging, long-term access, device installation information and any extra contributor terms remain open. Check the [licenses of Debian packages](https://www.debian.org/doc/debian-policy/ch-docs.html#copyright-information) and third-party applications separately.

## Desktop and sessions

Related [desktop requirements](requirements.md#personal-desktop) include session recovery, app interaction and [desktop personalization](development/plan.md#m8-desktop-experience--personalization). The [app boundaries](technical-direction.md#app-boundaries) define who restores each kind of state.

**Open decisions**

- **Q-06** Which browsers and devices should support the desktop? The [first phone tasks](development/phone.md) cover app switching, folder navigation, preview and rename in both orientations. Which additional tasks need touch support?
- **Q-07** For built-in apps, how recent must [restored input](technical-feasibility.md#session-recovery) be, how long should drafts survive, and who can access them? The [Text Editor decision](development/editor-drafts.md#retention-and-access) covers its confirmed drafts in the disposable service.
- **Q-08** What should happen when both devices stay active or edit the same draft? Where does session restoration end and app-managed collaboration begin? The guest Text Editor keeps [private drafts](development/editor-drafts.md#retention-and-access) separate from [shared editing](development/editor-collaboration.md#conflicts-and-reconnection). The desktop restores the document in private mode. The editor checks revisions and asks users to resolve competing changes.
- **Q-31** [Theme and wallpaper choices](development/desktop-layout.md#personalization), [taskbar pins](development/desktop-layout.md#taskbar-apps), [clock placement](development/desktop-layout.md#clock-widget) and [shortcut positions](development/desktop-layout.md#desktop-shortcuts) follow the account and use the same revision checks as saved windows. Which other preferences should follow an account across devices, and which should be specific to the screen?
- **Q-32** In the [local review](development/system-health.md#warning-policy), dismissing a message leaves the warning active in Settings. Which other local events belong in the notification center? How long should messages and acknowledgements remain available across restarts?
- **Q-33** The first [clock widget](development/desktop-layout.md#clock-widget) uses the local date and time. What permission and refresh rules should apply to future widgets that need protected server data?
- **Q-34** The [local desktop lock](development/local-sessions.md#lock-the-desktop) covers tabs sharing the session cookie and preserves the existing expiry deadlines. What should happen to recoverable drafts and long-running transfers when the desktop locks? The [Text Editor](development/editor-drafts.md#retention-and-access) preserves confirmed drafts through lock and unlock.

**Unverified assumptions**

| ID | Assumption | Evidence needed |
| --- | --- | --- |
| A-03 | Target browsers allow the intended desktop interactions. | Check shortcuts, context menus, clipboard access, dragging between windows and dropping local files. Record browser or operating system restrictions and permission prompts. |
| A-04 | Built-in editors can restore unsaved work on a second device. | Type without saving, switch devices and compare the restored window, document, draft and cursor position. Repeat with both devices active. |

## Files and permissions

Related [file requirements](requirements.md#files-and-collaboration) and [access requirements](requirements.md#access-and-sharing)

**Q-10 · Guest decision.** The [preview formats](development/file-previews.md#formats) apply to readable files on the signed-in desktop’s registered shares, up to 1 MiB per file.

**Q-10 · Guest collaboration.** [Shared editing](development/editor-collaboration.md#supported-files-and-access) covers writable UTF-8 `.txt` files up to 64 KiB on group shares. Other formats and production storage remain open.

**Q-10 · Guest search.** [Content search](development/file-search.md) covers saved UTF-8 TXT and CSV files directly in the current folder on an authorized registered share. Production formats and locations remain open.

**Open decisions**

- **Q-09** How should production storage discover and register the mounts used by [FILE-03](requirements.md#files-and-collaboration)? The [guest transfer review](development/smb.md#file-transfers) registers its backing mounts explicitly. The [isolated LAN review](development/persistent-lan.md#boundaries) verifies two image identities and their mounts on each boot.
- **Q-10** Which actions can be undone? Which file types and locations should support previews, full-text search, archives and live editing?
- **Q-11** The [guest upload review](development/smb.md#local-file-uploads) keeps unfinished data in the running service, asks before resuming and requires the original files. A changed destination blocks continuation. The [LAN test](development/persistent-lan.md#proof-of-done) resumes after another login and discards unfinished uploads on a clean stop. How should production storage retain and expire upload state across service restarts?
- **Q-12** The [access matrix](development/server-access.md#access-matrix) proposes how user, group and app grants interact. The [guest review](development/smb.md#proof-of-done) checks rename conflicts and revocation on existing SMB handles. How should the service reconcile in-place edits, directory moves and deletions? How can it verify [revocation](development/server-access.md#revocation) across cached network clients and running apps?
- **Q-13** Review the proposed [session rules](development/server-access.md#desktop-service-contract) and [confirmation policy](development/server-access.md#administration-and-confirmation). Which session lifetimes and recovery steps should apply in production? The [local review](development/local-sessions.md#what-is-protected) uses provisional limits. How should SMB and apps handle irreversible changes without an interactive prompt? The [guest link review](development/share-links.md) covers password protection, expiry and revocation on loopback. Which operators may delegate sharing, and what exposure, abuse controls and retention rules should production deployments support?

**Q-10 · Archive and undo review.** On writable guest shares, [File Manager actions](development/file-actions.md#supported-actions) support ZIP and one reversible rename or move per session. Permanent file deletion requires separate confirmation. The production scope remains open.

**Unverified assumptions**

| ID | Assumption | Evidence needed |
| --- | --- | --- |
| A-05 | Different access paths can present the same files while respecting each actor's rights. | The [guest matrix](development/smb.md#proof-of-done) covers two users and a restricted app identity. The [LAN client](development/persistent-lan.md#proof-of-done) checks persistent grants after reboot and open SMB handles after revocation. [File Manager search](development/file-search.md#proof-of-done) checks permission changes and SMB renames. Repeat with deployed apps. |
| A-06 | File operations can recover predictably after interruption. | Interrupt a real multi-file transfer, change one target via SMB, then inspect partial files, the resume prompt and final contents for duplication or loss. |

## Storage and recovery

The [storage and recovery requirements](requirements.md#storage-and-recovery) record the owner’s objectives. The [comparison](development/storage-comparison.md) separates the decisions from the measurements and remaining limits.

**Open decisions**

| ID | Situation | Decision needed |
| --- | --- | --- |
| Q-14 | Add a drive | Beyond the [first MD RAID5 and ext4 trial](development/storage-expansion.md), when gaining protected capacity requires redistribution, how much movement is worthwhile? Which limits on workspace, growth time and slowdown are acceptable? How should placement account for metadata, reserves, background work and future standby? |
| Q-15 | Lose a data drive | Under DISK-04, where does each client receive a durable acknowledgement? Which hardware, sizes, loads and checks should qualify service restoration within the 48-hour limit? |
| Q-16 | Overwrite a document | The [version review](development/backup-restore.md#policies-and-boundaries) tests folder overrides, UTC retention and confirmed replacements. Which retention boundaries, missed intervals and conflict options should apply in production? |
| Q-17 | Restore a backup | The [two-target review](development/backup-restore.md) restores files, folders, settings and a sample app separately. Which real destinations and app-specific checks should come first? How should the system verify independence from all server storage, including keys and indexes? |
| Q-18 | Manage storage | The [test pool](development/storage-expansion.md#what-the-numbers-mean) distinguishes data offsets and unused capacity. How should expert mode measure and display a safe reserve, health and progress across designs? Which distribution details, load limits or maintenance windows should it offer? How should operators validate changes while preserving protection and confirmation requirements? |

**Unverified assumptions**

| ID | Assumption | Evidence needed |
| --- | --- | --- |
| A-07 | Drives of unequal capacity can be combined and added one at a time without first moving existing data off the system. | The [guest comparison](development/storage-comparison.md#measurements), [Settings review](development/storage-expansion.md) and [near-full expansion](development/fault-recovery.md#single-drive-loss) cover one layout. Repeat at scale, measure redistribution and test placement and actual standby on hardware. |
| A-08 | Recovery can meet the chosen objectives for each type of loss. | The [drive comparison](development/storage-comparison.md#single-drive-loss) and [fault tests](development/fault-recovery.md#proof-of-done) cover local writes before and after expansion, a full destination and recovery from a version or one surviving test backup. Verify acknowledgements on each client path under load and time full service recovery. Repeat the [generated recovery checks](development/backup-restore.md#proof-of-done) with physically independent storage and production app checkpoints. |

## Operations

Related [administration requirements](requirements.md#system-administration) and [error handling](requirements.md#project-principles-and-operating-context)

**Open decisions**

- **Q-19** The [first local review](development/system-health.md#warning-policy) uses Settings and desktop notifications only. Warn at 90% storage use, mark 98% as critical and report missing drives, service failures and backup failures immediately on detection. Which other sources, thresholds and retention rules should production support? How can operators check failures when the desktop is unavailable?
- **Q-20** [OPS-04](requirements.md#system-administration) sets the first update policy. The [signed file review](development/system-updates.md) tests two RunMyBox releases and a failed trial start. Which release keys, rotation procedure and compatibility evidence should production systems use? The [local console](development/console-recovery.md) requires an administrator password and refuses unreadable accounts. How should the operator recover on physical hardware if the boot medium itself or the account store is lost?

**Unverified assumption**

| ID | Assumption | Evidence needed |
| --- | --- | --- |
| A-09 | Operators can diagnose failures and regain control even when the desktop is unavailable. | The [update review](development/system-updates.md#proof-of-done) returns to a working release on a failed start. The [console test](development/console-recovery.md#proof-of-done) covers interrupted activation and full boot storage. Repeat both on approved expendable hardware. |

## Applications and virtualization

Related [app, container and VM requirements](requirements.md#applications-and-virtualization)

**Open decisions**

- **Q-21** The [package policy](development/package-trust.md) defines the source, review, permission and refresh rules. The [local catalog](development/app-catalog.md) exercises a restricted format with generated keys. Which schema, Compose fields and platforms should production support? How should releases be published and signed, and trust roots distributed and recovered?
- **Q-22** Which Docker web interfaces support embedding in practice? How should the desktop detect a blocked embed and present the new-tab option? The [web app review](development/web-apps.md) covers two generated pages and a tab fallback. The [upstream app tests](development/reference-services.md) check framing outside the Store. For the [first operator review](development/operator-tools.md), [OPS-03](requirements.md#system-administration) specifies separate administrator grants and an isolated test shell. What additional isolation and audit evidence would be required before wider use?
- **Q-23** Given the [rollback and recovery rules](development/package-trust.md#upgrades-and-recovery), how should each app demonstrate compatibility, capture a consistent restore point and verify recovery of configuration and persistent data?
- **Q-24** [VM-01](requirements.md#applications-and-virtualization) defines the first Debian ARM64 guest, its private disk, creator-only permissions and optional isolated network. The [lifecycle test](development/virtual-machines.md#proof-of-done) used software emulation. Which physical hosts and KVM capabilities should be verified before supporting persistent guests beyond this test? Which additional operations or guest profiles are needed?

**Unverified assumptions**

| ID | Assumption | Evidence needed |
| --- | --- | --- |
| A-10 | The reference apps can run independently of the desktop with the intended access restrictions. | The [three ARM64 services](development/reference-services.md) responded after desktop logout. Check full client sessions, device access and window recovery through the Store before enabling installation. |
| A-11 | A previous app version can be restored safely after an update changes data. | The [Journal review](development/app-upgrades.md) covers incompatible records. The [upstream trials](development/reference-services.md#recovery-procedure) preserve the original during a failed update. Verify app-specific migrations with later writes and a complete host restart. Verify both application behavior and stored contents. |

## Development and testing

Related [development requirements](requirements.md#contribution-and-development) and [workflow rules](development/workflow.md)

**Open decisions**

- **Q-25** The [accepted baseline](development/debian-guest.md#resource-measurements) is two vCPUs and 4 GiB of RAM for local file reviews. Which overhead is acceptable on other Macs and for container workloads? How should contributors safely simulate disk and update failures?
- **Q-26** The [workflow](development/workflow.md#keep-parallel-work-understandable) records ownership, dependencies and merge order. The [four-session map](development/parallel-reviews.md#task-map) is a manual snapshot. Which additional tooling, if any, is needed to keep that information current across T3 Code, Codex sessions, Git and GitHub?
- **Q-27** The [cleanup exercise](development/worktree-cleanup.md) retains abandoned tasks, extra files and test data. Who should resolve these cases? How can live tools establish full integration and prevent new sessions or writes during removal?
- **Q-28** The [review policy](development/workflow.md#review-and-merge) and [focused UI and documentation checks](../CONTRIBUTING.md#focused-checks) establish a baseline. Which additional checks and documentation are needed for other types of change?
- **Q-29** The [Go service design](development/server-access.md#request-paths) proposes a local API and separate file and administration paths. How should Debian map caller identities, isolate workers and authenticate helper requests? The [first administrator](development/persistent-accounts.md) verifies the fingerprint and uses a one-time console code. How should operators renew or replace a certificate and recover account state if the original storage is lost? The [LAN review](development/persistent-lan.md#boundaries) maps two enrolled users to Samba accounts with separate credentials. How should their credentials be provisioned and rotated together?

**Design selected**

- **Q-30** The [local examples](development/built-in-apps.md#local-examples) exercise discovery, independent window state and resource cleanup. The [browser checks](development/built-in-apps.md#browser-sample) cover local pages and a separate-tab fallback. The [layout review](development/desktop-layout.md) covers separate browser sessions, window placement and selected module context. [Text Editor recovery](development/editor-drafts.md) covers confirmed drafts. Q-07 and Q-08 track broader app policies.

**Unverified assumptions**

| ID | Assumption | Evidence needed |
| --- | --- | --- |
| A-12 | Three to four parallel sessions can share one test environment for sequential reviews without interfering with each other. | The [review exercise](development/parallel-reviews.md#proof-of-done) covers fresh guests, overlapping edits, setup time and checkout sizes. Check sustained concurrent builds and handoffs between actual pull request revisions. |
| A-13 | Integration, cleanliness and inactivity can be established reliably enough for automatic cleanup. | The [disposable cases](development/worktree-cleanup.md#proof-of-done) cover merge, squash, rebase and changed evidence. Verify authoritative integration records and exclusive access across live tools before enabling cleanup. |
| A-14 | A small native ARM64 VM can run representative file and container workloads while leaving the host responsive. | Compare host CPU, memory pressure and responsiveness with the VM off, idle, under load and idle again. Check each test image for ARM64 support. |

Use the [evidence rules](development/workflow.md#technical-recommendations) when reporting findings. Record an unsupported case as a limitation even if other apps, devices or merge methods pass.
