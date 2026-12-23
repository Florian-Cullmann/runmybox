# RunMyBox

RunMyBox aims to bring network-attached storage (NAS), self-hosted apps and virtual machines together on a personal desktop in the browser. The goal is a free, open-source server operating system for homelabs, developers and small businesses.

**Status — Planning and documentation.** The [development plan](docs/development/plan.md) groups work into milestones. Follow progress on [GitHub](https://github.com/Florian-Cullmann/runmybox/issues/51). No software, boot image or working demo is available yet.

The planned system uses Debian, a Go backend and a browser desktop built with React, TypeScript, Vite and CSS Modules. The storage architecture remains open.

![RunMyBox desktop concept with a file manager, an open context menu and a bottom taskbar against a mountain lake](docs/images/desktop-reference.png)

*Design reference for the [browser desktop](docs/vision.md#desktop-reference). The concept uses German labels. The planned default interface language is English.*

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

Contributions at this stage can clarify a requirement, review a planned task or improve an example. See [Contributing to RunMyBox](CONTRIBUTING.md) for how to get involved.

## License

RunMyBox is licensed under the [GNU Affero General Public License, version 3 only](LICENSE) (`AGPL-3.0-only`). Personal and commercial use are permitted. See [distribution and hosting obligations](docs/open-questions.md#licensing-trade-off) for examples. Third-party components retain their own licenses.
