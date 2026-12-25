# Desktop notifications

The bell on the taskbar or in [Apps on a phone](phone.md) collects local desktop notices for [#76](https://github.com/Florian-Cullmann/runmybox/issues/76) (DESK-14, UX-03, CORE-05, ACCESS-02). It keeps the latest occurrence of each unsupported drop, incompatible selection or [layout issue](desktop-layout.md#storage-and-access), newest first. Hiding a banner leaves the entry available. Opening the center marks the list as read. Removing an entry only clears the message. A paused layout save stays paused.

The [desktop hook](../../ui/src/desktop/notifications.ts) keeps only event identifiers, times and read state in memory until the desktop unmounts. The list excludes file names, account names, contents and raw server responses. Locking, signing out, losing desktop access or reloading discards it. Bundled translations work offline. On an authenticated administrator desktop, [system warnings and recovery](system-health.md) use the same bell. Dismissing a message leaves the problem in Settings. Production retention remains open under [Q-32](../open-questions.md#desktop-and-sessions).

## How to test

1. Start the [local UI](../../CONTRIBUTING.md#local-ui-quickstart) in Safari. Type sample text in Notes. Drop a generated file from Finder onto the desktop background. Expect a warning and an unread count of one. No file is uploaded.
2. Focus the bell with Tab (Option-Tab in Safari if needed) and press Return. The badge clears. Press Escape to return to the bell. Reopen with Space, move to the message’s dismiss button and press Return. Expect **No notifications** and the original note.
3. Repeat in German at a narrow width. Run `npm test -- desktop/NotificationCenter` for offline use, sign-out, revoked desktop access and a second account with simulated session responses.

## Proof of Done

Safari 27.2 showed the [unread badge](../images/notifications-unread.webp) and the [German panel at 540 px](../images/notifications-narrow-de.webp) after a generated file drop. Reading and dismissal kept the draft and made no fetch requests with fetch blocked.

With simulated API responses, the compiled desktop showed [two notices](../images/notifications-session.webp) after a layout conflict and a drop. Dismissal left saving paused. After sign-out, [the second account started empty](../images/notifications-second-account.webp). A denied session check removed the open panel. The German panel and sign-out control fit a 320 × 375 viewport. These checks cover UI behavior only.
