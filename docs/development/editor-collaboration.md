# Edit a text file together

[Issue #26](https://github.com/Florian-Cullmann/runmybox/issues/26) covers [FILE-10](../requirements.md#files-and-collaboration), [DESK-06](../requirements.md#personal-desktop) and [ACCESS-02](../requirements.md#access-and-sharing). In the signed-in guest, **Text Editor** opens each document in private mode. Choose **Edit together** separately in each window to see and change the same text.

## Supported files and access

Use UTF-8 `.txt` files up to 64 KiB on the **inbox** and **transfers** group shares, including subfolders. The [editor](editor-drafts.md) accepts LF or consistent CRLF line endings and rejects NUL bytes. The limit includes the original line endings when saving. Personal folders support private editing only.

| State | Visibility and lifetime |
| --- | --- |
| Private draft | Only the account that confirmed it can recover the text and cursor. Wait for confirmation before joining. **Back to private** reloads the account's own versions. A changed file triggers the [private draft comparison](editor-drafts.md#retention-and-access). |
| Shared text | Every current writer can join. The first view starts from the saved file. Confirmed edits remain available to later participants until a shared save or the review service stops. The service holds one unsaved shared version per document, up to 256 documents, separately from private drafts. |
| Saved file | **Save shared text to file** writes the displayed shared version and preserves every account's private drafts. File Manager and SMB see the saved bytes. A confirmed, unsaved shared version blocks permanent deletion and undo that would affect the document. |

The desktop layout holds only a document ID. Reopening the window requires a new choice to join. The [shared routes](../../server/editor_shared_linux.go) check the session, current write permission and registered file on every read, edit, resolution and save. This includes requests for unchanged text. Revocation blocks the next operation and the editor removes the protected view on denial. A disconnected browser can still display text it already received.

## Conflicts and reconnection

- During normal editing the editor waits 400 ms after each exchange before sending pending text or checking for a new revision. Unchanged reads return 304. Request latency and browser scheduling affect the time to see an edit. Reads leave the session's idle deadline unchanged.
- Each write names the shared revision and the saved file revision it started from. The first matching write succeeds. A stale write returns 409 and the current versions. If the text already matches, the editor can acknowledge a lost response. Otherwise, even edits to separate lines require comparison. There is no automatic merge.
- **Shared text** shows the accepted version. **Your version** keeps the local input editable. Combine the two and choose **Share this version**, or confirm **Use shared text** to discard local changes. If a separate save changed the file under unsaved shared work, compare **Saved file** as well. Sharing a resolution leaves the file untouched. Another intervening change requires a fresh comparison.
- During a connection interruption, keep the same editor and session open. It retries pending edits against their original revision. The editor asks before leaving with unconfirmed input. Input that has yet to reach the service lives only in this window. Reload, lock, expiry, sign-out or access denial can remove it. Both shared state and private drafts are in memory for the disposable service. Persistent recovery after a restart remains open.

### Interrupted session checks

If a focus or activity request fails in transit after sign-in, the [desktop](../../ui/src/session/ServerDesktop.tsx) hides the workspace and makes it inert, including keyboard interaction. A session read retries every 1.5 seconds and on return to the network. Only a successful check of the same account and session token can uncover it. Retries send no activity renewal. The existing deadline still applies. Lock, logout, navigation, a different session, a denied request or an invalid server response discard the workspace. The editor writes no input to browser storage.

## How to test

1. Follow the [guest setup and certificate check](local-sessions.md#how-to-test). Run `npm run dev -- --server desktop`. Open the [local desktop](https://127.0.0.1:8443/) in two independent Safari sessions and sign in as **robin** and **morgan**. In each, open **Text Editor → inbox / Read me.txt**.
2. As Morgan, type a private note, position the cursor and wait for **Draft confirmed**. Both users choose **Edit together**. Expect the saved text without the note. As Robin, type `Pier 1 · 10:00`. As Morgan, add a second line. Check both updates without reloading.
3. Interrupt Morgan's connection while keeping the window open. As Morgan, change the time to `11:30`. As Robin, change the pier to `4`. Focus Morgan’s offline window and expect a covered desktop. Reconnect Morgan and expect both versions. Combine them as `Pier 4 · 11:30` and choose **Share this version**. Expect both editors to agree and File Manager to retain the original file.
4. As Morgan, choose **Back to private** and check the note and cursor. Join again and select **Save shared text to file**. Check the file and confirm the private draft remains available for comparison.
5. As Robin, [remove Morgan from Field team](folder-access.md#how-to-test). Expect Morgan to return to sign-in. A new Morgan session has no inbox access. Press Enter in the launcher to discard the guest.

## Proof of Done

On 25 December 2026 the implementation at `5726332` on `216d603` ran in disposable Debian ARM64 guests with fixture SHA-256 `f7840817a320b675a6ff1d9fd0a934bbe3b974f9b5e758726b9270545f79ee9e`. Safari 27.2 used two windows on one Mac. A temporary loopback relay separated Morgan’s cookies from Robin’s and dropped Morgan’s requests to simulate a disconnect. The review checked the guest certificate fingerprint before sign-in. Both windows ran the compiled desktop against the same service.

| Check | Observed result |
| --- | --- |
| Join and edit | Morgan’s private note stayed out of shared editing. Morgan saw Robin’s pier and time. Robin saw Morgan add a camera to the equipment list without reopening the document. |
| Disconnect and focus | Morgan edited the time offline. Robin changed the pier. Focusing the disconnected window covered the desktop and prevented focus on the text field. After reconnecting, [Morgan’s comparison](../images/editor-conflict.webp) retained `Pier 1 · 11:30` beside Robin’s `Pier 4 · 10:00`. |
| Explicit resolution | [Robin’s view in English](../images/editor-robin.webp) and [Morgan’s view in German](../images/editor-morgan.webp) both showed `Pier 4 · 11:30` and the equipment list. The service returned identical shared versions for both accounts. The saved text was unchanged. |
| Return to private and save | Morgan recovered the original note at cursor offset 9. Morgan rejoined and saved the shared text. The file now contained the combined version. The original private checkpoint, including its cursor and revision, remained unchanged. |
| Revoke access | Removing Morgan from Field team returned the visible editor to sign-in. Reads and edits received 401 with the old session and 404 after a new sign-in. Robin retained the combined text. |

The [Linux tests](../../server/editor_shared_linux_test.go) also rejected a stale resolution, a save against a newer file, access by a read-only viewer, oversized text and deletion or undo over unsaved work. They checked CRLF preservation, the storage limit and permission checks on conditional reads. The [editor tests](../../ui/src/apps/editor/Window.test.tsx) covered delayed and lost acknowledgments. The [session tests](../../ui/src/session/Lock.test.tsx) covered expiry during retry, account and token changes, lock and logout broadcasts, and navigation.

`npm run check` passed 209 UI tests, type checking and the production build. Host Go tests and vet passed, as did Linux ARM64 vet. `npm run dev -- --server auth-check` passed all 54 Debian service tests. The separate `smb-check` regression run passed the existing file comparisons, deletion, undo and revocation tests. The launchers discarded the guests. The review used generated data. It did not measure performance across physical devices or test a persistent installation.
