# Settings · Users & Groups

The [#17](https://github.com/Florian-Cullmann/runmybox/issues/17) review adds the [Accounts section](../images/settings.webp) to Settings on the [authenticated desktop](local-sessions.md). Each account gets a private directory. Each group has one shared directory. Membership grants access to its folder. Administration alone never grants access to someone else’s home or to a group folder.

## How to test

1. Follow the [Debian sign-in instructions](local-sessions.md#how-to-test). Run `npm run dev -- --server desktop` and use the two separate temporary passwords printed in the terminal. Use only generated test data. Sign out between accounts, since tabs share a session.
2. As **robin**, open **Settings → Accounts → Groups → Field team**. Alternatively, type `groups` in **Find a setting**, press Enter and select **Field team**. Clear **morgan** and select **Review changes**. Check the [affected user and folder](../images/access-impact.webp). Select **Cancel**. Membership should remain unchanged.
3. In **My folders**, select **Read note** beside **Field team**. Sign out and repeat as **morgan**. Both users should see the same field notes. Morgan’s navigation and search should show no user or group management controls.
4. Sign in as **robin** and repeat step 2 with **Confirm changes**. Read the group note again. Sign in as **morgan** and check that only [Morgan’s private folder](../images/access-private.webp) remains. To restore access, select Morgan in Field team as Robin, review and confirm. Read the note again as Morgan.
5. Under **Users**, choose **New user** to create another ordinary account with a disposable password. Under **Groups**, choose **New group** to create an empty group. Select two users and check [both names](../images/access-bulk.webp) before confirming. [Disabling an account](../images/access-disable-de.webp) signs it out and removes its memberships. Enabling it again restores its private folder only.
6. Narrow the window and open the [compact menu](../images/settings-compact-de.webp) beside the search box. Check that the selected page stays highlighted. Escape clears a search. During review, use **Cancel** or **Confirm changes** before switching pages.
7. Press Enter in the terminal to discard the guest. The standard Vite preview has no signed-in session and omits Settings.

## Proof of Done

These results cover the generated notes in the disposable Debian guest. The [Go tests](../../server/access_test.go) change the shared note on disk and verify the bytes returned to both accounts. The table shows fresh authenticated requests. An invalidated session receives 401 until the user signs in again.

| Generated folder | Robin | Morgan initially | Morgan after cancel | Morgan after removal | Morgan after rejoining |
| --- | --- | --- | --- | --- | --- |
| Robin’s home | Read | Hidden | Hidden | Hidden | Hidden |
| Morgan’s home | Hidden | Read | Read | Read | Read |
| Field team | Read | Read | Read | Hidden | Read |

Safari 27.2 reproduced the cancel, confirm and rejoin sequence with both accounts. Search reached Groups in English and German and hid management results for Morgan. The wide sidebar and compact menu each highlighted one active page. The server rejected management attempts by ordinary users, concealed unauthorized notes with 404, invalidated both of Morgan’s open sessions on removal and left Robin’s session usable. It rejected stale, cancelled, expired, cross-session and replayed confirmations. Of two simultaneous confirmation requests, one succeeded and one returned 409.

Run `npm test -- apps/settings` for component checks, `go test -race ./...` for the service and `npm run dev -- --server auth-check` for the offline guest. The guest run includes the session tests and the folder matrix.

## Enforcement and scope

The [service](../../server/access.go) derives identity from the current session. It checks access under the same lock as policy changes. Only the administrator receives the account and group directory. Session credentials, password verifiers and guest paths stay out of those responses.

| Endpoint under `/api/v1/access` | Behavior |
| --- | --- |
| `GET` | Return the caller’s accessible folders. Include management data and the policy revision for the administrator. |
| `GET /folders/{id}` | Check the current grant and read the generated `Read me.txt` from disk. An ID never grants access. |
| `POST /users` and `POST /groups` | Create an ordinary account with a private folder or a group with no members. Neither operation grants shared access. |
| `POST /review` | Validate the proposed membership or account change against the displayed revision. Return the affected names, folders and a two-minute confirmation token. |
| `POST /cancel` or `POST /confirm` | Consume a session-bound token. Only confirmation can apply the stored change, after rechecking authorization, expiry and revision. A newer review in the same session replaces the previous one. |

The [confirmation policy](server-access.md#administration-and-confirmation) applies to grants and revocations. A change to the directory invalidates outstanding reviews. A user who loses access must sign in again on every device. Previously delivered content cannot be recalled.

**Temporary accounts.** For durable settings across service restarts, use the [first administrator review](persistent-accounts.md). In the original desktop review the [directory service](../../server/directory.go) creates separate mode-0700 directories with generated IDs under a fresh guest-only root. The unprivileged service owns these directories. It serves one fixed note per folder and accepts no client paths. Account names are immutable for this run. Password verifiers, grants and sessions live in memory. The launcher discards all data when it stops.

The similarly named Linux fixtures in the [file review](debian-guest.md) are separate. No desktop account confers a Linux login or administrative privilege on the host. The [SMB review](smb.md) also maps two Samba identities and a restricted viewer to the shared policy. The basic desktop mode has no SMB server. In either guest mode, [File Manager](smb.md#file-manager) lists authorized shares using the current desktop session.
