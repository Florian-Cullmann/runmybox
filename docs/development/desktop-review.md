# First desktop review

[Issue #15](https://github.com/Florian-Cullmann/runmybox/issues/15) compares the preview with the [desktop reference](../vision.md#desktop-reference). Both windows kept their selection, Escape returned focus to the selected row and the taskbar stayed visible at both sizes.

## How to test

1. Follow the [quickstart](../../CONTRIBUTING.md#local-ui-quickstart) in a fresh checkout. Start with a **1672 × 941** Safari content area in CSS pixels. Reload to reset the [sample workspace](sample-workspace.md).
2. Select the **File Manager** desktop shortcut. Select **Photos** and open its context menu with a secondary click. Compare the [centered window](../images/review-reference.webp). Press Escape.
3. Select the desktop shortcut again. In the second window, double-click **Documents** and select **Notes.txt**. Drag its lower right corner to enlarge the window. Switch between the numbered taskbar icons. Check the active underline, keyboard focus and both selections.
4. Drag the second title bar to the right screen edge and the first to the left. Open the **Photos** menu and press Escape.
5. Reduce the content area to **960 × 640**. Activate the second window from the taskbar. Open the context menu near the right edge of the **Notes.txt** row. Press Escape and switch back to the first window.

## Proof of Done

| Safari capture | Observed result |
| --- | --- |
| [Centered, 1672 × 941](../images/review-reference.webp) | The 842 × 472 window occupies about half the width and height. The folder tree takes about a fifth of the width. The 30 px rows and 46 px taskbar match the reference proportions. |
| [Side by side, 1672 × 941](../images/review-wide.webp) | Both windows snapped to 836 × 895 above the taskbar. Resizing the second window left the first window’s bounds and selection unchanged. Switching restored focus to Photos or Notes.txt as expected. |
| [Side by side, 960 × 640](../images/review-narrow.webp) | Both windows resized to 480 × 594. The menu ended 4 px inside the right edge. All actions were visible. No window covered the taskbar and the page had no horizontal overflow. |

**Layout differences.** At the smaller width the sidebar opens on demand, toolbar actions use icons and the Type column is hidden. The original search hint was clipped. The shorter English and German hints fit on retest, with the full folder search label retained for assistive technology.

**Preview limits.** The shortcuts reflect the available modules. The taskbar identifies a local preview. The [in-memory file manager](built-in-apps.md#file-manager-sample) has a smaller menu than the concept. Storage usage, network sharing, permissions and backups require server data.

**Test scope.** The first run used a fresh checkout of `e465a2c`. The screenshots show the repeat run with the search hint fix. Safari 27.2 on an Apple silicon Mac rendered the desktop. WebDriver dispatched DOM events and captured the desktop element. These checks cover layout and application focus handling. Native input, touch and phone layouts need separate testing. The [device and browser decision](../open-questions.md#desktop-and-sessions) remains open.

## Window transitions

For [#78](https://github.com/Florian-Cullmann/runmybox/issues/78), compare overlapping windows [before](../images/window-focus-before.webp) and [after](../images/window-focus-after.webp) at 1440 × 820. The active window has a blue title bar and a stronger shadow. [Snapped windows](../images/window-focus-snapped.webp) meet without shadows. The [Safari recording](../images/window-transitions.mp4) shows the snap guide, taskbar switching and window controls.

Select **Photos** in File Manager and type in Notes. Snap the windows to opposite sides. Rapidly minimize, reactivate, maximize and restore them, switching focus during each transition. Resize to 960 × 640 and repeat with **Reduce Motion** enabled. Check that the selected row and text survive, the taskbar marks the focused window and closing one window immediately releases its controls.

Safari 27.2 passed four WebDriver cycles per size with motion and four with the reduced-motion CSS rules simulated in the test tab. No frame animations ran in the latter case. The macOS setting and native pointer input were not tested.
