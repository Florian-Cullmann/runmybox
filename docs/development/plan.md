# Development plan

The [GitHub overview](https://github.com/Florian-Cullmann/runmybox/issues/51) tracks 63 tasks across [nine milestones](https://github.com/Florian-Cullmann/runmybox/milestones). Each milestone has a demonstrable outcome. There are no target dates or release commitments. Follow the [review policy](workflow.md#review-and-merge) and confirm the scope of each task before starting implementation.

## Where to start

The current priority is the [first home server deployment](#m9-first-home-server-deployment). [Guided expansion](storage-expansion.md) and [USB replacement](usb-boot.md) have been tested on virtual devices. Review [persistent file access](persistent-lan.md), [independent restores](https://github.com/Florian-Cullmann/runmybox/issues/41) and [local warnings](https://github.com/Florian-Cullmann/runmybox/issues/44) in parallel. Independent restores are a prerequisite for both [failure testing](https://github.com/Florian-Cullmann/runmybox/issues/43) and [updates without reinstalling](https://github.com/Florian-Cullmann/runmybox/issues/108). The storage architecture and system update mechanism remain open.

| Priority | Scope |
| --- | --- |
| [P0](https://github.com/Florian-Cullmann/runmybox/issues?q=is%3Aissue%20is%3Aopen%20label%3A%22priority%3A%20P0%22) | Required for M9, including a complete deployment and recovery test on isolated hardware. |
| [P1](https://github.com/Florian-Cullmann/runmybox/issues?q=is%3Aissue%20is%3Aopen%20label%3A%22priority%3A%20P1%22) | Docker apps, operator tools, shared workload checks and distribution preparation. Complete [#50](https://github.com/Florian-Cullmann/runmybox/issues/50) before distribution. |
| [P2](https://github.com/Florian-Cullmann/runmybox/issues?q=is%3Aissue%20is%3Aopen%20label%3A%22priority%3A%20P2%22) | App-provided backup destinations and virtual machines can follow later. |

### Project foundations

The original four tasks have no technical prerequisites.

| Task | Independent result |
| --- | --- |
| [#1 Repository and review controls](https://github.com/Florian-Cullmann/runmybox/issues/1) | A common, approved baseline on main with a review path for both owner-authored and external changes. |
| [#2 App module design](https://github.com/Florian-Cullmann/runmybox/issues/2) | The [module interface and examples](built-in-apps.md) show how to add an app without editing another app. |
| [#3 Server access model](https://github.com/Florian-Cullmann/runmybox/issues/3) | The [access matrix and request paths](server-access.md#access-matrix) define how to check users, SMB clients, apps and privileged operations. |
| [#4 Sample workspace](https://github.com/Florian-Cullmann/runmybox/issues/4) | A small first contribution defining fictional files and expected results, reusable in UI and server checks. |

## Parallel work and handoffs

Use the [development workflow](workflow.md) for separate task worktrees, sequential testing and human review. The dependency links below describe required outputs. A milestone can start as soon as the relevant issues are unblocked. Independent changes can merge in either order.

| Work that can overlap | Integration point |
| --- | --- |
| After [#5](https://github.com/Florian-Cullmann/runmybox/issues/5), one session can work on translations, another on app modules once [#2](https://github.com/Florian-Cullmann/runmybox/issues/2) is resolved, and another on the Debian guest once [#4](https://github.com/Florian-Cullmann/runmybox/issues/4) is ready. | The desktop and file manager meet in [#14](https://github.com/Florian-Cullmann/runmybox/issues/14). Server work uses the guest in [#6](https://github.com/Florian-Cullmann/runmybox/issues/6). |
| Develop the window manager and file manager in separate worktrees. In parallel, prepare the server and SMB permissions. | [#15](https://github.com/Florian-Cullmann/runmybox/issues/15) demonstrates two windows in Safari using generated listings. [#20](https://github.com/Florian-Cullmann/runmybox/issues/20) exercises real files after both the UI and share operations are available. |
| Once local accounts exist, layout recovery, container access and storage management can progress independently with their own prerequisites. | [#25](https://github.com/Florian-Cullmann/runmybox/issues/25) joins editor state with real files. [#36](https://github.com/Florian-Cullmann/runmybox/issues/36) restores Docker web views. [#43](https://github.com/Florian-Cullmann/runmybox/issues/43) tests data recovery. |
| USB boot and virtual machine work need target hardware. Browser and file reviews can continue on a development machine. | [#49](https://github.com/Florian-Cullmann/runmybox/issues/49) checks the integrated system offline under a shared workload. A passed UI check alone cannot establish hardware safety. |

**Decisions and evidence.** The [technical direction](../technical-direction.md) records the planning baseline. Use the [feasibility assessment](../technical-feasibility.md) to distinguish evidence from assumptions. Record decisions before relying on them, especially acceptable data loss in [#39](https://github.com/Florian-Cullmann/runmybox/issues/39), privileged access in [#3](https://github.com/Florian-Cullmann/runmybox/issues/3) and package trust in [#31](https://github.com/Florian-Cullmann/runmybox/issues/31). Do not exercise failure scenarios on live data.

**Reading the tables.** Each task links to its scope, acceptance criteria, **How to test** and expected **Proof of Done**. The second column lists direct blockers. Codes refer to [requirements](../requirements.md) and [open questions and assumptions](../open-questions.md). GitHub holds the current issue status. Closing a prerequisite without delivering its outcome requires reviewing dependent tasks.

## M1 Contributor workspace

[Milestone 1](https://github.com/Florian-Cullmann/runmybox/milestone/1) · A new contributor can start one local workspace, reset generated data and review parallel changes in sequence. Owner approval is preserved and uncertain worktrees survive cleanup.

| Task | Requires | Reference IDs |
| --- | --- | --- |
| [#1 Publish the approved baseline and configure owner-controlled reviews](https://github.com/Florian-Cullmann/runmybox/issues/1) | None | DEV-01, DEV-03, REVIEW-01, REVIEW-02, REVIEW-03, Q-26, Q-28 |
| [#2 Define how independent built-in apps join the desktop](https://github.com/Florian-Cullmann/runmybox/issues/2) | None | APP-07, DEV-05, CORE-06, DESK-02, DESK-06, Q-30, REVIEW-04 |
| [#3 Define the Go service trust boundary and file access rules](https://github.com/Florian-Cullmann/runmybox/issues/3) | None | CORE-05, ACCESS-01, ACCESS-02, ACCESS-04, FILE-01, Q-12, Q-13, Q-29, REVIEW-04 |
| [#4 Describe a reusable sample workspace for file and desktop reviews](https://github.com/Florian-Cullmann/runmybox/issues/4) | None | DEV-01, TEST-03, FILE-02, FILE-03, UX-04 |
| [#5 Provide a single local start command and a contributor quickstart](https://github.com/Florian-Cullmann/runmybox/issues/5) | [#1](https://github.com/Florian-Cullmann/runmybox/issues/1) | DEV-01, TEST-01, CORE-03, CORE-07, REVIEW-01, REVIEW-03, Q-28 |
| [#6 Add an isolated Debian ARM64 guest with repeatable file fixtures](https://github.com/Florian-Cullmann/runmybox/issues/6) | [#4](https://github.com/Florian-Cullmann/runmybox/issues/4), [#5](https://github.com/Florian-Cullmann/runmybox/issues/5) | TEST-01, TEST-02, TEST-03, TEST-04, TEST-05, Q-25, A-12, A-14 |
| [#7 Rehearse parallel worktrees and dependent pull request reviews](https://github.com/Florian-Cullmann/runmybox/issues/7) | [#6](https://github.com/Florian-Cullmann/runmybox/issues/6) | DEV-02, DEV-03, TEST-02, REVIEW-02, REVIEW-03, Q-26, A-12 |
| [#8 Remove worktrees automatically only after verified integration and release](https://github.com/Florian-Cullmann/runmybox/issues/8) | [#7](https://github.com/Florian-Cullmann/runmybox/issues/7) | DEV-04, CORE-05, Q-27, A-13 |

## M2 Browser desktop

[Milestone 2](https://github.com/Florian-Cullmann/runmybox/milestone/2) · In Safari, open two independent file manager windows, arrange them, switch focus from the taskbar and work with generated folder listings. Server storage is outside this demonstration.

| Task | Requires | Reference IDs |
| --- | --- | --- |
| [#9 Load built-in app modules and keep window instances independent](https://github.com/Florian-Cullmann/runmybox/issues/9) | [#2](https://github.com/Florian-Cullmann/runmybox/issues/2), [#5](https://github.com/Florian-Cullmann/runmybox/issues/5) | APP-07, DEV-05, DESK-02, CORE-06 |
| [#10 Support English UI strings, language packs and actionable errors](https://github.com/Florian-Cullmann/runmybox/issues/10) | [#5](https://github.com/Florian-Cullmann/runmybox/issues/5) | CORE-07, CORE-08, UX-01, UX-03, Q-05 |
| [#11 Build the desktop, shortcuts, taskbar and app search](https://github.com/Florian-Cullmann/runmybox/issues/11) | [#9](https://github.com/Florian-Cullmann/runmybox/issues/9), [#10](https://github.com/Florian-Cullmann/runmybox/issues/10) | DESK-01, DESK-05, UX-01, UX-04, CORE-03 |
| [#12 Move, resize, snap and restore independent windows](https://github.com/Florian-Cullmann/runmybox/issues/12) | [#11](https://github.com/Florian-Cullmann/runmybox/issues/11) | DESK-02, UX-01, UX-02, UX-04 |
| [#13 Create the modular file manager with generated folder listings](https://github.com/Florian-Cullmann/runmybox/issues/13) | [#4](https://github.com/Florian-Cullmann/runmybox/issues/4), [#9](https://github.com/Florian-Cullmann/runmybox/issues/9), [#10](https://github.com/Florian-Cullmann/runmybox/issues/10) | FILE-02, FILE-04, APP-07, UX-04, DEV-05 |
| [#14 Unify context menus, shortcuts, selection and drag interactions](https://github.com/Florian-Cullmann/runmybox/issues/14) | [#12](https://github.com/Florian-Cullmann/runmybox/issues/12), [#13](https://github.com/Florian-Cullmann/runmybox/issues/13) | DESK-03, DESK-04, FILE-08, UX-02, Q-06, A-03 |
| [#15 Check the desktop against the reference and document the first review](https://github.com/Florian-Cullmann/runmybox/issues/15) | [#14](https://github.com/Florian-Cullmann/runmybox/issues/14) | UX-01, UX-02, UX-04, DEV-01, DESK-02, DESK-03, REVIEW-03, Q-06 |

## M3 Files, accounts and SMB

[Milestone 3](https://github.com/Florian-Cullmann/runmybox/milestone/3) · Browser and SMB clients see the same files with consistent permissions. Demonstrate safe moves, interrupted transfers, undo and controlled sharing on disposable data.

| Task | Requires | Reference IDs |
| --- | --- | --- |
| [#16 Serve the desktop and authenticate local sessions through Go](https://github.com/Florian-Cullmann/runmybox/issues/16) | [#3](https://github.com/Florian-Cullmann/runmybox/issues/3), [#6](https://github.com/Florian-Cullmann/runmybox/issues/6) | CORE-03, CORE-05, DESK-01, ACCESS-02, Q-13, Q-29 |
| [#17 Manage users, groups and private or shared directories](https://github.com/Florian-Cullmann/runmybox/issues/17) | [#11](https://github.com/Florian-Cullmann/runmybox/issues/11), [#16](https://github.com/Florian-Cullmann/runmybox/issues/16) | ACCESS-01, ACCESS-02, ACCESS-04, OPS-01, CORE-05 |
| [#18 Expose the same authorized files through SMB and the service API](https://github.com/Florian-Cullmann/runmybox/issues/18) | [#17](https://github.com/Florian-Cullmann/runmybox/issues/17) | FILE-01, ACCESS-02, CORE-05, Q-12, A-05 |
| [#19 Connect file manager navigation and renaming to real shares](https://github.com/Florian-Cullmann/runmybox/issues/19) | [#13](https://github.com/Florian-Cullmann/runmybox/issues/13), [#18](https://github.com/Florian-Cullmann/runmybox/issues/18) | FILE-01, FILE-02, FILE-04, UX-03, ACCESS-02 |
| [#20 Copy and move selections safely across folders and drives](https://github.com/Florian-Cullmann/runmybox/issues/20) | [#14](https://github.com/Florian-Cullmann/runmybox/issues/14), [#19](https://github.com/Florian-Cullmann/runmybox/issues/19) | FILE-02, FILE-03, FILE-08, ACCESS-02, Q-09, Q-12, A-06 |
| [#21 Upload local files and ask before resuming interrupted transfers](https://github.com/Florian-Cullmann/runmybox/issues/21) | [#20](https://github.com/Florian-Cullmann/runmybox/issues/20) | FILE-08, FILE-09, UX-03, Q-11, A-06 |
| [#22 Manage archives and undo eligible file operations](https://github.com/Florian-Cullmann/runmybox/issues/22) | [#20](https://github.com/Florian-Cullmann/runmybox/issues/20) | FILE-06, FILE-07, ACCESS-04, Q-10, CORE-05 |
| [#23 Protect expiring share links and guest uploads](https://github.com/Florian-Cullmann/runmybox/issues/23) | [#19](https://github.com/Florian-Cullmann/runmybox/issues/19) | ACCESS-03, ACCESS-04, CORE-04, CORE-05, Q-13 |

## M4 Personal workspace

[Milestone 4](https://github.com/Florian-Cullmann/runmybox/milestone/4) · Resume built-in apps and unsaved editor work on another device. Exercise simultaneous edits, file previews, search and the [initial phone tasks](phone.md).

| Task | Requires | Reference IDs |
| --- | --- | --- |
| [#24 Restore each user’s desktop layout across devices](https://github.com/Florian-Cullmann/runmybox/issues/24) | [#12](https://github.com/Florian-Cullmann/runmybox/issues/12), [#16](https://github.com/Florian-Cullmann/runmybox/issues/16) | DESK-01, DESK-06, ACCESS-02, Q-07 |
| [#25 Recover unsaved work in the built-in editor](https://github.com/Florian-Cullmann/runmybox/issues/25) | [#19](https://github.com/Florian-Cullmann/runmybox/issues/19), [#24](https://github.com/Florian-Cullmann/runmybox/issues/24) | APP-01, APP-07, DESK-06, CORE-05, Q-07, Q-08, A-04 |
| [#26 Support real-time collaboration in the document editor](https://github.com/Florian-Cullmann/runmybox/issues/26) | [#25](https://github.com/Florian-Cullmann/runmybox/issues/25) | FILE-10, DESK-06, ACCESS-02, Q-08, Q-10 |
| [#27 Preview documents and play local media in modular viewers](https://github.com/Florian-Cullmann/runmybox/issues/27) | [#19](https://github.com/Florian-Cullmann/runmybox/issues/19) | APP-01, APP-07, FILE-04, FILE-02, Q-10, DEV-05 |
| [#28 Search file contents and filter results within access boundaries](https://github.com/Florian-Cullmann/runmybox/issues/28) | [#19](https://github.com/Florian-Cullmann/runmybox/issues/19) | FILE-05, ACCESS-02, CORE-05, Q-10, A-05 |
| [#29 Integrate the built-in web browser as an independent module](https://github.com/Florian-Cullmann/runmybox/issues/29) | [#12](https://github.com/Florian-Cullmann/runmybox/issues/12) | APP-07, DEV-05, DESK-02, CORE-05, Q-06, Q-30 |
| [#30 Provide a dedicated phone view for the agreed core tasks](https://github.com/Florian-Cullmann/runmybox/issues/30) | [#24](https://github.com/Florian-Cullmann/runmybox/issues/24), [#19](https://github.com/Florian-Cullmann/runmybox/issues/19) | DESK-07, UX-01, UX-02, Q-06 |

## M5 Docker and app store

[Milestone 5](https://github.com/Florian-Cullmann/runmybox/milestone/5) · Install a reviewed package, manage a custom container, reopen a web interface and recover from an incompatible update. Demonstrate continued service after logout.

| Task | Requires | Reference IDs |
| --- | --- | --- |
| [#31 Define package trust, permissions and catalog update policy](https://github.com/Florian-Cullmann/runmybox/issues/31) | [#3](https://github.com/Florian-Cullmann/runmybox/issues/3) | APP-03, APP-05, APP-06, CORE-03, CORE-05, Q-03, Q-21, Q-23, REVIEW-04 |
| [#32 Run custom Docker containers with explicit installation rights](https://github.com/Florian-Cullmann/runmybox/issues/32) | [#17](https://github.com/Florian-Cullmann/runmybox/issues/17), [#31](https://github.com/Florian-Cullmann/runmybox/issues/31) | APP-02, APP-03, APP-05, CTR-01, ACCESS-02, CORE-05 |
| [#33 Manage container resources, networking, volumes and diagnostics](https://github.com/Florian-Cullmann/runmybox/issues/33) | [#32](https://github.com/Florian-Cullmann/runmybox/issues/32) | CTR-02, CTR-03, APP-05, OPS-01, CORE-05 |
| [#34 Refresh a reviewed app catalog without changing installed services](https://github.com/Florian-Cullmann/runmybox/issues/34) | [#31](https://github.com/Florian-Cullmann/runmybox/issues/31) | APP-03, APP-06, CORE-03, Q-21 |
| [#35 Install reviewed apps from the store with one click when ready](https://github.com/Florian-Cullmann/runmybox/issues/35) | [#32](https://github.com/Florian-Cullmann/runmybox/issues/32), [#34](https://github.com/Florian-Cullmann/runmybox/issues/34) | APP-02, APP-03, APP-05, APP-06, CORE-03, UX-03 |
| [#36 Open Docker web interfaces in windows or browser tabs](https://github.com/Florian-Cullmann/runmybox/issues/36) | [#24](https://github.com/Florian-Cullmann/runmybox/issues/24), [#35](https://github.com/Florian-Cullmann/runmybox/issues/35) | APP-04, DESK-08, APP-02, Q-22, A-10 |
| [#37 Upgrade and roll back app versions without hiding data changes](https://github.com/Florian-Cullmann/runmybox/issues/37) | [#33](https://github.com/Florian-Cullmann/runmybox/issues/33), [#35](https://github.com/Florian-Cullmann/runmybox/issues/35) | CTR-04, APP-05, APP-06, CORE-05, Q-23, A-11 |
| [#38 Validate Jellyfin, Home Assistant and Pi-hole in isolation](https://github.com/Florian-Cullmann/runmybox/issues/38) | [#36](https://github.com/Florian-Cullmann/runmybox/issues/36), [#37](https://github.com/Florian-Cullmann/runmybox/issues/37) | APP-04, APP-05, APP-06, CTR-03, DESK-08, Q-22, A-10, A-11 |

## M6 Storage and recovery

[Milestone 6](https://github.com/Florian-Cullmann/runmybox/milestone/6) · Allow apps to add backup destinations with restricted, revocable access. Mixed-drive expansion, independent backups and recovery tests are tracked in [M9](#m9-first-home-server-deployment).

| Task | Requires | Reference IDs |
| --- | --- | --- |
| [#42 Allow apps to add backup destinations with restricted access](https://github.com/Florian-Cullmann/runmybox/issues/42) | [#32](https://github.com/Florian-Cullmann/runmybox/issues/32), [#41](https://github.com/Florian-Cullmann/runmybox/issues/41) | BACKUP-02, BACKUP-03, APP-05, CORE-05 |

## M7 Server operation and USB boot

[Milestone 7](https://github.com/Florian-Cullmann/runmybox/milestone/7) · Use the USB system from [M9](#m9-first-home-server-deployment) to verify restricted administration, VM management, offline workloads and distribution checks. Boot, health warnings and system update recovery are tracked in [M9](#m9-first-home-server-deployment).

| Task | Requires | Reference IDs |
| --- | --- | --- |
| [#45 Restrict terminal and process tools to authorized operators](https://github.com/Florian-Cullmann/runmybox/issues/45) | [#17](https://github.com/Florian-Cullmann/runmybox/issues/17) | OPS-03, ACCESS-02, CORE-05, APP-07, Q-22 |
| [#48 Run and manage virtual machines on supported server hardware](https://github.com/Florian-Cullmann/runmybox/issues/48) | [#46](https://github.com/Florian-Cullmann/runmybox/issues/46) | VM-01, OPS-01, ACCESS-02, CORE-02, Q-24 |
| [#49 Verify offline use and responsiveness under a shared workload](https://github.com/Florian-Cullmann/runmybox/issues/49) | [#15](https://github.com/Florian-Cullmann/runmybox/issues/15), [#21](https://github.com/Florian-Cullmann/runmybox/issues/21), [#23](https://github.com/Florian-Cullmann/runmybox/issues/23), [#38](https://github.com/Florian-Cullmann/runmybox/issues/38), [#41](https://github.com/Florian-Cullmann/runmybox/issues/41), [#46](https://github.com/Florian-Cullmann/runmybox/issues/46), [#107](https://github.com/Florian-Cullmann/runmybox/issues/107) | CORE-01, CORE-02, CORE-03, CORE-04, HOST-01, UX-02, Q-03, Q-04, A-02, TEST-05 |
| [#50 Document source access, component licenses and distribution obligations](https://github.com/Florian-Cullmann/runmybox/issues/50) | [#35](https://github.com/Florian-Cullmann/runmybox/issues/35), [#46](https://github.com/Florian-Cullmann/runmybox/issues/46) | CORE-01, CORE-07, CORE-09, DEV-01, Q-01, REVIEW-04 |

## M8 Desktop Experience & Personalization

[Milestone 8](https://github.com/Florian-Cullmann/runmybox/milestone/8) · Personalize the desktop, open apps from Start, review notifications and lock the session. Demonstrate two independent accounts, a smaller screen and reduced motion in Safari.

The desktop and local session prerequisites are in place. Start and taskbar changes share launcher controls. Coordinate keyboard focus and test both changes together. Shortcut and widget placement also need a combined check on a smaller screen. The notification center can use local events before [#44](https://github.com/Florian-Cullmann/runmybox/issues/44) supplies system warnings.

| Task | Requires | Reference IDs |
| --- | --- | --- |
| [#71 Switch the desktop and built-in apps between light and dark mode](https://github.com/Florian-Cullmann/runmybox/issues/71) | [#17](https://github.com/Florian-Cullmann/runmybox/issues/17), [#24](https://github.com/Florian-Cullmann/runmybox/issues/24) | DESK-09, UX-01, UX-04, OPS-01, Q-31 |
| [#72 Choose and reset the desktop wallpaper](https://github.com/Florian-Cullmann/runmybox/issues/72) | [#17](https://github.com/Florian-Cullmann/runmybox/issues/17), [#24](https://github.com/Florian-Cullmann/runmybox/issues/24) | DESK-10, UX-04, CORE-03, OPS-01, Q-31 |
| [#73 Pin and reorder apps on the taskbar](https://github.com/Florian-Cullmann/runmybox/issues/73) | [#11](https://github.com/Florian-Cullmann/runmybox/issues/11), [#24](https://github.com/Florian-Cullmann/runmybox/issues/24) | DESK-11, DESK-01, DESK-02, UX-01, Q-31 |
| [#74 Arrange desktop shortcuts freely and restore their positions](https://github.com/Florian-Cullmann/runmybox/issues/74) | [#14](https://github.com/Florian-Cullmann/runmybox/issues/14), [#24](https://github.com/Florian-Cullmann/runmybox/issues/24) | DESK-12, DESK-03, DESK-04, DESK-06, Q-31 |
| [#75 Launch apps from a keyboard-accessible Start menu](https://github.com/Florian-Cullmann/runmybox/issues/75) | [#11](https://github.com/Florian-Cullmann/runmybox/issues/11) | DESK-13, DESK-05, UX-01, CORE-08 |
| [#76 Review desktop notifications in one place](https://github.com/Florian-Cullmann/runmybox/issues/76) | [#11](https://github.com/Florian-Cullmann/runmybox/issues/11), [#16](https://github.com/Florian-Cullmann/runmybox/issues/16) | DESK-14, UX-03, CORE-05, ACCESS-02, Q-19, Q-32 |
| [#77 Add and arrange optional desktop widgets](https://github.com/Florian-Cullmann/runmybox/issues/77) | [#24](https://github.com/Florian-Cullmann/runmybox/issues/24) | DESK-15, UX-01, CORE-05, CORE-06, Q-31, Q-33 |
| [#78 Refine window transitions and visual states](https://github.com/Florian-Cullmann/runmybox/issues/78) | [#12](https://github.com/Florian-Cullmann/runmybox/issues/12), [#15](https://github.com/Florian-Cullmann/runmybox/issues/15) | DESK-16, DESK-02, UX-02, UX-04, Q-06 |
| [#79 Lock and unlock the signed-in desktop](https://github.com/Florian-Cullmann/runmybox/issues/79) | [#16](https://github.com/Florian-Cullmann/runmybox/issues/16), [#24](https://github.com/Florian-Cullmann/runmybox/issues/24) | DESK-17, DESK-06, CORE-05, ACCESS-02, Q-13, Q-34 |

## M9 First home server deployment

[Milestone 9](https://github.com/Florian-Cullmann/runmybox/milestone/9) · Boot from USB, set up a local administrator and access the same persistent files through SMB and the browser. Verify drive recovery, warnings and independent restores. Update without reinstalling and recover from an interrupted update with accounts, permissions, settings and data intact.

Use generated files and expendable media on isolated hardware. Keep live disks disconnected. The final check in [#109](https://github.com/Florian-Cullmann/runmybox/issues/109) covers the core server. The broader workload in [#49](https://github.com/Florian-Cullmann/runmybox/issues/49) also needs the Docker app checks.

| Task | Requires | Reference IDs |
| --- | --- | --- |
| [#39 Set recovery objectives and compare mixed-drive storage designs](https://github.com/Florian-Cullmann/runmybox/issues/39) | [#6](https://github.com/Florian-Cullmann/runmybox/issues/6) | DISK-01, DISK-02, DISK-04, BACKUP-01, BACKUP-03, Q-14, Q-15, Q-16, Q-17, Q-18, A-07, A-08, REVIEW-04 |
| [#106 Set up the first local administrator offline and keep accounts across restarts](https://github.com/Florian-Cullmann/runmybox/issues/106) | [#16](https://github.com/Florian-Cullmann/runmybox/issues/16), [#17](https://github.com/Florian-Cullmann/runmybox/issues/17) | CORE-03, CORE-05, ACCESS-01, ACCESS-02, OPS-01, Q-02, Q-13, Q-29 |
| [#40 Expand mixed-capacity storage without moving data off the server](https://github.com/Florian-Cullmann/runmybox/issues/40) | [#17](https://github.com/Florian-Cullmann/runmybox/issues/17), [#39](https://github.com/Florian-Cullmann/runmybox/issues/39) | DISK-01, DISK-02, DISK-03, DISK-04, ACCESS-04, OPS-01, A-07 |
| [#46 Boot Debian from a persistent USB system drive on test hardware](https://github.com/Florian-Cullmann/runmybox/issues/46) | [#17](https://github.com/Florian-Cullmann/runmybox/issues/17), [#39](https://github.com/Florian-Cullmann/runmybox/issues/39) | HOST-02, DISK-04, CORE-03, ACCESS-04, Q-02, A-01 |
| [#107 Share persistent folders over SMB and the browser on the local network](https://github.com/Florian-Cullmann/runmybox/issues/107) | [#18](https://github.com/Florian-Cullmann/runmybox/issues/18), [#20](https://github.com/Florian-Cullmann/runmybox/issues/20), [#21](https://github.com/Florian-Cullmann/runmybox/issues/21), [#40](https://github.com/Florian-Cullmann/runmybox/issues/40), [#46](https://github.com/Florian-Cullmann/runmybox/issues/46), [#106](https://github.com/Florian-Cullmann/runmybox/issues/106) | CORE-03, CORE-04, CORE-05, FILE-01, FILE-02, FILE-08, ACCESS-01, ACCESS-02, Q-09, Q-11, Q-12, Q-29, A-05 |
| [#41 Keep recoverable file versions and restore independent backups](https://github.com/Florian-Cullmann/runmybox/issues/41) | [#40](https://github.com/Florian-Cullmann/runmybox/issues/40) | BACKUP-01, BACKUP-02, BACKUP-03, OPS-01, Q-16, Q-17, A-08 |
| [#44 Show system health and deliver actionable warnings](https://github.com/Florian-Cullmann/runmybox/issues/44) | [#40](https://github.com/Florian-Cullmann/runmybox/issues/40) | OPS-01, OPS-02, UX-03, CORE-03, Q-19, A-09 |
| [#43 Prove drive failure, full storage and restore behavior](https://github.com/Florian-Cullmann/runmybox/issues/43) | [#20](https://github.com/Florian-Cullmann/runmybox/issues/20), [#41](https://github.com/Florian-Cullmann/runmybox/issues/41) | DISK-04, BACKUP-01, BACKUP-03, TEST-04, CORE-05, A-07, A-08 |
| [#108 Update RunMyBox from Settings without reinstalling the server](https://github.com/Florian-Cullmann/runmybox/issues/108) | [#41](https://github.com/Florian-Cullmann/runmybox/issues/41), [#46](https://github.com/Florian-Cullmann/runmybox/issues/46), [#106](https://github.com/Florian-Cullmann/runmybox/issues/106) | HOST-02, OPS-01, CORE-03, CORE-05, BACKUP-03, TEST-04, Q-02, Q-20, A-01, A-09 |
| [#47 Recover from an interrupted system update and an unavailable desktop](https://github.com/Florian-Cullmann/runmybox/issues/47) | [#43](https://github.com/Florian-Cullmann/runmybox/issues/43), [#44](https://github.com/Florian-Cullmann/runmybox/issues/44), [#46](https://github.com/Florian-Cullmann/runmybox/issues/46), [#108](https://github.com/Florian-Cullmann/runmybox/issues/108) | HOST-02, OPS-01, OPS-02, TEST-04, CORE-05, Q-20, A-01, A-09 |
| [#109 Verify the first home server deployment on isolated hardware](https://github.com/Florian-Cullmann/runmybox/issues/109) | [#47](https://github.com/Florian-Cullmann/runmybox/issues/47), [#107](https://github.com/Florian-Cullmann/runmybox/issues/107) | HOST-02, CORE-03, CORE-05, FILE-01, ACCESS-02, DISK-04, BACKUP-03, OPS-02, TEST-03, TEST-04, Q-02, Q-15, Q-17, Q-20, A-01, A-07, A-08, A-09 |
