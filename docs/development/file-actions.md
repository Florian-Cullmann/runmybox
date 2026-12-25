# ZIP, undo and permanent deletion

The [#22](https://github.com/Florian-Cullmann/runmybox/issues/22) review applies to registered folders in the signed-in Debian guest. It uses the [same storage and permissions as SMB](smb.md#identities-and-paths). The standalone sample stays in memory. See [FILE-06 and FILE-07](../requirements.md#files-and-collaboration), [ACCESS-04](../requirements.md#access-and-sharing), [CORE-05](../requirements.md#project-principles-and-operating-context) and [Q-10](../open-questions.md#files-and-permissions).

## Supported actions

| File Manager action | Result | When the service refuses |
| --- | --- | --- |
| Create ZIP | Save selected files and folders, including empty folders, as a new sibling ZIP. | A source changed, has a writer or contains unregistered entries. The output name is taken or a limit is exceeded. |
| Extract ZIP | Unpack one ZIP into a new sibling folder. | The folder already exists, even with different capitalization, or the ZIP fails validation. No merging or replacement. |
| Undo rename | Restore the previous file name in the same folder. | The file or parent changed, a draft exists or the old name is occupied. |
| Undo move | Return the whole moved selection to its original location, including across mounts. Restore the original names after **Keep both**. | Either parent, a moved item or a descendant changed, a file is busy or has a draft, or any original name is taken. |
| Delete file | Review the full path and effect on other users. **Cancel** or Escape leaves the file intact. **Delete permanently** removes that file for everyone. | Folders, fixed notes, busy files and files with any account’s [editor drafts](editor-drafts.md) are ineligible. A stale, canceled, expired or reused approval fails. |

Only the latest successful desktop rename or move in the current sign-in can be undone. The service checks both folders’ write access and revisions when offering Undo and again before committing. A sibling change can invalidate the offer. A stale window cannot undo a newer operation. Copy, upload, ZIP actions, deletion and SMB operations have no undo. The [transfer rules](smb.md#file-transfers) still apply to the inverse move.

## Limits and safety

- Use [portable guest names](smb.md#file-api) for every path component. The [ZIP service](../../server/archive_linux.go) accepts stored or deflated regular files and directories. It rejects encrypted entries, absolute paths, traversal, backslashes, links, special files, duplicates and ambiguous file or directory names. Nested archives remain ordinary files.
- Allow up to 1 MiB per file including the ZIP itself, 8 MiB total uncompressed, 128 members including implicit folders and 12 path components per member. The guest also limits a destination folder to 128 entries, the registered tree to 512 directories and paths to 24 levels below a share root.
- Check sizes before extraction, bound each read and verify the actual length and CRC. Stage on the destination mount and publish one complete output with an exclusive rename. New members get fresh identities and inherit the destination’s access rules. The disposable service holds its shared lock through these bounded operations. Power-loss recovery and production storage remain open.
- [Deletion review](../../server/actions_linux.go) binds a single-use reference to the session, account, target location, document ID, revision and current permission policy for two minutes. A new review replaces the previous one. Confirmation rechecks eligibility under the same lock as SMB. Locking or ending the session clears pending actions. SMB and viewer clients cannot permanently delete files.

## How to test

Use generated data only. Follow the [guest prerequisites](debian-guest.md#start-and-stop) and run one guest at a time. Run `npm run dev -- --server auth-check` for Linux tests, then `npm run dev -- --server smb-check` for [paired comparisons](../../scripts/guest/file_actions.py). Wait for cleanup after each run.

1. For a manual review, start the [interactive SMB guest](smb.md#how-to-test), verify the certificate and sign in as Robin in [Safari](https://127.0.0.1:8443/). In **File Manager → robin**, select **Documents** and choose **Create ZIP**. Select **Documents.zip**, choose **Extract ZIP** and accept the suggested name. Open **Documents - extracted → Documents**. Check **Field log.txt** and **Empty**. Repeat extraction with the same destination and expect a conflict.
2. In **inbox**, copy the fixed note and paste in the same folder with **Keep both**. Rename the copy to **Survey.txt**, undo the rename and rename it again. Cut **Survey.txt**, then paste in **transfers**. In Morgan’s guest SMB client connected to **transfers**, run `rename "Survey.txt" "Reviewed.txt"`. Click **Undo move** before refreshing. Expect a refusal. Safari may refresh on focus and hide Undo first. The paired test submits the stale request directly. In both cases **Reviewed.txt** remains.
3. Select **Reviewed.txt** and choose **Delete file**. Check the path and cancel. Verify the bytes through SMB. Start another review, rename the file away and back through SMB, then confirm. The stale confirmation must fail. Only a fresh review followed by **Delete permanently** should remove the file from both clients.

## Proof of Done

The disposable Debian reviews used application revision `48ea4ce` and fixture SHA-256 `f7840817a320b675a6ff1d9fd0a934bbe3b974f9b5e758726b9270545f79ee9e`.

- The [Linux archive tests](../../server/archive_linux_test.go) compared a nested 1 MiB binary file, preserved an empty directory and rejected invalid paths, links, duplicate names, corrupt data and oversized outputs. A full 2 MiB test mount left only the original ZIP. [Action tests](../../server/actions_linux_test.go) exercised session isolation, stale revisions, access loss, drafts and cross-mount undo.
- Python’s ZIP reader and the SMB client verified the same 4,352 generated bytes in `Documents/Empty/Sample.bin` before and after a conflicting extraction. SHA-256 was `4043ab3659cd61351795c186762a045221774893a97dcc74f6ba3deade65ac03`.
- Safari 27.2 showed the [extracted folder](../images/files-zip-extracted.webp), [refused undo after an SMB rename](../images/files-undo-refused.webp) and [focused Cancel on the permanent deletion prompt](../images/files-delete-confirmation.webp). Cancellation and a stale confirmation preserved the original bytes over SMB. A fresh confirmation removed the file. The German dialog also focused **Abbrechen**.
