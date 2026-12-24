# Technical direction

The [requirements](requirements.md) define the outcomes. This document distinguishes selected technology from proposals that still need evaluation. The [feasibility assessment](technical-feasibility.md) records upstream evidence, local checks and remaining limits. The [local UI preview](../CONTRIBUTING.md#local-ui-quickstart) exercises the frontend toolchain. System benchmarks remain open.

## Debian and USB boot

**Decided · HOST-02.** RunMyBox will be based on Debian. The operator should be able to insert a prepared USB stick, boot from it and keep using it as the system medium across restarts. A separate installation on a data drive should be unnecessary.

**Proposed design.** Use Debian Stable and keep a read-only system image on the stick. Load it into RAM at boot. Persist selected settings across restarts and keep frequent writes, container storage and user data off the stick. The operator should be able to replace a failed stick without rebuilding the data drives.

[Unraid documents](https://docs.unraid.net/unraid-os/getting-started/what-is-unraid/) a USB boot device and a root filesystem in RAM. Debian's [live-boot documentation](https://manpages.debian.org/trixie/live-boot-doc/live-boot.7.en.html) describes copying the read-only medium to RAM with `toram`. [Debian Live persistence](https://live-team.pages.debian.net/live-manual/html/live-manual/customizing-run-time-behaviours.en.html) can preserve selected directories. These are building blocks. The image size affects memory demand, and the choice of persistent storage affects recovery.

**Still to verify · Q-02, A-01.** Measure memory use and writes to the stick. Check what survives a reboot, an interrupted system update and replacement of the boot medium. Verify that existing data drives remain intact.

## Browser desktop

**Selected frontend stack · UX-01, UX-04, DESK-01 to DESK-06.** The [desktop reference](vision.md#desktop-reference) guides the appearance. The stack covers the browser interface only.

| Choice | Role in RunMyBox |
| --- | --- |
| [React and TypeScript](https://react.dev/learn/typescript) | Share window frames, menus and taskbar controls across apps. Define types for window identities, actions and session data so that two windows of the same app can be handled independently. |
| [Vite](https://vite.dev/guide/build.html) | Build static frontend assets the server can deliver locally. Bundle the resources needed for offline use with the system. |
| [CSS Modules](https://vite.dev/guide/features.html#css-modules) | Scope styles to individual components. Share colors, spacing and type through CSS custom properties so apps follow the same visual conventions. |

**Limits · Q-06 to Q-08, A-03, A-04.** [React component state](https://react.dev/learn/preserving-and-resetting-state) alone cannot restore work on another device. Draft storage, retention and conflict handling remain open. See the [browser interaction and recovery checks](technical-feasibility.md#browser-desktop).

### App boundaries

**Decided · APP-04, APP-07, DESK-06, DESK-08, DEV-05.** RunMyBox manages its own windows. The application inside a window owns its content.

| What the user opens | What RunMyBox restores | Who handles work in progress |
| --- | --- | --- |
| Built-in app | The window and the app's working state across devices | The RunMyBox app module provides its own recovery behavior, including unsaved edits where applicable. |
| Docker web interface in a desktop window | The interface and its window position and size, when embedding is supported | The Docker app handles its own forms, playback and other internal state. |
| Docker web interface in a new tab | Access to the interface using the preferred opening mode | The browser manages the tab. The Docker app handles its own state. |

An icon for a running Docker service opens its web interface. Closing the window or tab leaves the service running. If embedding is blocked, offer a new tab. Containers without a web interface have no web view to restore.

**Built-in app modules · Q-30.** The [local examples](development/built-in-apps.md#local-examples) use Vite to discover one manifest per app folder. The shared window frame routes focus, actions and close requests. Each app owns its UI, translations, styles, tests and per-window state. The taskbar activates individual windows. Cross-device recovery remains planned.

## Backend

**Go service · Q-29.** The [local session review](development/local-sessions.md) serves the desktop and authenticates temporary accounts in Debian. The [access review](development/folder-access.md) exercises group membership and server-side authorization on generated notes. The [backend comparison](technical-feasibility.md#backend) explains the trade-offs with Rust. The [server access model](development/server-access.md) proposes common file access rules for the desktop, SMB and apps, and separate authorization for administrative operations. Those checks still need implementation and testing. The storage architecture remains open.

## App store

**Decided · APP-02, APP-03, APP-05, APP-06.** Offer ready-to-install Docker apps in an up-to-date catalog. A user with installation rights should be able to install a prepared package with one click when all required choices and permissions are in place.

**Proposed distribution model.** Start with a versioned catalog and existing image registries. A dedicated RunMyBox catalog server or image registry would be optional.

| Part | What it provides |
| --- | --- |
| Catalog release | A downloadable index and reviewed packages, published as static files through a service such as [GitHub Releases](https://docs.github.com/en/repositories/releasing-projects-on-github/about-releases). |
| App package | A [Compose definition](https://docs.docker.com/compose/intro/compose-application-model/) for services, networks and volumes, plus store metadata for versions, supported platforms, required settings and requested access. |
| Image registry | The publisher's [registry](https://docs.docker.com/get-started/docker-concepts/the-basics/what-is-a-registry/) supplies the built images. A [Dockerfile](https://docs.docker.com/build/concepts/dockerfile/) describes how to build an image. Users should not have to build it during installation. |

For example, a media server package needs a location for its own data and permission to read the selected media folder. If those choices are missing, ask for them before installation. Never silently grant access to all shares. [Docker treats Compose files as trusted input](https://docs.docker.com/compose/trust-model/), so review and enforce access rules before applying a package, including one from a community source. Once approved, the local server pulls the specified images and starts the services.

**Proposed update flow**

1. Track upstream changes with a tool such as [Renovate](https://docs.renovatebot.com/modules/manager/docker-compose/). Pin reviewed images by [digest](https://docs.docker.com/dhi/explore/security-concepts/digests/) so a tag change cannot silently replace a reviewed image.
2. Review proposed changes to versions, permissions and data compatibility. Test installation and upgrade before publishing a new catalog release.
3. Let connected servers check for catalog releases and retain the last verified copy locally. Refreshing the catalog should leave running apps untouched.
4. Treat an installed app upgrade as a separate operator decision. A previous image may be unable to read data written by a newer version.

**Limits · Q-03, Q-21, Q-23, A-10, A-11.** Keep local services usable when external hosts are unavailable. An offline install needs the package and all referenced images to be locally available. Catalog verification, update frequency, supported platforms and data recovery during rollback need decisions.

## Local testing on Apple silicon

**Local file reviews · TEST-01 to TEST-05, Q-25.** Use the local frontend in Safari for interface work. For real file operations, the [optional Debian ARM64 guest](development/debian-guest.md) runs one headless Lima VM at a time with the accepted file review settings of two vCPUs and 4 GiB of RAM. Each review starts with a fresh virtual disk. SMB and Docker need separate integration checks.

[Lima's VZ driver](https://lima-vm.io/docs/config/vmtype/vz/) uses Apple's [Virtualization framework](https://developer.apple.com/documentation/virtualization/running-linux-in-a-virtual-machine). Lima provides a [Debian ARM64 image definition](https://github.com/lima-vm/lima/blob/master/templates/_images/debian-13.yaml). The review profile disables [host directory sharing](https://lima-vm.io/docs/config/plain/) and uses generated files.

**Evidence · A-12, A-14.** The [resource measurements](development/debian-guest.md#resource-measurements) cover local file work. Concurrent development and representative container workloads remain unverified. Physical USB boot, drive failure behavior and x86 compatibility need separate checks.
