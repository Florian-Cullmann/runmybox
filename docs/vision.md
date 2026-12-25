# Product vision

RunMyBox should let people use their server as a personal workspace and operate it as shared infrastructure. A person working with documents may only need a network drive. Another may spend the day in the browser desktop. Both should be able to work on the same files with permissions they understand.

## Who it serves

| Audience | What matters in daily use |
| --- | --- |
| Homelab users | Organize media, add storage as needs grow and keep self-hosted services running without specialist knowledge. |
| Developers | Work with files, edit configuration, inspect processes and run their own containers and virtual machines. |
| Small businesses and their operators | Share business documents, separate private and group access, manage applications and recover from mistakes. |

A representative small installation has **one to five people active at once**, including people who only use network drives. This is a reference workload. Larger installations must remain possible without artificial caps. Home use and small internal deployments provide practical contexts for evaluation after testing with generated data.

## Desktop reference

![RunMyBox desktop concept showing a centered file manager with a selected folder and its context menu, shortcuts on the left and a taskbar along the bottom](images/desktop-reference.png)

The desktop concept sets the visual direction for UX-04. Use a full-bleed mountain and lake wallpaper in cool blues, with a narrow column of labeled shortcuts at the upper left. Keep the workspace clear around the open windows.

Use the [RunMyBox logo and app icon](../ui/src/brand) in place of the cube in the concept. The transparent logos use dark green lettering on light surfaces and white lettering on dark surfaces. Each asset is available as an SVG and a PNG.

In the 1672 × 941 reference, the centered file manager occupies about half the screen width and height. Its sidebar takes up one fifth of the window. File rows are about 30 pixels high and the taskbar about 46 pixels high. Treat these proportions as a visual guide at that size. Users can move and resize the window.

| Area | Visual cues |
| --- | --- |
| Taskbar | A slim, dark strip across the bottom. RunMyBox identity at the left, search and app icons in the center, server status and user controls at the right. Mark the active app with a cyan underline. |
| Windows | Light surfaces, a pale blue title bar, a restrained shadow and gently rounded corners. Place the app icon and title on the left and minimize, maximize and close controls on the right. |
| File manager | Put navigation, breadcrumbs and search above a compact action bar. Place favorites, the folder tree and storage usage in a narrow left pane. Keep the main file list aligned in columns with small icons and fine separators. |
| Interaction | Highlight the selected row and current folder in light blue. Show a compact context menu beside the pointer with grouped commands, action icons and right-aligned shortcuts. Keep the selected item visible while the menu is open. |

Use the concept to judge hierarchy, density and interaction states. It shows the default light appearance. Users should be able to change the theme, wallpaper and shortcut arrangement while retaining the same familiar controls. The sample language, specific commands, files and artwork are illustrative. English remains the default interface language.

## A day on the desktop

### Make the desktop your own

A user switches to dark mode, pins the apps they use every day and places a widget beside their shortcuts. They open a less familiar app from Start and check a notification without losing their place. Before leaving a shared screen, they lock the desktop. On return, they authenticate to resume their work.

### Organize a shared folder

A user copies photos to an SMB share in Windows. In the browser, they open the same folder and place two file manager windows side by side. They preview images, rename a few and drag a selection into the other window. They then drop additional photos from their computer into the open destination.

The user should be able to predict which files will move, which will be copied and what happens when names collide. If a transfer stops, they should have a choice before it resumes. The boundary between drives in this experience still needs a definition.

### Continue on another computer

A user starts writing in the built-in editor on a Mac and moves to a PC before saving. On signing in, they expect to find their windows and continue typing where they left off, with the last sentence intact.

Draft retention and simultaneous edits on two devices are [open questions](open-questions.md#desktop-and-sessions). In the [phone view](development/phone.md), a user switches apps, browses folders, previews a file and renames it. Back on the computer, the windows should be where the user left them.

### Run a service for other people

An authorized user chooses a media server from the app store. If an administrator has already approved the media folder and the required settings are available, installation takes one click. Otherwise the store asks for the missing choices. The user chooses how to open the app and can inspect its resource use. When the user closes the browser, the service should continue to run on the server for others.

For example, a Jellyfin shortcut would open the running service's web interface in a new tab or, if supported, in a RunMyBox window. RunMyBox would restore the embedded window's position and size. Jellyfin would decide where playback resumes. Embedding support still needs to be checked for Jellyfin, Home Assistant and Pi-hole.

## Product principles

- **Keep control local.** Everyday local work must remain possible without an internet connection or a cloud account. The operator controls external access.
- **Protect data and privacy.** Make permissions understandable across apps and network drives. Ask for confirmation before consequential actions. Explain what went wrong and what the user can do next.
- **Keep routine tasks approachable.** Common file and administration tasks should be accessible to newcomers. Offer expert storage controls and editable container configuration for people who need them.
- **Treat the desktop as a working environment.** Windows, the taskbar, search, keyboard shortcuts and drag-and-drop should behave consistently across tasks. Users should be able to switch activities without losing their place.
- **Keep the whole system accessible.** RunMyBox uses [AGPLv3](../LICENSE) and aims to offer every feature free of charge. English is the starting language. Community language packs should make the experience accessible in other languages.
- **Make change sustainable.** Long-term maintainability, extensibility, current documentation and an approachable contribution process matter alongside the user experience.

## Design references

Unraid informs the goals for flexible storage and app management. Synology DSM illustrates a browser desktop. Proxmox and Portainer provide reference points for virtualization and container management. Windows and macOS inform familiar desktop interactions, with Windows Explorer as the reference for file operations. RunMyBox should develop its own visual identity and interaction conventions. These comparisons imply no product dependency or promise of feature parity.

See the [requirements](requirements.md) for the specific outcomes and [open questions](open-questions.md) for the limits that still need investigation.
