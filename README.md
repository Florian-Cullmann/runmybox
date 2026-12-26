<h1>
  <picture>
    <source media="(prefers-color-scheme: dark)" srcset="ui/src/brand/runmybox-on-dark.svg">
    <img alt="RunMyBox" src="ui/src/brand/runmybox-on-light.svg" width="360">
  </picture>
</h1>

RunMyBox aims to bring network-attached storage (NAS), self-hosted apps and virtual machines together on a personal desktop in the browser. The goal is a free, open-source server operating system for homelabs, developers and small businesses.

**Status — Early development.** The [local preview](#start-the-local-ui) includes a desktop, app search, a file manager with sample data, Notes, Stopwatch and a [sandboxed browser](docs/development/built-in-apps.md#browser-sample). The planned system uses Debian, a Go backend and a browser desktop built with React, TypeScript, Vite and CSS Modules.

Separate reviews use generated data only.

- In a disposable Debian guest, [sign in locally](docs/development/local-sessions.md), [manage users and groups](docs/development/folder-access.md) and [browse, rename, transfer and upload files](docs/development/smb.md#file-manager).
- [Offline setup](docs/development/persistent-accounts.md) keeps accounts, permissions and preferences across restarts. The [isolated LAN review](docs/development/persistent-lan.md) checks SMB and browser access to the same files after a Debian restart.
- Settings can [expand a virtual test pool](docs/development/storage-expansion.md), [restore file versions and backups](docs/development/backup-restore.md) and [show local warnings](docs/development/system-health.md) in independent test environments.
- The [VM review](docs/development/virtual-machines.md) checks creator-only control and file persistence across a Debian host restart. It runs a minimal Debian ARM64 guest under software emulation.
- The [App Store review](docs/development/store-installation.md) uses generated packages to test [web app windows and tabs](docs/development/web-apps.md) and [update recovery](docs/development/app-upgrades.md). A separate [compatibility test](docs/development/reference-services.md) runs Jellyfin, Home Assistant and Pi-hole outside the catalog.
- The [emulated USB boot test](docs/development/usb-boot.md) checks offline restarts and stick replacement. A separate [system update review](docs/development/system-updates.md) tests signed offline files and automatic recovery after a failed start. A local administrator can [recover an interrupted update at the console](docs/development/console-recovery.md).

Physical hardware validation and the storage architecture remain open. See the [development plan](docs/development/plan.md) and [GitHub issues](https://github.com/Florian-Cullmann/runmybox/issues/51).

![RunMyBox in Safari with the Photos folder selected, its context menu open and the taskbar below](docs/images/review-reference.webp)

*Local preview in Safari with sample files. See the [desktop review](docs/development/desktop-review.md) and [original design](docs/vision.md#desktop-reference).*

## Start the local UI

With Node.js 22.12 or newer and npm 10 or newer, run `npm run dev` from the repository root. Open [http://127.0.0.1:5173/](http://127.0.0.1:5173/) in Safari. The first run installs dependencies. No NAS, Docker or VM is needed. See the [contributor quickstart](CONTRIBUTING.md#local-ui-quickstart) for checks and shutdown.

Open **File Manager**, double-click **Photos**, select **Lake.webp** and choose **Preview**. The [example folders](docs/development/sample-workspace.md) are local fixtures. Try [copying or moving a selection](docs/development/built-in-apps.md#file-interactions) between two windows. Changes affect only the in-memory sample until reload.

In the [phone view](docs/development/phone.md), tap **Photos** and then **Lake.webp**. Tap **Apps** to open another app or switch between windows.

Open **Notes** twice, enter different sample text in each window and start **Stopwatch**. Open [Start](docs/images/start-apps.webp) from the RunMyBox logo, or use the [taskbar](docs/development/desktop-layout.md#taskbar-apps) to pin apps and switch windows. Choose **Deutsch** to try the [sample language pack](docs/development/localization.md) without interrupting either app. Reloading clears the notes and timers and returns to English.

For real file operations on Apple silicon, the [optional Debian guest](docs/development/debian-guest.md) provides a disposable copy of the sample workspace. Run `npm run dev -- --server desktop` for the [signed-in desktop](docs/development/local-sessions.md#how-to-test) with real guest files. File Manager can [preview documents, images, audio and video](docs/development/file-previews.md) from authorized shares. Plain `npm run dev` keeps the in-memory samples. A separate [custom container review](docs/development/custom-containers.md) runs a generated Docker image inside Debian and tests read-only data grants.

The [authenticated desktop](docs/development/desktop-layout.md) restores each account’s window layout across browser sessions while the Go service runs. Choose a theme and wallpaper in [Settings → Personalization](docs/development/desktop-layout.md#personalization). The [session lock](docs/development/local-sessions.md#lock-the-desktop) covers all tabs sharing a sign-in. The [Text Editor](docs/development/editor-drafts.md) restores confirmed drafts and cursor positions across sessions for the same account. Unsaved Notes text clears on lock or reload.

## What working in RunMyBox should feel like

Copy a folder of photos to a network drive. Open it in the browser, preview the photos and drag a selection into a second file manager window. Drop more files from your computer into the destination folder. Close the browser while your media server keeps running.

- **A personal desktop.** Work in several windows, switch between apps with the keyboard and resume a session on another device, including unsaved edits in built-in apps.
- **Shared storage.** Use the file manager and SMB network drives side by side. Combine drives of different sizes, expand storage one drive at a time and manage backups and recovery.
- **Server applications.** Install preconfigured Docker apps with one click, run custom containers and manage virtual machines. Open a service's web interface in a new tab or, where supported, in a desktop window.
- **Administration.** Boot from a prepared USB stick and keep it as the system drive. Manage users, groups, app access, system health and warnings from the browser.

## Project commitments

Every feature should be free to use. RunMyBox will have no paid tiers, artificial hardware limits or mandatory cloud account. Local functions must remain usable indefinitely without internet access. Operators decide whether and how to allow outside access.

## Explore the project

Look up a [requirement](docs/requirements.md), check the [technical direction](docs/technical-direction.md) or read the [feasibility assessment](docs/technical-feasibility.md). The [documentation index](docs/README.md) also covers [open questions](docs/open-questions.md) and the development workflow.

See [Contributing to RunMyBox](CONTRIBUTING.md) to try the preview, review a planned task or improve an example.

## License

RunMyBox is licensed under the [GNU Affero General Public License, version 3 only](LICENSE) (`AGPL-3.0-only`). Personal and commercial use are permitted. See the [distribution and hosting examples](docs/open-questions.md#licensing-trade-off) and [source and notice check](docs/development/source-access.md). Third-party components retain their own licenses.
