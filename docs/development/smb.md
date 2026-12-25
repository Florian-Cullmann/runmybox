# Shared files over SMB and HTTPS

The [#18](https://github.com/Florian-Cullmann/runmybox/issues/18) review uses real files in a disposable Debian guest. A desktop session, an SMB3 client and a restricted app can read the same Inbox bytes. Changing Field team membership in [Settings](folder-access.md) affects both protocols. [File Manager](#file-manager) uses that session to browse shares and rename files in [#19](https://github.com/Florian-Cullmann/runmybox/issues/19).

For configured accounts and larger files across a guest restart, see the separate [isolated LAN review](persistent-lan.md).

## How to test

Use the [Apple silicon guest prerequisites](debian-guest.md#start-and-stop), Go 1.25 or newer and one free review slot. Keep other worktrees out of the guest. Use generated data only.

1. Run `npm run dev -- --server auth-check` for the Linux service tests, including competing renames, identity checks and replacement of a registered file. Wait for guest cleanup.
2. Run `npm run dev -- --server smb-check`. This [paired test](../../scripts/guest/smb-check.py) creates a file through Samba, reads and renames it over authenticated HTTPS, then checks the original client again. It repeats permission checks before and after revocation. Expect the [results below](#proof-of-done) and a discarded guest.
3. For an interactive run, use `npm run dev -- --server smb`. Verify the certificate as in the [sign-in review](local-sessions.md#how-to-test). Use Robin’s **desktop** password at the [local desktop](https://127.0.0.1:8443/). Open **Settings → Accounts → My folders** and read the Field team note.
4. In a second terminal on the Mac, run the command below and enter Morgan’s **SMB** password from the launcher. Keep the temporary credentials private.

```sh
LIMA_HOME="$HOME/.runmybox-lima" limactl shell --workdir / review smbclient //127.0.0.1/inbox -U morgan
```

At the SMB prompt, run `ls`, then `get "Read me.txt" -`. Expect the same field notes. In Settings as Robin, remove Morgan from Field team, review the impact and confirm. Repeat the read and reconnect. Both attempts should fail. Use `quit` to leave the client. Press Enter in the launcher to discard the guest.

The two SMB modes and the [container modes](custom-containers.md) need access to Debian package repositories on **each** fresh run. The [launcher](../../scripts/guest/review.sh) downloads signed repository metadata and packages during boot. It disables the guest network before installing the packages, generating data or starting services. The [guest supervisor](../../scripts/guest/smb-review.py) verifies that Samba listens only on guest loopback. The interactive mode forwards HTTPS to Mac loopback. No SMB port is forwarded. Existing desktop and Linux checks do not install Samba.

## File Manager

For a browser-only check, run `npm run dev -- --server desktop` and follow the [sign-in instructions](local-sessions.md#how-to-test). In **File Manager**, open **robin → Documents**. Select **Field log.txt** and choose **Rename** in the toolbar or context menu, or press **F2**. The [dialog](../images/files-rename.webp) selects the base name, including in the [narrow German view](../images/files-rename-de.webp). **Escape** cancels. Try a new name, then **Split view** and open **Empty** in one pane. The other pane should retain its folder and selection. Repeat with **New tab**. Stop the guest before switching modes.

To compare with SMB, start a fresh `smb` run as in steps 3–4 above. Keep Morgan in Field team for this test. At the SMB prompt, make two copies of the generated note inside the guest.

```text
get "Read me.txt" /tmp/field-review.txt
put /tmp/field-review.txt "Report.txt"
put /tmp/field-review.txt "Pending.txt"
```

1. In two Safari windows on the same desktop account, open **File Manager → inbox**. Rename **Report.txt** to **Survey.txt**. Both windows should show the new name. Compare **Preview** with `get "Survey.txt" -` at the SMB prompt. Check with `ls` that the old name is gone.
2. Open **Rename** on **Pending.txt**. From SMB, run `rename "Pending.txt" "Received.txt"`. Return to Safari and submit if the dialog is still open. Expect a changed or unavailable item. Use **Refresh** and verify that **Received.txt** appears. Renaming it to **Survey.txt** should leave both files intact.
3. For an actual removal from disk, run the separate `auth-check` in step 1 above after stopping this guest. [TestShareDirectories](../../server/files_linux_test.go) removes a generated file and checks that a stale read and rename return 404. SMB deletion is disabled.

The [desktop adapter](../../ui/src/apps/file-manager/server.ts) reads metadata for the small registered tree. It fetches file content only for a requested [document or media preview](file-previews.md#formats). Mutations refresh open views. Other browser windows receive a refresh signal without file data. Return to the browser or select **Refresh** to pick up SMB changes. The [standalone preview](built-in-apps.md#file-manager-sample) keeps its fixtures and simulated transfers.

## File transfers

The [#20](https://github.com/Florian-Cullmann/runmybox/issues/20) review copies or moves selections of files and folders between registered directories. Each explicitly registered Linux mount acts as one drive. A bind mount can share a device ID with the guest disk and still be a separate drive. The guest normally registers **transfers** on a dedicated temporary filesystem. The other shares stay on the guest disk, and each share checks its own access rules.

1. Start the signed-in desktop and open **robin → Documents** in File Manager. Copy **Field log.txt**, open **Empty** in a second window or pane, and paste. Verify the file appears in both folders with the same contents.
2. Select the original and choose **Cut**, then paste in **Empty**. In the name conflict dialog choose **Keep both**. **Field log - 2.txt** should appear beside **Field log.txt** in **Empty**, and the source should disappear. Choose **Skip** to leave that source and its occupied target alone. **Cancel** leaves the whole selection untouched.
3. Open **robin** and **transfers** in two panes. Drag **Documents** to **transfers**. The hint says **Copy here**. Verify that both folders contain **Empty** and the fixture files. Select **Documents** in **robin**, choose **Cut** and paste into **transfers**. Choose **Keep both** and confirm that **Documents - 2** contains the moved tree.
4. On one mount, dragging movable items defaults to move. Hold Option or Control to copy. Dragging across mounts or dragging a selection with a fixed sample note defaults to copy. Use the context menu or Command or Control with C, X and V to issue the same explicit copy or move with the keyboard.

| Situation | Expected result |
| --- | --- |
| Occupied name, including a different letter case | Review each conflict before the selection is changed. Keep both adds a numbered name. Skip leaves that item at its source. |
| Source or a descendant changed since selection or is open for writing in SMB | Reject the selection. Refresh and select the source again once it is ready. |
| Folder dropped into itself or a descendant | Reject the selection without changing the tree. |
| Source or destination access was lost | Reject the selection before changing either folder. |
| Destination filesystem fills while staging a move | Discard staged copies. The original paths and occupied destinations keep their bytes. |
| Destination becomes occupied before publication | Restore reserved originals and retract outputs already published by the selection. |

The [`files/transfer` route](../../server/transfer_linux.go) checks revisions, registered descendants and both permissions under the lock shared with SMB. Copying stages a new tree on the destination mount before publication. Moving within one mount uses exclusive renames. A move across mounts stages the destination first and reserves the originals on their own mount until publication succeeds. Moves preserve editor and SMB identities and issue new revisions. Copies get new identities. The disposable review keeps transaction state in memory. Recovery after a service or power loss still needs a persistent storage design.

`auth-check` uses a 2 MiB guest-only mount. Its tests fill the filesystem during a batch, compare the surviving source and destination bytes and simulate a late publication conflict. A separate bind mount verifies that a move works across mounts with the same device ID. The signed-in desktop and `smb-check` use a 16 MiB mount. The SMB test compares files and a nested folder across both mounts and rejects stale selections after SMB renames.

## Local file uploads

In a writable folder in the signed-in [File Manager](#file-manager), select **Upload files** or drop local files into the pane that shows the destination. Each file appears after the server has received and checked all its bytes. The review accepts portable names and files up to 1 MiB. A selected name that matches an occupied name, including a different letter case, is reported before staging the batch.

1. Select several generated files. Choose **Pause upload** while a file is still in progress, or close the window. Completed files remain available in File Manager and SMB. The remaining bytes stay private to the account that uploaded them.
2. Reopen the destination and choose **Resume…**. In the prompt, choose the remaining original files. The browser checks the name, size and digest of each unfinished file, then starts at the offset the server reports. Cancel closes the prompt and keeps the remaining upload available.
3. If another client changes the destination between requests, review the new listing. The interrupted upload reports the changed destination and blocks continuation. **Discard remainder** removes the staged bytes. Completed files and occupied names stay intact. To start over, select the unfinished files again in a valid destination.

The service rechecks the current session, access and destination revision on each request. Completed upload receipts prevent replays from publishing a second copy, including after a rename. The browser asks for the original files after reopening. Pending uploads and receipts last for the disposable service run. The review bounds uncompleted files to 128 and keeps up to 512 batch receipts per run. See [#21](https://github.com/Florian-Cullmann/runmybox/issues/21) and [Q-11](../open-questions.md#files-and-permissions).

`auth-check` covered offset replays, content verification, access revocation and discard. `smb-check` resumed a binary upload from a fresh session and compared the bytes through SMB. Declining after an SMB change preserved the completed file and the occupied target. Safari 27.2 showed the [resume prompt](../images/upload-resume.webp) and resumed the verified original to completion.

## Identities and paths

| Principal | HTTPS identity | Samba identity | Accessible shares |
| --- | --- | --- | --- |
| Robin | Local session for `robin` | Guest UID for `robin` | `robin`, plus `inbox` and `transfers` as a Field team member |
| Morgan | Local session for `morgan` | Guest UID for `morgan` | `morgan`, plus the same two group shares while a member |
| Inbox viewer | Separate, temporary bearer token | Guest UID for `inboxviewer` | `inbox` read-only, independent of the team |
| Other identities | No file mapping | No valid share login | None |

The two protocols have independent credentials. The app token cannot start a desktop session. The file API rejects mixed session and viewer credentials. Account administration alone grants no file rights. Additional accounts and groups created in Settings do not provision new SMB mappings in this review.

Each [Samba share](../../scripts/guest/smb.conf) points at a registered tree under `/srv/exports`. The [FUSE view](../../server/export_linux.go) checks the calling UID for file operations. There is no common forced Samba user. The unprivileged Go process owns the private backing tree and also checks the HTTP session or app identity. Both paths use [one store](../../server/store_linux.go) and the [same membership policy](../../server/directory.go). The private notes and Inbox note are the ones in Settings. Transfers starts empty. The separate Linux shell fixtures under `/srv/review` are never exported.

Only registered directories and regular files are visible. Each private share includes **Documents** with **Field log.txt** and an **Empty** folder. Subdirectories inherit the root share’s access rules. The store accepts single names, opens files relative to the private root with [openat2](https://man7.org/linux/man-pages/man2/openat2.2.html) and rejects links, mount crossings, multiple hard links and unexpected inodes. The store is the sole writer. Under the policy lock, a rename checks the source, opens the parent and uses [RENAME_NOREPLACE](https://man7.org/linux/man-pages/man2/rename.2.html). The rename command operates within one directory.

## File API

Use the [local session](local-sessions.md#what-is-protected) and send its request token and origin on mutations. The [HTTP handlers](../../server/files_linux.go) use the following paths under `/api/v1`. Encode names as single URL components.

| Method and path | Request or result |
| --- | --- |
| `GET /shares` | Accessible share IDs |
| `GET /shares/{share}/entries` | Sorted entries with stable `id`, `name`, `modified`, `size`, `canRename`, a `directory` flag for folders and an opaque `revision` for files |
| `GET /shares/{share}/entries/{name}` | Current metadata for one file |
| `GET /shares/{share}/entries/{name}/content` | Bytes as a download |
| `POST /files/create` | JSON fields `share`, `name`, `content` (base64). Returns metadata. |
| `POST /files/rename` | JSON fields `share`, `name`, `newName`, `revision`. Returns updated metadata. |

For a nested listing, read, create or rename, append `?folder={id}` using a directory ID from the same share. Omit it for the share root. IDs last for the guest run. File IDs survive a rename and revisions change. Add `revision` as a query parameter to a preview request to reject a stale read.

An invalid session returns 401. A disallowed mutation returns 403. Hidden or missing resources return 404. A stale revision, a busy writer or an existing destination returns 409. Refresh before deciding whether to retry. Names are case-sensitive and use up to 120 ASCII letters, digits, spaces, dots, underscores or hyphens. Start with a letter, digit or underscore and avoid trailing spaces or dots.

**Scope.** The disposable shares support file creation, reading and same-directory renaming. File Manager can also [transfer files and folders](#file-transfers). Only the creating SMB handle may write a new file. The API withholds it until close. Bytes accepted before interruption can remain after close. The original notes stay fixed. The review caps files at 1 MiB and checks a 128-entry limit in each transfer destination. The production storage design remains open.

## Proof of Done

Safari 27.2 opened the same Inbox in two windows. Files created over SMB included **Field report.txt**. After a [rename](../images/files-rename.webp), both windows showed **Survey report.txt**. Its [preview](../images/files-shares.webp) matched the text and the SMB download matched all 75 original bytes. An existing destination and an intervening SMB rename away and back both prevented overwriting. A manual refresh showed an external rename. The [paired test](../../scripts/guest/smb-check.py) also round-tripped a file under **Documents** and listed the empty subdirectory.

For the [stale item check](../images/files-stale.webp), the guest operator moved the generated **To review.txt** outside the export while its dialog was open. Safari reported the missing item. Both windows and SMB omitted the old and proposed names. Navigation into **Empty** and back still worked.

Observed in the isolated Debian 13 ARM64 guest with Samba 4.22.11. The original SMB client and HTTPS clients agreed on the binary payload, including a zero byte and a non-UTF-8 byte. Its SHA-256 was `ca8a9e873f60a63764c69137fdb9adb09d68588c8b44e2c890bc7cfc791c4c38`.

| Case | HTTPS | SMB3 |
| --- | --- | --- |
| Shared file | Morgan read Robin’s bytes and renamed `Log.txt` to `log.txt`. A new `Log.txt` held distinct bytes. | Robin saw the case-only rename in the original connection and read both distinct files. |
| Private homes | Each owner created and read files. The other user and viewer had no access. | Each owner read and wrote. Other identities could not connect to that home. |
| Viewer | Listed Inbox alone. Create and rename were denied. | Read Inbox. Write, rename and connection to Transfers were denied. |
| Concurrent changes | A busy file, a stale rename after an intervening rename pair and a name collision returned 409. | The writer’s bytes survived. Neither existing case variant was overwritten. |
| Remove Morgan | The old session returned 401. After sign-in, Inbox returned 404 and the private file remained readable. | A held read and write, a fresh open and a reconnect failed. Robin and the viewer retained access. Re-grant allowed a fresh read without reviving the old handle. |
| Boundary fixtures | A symlink, a multiply linked file and a file bind mount disappeared from listings and could not be read or replaced. Settings also denied the mounted note. | The same names were hidden. Reads and writes failed. The outside file was unchanged. |

The review’s [Samba settings](https://www.samba.org/samba/docs/current/man-html/smb.conf.5.html) disable leases, oplocks and durable handles. The view requests [direct I/O](https://www.kernel.org/doc/html/latest/filesystems/fuse/fuse-io.html) and checks each open handle against the actor’s current grant generation. Losing access invalidates the actor’s old handles. New opens need a current grant. This does not recall delivered bytes or terminate a whole SMB transport. LAN clients, arbitrary Linux users, app deployment, app grant withdrawal, persistent recovery and production worker isolation remain outside this test. See [Q-12 and A-05](../open-questions.md#files-and-permissions).
