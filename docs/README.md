# RunMyBox documentation

Start with the [project overview](../README.md) for the current status. The local UI preview is available for development. The product scenarios describe planned behavior.

## Find the right document

| I want to… | Read |
| --- | --- |
| Start, stop and check the local interface | [Contributor quickstart](../CONTRIBUTING.md#local-ui-quickstart) |
| Understand who will use RunMyBox and what a session should feel like | [Product vision](vision.md) |
| Find a starting issue, milestone outcome or dependency between tasks | [Development plan](development/plan.md) |
| Check the priorities for persistent accounts, LAN shares, storage and system updates | [First home server deployment](development/plan.md#m9-first-home-server-deployment) |
| See the intended layout, file manager and visual style | [Desktop reference](vision.md#desktop-reference) |
| Find the issues for appearance, shortcuts, widgets and locking | [Desktop Experience & Personalization](development/plan.md#m8-desktop-experience--personalization) |
| Compare the preview with the reference at two window sizes | [First Safari review](development/desktop-review.md) |
| Review and dismiss local taskbar messages | [Desktop notifications](development/notifications.md) |
| Check system health, acknowledge a warning and verify recovery offline | [Local system warnings](development/system-health.md) |
| Reproduce folder, permission and transfer examples | [Sample workspace](development/sample-workspace.md) |
| Test real files on Apple silicon and compare host resource use | [Disposable Debian guest](development/debian-guest.md) |
| Create the first administrator and verify access after restarting the service | [Persistent local accounts](development/persistent-accounts.md) |
| Boot twice offline, replace the emulated USB stick and compare disk hashes | [USB boot and replacement](development/usb-boot.md) |
| Check KVM access and test private Debian guests across a host restart | [Virtual machine lifecycle](development/virtual-machines.md) |
| Install two offline releases and return automatically after a failed start | [System updates](development/system-updates.md) |
| Recover an interrupted update without the desktop | [Local recovery at the server console](development/console-recovery.md) |
| Sign in offline, check session expiry and sign out in Safari | [Local sessions](development/local-sessions.md) |
| Inspect isolated processes and revoke a restricted test terminal | [Operator tool access](development/operator-tools.md) |
| Change the theme or wallpaper and check account isolation | [Personalization](development/desktop-layout.md#personalization) |
| Move and reset icons with a pointer or keyboard | [Desktop shortcuts](development/desktop-layout.md#desktop-shortcuts) |
| Recover an unsaved text draft across sessions | [Text Editor](development/editor-drafts.md) |
| Edit a text file together and resolve overlapping changes | [Shared editing](development/editor-collaboration.md) |
| Create local accounts and review who gains or loses folder access | [Settings → Accounts](development/folder-access.md) |
| Enable, review and revoke password-protected downloads and guest uploads | [Guest links](development/share-links.md) |
| Preview documents and media from two panes and check access after revocation | [File previews](development/file-previews.md) |
| Search saved text in one folder and filter by name or file type | [File content search](development/file-search.md) |
| Browse, rename and transfer files and compare SMB and HTTPS results | [Shared file review](development/smb.md#file-manager) |
| Check persistent folders with a separate SMB client after an offline restart | [Isolated LAN review](development/persistent-lan.md) |
| Upload local files and resume or discard interrupted uploads | [Local file uploads](development/smb.md#local-file-uploads) |
| Create or extract ZIP files, undo a move or review permanent deletion | [File Manager actions](development/file-actions.md) |
| Trace a file request, revoke a grant or review a privileged action | [Server access model](development/server-access.md) |
| Install a custom image and verify data withdrawal in Debian | [Custom containers](development/custom-containers.md) |
| Check private volumes, guest ports, logs and the app console | [Container management](development/container-management.md) |
| Review a Docker package, its permissions and its update path | [Package trust and catalog updates](development/package-trust.md) |
| Refresh a signed sample catalog, browse offline and compare access | [Local app catalog](development/app-catalog.md) |
| Open a Docker app in a tab or restore its desktop window | [Web app launch and recovery](development/web-apps.md) |
| Install a reviewed local image, approve read access and check service continuity | [App Store installation](development/store-installation.md) |
| Compare app revisions, test rollback and recover migrated records | [App upgrades and recovery](development/app-upgrades.md) |
| Check Jellyfin, Home Assistant and Pi-hole with restricted access | [Reference services in isolation](development/reference-services.md) |
| Add a built-in app without changing other modules | [Registration, file ownership and window lifecycle](development/built-in-apps.md) |
| Translate the interface, review a language pack or write a safe error message | [Localization guide](development/localization.md) |
| Try the phone view and review touch targets | [Phone tasks and device coverage](development/phone.md) |
| Restore a user's windows on a smaller screen and verify account isolation | [Desktop layout](development/desktop-layout.md) |
| Lock a session in all its tabs and check what reopens | [Desktop lock](development/local-sessions.md#lock-the-desktop) |
| Check what RunMyBox restores for built-in apps and Docker web interfaces | [App boundaries](technical-direction.md#app-boundaries) |
| Check whether a particular outcome is required or cite its ID | [Requirements](requirements.md) |
| Check the technology choices, planning assumptions and open design questions | [Technical direction](technical-direction.md) |
| Compare Go and Rust, assess desktop and worktree limits, or see what was tested locally | [Technical feasibility](technical-feasibility.md) |
| Compare mixed-drive expansion, single-drive recovery and backup objectives | [Storage comparison](development/storage-comparison.md) |
| Add a virtual drive in Settings and verify capacity, data and permissions | [Guided storage expansion](development/storage-expansion.md) |
| Set folder policies, disconnect a test destination and recover from another | [File versions and backup recovery](development/backup-restore.md) |
| Approve a backup app, stop a transfer and restore only Reports | [Restricted app destination](development/backup-app.md) |
| Reproduce drive loss, a full destination and recovery after overwrite | [Fault and recovery tests](development/fault-recovery.md) |
| Find an unresolved choice or a claim that needs evidence | [Open questions](open-questions.md) |
| See which decisions matter for a particular development task | [Development scope](open-questions.md#development-scope) |
| Trace a test build to its source, notices and Debian package versions | [Source access and distribution checks](development/source-access.md) |
| Check the RunMyBox license and its implications for distribution | [AGPLv3](../LICENSE) and [licensing examples](open-questions.md#licensing-trade-off) |
| Make a first contribution or use AI responsibly | [Contributing](../CONTRIBUTING.md) |
| Coordinate parallel work, review changes or check cleanup conditions | [Development workflow](development/workflow.md) |
| Replay a dependent review and resolve overlapping edits on generated files | [Parallel review exercise](development/parallel-reviews.md) |
| Check which disposable worktrees survive cleanup and why | [Worktree cleanup](development/worktree-cleanup.md) |
| Start an AI-assisted task in this repository | [Agent instructions](../AGENTS.md) |

## How to read the documents

| Category | Meaning |
| --- | --- |
| **Vision** | A description of the intended experience. Scenarios and reference products help interpret the goals. |
| **Confirmed requirement** | An outcome or constraint requested for RunMyBox. Its ID is stable. Confirmation carries no delivery date or guarantee of feasibility. |
| **Selected technology** | A choice for a specific part of the system. Implementation and validation may still be pending. |
| **Proposal** | A possible way to satisfy a requirement. Its evidence and remaining limits are documented separately. |
| **Open decision** | A choice, scope boundary or acceptance criterion that still needs a decision. |
| **Unverified assumption** | A technical possibility that needs evidence. Each entry describes what to check. |

For example, [desktop sessions](requirements.md#personal-desktop) should preserve unsaved input in built-in editors across devices. [Session questions](open-questions.md#desktop-and-sessions) distinguish the policy for simultaneous edits from the technical ability to recover a draft.

The requirements consolidate the project brief, the NAS requirements profile and subsequent decisions. Specific clarifications take precedence over broader answers. Silence about an option leaves it undecided.
