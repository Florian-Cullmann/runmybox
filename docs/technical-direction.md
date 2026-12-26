# Technical direction

The [requirements](requirements.md) define the outcomes. This document distinguishes selected technology from proposals that still need evaluation. The [feasibility assessment](technical-feasibility.md) records upstream evidence, local checks and remaining limits. The [local UI preview](../CONTRIBUTING.md#local-ui-quickstart) exercises the frontend toolchain. System benchmarks remain open.

## Debian and USB boot

**Decided · HOST-02.** RunMyBox will be based on Debian. The operator should be able to insert a prepared USB stick, boot from it and keep using it as the system medium across restarts. A separate installation on a data drive should be unnecessary.

**Proposed design.** Use Debian Stable and keep a read-only system image on the stick. Load it into RAM at boot. Persist selected settings across restarts and keep frequent writes, container storage and user data off the stick. The operator should be able to replace a failed stick without rebuilding the data drives.

[Unraid documents](https://docs.unraid.net/unraid-os/getting-started/what-is-unraid/) a USB boot device and a root filesystem in RAM. Debian's [live-boot documentation](https://manpages.debian.org/trixie/live-boot-doc/live-boot.7.en.html) describes copying the read-only medium to RAM with `toram`. [Debian Live persistence](https://live-team.pages.debian.net/live-manual/html/live-manual/customizing-run-time-behaviours.en.html) can preserve selected directories. These are building blocks. The image size affects memory demand, and the choice of persistent storage affects recovery.

**Evidence · Q-02, A-01.** The [emulated USB review](development/usb-boot.md) measures memory and writes during offline boot and replacement with separate test state. The [signed update review](development/system-updates.md) keeps the service and UI in two slots on a separate test stick. The [local recovery test](development/console-recovery.md) uses the administrator password before the web service starts. Physical hardware and production persistence still need verification.

## Browser desktop

**Selected frontend stack · UX-01, UX-04, DESK-01 to DESK-06.** The [desktop reference](vision.md#desktop-reference) guides the appearance. The stack covers the browser interface only.

| Choice | Role in RunMyBox |
| --- | --- |
| [React and TypeScript](https://react.dev/learn/typescript) | Share window frames, menus and taskbar controls across apps. Define types for window identities, actions and session data so that two windows of the same app can be handled independently. |
| [Vite](https://vite.dev/guide/build.html) | Build static frontend assets the server can deliver locally. Bundle the resources needed for offline use with the system. |
| [CSS Modules](https://vite.dev/guide/features.html#css-modules) | Scope styles to individual components. Share colors, spacing and type through CSS custom properties so apps follow the same visual conventions. |

**Limits · Q-06 to Q-08, A-03, A-04.** [React component state](https://react.dev/learn/preserving-and-resetting-state) alone cannot restore work on another device. The [Text Editor](development/editor-drafts.md) stores confirmed drafts in the signed-in review service. Broader retention and collaboration policies remain open. See the [browser interaction and recovery checks](technical-feasibility.md#browser-desktop).

### App boundaries

**Decided · APP-04, APP-07, DESK-06, DESK-08, DEV-05.** RunMyBox manages its own windows. The application inside a window owns its content.

| What the user opens | What RunMyBox restores | Who handles work in progress |
| --- | --- | --- |
| Built-in app | The window and the app's working state across devices | The RunMyBox app module provides its own recovery behavior, including unsaved edits where applicable. |
| Docker web interface in a desktop window | The interface and its window position and size, when embedding is supported | The Docker app handles its own forms, playback and other internal state. |
| Docker web interface in a new tab | Access to the interface using the preferred opening mode | The browser manages the tab. The Docker app handles its own state. |

An icon for a running Docker service opens its web interface. Closing the window or tab leaves the service running. If embedding is blocked, offer a new tab. Containers without a web interface have no web view to restore.

**Built-in app modules · Q-30.** The [local examples](development/built-in-apps.md#local-examples) use Vite to discover one manifest per app folder. The shared window frame routes focus, actions and close requests. Each app owns its UI, translations, styles, tests and per-window state. The taskbar activates individual windows. The [layout review](development/desktop-layout.md) restores windows and opt-in module context across authenticated sessions.

## Backend

**Go service · Q-29.** The [local session review](development/local-sessions.md) serves the desktop and authenticates temporary accounts in Debian. The [access review](development/folder-access.md) exercises group membership and server-side authorization on generated notes. The [backend comparison](technical-feasibility.md#backend) explains the trade-offs with Rust. The [server access model](development/server-access.md) proposes common file access rules for the desktop, SMB and apps, and separate authorization for administrative operations. The [shared file review](development/smb.md) tests one policy for Samba, HTTPS sessions and a read-only app identity. General worker isolation and the storage architecture remain open.

## App store

**Decided · APP-02, APP-03, APP-05, APP-06.** Distribute a signed, versioned static catalog with a restricted Compose model and prebuilt images pinned by digest. Only RunMyBox-reviewed packages qualify for one-click installation once the installer has permission and all settings and grants are in place. Community packages and operator images require confirmation for each version.

The [package trust decision](development/package-trust.md) defines the review process, daily and manual refresh, offline installation and limits on host access. Refreshing the catalog leaves installed services unchanged. [Upgrades and recovery](development/package-trust.md#upgrades-and-recovery) require a separate decision about compatibility and data protection.

**Still to verify · Q-03, Q-21, Q-23, A-10, A-11.** The exact catalog format, publication and signing tools, supported platforms and app-specific recovery procedures remain open. See the [reference app checks](technical-feasibility.md#boot-and-applications).

## Local testing on Apple silicon

**Local file reviews · TEST-01 to TEST-05, Q-25.** Use the local frontend in Safari for interface work. For real file operations, the [optional Debian ARM64 guest](development/debian-guest.md) runs one headless Lima VM at a time with the accepted file review settings of two vCPUs and 4 GiB of RAM. Each review starts with a fresh virtual disk. The [SMB modes](development/smb.md) install Samba in the disposable guest. The [custom container review](development/custom-containers.md) tests one generated ARM64 image in a separate guest run.

[Lima's VZ driver](https://lima-vm.io/docs/config/vmtype/vz/) uses Apple's [Virtualization framework](https://developer.apple.com/documentation/virtualization/running-linux-in-a-virtual-machine). Lima provides a [Debian ARM64 image definition](https://github.com/lima-vm/lima/blob/master/templates/_images/debian-13.yaml). The review profile disables [host directory sharing](https://lima-vm.io/docs/config/plain/) and uses generated files.

**Evidence · A-12, A-14.** The [resource measurements](development/debian-guest.md#resource-measurements) cover local file work. Concurrent development and representative container workloads remain unverified. Physical USB boot, drive failure behavior and x86 compatibility need separate checks.
