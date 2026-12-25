# Phone view

[Issue #30](https://github.com/Florian-Cullmann/runmybox/issues/30) covers DESK-07, UX-01 and UX-02. The first target for [Q-06](../open-questions.md#desktop-and-sessions) is Safari on an iPhone in portrait and landscape. This is a review target. Supported devices, browsers and performance thresholds remain open.

## Priorities

| Task | Touch interaction | Expected result |
| --- | --- | --- |
| Open an available app | Tap its icon in Apps | A new instance fills the workspace. |
| Switch windows | Tap Apps, then a numbered open window | Return to the same instance, including unsaved input. |
| Close the active window | Tap the close button and respond to any app confirmation | Only that window closes. Return to the previous window or Apps. |
| Browse folders | Tap a folder once. Use Back, Up or the folder name to change locations. | See the same entries and access errors as on the desktop. |
| Preview a file | Tap the file, then Back to return | Read the selected text or image without a double-click. |
| Rename a server file | Tap the file, choose Rename, edit and confirm or cancel | Only permitted files can be renamed. Other windows refresh after a change. |
| Rotate and return to a large screen | Turn the phone during a task, then reopen the saved desktop | Preserve the active task on rotation and the desktop bounds and modes of remaining windows. |

Use the bell in **Apps** to open [notifications](notifications.md). Signed-in users can [lock the session](local-sessions.md#lock-the-desktop) or sign out here. Locking discards unsaved edits. Desktop widgets and shortcuts stay hidden on a phone and retain their saved placement.

Window dragging, resizing, snapping, split view and cross-window transfers stay on the desktop. The phone uses the same [app registry](built-in-apps.md), [file access checks](smb.md#file-manager) and [account layout](desktop-layout.md). Sample files in the local preview have no server rename action.

## When the phone view appears

The [shell](../../ui/src/desktop/phone/view.ts) checks for a coarse primary pointer, a viewport up to 960 CSS pixels wide and a shorter edge of at most 600 CSS pixels. These thresholds cover the two orientations under review. A mouse-driven desktop retains its controls even at 390 pixels wide. Small tablets and hybrid devices can also match. No browser name or account preference selects the view.

The shell keeps each window mounted and shows only the active one. Apps lists all available launchers and open instances, including minimized windows. Opening the list and rotating the screen do not change saved placement. Launch, activation and close still affect the shared workspace. The phone never writes full-screen bounds over a restored window. The [File Manager](../../ui/src/apps/file-manager/Window.tsx) reads the shell’s `PhoneView` context and shows the active pane. It keeps the same listing, preview, rename dialog and server requests. A refresh that removes write access dismisses a pending rename even if the file revision stays the same.

## How to test

1. Follow the [quickstart](../../CONTRIBUTING.md#local-ui-quickstart). In an iPhone simulator on the same Mac, open [the preview](http://127.0.0.1:5173/) in Safari. Open Notes, enter sample text, tap Apps and open Stopwatch. Start it, switch back to the numbered note, then return to Stopwatch and close it. The note should survive.
2. Open File Manager. Tap **Photos → Lake.webp**, rotate, then use Back and Up. Tap the current folder name and choose **Restricted**. Expect a permission message with no entries. At the same width in desktop Safari, one click should select a folder and a double-click should open it.
3. Run `npm test -- desktop/phone apps/file-manager/Server session/Layout` for generated account, layout and permission cases. For an optional live review, use an authorized [file review](smb.md#file-manager) session. Tap **robin → Documents → Field log.txt → Rename**. Cancel once, then confirm a new name. Check the listing in a second window. A read-only file should have Rename disabled.
4. For a live handoff, start with a normal window and a snapped window on the [signed-in desktop](desktop-layout.md#how-to-test). Use the same account on the phone and return to the original screen size. Check placement and the changed file name. Use sequential sessions to avoid competing layout revisions.

## Proof of Done

SafariDriver ran Mobile Safari 26.2 on an iPhone Air simulator. The portrait sample used the simulator viewport. A temporary same-origin frame provided the other viewport sizes and generated session, layout and file responses. The review used DOM button activations and input events because the driver did not reliably finish native taps. Dimensions below are CSS pixels.

| Device or viewport | Observed result |
| --- | --- |
| iPhone Air, 420 × 746 | [Apps](../images/phone-apps.webp) switched between a note and a running stopwatch. Closing the timer kept the note. [File Manager](../images/phone-files.webp) opened [Lake.webp](../images/phone-photo.webp), filtered folders and reported denied access. |
| 390 × 844 to 844 × 390 | The [rename dialog](../images/phone-rename.webp) kept the edited name across the change. One write renamed the fixture to **Trip notes.txt**. The [landscape switcher](../images/phone-landscape.webp) returned to the same window. |
| 320 × 480 | Revoking folder access and refreshing removed the preview and name. The read-only file had a disabled Rename action. The German launcher remained scrollable. |
| 1280 × 720 [before](../images/phone-before.webp) and [after](../images/phone-after.webp) | File Manager measured 832 × 470 at (265, 98) both times. Stopwatch stayed snapped right at 640 × 674. The renamed file remained selected. Both saved modes and normal bounds matched. |

After integrating the desktop changes, Mobile Safari on the same simulator showed [the switcher with session controls](../images/ios-switcher.webp) and [the rename dialog above the software keyboard](../images/ios-rename.webp). A local test page used generated API responses and DOM events to dismiss a notification, return to Notes, cancel and confirm a rename, check the listing and reach the lock screen. Input was set programmatically.

Desktop Safari 27.2 used a simulated coarse pointer and a foreground event with an isolated Go test service. The window bounds matched before and after switching views, locking from Apps and unlocking with the account password. Physical taps, typing, device rotation, live SMB operations and a session across separate devices remain unverified.
