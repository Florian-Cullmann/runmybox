# Built-in app modules

**Design for [#2](https://github.com/Florian-Cullmann/runmybox/issues/2) · Q-30.** Give each built-in app one folder and one manifest. The desktop discovers manifests, loads an app when needed and gives each window its own services. Two file manager windows share code while keeping their folders and selections independent.

This document defines the interface for [#9](https://github.com/Florian-Cullmann/runmybox/issues/9). The paths below describe the intended layout. The current preview has no app registry. The design covers [APP-07](../requirements.md#applications-and-virtualization), [CORE-06](../requirements.md#project-principles-and-operating-context), [DESK-02 and DESK-06](../requirements.md#personal-desktop) and [DEV-05 and REVIEW-04](../requirements.md#contribution-and-development).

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
| `appId` | Stable, unique identifier such as `file-manager`. Keep it independent of the display name and locale. Never reuse a retired ID for a different app. |
| `nameKey`, `englishName`, `icon` | A label key scoped by app ID, its fallback from the app's English translations and a bundled icon. The launcher can show the app before a window loads. [#10](https://github.com/Florian-Cullmann/runmybox/issues/10) covers language packs. |
| `load()` | A deferred [local import](https://developer.mozilla.org/en-US/docs/Web/JavaScript/Reference/Operators/import) returning the window component and the app's recovery logic. Multiple opens may reuse the loaded code. |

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

Once the shared interfaces exist, each contributor can add their column, supply a test double for desktop services and test their app alone. Neither branch edits the registry, a global translation list or the other app. [CSS Modules](https://vite.dev/guide/features.html#css-modules) scope app classes. Keep global styles and shared design tokens with the desktop.

If both apps need a new shared command, define it and test its routing in a separate desktop change. Link that prerequisite in both pull requests. After it lands, either app can merge first. Apps may import public desktop interfaces and shared UI components. They must never import another app's private files.

## Window lifecycle

An `appId` selects code. A `windowId` selects one instance in a user's workspace. The desktop passes each component its own ID, initial context, focus state and a service object bound to that window. A call to change the title, for example, takes the new title. The desktop already knows which window to update.

The window can set its title, request focus or closure, present a menu and publish recovery state. The desktop sends focus changes, selected actions and close requests back to that instance. These operations define the interface. Exact TypeScript signatures belong to #9.

| Interaction | Desktop responsibility | App responsibility |
| --- | --- | --- |
| Open | Allocate a fresh `windowId`, load the component and mount it with that ID as its [React key](https://react.dev/learn/preserving-and-resetting-state). | Create state for this window. Keep mutable selection, navigation and drafts out of module globals. |
| Focus and taskbar | Own bounds, stacking, focus and taskbar entries. Activating an existing entry restores that instance. Minimizing keeps it mounted under the same parent. | Supply a title, request focus when needed and restore the last valid control on activation. |
| Menus and shortcuts | Render shared menus. Route a menu choice to the invoking window and shortcuts to the focused window. [Escape returns focus](https://www.w3.org/WAI/ARIA/apg/patterns/menubar/) to the invoking context. | Provide action IDs, localized labels, availability and handlers for the current selection. Recheck the target before acting. |
| Close | Ask the instance to resolve pending edits. On cancellation keep it open. On acceptance remove its menu, taskbar entry and open-window record, and ignore late callbacks. | Release only this window's timers, subscriptions and pending requests. Pair setup with [cleanup](https://react.dev/reference/react/useEffect) even when React repeats setup during development. |

## Session recovery

The desktop records the signed-in user's open windows by `windowId`, including `appId`, bounds, display state, stacking and focus. An app publishes a versioned, serializable description of its own work as it changes. The desktop stores this with the window without interpreting app fields. Keep callbacks, DOM nodes and credentials out of that description. [Page exit](https://developer.mozilla.org/en-US/docs/Web/API/Window/beforeunload_event) is unreliable as a final save opportunity.

On another device, the desktop retrieves only that user's records, resolves the app ID and fits the window to the available screen. Restore the saved `windowId` once, even if the same record arrives twice. The app validates its context version and data before using them. The server [checks current permissions](https://cheatsheetseries.owasp.org/cheatsheets/Authorization_Cheat_Sheet.html#validate-the-permissions-on-every-request) on each request. Skip unavailable apps and inaccessible content without exposing old titles or blocking unrelated windows. Report incompatible state without overwriting recoverable work.

The editor owns its document reference, cursor and acknowledged draft revision. Pending input may still exist only on the originating device. [Layout recovery](https://github.com/Florian-Cullmann/runmybox/issues/24) and [draft recovery](https://github.com/Florian-Cullmann/runmybox/issues/25) are separate tasks. Retention and concurrent editing remain [open questions](../open-questions.md#desktop-and-sessions).

The built-in browser owns its navigation controls. A third-party site owns its forms, cookies, playback and session. Never pass desktop services into page content or capture page state. Respect [cross-origin restrictions](https://developer.mozilla.org/en-US/docs/Web/Security/Defenses/Same-origin_policy) and [embedding restrictions](https://developer.mozilla.org/en-US/docs/Web/HTTP/Reference/Headers/Content-Security-Policy/frame-ancestors). Offer a new tab when embedding is unavailable. The same [content boundary](../technical-direction.md#app-boundaries) applies to Docker web interfaces. Closing a view leaves its service running.

## Review walkthrough

This is a design check using fictional records. The expected behavior still needs implementation tests.

1. Compare the two columns in [Parallel contributions](#parallel-contributions). Discover `file-manager` and `browser` separately, then together in either order. Expect two unique entries and no shared file edits. As a negative check, give both manifests the same ID. Neither should win.
2. Open `file-manager` twice. In window `w1` select `Lake.jpg` in Photos. In `w2` select `Notes.txt` in Documents. Activate `w1` from the taskbar, open its menu and press Escape. Focus returns to its selection. The selection in `w2` stays unchanged.
3. Close `w1`. Its handlers and saved window disappear. A late response for `w1` must never update `w2`. Leave `w2` open. The desktop records `file-manager`, `w2` and its layout. The app supplies version 1 of its context with folder ID `docs` and selected file ID `notes`.
4. Resume on a smaller screen as the same user. Expect one file manager window, `w2`, open to Documents with `Notes.txt` selected if still accessible. Repeat after access is revoked and with another account. Neither case may reveal the previous selection.

### Discovery check

An isolated check on Apple silicon with Node.js 26.7.0 and Vite 8.4.5 used the registration pattern above. To repeat it, build a temporary [ES module library](https://vite.dev/guide/build.html#library-mode) with the registry as its entry point. Give each sample manifest an ID and a deferred import of a local module that records when it runs. Place an extra manifest under the first app's `tests/` folder. Import the built registry and call one loader twice.

Both single-app builds found one entry. Both combined builds found the same two paths regardless of folder creation order. The nested manifest was excluded. Neither window module ran at discovery, and the selected module ran once across two loads. This checks Vite's import behavior only. The window and recovery steps above were reviewed on paper.
