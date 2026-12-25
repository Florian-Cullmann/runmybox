# Restore a desktop layout

[Issue #24](https://github.com/Florian-Cullmann/runmybox/issues/24) covers DESK-01, the window layout part of DESK-06 and ACCESS-02. Each signed-in account has one layout in the Go service. It survives sign-out, expiry and a new browser session while the service runs. The default disposable review clears accounts and layouts on restart. The [first administrator review](persistent-accounts.md) retains confirmed layouts across service restarts. The Vite preview has no account storage.

## How to test

Run `npm test -- session/ desktop/` and `go test ./server -run Layout` locally. For an interactive review, reserve the guest and follow [local sign-in](local-sessions.md#how-to-test). Keep the same service running throughout. Use separate Safari sessions or sign out between accounts. Tabs can share a login.

1. At **1280 × 720** in Safari, sign in as **robin**. Open Stopwatch twice. Start and pause each at a different time. Resize both by their lower right corners. Drag the title bars to opposite edges and activate the first stopwatch. Reload. Both times, halves and the active taskbar entry should match.
2. Sign in as **robin** in a fresh session at **760 × 500**. Both windows should fit above the taskbar. Reduce the width to **510**. Switch between the two full-width windows using the numbered taskbar entries.
3. Restore the second window to normal, return to **760 × 500** and sign out. Sign in as **morgan**. Expect an empty desktop. Open Notes, enter sample text and sign out. Robin should get only the two stopwatches. Morgan should get only an empty Notes window.
4. Enlarge Robin's desktop and restore the first window. Check both original sizes and positions. Maximize one, minimize it and reload. Its taskbar button should bring it back maximized. Open **Browser → Lake survey** and reload. The bundled page should reopen without any form entries.

## Personalization

Open **Settings → Personalization** on the signed-in desktop. Both choices follow the account while the service runs. The sign-in screen stays independent.

- **Theme** — Select a row in File Manager. Use the arrow keys in **Theme** to switch between [Light](../images/theme-light.webp) and [Dark](../images/theme-dark.webp). The selection and keyboard focus should remain visible. Inspect the [context menu](../images/theme-dark-menu.webp) and try a slash in a [new file name](../images/theme-dark-error.webp). Press Escape to cancel. Reload, then sign in with a fresh account. The first account keeps its choice and the new account starts in Light.
- **Desktop wallpaper** — Select a [background](../images/wallpaper-tide.webp), [resize the desktop](../images/wallpaper-compact.webp) and reload. **Restore default** brings back the original lake without changing the theme.

The desktop and built-in controls share a [color palette](../../ui/src/desktop/theme.css). Images and embedded pages keep their own colors. Layouts without a theme use Light. The theme screenshots use Safari 27.2 with generated file listings on a local Go HTTPS test server.

The [personalization panel](../../ui/src/apps/settings/modules/personalization) and desktop use the same local artwork. Only the selected identifier travels with the account layout. The [server](../../server/layout.go) rejects external URLs. A missing or unrecognized choice falls back to the lake. Changes in a second session follow the same revision checks as window changes.

### Taskbar apps

Open the pin button on the taskbar or right-click an app. Select an app to pin or unpin it and use the chevrons to reorder pins. With the keyboard, focus a task and press **Shift+F10**. Use **↑/↓** to select an app, **Enter** to toggle its pin, **←/→** to reorder and **Esc** to return. In Safari, use **Option+Tab** if Tab skips buttons.

Compare the [default order](../images/taskbar-default.webp) with [two unpinned File Manager windows](../images/taskbar-files-edit.webp). Switch between the numbered buttons. An underline marks each running window and the active one is cyan. On a [narrow desktop](../images/taskbar-compact.webp), scroll the app icons to reach other windows. Unpin every app and use the pin button to add one back.

For [#73](https://github.com/Florian-Cullmann/runmybox/issues/73) (DESK-11), reload the signed-in desktop and compare a second account. Each account saves an ordered list of app IDs. A missing list shows all available apps, an empty list keeps only running windows, and unavailable apps keep their positions without showing a launcher.

## Desktop shortcuts

Drag an app icon or focus it and press **M**. Use the arrow keys to move, **Shift** with an arrow for a one-pixel step, **Enter** to place or **Esc** to cancel. Right-click a shortcut or press **Shift+F10** for **Open**, **Move shortcut** and **Reset all shortcuts**.

Try placing two shortcuts in the same spot near the taskbar. The second takes the nearest free space. In the [local preview](../../CONTRIBUTING.md#local-ui-quickstart), drop **Documents → Notes.txt** from File Manager on the moved Notes icon. Expect a new note containing the sample text.

On the signed-in desktop, reload, shrink the workspace and widen it again. The account layout stores the app ID and preferred coordinates in CSS pixels for each moved shortcut. Fitting to a smaller screen leaves those coordinates intact. The [clock widget takes priority](../images/shortcuts-clock.webp) when a shortcut would overlap it. Removing or moving the clock restores the preferred position when space permits. Reset clears only shortcut positions.

The Safari check for [#74](https://github.com/Florian-Cullmann/runmybox/issues/74) covered [keyboard placement](../images/shortcuts-moving.webp) and a [sample file drop](../images/shortcuts-file-drop.webp). All five icons stayed clear of the taskbar at [510 × 450](../images/shortcuts-narrow.webp). After a reload and resize, the [restored desktop](../images/shortcuts-restored.webp) matched the [original positions](../images/shortcuts-before.webp) at 1280 × 720.

## Clock widget

Right-click empty desktop space or focus the desktop and press **Shift+F10**. Choose [Add clock widget](../images/desktop-clock.webp). Drag the clock or use the arrow keys on its move control. Hold **Shift** for smaller steps. Use the close button or the desktop menu to remove it. Focus returns to the desktop so **Shift+F10** works again.

The week starts on Monday. The clock reads the device's date and time once per minute and when the page becomes visible. It has no location or server data source. Only its position is saved in the account layout. A [smaller screen](../images/desktop-clock-compact.webp) fits the clock inside the available space or hides it when there is too little room. Returning to a larger screen restores its position. The standalone preview keeps changes in memory until reload.

## Storage and access

The [layout endpoint](../../server/layout.go) accepts `GET` and `PUT` at `/api/v1/desktop/layout`. Both require the current desktop grant, session cookie and matching request token. A stale tab cannot use a different account's new cookie with its old token. Neither operation renews the session. The service checks ownership through the session alone and keeps one versioned snapshot per account under the policy lock.

Each record identifies an instance by app ID and number. It holds normal bounds, display mode, stacking layer and optional [module context](built-in-apps.md#session-recovery). Layer zero means minimized. The top visible layer has focus. Screen fitting leaves the original bounds intact. Side-by-side windows temporarily use the full workspace below 572 CSS pixels.

The [client](../../ui/src/session/layout.ts) saves completed changes and sends only the latest pending layout after a successful write. Sign-out hides the desktop and waits for pending writes. A sudden disconnect can lose unacknowledged changes. A stale revision returns 409. The client pauses saving after a conflict, uncertain write or incomplete restore. Preserve unsaved input before reloading. The review limits a request to 60 KiB, 100 windows, 100 shortcut positions and 4 KiB of data per context.

## Proof of Done

Safari 27.2 used the compiled UI and the Go HTTPS test server with generated accounts on one Mac. Two independent SafariDriver sessions exercised the device handoff. The shared Debian guest and separate physical devices were outside this run.

| Safari check | Observed result |
| --- | --- |
| 1280 × 720 [before](../images/layout-wide-before.webp) and [after reload](../images/layout-wide-after.webp) | Two 640 × 674 windows retained their separate paused times and focus on Stopwatch 1. |
| [Fresh session at 760 × 500](../images/layout-narrow-after.webp) and [510 × 450](../images/layout-compact.webp) | The halves became 380 × 454. At 510 px, each taskbar entry activated a 510 × 404 window. |
| 760 × 500 [before sign-out](../images/layout-narrow-before.webp) and [after returning](../images/layout-narrow-return.webp) | Stopwatch 2 remained focused and within the screen. Enlarging and restoring returned the original 526 × 334 and 476 × 316 bounds. |
| [Morgan's desktop](../images/layout-morgan-notes.webp) | Morgan saw no stopwatches. Robin saw no Notes window. Morgan's next login restored an empty Notes window. |

After removing the clock, reloading kept the [desktop clear with Start open in German](../images/start-de.webp). The widget test also checks the unavailable state with an invalid date.

In the [combined desktop](../images/desktop-dark.webp), Start and Settings both use Dark. The integration check saved the theme, wallpaper, clock, shortcut positions and taskbar pins together. A reload restored all five choices. The second account kept the defaults. SafariDriver reported a hidden tab, so the test simulated a return to the foreground and finished pending transitions for the screenshot.

The service tests also cover expired, revoked and switched sessions, stale revisions and invalid records. The UI tests cover unavailable modules, duplicate instances, unsafe context, delayed responses and sign-out during a save. Running stopwatches use device wall clocks for the handoff, so clock skew can affect elapsed time. The [Text Editor](editor-drafts.md) restores an opaque document ID through the layout and retrieves authorized draft content separately.
