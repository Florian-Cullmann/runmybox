# Requirements

These are confirmed goals and constraints for RunMyBox. They describe intended behavior, including long-term goals. Feasibility, implementation and release scope remain unconfirmed. See [how to read the documents](README.md#how-to-read-the-documents) for the distinction.

Use the full ID when discussing a requirement. Keep IDs stable when editing or moving rows. Give a new requirement a new ID and never reuse a retired one. The order below carries no priority.

| Area | IDs |
| --- | --- |
| [Project principles and operating context](#project-principles-and-operating-context) | CORE, UX, HOST |
| [Personal desktop](#personal-desktop) | DESK |
| [Files and collaboration](#files-and-collaboration) | FILE |
| [Access and sharing](#access-and-sharing) | ACCESS |
| [Storage and recovery](#storage-and-recovery) | DISK, BACKUP |
| [System administration](#system-administration) | OPS |
| [Applications and virtualization](#applications-and-virtualization) | APP, CTR, VM |
| [Contribution and development](#contribution-and-development) | DEV, TEST, REVIEW |

## Project principles and operating context

| ID | Required outcome or constraint |
| --- | --- |
| CORE-01 | Make the entire system free of charge and open source, with no paid feature tiers. |
| CORE-02 | Impose no artificial hardware limits. |
| CORE-03 | Require no cloud account. Keep all local functions usable indefinitely without internet access. |
| CORE-04 | Let each operator decide whether and how to allow access from outside the local network. |
| CORE-05 | Give privacy, security and protection against data loss high priority in product decisions. |
| CORE-06 | Preserve extensibility and long-term maintainability as the system grows. |
| CORE-07 | Use English as the primary language for the project, collaboration, documentation and interface. |
| CORE-08 | Prepare the interface for internationalization and community-contributed language packs. |
| CORE-09 | License RunMyBox under [AGPLv3](../LICENSE) (`AGPL-3.0-only`). Allow personal and commercial use, forks and modifications. Preserve source access for recipients of distributed modifications and users interacting with modified versions over a network as required by the license. |
| UX-01 | Provide a modern, consistent desktop with its own identity and interaction conventions. Make everyday work approachable without specialist knowledge. |
| UX-02 | Keep the interface responsive during multitasking. Performance targets still need definition. |
| UX-03 | Start each error message with a plain-language sentence explaining the cause and the next step. |
| UX-04 | Follow the [desktop reference](vision.md#desktop-reference) for the layout, visual hierarchy, window controls, file manager and selection states. |
| HOST-01 | Design for homelabs, development and small businesses. Use one to five simultaneous users, including SMB-only users, as a reference workload, with no user cap implied. |
| HOST-02 | Base RunMyBox on Debian. Boot directly from a prepared USB stick on the operator's hardware and retain it as the system medium for subsequent starts. Require no separate OS installation on a data drive. A fresh installation on empty drives is acceptable. |

[Open scope, distribution and hardware questions](open-questions.md#scope-and-distribution)

## Personal desktop

| ID | Required outcome |
| --- | --- |
| DESK-01 | After login, show the user's desktop, icons, taskbar and last personal session in the browser. |
| DESK-02 | Allow users to multitask, open multiple windows per app and freely move, resize and snap windows into place. |
| DESK-03 | Provide right-click context menus, keyboard shortcuts and mouse-based multiple selection. |
| DESK-04 | Support copy and paste between apps and drag-and-drop across the desktop, including drops on app icons. |
| DESK-05 | Provide a global app search. |
| DESK-06 | Restore built-in RunMyBox apps across devices, including window position, size and work in progress. For editing tasks, recover the user's place in the document and input they have yet to save manually. |
| DESK-07 | Provide a dedicated mobile view for smartphones. |
| DESK-08 | Let users reopen a Docker app's web interface in their preferred mode. For embedded interfaces, restore the RunMyBox window's position and size across devices. The app itself manages its internal state, including unsaved input. |
| DESK-09 | Let each user choose light or dark mode across the desktop and built-in apps. Keep controls, selections and focus readable in both modes. |
| DESK-10 | Let each user change the desktop wallpaper offline and restore the default background. |
| DESK-11 | Let users pin, unpin and reorder taskbar apps while keeping running windows accessible. |
| DESK-12 | Let users position desktop shortcuts freely and keep them reachable when the screen size changes. |
| DESK-13 | Provide a Start menu for browsing, finding and launching available apps by keyboard or pointer. |
| DESK-14 | Collect authorized desktop notifications in a center where users can review and dismiss them. |
| DESK-15 | Let users add, arrange and remove optional desktop widgets. Respect the user's access to the underlying data. |
| DESK-16 | Make window transitions and focus changes easy to follow. Respect reduced-motion preferences and keep controls responsive. |
| DESK-17 | Let users lock the desktop and require authentication before resuming the authorized workspace. Keep private content hidden while locked. |

[Open desktop and session questions](open-questions.md#desktop-and-sessions)

## Files and collaboration

| ID | Required outcome |
| --- | --- |
| FILE-01 | Expose the same shared files through the browser file manager and SMB network drives. |
| FILE-02 | Let users organize files and media in the browser, including renaming, copying and moving selections, without requiring SSH or FTP. |
| FILE-03 | Follow familiar Windows Explorer behavior for copying, moving and resolving name conflicts. Treat registered Linux mounts as separate drives. Dragging defaults to move within a drive and copy across drives. Cut followed by Paste moves the selection. Offer Keep both and Skip for each name conflict. |
| FILE-04 | Provide tabs, split view and file previews. |
| FILE-05 | Support full-text search and filtering. |
| FILE-06 | Create and extract archives. |
| FILE-07 | Offer undo for suitable file operations. |
| FILE-08 | Support dragging selections between file manager windows. Aim to upload files dropped from the local computer directly into the open destination folder. |
| FILE-09 | Ask before resuming an interrupted transfer. |
| FILE-10 | Let people edit documents together in real time. The editing app handles simultaneous changes and conflicts. |

[Open file operation questions](open-questions.md#files-and-permissions)

## Access and sharing

| ID | Required outcome |
| --- | --- |
| ACCESS-01 | Create the first administrator offline after checking the server certificate fingerprint and entering a one-time console code in the browser. Preserve users, groups, private directories, shared folder permissions and settings across service restarts. Stop on unreadable account state and require local recovery. |
| ACCESS-02 | Keep effective access rights understandable and consistent with the permissions granted across SMB, browser and app access. |
| ACCESS-03 | Provide password-protected sharing links with expiration dates and guest upload links, subject to the operator's external access settings. |
| ACCESS-04 | Ask for additional confirmation before formatting storage, removing drives, permanently deleting data, sharing publicly or making broad permission changes. |

[Open access and sharing questions](open-questions.md#files-and-permissions)

## Storage and recovery

| ID | Required outcome or constraint |
| --- | --- |
| DISK-01 | Combine drives of different capacities in the same storage system. Maximize usable capacity protected against one drive failure. No fixed minimum percentage applies. |
| DISK-02 | Expand storage one drive at a time without requiring existing data to be moved out of the system first. Minimize redistribution of existing data and avoid it where possible. The longer-term goal is configurable placement on as few drives as protection allows so empty drives can stay in standby until needed. |
| DISK-03 | Make routine storage management simple. Offer an optional expert mode that shows storage reserve, health and operation progress. |
| DISK-04 | Lose no acknowledged writes when one data drive fails. Restore service within 48 hours of a replacement drive becoming available. |
| BACKUP-01 | Restore overwritten files or folders individually. Keep hourly versions for 48 hours, then daily versions for 30 days by default. Allow changes per folder or customer. |
| BACKUP-02 | Offer automated backups. Let each operator choose whether to back up, where, on what schedule and for how long. Support multiple destinations and allow apps to add further destinations. Show whether a backup would survive loss of all server storage. |
| BACKUP-03 | Allow separate restoration of files, folders, settings and consistently backed-up app data. |

Downtime, loss after a hardware fault, the age of an earlier document version and the availability of an independent backup are separate concerns. None determines the others.

[Open storage and recovery questions](open-questions.md#storage-and-recovery)

## System administration

| ID | Required outcome |
| --- | --- |
| OPS-01 | Provide system administration through the browser desktop, including management of storage, users, apps and backups. Organize settings in a single searchable Settings app with independently maintained sections, starting with users and groups. |
| OPS-02 | Monitor the system and warn operators about problems. |
| OPS-03 | Make a terminal and a process viewer available as built-in tools. In the [first review](development/operator-tools.md), require separate, explicit grants per local administrator. Hide command arguments. Restrict the terminal to an isolated test environment without root, networking or server data. End access on lock, sign-out or withdrawal. |
| OPS-04 | Let local administrators review signed offline update files in Settings and confirm installation and restart. Never install automatically. For the first update trial, keep two system slots on the boot medium, reject incompatible data changes and automatically return to the last working version if startup fails. When the desktop is unavailable, let an active local administrator use their password at the server console to start the last verified version. Stop on unreadable accounts and explain local recovery. |

[Open operations questions](open-questions.md#operations)

## Applications and virtualization

| ID | Required outcome |
| --- | --- |
| APP-01 | Include a text or code editor, a PDF viewer, media viewing and playback. Prioritize organizing and managing media. |
| APP-02 | Provide an integrated app store for installing Docker applications that keep running on the server independently of browser sessions. |
| APP-03 | Support installation from a RunMyBox-reviewed catalog, community sources and the operator's own container images. Identify each source and require explicit confirmation of each community or custom version. |
| APP-04 | For each Docker app with a web interface, let users choose a new browser tab or an embedded RunMyBox window where supported. Offer a new tab if embedding is unavailable. Opening or closing the interface leaves the container running. Use Jellyfin, Home Assistant and Pi-hole as reference cases. |
| APP-05 | Restrict installation rights to designated users or groups. Give administrators control over each app's data access. Require explicit administrator approval for individual elevated permissions. Prohibit fully privileged containers. |
| APP-06 | Track upstream releases. Check for catalog updates daily by default, with manual checks and an option to disable scheduled checks. Keep installed apps unchanged on refresh. Offer one-click installation only for RunMyBox-reviewed packages with all settings and permissions in place. |
| APP-07 | Build every built-in RunMyBox app, including the file manager and web browser, as a self-contained module. Keep app-specific behavior and state within the module and use documented interfaces for shared desktop services. |
| CTR-01 | Let users set up and manage their own containers through guided setup and text-based configuration editing. |
| CTR-02 | Provide container logs, console access and visibility into resource use per app. |
| CTR-03 | Provide network and storage management for containers. |
| CTR-04 | Support returning to the previous app version. Require a tested recovery path before a potentially incompatible upgrade. Allow direct rollback only with proven data and configuration compatibility. Never reset data automatically. |
| VM-01 | Let operators run and manage virtual machines on the server. For the [first test](development/virtual-machines.md), only the creating local administrator may inspect, start or stop a Debian ARM64 guest with its own virtual disk. Networking defaults to off, with an optional isolated test segment. Do not pass through devices or share host folders. |

[Package trust and offline installation](development/package-trust.md) · [Built-in app design for APP-07](development/built-in-apps.md) · [Open app and virtualization questions](open-questions.md#applications-and-virtualization)

## Contribution and development

These are requirements for the development process. The [development workflow](development/workflow.md) explains how to apply the agreed rules and which tools still need evaluation.

| ID | Required outcome |
| --- | --- |
| DEV-01 | Keep the entry barrier low through small, clearly identified starter tasks, prompt feedback and up-to-date documentation. |
| DEV-02 | Allow independent tasks to proceed in parallel in distinct Git worktrees. Keep changes identifiable and disk use manageable with three to four concurrent AI sessions as a reference case. |
| DEV-03 | Make pull request dependencies, recommended merge order and whether work can continue before a merge clear. Allow overlapping edits to be reconciled at merge time. |
| DEV-04 | Automatically remove a worktree after merge only when all its changes are integrated, it is clean and no session uses it. Keep it if any condition is uncertain. |
| DEV-05 | Let contributors develop, test and review built-in apps independently. Adding an app should leave unrelated modules untouched and minimize edits to shared files that could cause merge conflicts. |
| TEST-01 | Provide a simple, reproducible local environment with one documented start command. Favor the simplest suitable setup for early tests. |
| TEST-02 | Support sequential checks of independent changes on a shared test system. Parallel development must not require a separate running test server per task. |
| TEST-03 | Exercise real file operations on generated sample data before using real-world data. |
| TEST-04 | Make drive failure, full storage, a failed update and backup restoration safe to test. |
| TEST-05 | Keep the development host responsive during local testing. Avoid sustained high CPU use from an idle test environment and measure host load during representative tasks. |
| REVIEW-01 | Require contributors using AI to understand, explain and personally review their changes and supply reproducible checks. |
| REVIEW-02 | Require the project owner's explicit approval for each merge into the main branch. Prevent automatic integration without that approval. |
| REVIEW-03 | Include **How to test** and **Proof of Done** in every completed task report and pull request. Prefer a clickable preview for UI testing and screenshots as evidence of visible changes when possible. |
| REVIEW-04 | Support technical recommendations with official documentation and, where useful, clearly identified practical tests. Separate verified capabilities, limits, assumptions and pending decisions. |

[Open development and testing questions](open-questions.md#development-and-testing)
