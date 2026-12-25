# Restore a text editor draft

The signed-in **Text Editor** opens writable UTF-8 `.txt` files up to 64 KiB with LF or consistent CRLF line endings. Its account layout stores the document ID. The editor checks the current file grant before opening the document and loads the draft from the local service. See [#25](https://github.com/Florian-Cullmann/runmybox/issues/25), [APP-01, APP-07](../requirements.md#applications-and-virtualization), [DESK-06](../requirements.md#personal-desktop) and [CORE-05](../requirements.md#project-principles-and-operating-context).

## Retention and access

- A confirmed draft belongs to the account that edited the document. It has no time limit within the running review service. Saving the file successfully or explicitly discarding the drafts removes them. Signing out, closing a window and locking the desktop preserve confirmed drafts. The disposable review service stores drafts in memory and discards all review state when it stops. Persistent accounts, file identities and drafts across service restarts remain outside this review.
- The editor submits text and cursor position after 600 ms without a change. **Draft pending confirmation** means the editor is still waiting for a server acknowledgment. If the device disconnects, a new session can recover the latest version accepted by the server, including a request whose response was lost. Input that never reached the server is available only in the original open window. Use **Retry** after reconnecting.
- If two sessions checkpoint from the same starting revision, the server keeps both versions. If another account saved the file first, the current saved file and the account's draft remain available for comparison. **Keep this draft** resolves the displayed alternatives and leaves the chosen text as a draft. **Discard drafts** explicitly returns to the saved file. Saving and resolving compare the displayed revisions with the current ones before applying the action.
- Each read and write requires a valid desktop session and current write access to the file. Other accounts with access to the file see their own drafts. Revocation invalidates the affected sessions and blocks opening, checkpointing, resolving and saving under a new sign-in. Restoring the grant allows the original account to recover its retained drafts again.
- The review holds up to eight versions per account and file and 256 versions in total. The editor reports a full store without confirming the pending input. Resolve or discard versions in another window to make room. The app does not evict other drafts.

## How to test

Start the [disposable signed-in desktop](local-sessions.md#how-to-test) with `npm run dev -- --server desktop`. Open [the local desktop](https://127.0.0.1:8443/) in Safari. Use two independent Safari sessions, such as a regular window and a private window, with the temporary **morgan** account. Use **robin** in a separate session for permission changes.

1. In A, open **Text Editor → inbox / Read me.txt**. In B, load the same editor. Disconnect A before typing. Reopen B and expect the previous confirmed state. Reconnect A and wait for **Draft confirmed**, using **Retry** if needed, then reopen B. Expect the new text and the same cursor. File Manager still shows the original file.
2. Start both editors on the confirmed draft. Change A, then change B without reopening it. Expect **Draft 1** and **Draft 2** in B. Compare both with **Saved file**. Choose **Keep this draft** and check the file again. Then select **Save file**. Expect the chosen text in File Manager and no draft on reopening.
3. Confirm another draft. As Robin, use [Settings → Accounts](folder-access.md#how-to-test) to remove Morgan from **Field team**. Expect both former Morgan sessions to be rejected on their next requests and the editor to deny access after a new sign-in. Restore the membership and sign in again. Expect the draft to be visible to Morgan. Explicitly discard it and verify the saved file.

## Proof of Done

On 25 December 2026 the Debian ARM64 guest ran [the two-session editor test](../../server/editor_linux_test.go) along with the service suite via `npm run dev -- --server auth-check`. The test used two independent authenticated sessions for Morgan and a separate Robin session. The fixture SHA-256 was `f7840817a320b675a6ff1d9fd0a934bbe3b974f9b5e758726b9270545f79ee9e`.

| Scenario | Observed result |
| --- | --- |
| Before a checkpoint, then after acknowledgment and replay | B first saw the saved bytes only. After acknowledgment, B recovered the draft and UTF-16 cursor offset 16. Repeating the request kept a single version. The saved bytes and Robin's draft list were unchanged. |
| Two drafts from the same revision | Both texts survived. A stale discard and a save of unresolved drafts returned 409. Choosing a draft kept the file. Saving committed the chosen text with CRLF line endings and removed the draft. |
| Another account saved a newer revision | The stale save returned 409 and exposed the account's draft alongside the current saved file. |
| Membership removed, then restored | Both old sessions received 401 on reads and writes. A new Morgan session received 404 for the same document. After restoring the grant and simulating 40 days, Morgan recovered the draft and discarded it without changing the saved file. |

The [editor UI tests](../../ui/src/apps/editor/Window.test.tsx) verified the pending indicator, selection offset 8 after recovery, both conflict choices and removal of protected text after denial. `npm run check` passed 154 tests, TypeScript checking and the production build. `go test ./...` and `go vet ./...` passed on macOS. The Debian guest covered the Linux file handlers. Safari WebDriver timed out creating an automation session. The live Safari walkthrough and screenshots remain unverified.
