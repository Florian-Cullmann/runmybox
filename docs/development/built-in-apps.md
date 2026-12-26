# Built-in app modules

**Design for [#2](https://github.com/Florian-Cullmann/runmybox/issues/2) · Q-30.** Give each built-in app one folder and one manifest. The desktop discovers manifests, loads an app when needed and gives each window its own services. Two file manager windows share code while keeping their folders and selections independent.

The design covers [APP-07](../requirements.md#applications-and-virtualization), [CORE-06](../requirements.md#project-principles-and-operating-context), [DESK-02 and DESK-06](../requirements.md#personal-desktop) and [DEV-05 and REVIEW-04](../requirements.md#contribution-and-development).

## Local examples

The [local preview](../../CONTRIBUTING.md#local-ui-quickstart) implements registration and independent window lifecycles for [#9](https://github.com/Florian-Cullmann/runmybox/issues/9). The [desktop](../images/windows-overlap.webp) uses the bundled RunMyBox logo, module icons and a local wallpaper reconstructed from the [concept](../vision.md#desktop-reference) with ImageGen. The green dot identifies the local preview. It does not measure server health.

Select a shortcut or open the [Start menu](../images/start-apps.webp) from the RunMyBox logo on the taskbar. Press ↓ to [browse the available apps](../images/start-de.webp) with the arrow keys or type a localized or English name. Enter opens a new window. [All apps](../images/start-narrow.webp) clears the search and Escape returns focus to Start.

The magnifier and `/` outside an editor still open [global app search](../images/desktop-search.webp). The [taskbar](../images/windows-restored.webp) starts unopened apps and switches to specific running windows. A cyan line marks the active window. The globe changes the interface language.

| Module | Focused check | Expected result |
| --- | --- | --- |
| [Browser](../../ui/src/apps/browser) | `npm test -- apps/browser` | Two windows have independent request history and a separate-tab option. |
| [Document viewer](../../ui/src/apps/document-viewer) | `npm test -- apps/document-viewer` | Read literal UTF-8 text and switch PDF pages. |
| [File Manager](../../ui/src/apps/file-manager) | `npm test -- apps/file-manager` | Open Photos in one tab and Documents in another. Check selection and [image preview](../images/files-preview.webp) after switching. |
| [Media viewer](../../ui/src/apps/media-viewer) | `npm test -- apps/media-viewer` | Check typed image and playback sources and their release on close. |
| [Notes](../../ui/src/apps/notes) | `npm test -- apps/notes` | Selecting text or discarding a note affects only the intended window. Cancelling a close keeps both notes. |
| [Settings](../../ui/src/apps/settings) | `npm test -- apps/settings` | [Debian only](folder-access.md). Search for a setting and open it. Only administrators see account management. |
| [Stopwatch](../../ui/src/apps/stopwatch) | `npm test -- apps/stopwatch` | Closing one running stopwatch releases its interval. The other keeps counting. |

File Manager hosts both [preview modules](file-previews.md) in the signed-in guest. Each receives only the file name and authorized bytes. File Manager owns the selection and file request. The viewers have no separate launcher or desktop manifest.

To add a windowed app, create `ui/src/apps/<folder>/manifest.ts` following the [Notes manifest](../../ui/src/apps/notes/manifest.ts). Export a default window component from the module returned by `load()`. Keep its CSS Module, icon, English strings and tests in that folder. Run `npm test -- desktop` for discovery and shared lifecycle tests. Vitest uses a simulated DOM, so also try the workflow in Safari.

## Settings sections

[Settings](../../ui/src/apps/settings/Window.tsx) is one signed-in desktop app. The window discovers `modules/*/module.ts` inside the app. Each section owns its panel, localized strings, tests and service calls. To add a section, follow the [Accounts module](../../ui/src/apps/settings/modules/accounts/module.ts) and export a `SettingsModule` with a localized title, an icon path and a panel. No desktop manifest or shared list edit is needed for a section.

Render the [shared layout](../../ui/src/apps/settings/Layout.tsx) with the navigation props, a way back to the section overview and links for the current user. The search covers section titles and the active section’s visible links in English and the current language. Use translated labels and search terms. Keep names, passwords and other user data out of the index. Lock navigation during a pending review. Each window keeps its own selection and search. Authorization remains the server’s responsibility.

## File manager sample

In the standalone UI preview, [File Manager](../images/files-home.webp) uses the [sample adapter](../../ui/src/apps/file-manager/sample.ts). The [signed-in desktop](smb.md#file-manager) uses a [server adapter](../../ui/src/apps/file-manager/server.ts) instead. The view accepts a catalog so contributors can test it in isolation. Each tab owns its navigation history and per-folder selections. The filter applies only to the current folder. Click to select, then press Enter or double-click to open. **Preview** shows text or a local image.

Choose **New tab** with the plus button. **Split view** opens a second pane in the current folder. Select a pane heading to send navigation to that side. The [two panes](../images/files-split.webp) have independent selections. Closing split view keeps the active pane. The folder button toggles the sidebar when space is limited. Empty and Restricted show different outcomes in the [sample workspace](sample-workspace.md).

## File interactions

Open the [sample workspace](sample-workspace.md) in two File Manager windows. Snap them side by side. Open Documents in one and Empty in the other. Reload between scenarios to reset all sample changes. Reloading also clears unsaved notes.

| Action | Safari 27.2 result and alternatives |
| --- | --- |
| Click a row, then Shift-click the last row | Both files were selected. Use Command-click or Control-click to toggle individual items. The [context menu](../images/files-menu.webp) offers Select all. Escape returned focus to the invoking row. |
| Copy, then paste in the other window | Both copies appeared and both sources remained. The buttons and context menu work without the system clipboard. Command or Control with A, C, X or V applies to the focused listing. Synthetic Command-key events exercised selection, copy and paste. Browser-reserved keys can stay with Safari. |
| Drag a selection into the other pane or window | [The target](../images/files-drag.webp) indicated a move. Escape cancelled before release. A second drop [moved the file](../images/files-drop.webp). Hold Option or Control to copy instead. Cut and Paste provide a pointer-free alternative. |
| Restore the left window and drag two text files onto Notes | [A new note](../images/files-note.webp) contained both texts. Originals remained. Alternatively copy the files and use **Paste copied text files** in the Notes action menu. |
| Drop an external file | A synthetic file drop showed that uploads are unavailable. No data entered the sample drive. Real uploads belong to #21. |

These checks used generated data with the page's clipboard read and write methods replaced by rejecting stubs. The desktop made no calls to them. SafariDriver sent drag start without a native drop in the initial check. Internal transfers now use captured pointer events and registered drop targets. The desktop clipboard lives in memory and never reads the operating system clipboard. Native text editing remains with the browser.

The [transfer interface](../../ui/src/desktop/transfer.ts) supplies selected IDs and optional plain text. An app can opt into text drops with `fromText` in its manifest. The app supplies a fresh window snapshot. The file manager rechecks source, destination, cycles and conflicts before changing the shared sample view. Conflicting batches stop without overwriting files. The [conflict walkthrough](sample-workspace.md#repeat-a-case) also describes future choices outside the preview.

## Browser sample

Open **Browser** twice. Use the local examples or enter an explicit HTTP or HTTPS address. The address and history track requests made in the RunMyBox toolbar. Links followed inside a page can change its contents independently. The new-tab action opens the last requested address. Reloading, navigating away or closing a window can discard form input.

| Interaction | Safari 27.2 result |
| --- | --- |
| Open Lake survey in the first window and enter a fictional observation | [The field](../images/browser-input.webp) retained its value while the second window navigated. |
| In the second window choose Equipment list, Home, then Standalone page | [The list](../images/browser-supported.webp) appeared in a restricted frame. The [standalone example](../images/browser-blocked.webp) offered a new tab. Back twice returned to the list. |
| Choose Open in new tab from the standalone example | The document loaded in a separate tab with no opener. The first window was unchanged. |

SafariDriver tested the local samples using DOM actions and element screenshots. In development the [Vite fixture rule](../../vite.config.ts) sends `Content-Security-Policy: frame-ancestors 'none'` for the standalone document. Its known policy is declared in the sample, so the app offers the link directly. The example and rule are absent from production builds.

The [iframe sandbox](https://developer.mozilla.org/en-US/docs/Web/HTML/Reference/Elements/iframe#sandbox) has no exceptions. Sites that require scripts, forms or their own browsing context may need the separate tab. A frame's [load event](https://developer.mozilla.org/en-US/docs/Web/HTML/Reference/Elements/iframe#error_and_load_event_behavior) cannot reliably prove that a page rendered. Keep the link visible for all requests, respect the site's policies and use [noopener](https://developer.mozilla.org/en-US/docs/Web/HTML/Reference/Attributes/rel/noopener). RunMyBox passes no desktop services into the frame and does not inspect page content. External sites and authenticated sessions were outside the check.

## Registration

| Approach | Benefit | Cost |
| --- | --- | --- |
| Handwritten list of imports | Easy to read in one place | Every app addition edits the same file. |
| Generated list from a separate build step | Can validate metadata before bundling | Contributors need a generator and a way to keep its output current. |
| **Selected · Vite discovers local manifests** | Adding an app changes only its folder. The same pattern works in development and builds. | Discovery depends on Vite. Adding an app to a deployed system requires a new build. |

From `ui/src/desktop/registry.ts`, use the literal [Vite glob](https://vite.dev/guide/features.html#glob-import) `../apps/*/manifest.ts` with `eager: true` and `import: 'default'`. Only reviewed source shipped with RunMyBox belongs here. Docker catalog entries, files in a share and user-supplied URLs cannot register code.

Each manifest exports a default descriptor. Importing it must leave the desktop unchanged. Keep window code, subscriptions and data requests out of startup.

| Field | Contract |
| --- | --- |
| `appId` | Stable, unique identifier such as `file-manager`. Use up to 64 lowercase ASCII letters, digits or hyphens, starting with a letter. Keep it independent of the display name and locale. Never reuse a retired ID for a different app. |
| `nameKey`, `englishName`, `icon` | A label key scoped by app ID, its fallback from the app's English translations and a bundled icon. The launcher can show the app before a window loads. |
| `localizedName(language)` | Optional. Read the name from the [app's own language pack](localization.md). The launcher and default window title use the English name when the translation is missing. |
| `fromText(text)` | Optional. Convert a plain text drop on the shortcut into state for a new window. |
| `recover(snapshot)` | Optional. Select safe, versioned [context](#session-recovery) for saving and reopening. Return `undefined` for unsupported data. |
| `initialSize` | Optional starting width and height in CSS pixels. The desktop fits them to its usable area. |
| `requiresSession` | Optional boolean. The Vite preview omits apps that require a signed-in session. The server independently checks authorization. Trusted built-ins use the [request token](../../ui/src/desktop/SessionToken.ts) in memory only. |
| `load()` | A deferred [local import](https://developer.mozilla.org/en-US/docs/Web/JavaScript/Reference/Operators/import) returning the window component. Multiple opens may reuse the loaded code. |

Validate descriptors before exposing them. Report missing fields and duplicate IDs with their source paths during development. Reject conflicting entries together so discovery order cannot select a winner. A failed window load must leave other windows usable.

## Parallel contributions

The paths in each column are relative to its app folder under `ui/src/apps/`. Only the manifest location is required for discovery. The other filenames illustrate ownership.

| Responsibility | File manager · `file-manager/` | Browser · `browser/` |
| --- | --- | --- |
| Registration and icon | `manifest.ts`, `folder.svg` | `manifest.ts`, `browser.svg` |
| Window and scoped styles | `Window.tsx`, `Window.module.css` | `Window.tsx`, `Window.module.css` |
| State and recovery | `folders.ts`, `recovery.ts` for tabs, locations and selections | `navigation.ts`, `recovery.ts` for the browser's own controls |
| App translations | `locales/en.json` and other app locales | `locales/en.json` and other app locales |
| Tests | `tests/selection.test.ts`, `tests/recovery.test.ts` | `tests/navigation.test.ts`, `tests/recovery.test.ts` |

Each contributor can add their column, supply a test double for desktop services and test their app alone. Neither branch edits the registry, a global translation list or the other app. [CSS Modules](https://vite.dev/guide/features.html#css-modules) scope app classes. Keep global styles and shared design tokens with the desktop.

If both apps need a new shared command, define it and test its routing in a separate desktop change. Link that prerequisite in both pull requests. After it lands, either app can merge first. Apps may import public desktop interfaces and shared UI components. They must never import another app's private files.

The [operator tools](operator-tools.md) use the same registration boundary. [Process Viewer](../../ui/src/apps/process-viewer/manifest.ts) and [Terminal](../../ui/src/apps/terminal/manifest.ts) require a signed-in session. Each requests its own server permission. They restore window placement only. The desktop never saves process rows, command history or a live connection.

## Window lifecycle

An `appId` selects code. A `windowId` selects one instance in a user's workspace. The desktop passes each component its own ID, initial context, focus state and a service object bound to that window. A call to change the title, for example, takes the new title. The desktop already knows which window to update.

The [TypeScript interface](../../ui/src/desktop/app.ts) exposes `setTitle`, `requestFocus`, `requestClose`, `onBeforeClose`, `setMenu` and `publishState`. The [frame](../../ui/src/desktop/WindowFrame.tsx) supplies the current `focused` flag and runs the selected menu action. Register a synchronous close check in an effect and return its unsubscribe function. Returning `false` from the check cancels the close.

The desktop binds the `OpenSibling` context to the current module. It takes an initial snapshot and opens another instance with its own window ID. The [App Store](web-apps.md) uses it to host an embedded service while keeping the installed list open.

The following table describes the full desktop contract. The preview uses a native action picker. Drag a title bar to [move a window](../images/windows-overlap.webp). Drag any edge or corner to resize it. Drop the title bar at the top to maximize or along either side to [tile two windows](../images/windows-snapped.webp). The restore button returns to the [previous bounds](../images/windows-restored.webp). Minimized windows stay mounted. The taskbar brings back the same instance and its last focused app control.

On desktops narrower than 572 CSS pixels a tiled window fills the available space. The previous split returns when there is room. Closing and reloading still discard local state.

| Interaction | Desktop responsibility | App responsibility |
| --- | --- | --- |
| Open | Allocate a fresh `windowId`, load the component and mount it with that ID as its [React key](https://react.dev/learn/preserving-and-resetting-state). | Create state for this window. Keep mutable selection, navigation and drafts out of module globals. |
| Focus and taskbar | Own bounds, stacking, focus and taskbar entries. Activating an existing entry restores that instance. Minimizing keeps it mounted under the same parent. | Supply a title, request focus when needed and restore the last valid control on activation. |
| Menus and shortcuts | Render shared menus. Route a menu choice to the invoking window and shortcuts to the focused window. [Escape returns focus](https://www.w3.org/WAI/ARIA/apg/patterns/menubar/) to the invoking context. | Provide action IDs, localized labels, availability and handlers for the current selection. Recheck the target before acting. |
| Close | Ask the instance to resolve pending edits. On cancellation keep it open. On acceptance remove its menu, taskbar entry and open-window record, and ignore late callbacks. | Release only this window's timers, subscriptions and pending requests. Pair setup with [cleanup](https://react.dev/reference/react/useEffect) even when React repeats setup during development. |

## Session recovery

The [window manager](../../ui/src/desktop/windows.ts) keeps published snapshots in memory in the Vite preview. The [authenticated desktop](desktop-layout.md) also restores the user's open instances, including their bounds, display state, stacking and focus. Window IDs combine the stable app ID and instance number.

Use `services.publishState` for versioned JSON. Only modules with a `recover` hook opt into saving context. The [desktop](../../ui/src/desktop/layout.ts) calls the hook before saving and again before passing `initialState` to a restored instance. Return a fresh snapshot with only the fields needed to resume. Keep titles, callbacks, credentials, drafts and protected content out of the layout. Validate references against current permissions before displaying data. Skip unavailable content and allow other windows to load.

[Stopwatch](../../ui/src/apps/stopwatch/recovery.ts) retains elapsed time and a start timestamp while running. [Browser](../../ui/src/apps/browser/manifest.ts) accepts only bundled example keys. The [App Store](../../ui/src/apps/store/recovery.ts) accepts only an opaque service ID for an embedded view. Notes text stays local to the page. [Editor recovery](editor-drafts.md) covers document references, cursor position and pending input. Retention and concurrent editing remain [open questions](../open-questions.md#desktop-and-sessions).

The built-in browser owns its navigation controls. A third-party site owns its forms, cookies, playback and session. Never pass desktop services into page content or capture page state. Respect [cross-origin restrictions](https://developer.mozilla.org/en-US/docs/Web/Security/Defenses/Same-origin_policy) and [embedding restrictions](https://developer.mozilla.org/en-US/docs/Web/HTTP/Reference/Headers/Content-Security-Policy/frame-ancestors). Offer a new tab when embedding is unavailable. The same [content boundary](../technical-direction.md#app-boundaries) applies to Docker web interfaces. Closing a view leaves its service running.

## Review walkthrough

The [local examples](#local-examples) cover the file manager and desktop. See the [browser sample](#browser-sample) for navigation. Use the [layout walkthrough](desktop-layout.md#how-to-test) for current recovery checks. Steps 3 and 4 below describe future File Manager context recovery.

1. Compare the two columns in [Parallel contributions](#parallel-contributions). Discover `file-manager` and `browser` separately, then together in either order. Expect two unique entries and no shared file edits. As a negative check, give both manifests the same ID. Neither should win.
2. Open `file-manager` twice. In window `w1` select `Lake.webp` in the [sample Photos folder](sample-workspace.md#starting-tree). In `w2` select `Notes.txt` in Documents. Activate `w1` from the taskbar, open its menu and press Escape. Focus returns to its selection. The selection in `w2` stays unchanged.
3. Close `w1`. Its handlers and saved window disappear. A late response for `w1` must never update `w2`. Leave `w2` open. The desktop records `file-manager`, `w2` and its layout. The app supplies version 1 of its context with folder ID `docs` and selected file ID `notes`.
4. Resume on a smaller screen as the same user. Expect one file manager window, `w2`, open to Documents with `Notes.txt` selected if still accessible. Repeat after access is revoked and with another account. Neither case may reveal the previous selection.

### Discovery check

An isolated check on Apple silicon with Node.js 26.7.0 and Vite 8.4.5 used the registration pattern above. To repeat it, build a temporary [ES module library](https://vite.dev/guide/build.html#library-mode) with the registry as its entry point. Give each sample manifest an ID and a deferred import of a local module that records when it runs. Place an extra manifest under the first app's `tests/` folder. Import the built registry and call one loader twice.

Both single-app builds found one entry. Both combined builds found the same two paths regardless of folder creation order. The nested manifest was excluded. Neither window module ran at discovery, and the selected module ran once across two loads. This checks Vite's import behavior only. The window and recovery steps above were reviewed on paper.
