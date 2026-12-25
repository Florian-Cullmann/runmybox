# File content search

[Issue #28](https://github.com/Florian-Cullmann/runmybox/issues/28) adds [FILE-05](../requirements.md#files-and-collaboration) to the [signed-in File Manager](smb.md#file-manager) from #19. [ACCESS-02](../requirements.md#access-and-sharing) and [CORE-05](../requirements.md#project-principles-and-operating-context) apply to each request. The scope below records the guest decision for [Q-10 and the A-05 access check](../open-questions.md#files-and-permissions).

## Scope

Open an authorized share or subfolder and choose **Contents**. Type a literal string, then narrow the results with **Filter by name** or **File type**. Each pane searches its own folder. Opening another folder clears its filters. On a phone, open search first and choose the document button. The Shares overview and the standalone sample keep their name filter.

- Search covers saved files directly in the current folder, including those on the separate transfers mount. It skips subfolders, open SMB writers, incomplete uploads and private editor drafts.
- The [service](../../server/search_linux.go) checks the entire file for valid UTF-8 and rejects NUL bytes. It accepts `.txt` and `.csv` in any letter case within the existing 1 MiB file limit. It searches CSV as raw text. Matching lowercases the text and the trimmed query and checks for a substring. The input accepts up to 256 characters.
- The browser sends the query in a session-bound POST to `/api/v1/files/search`. The service reads only registered files through the same grant and file identity checks as browsing. It drops a scan if the folder revision changes. The response holds only matching document IDs and revisions. The browser resolves them against its current folder listing and applies the name filter before counting, selecting or previewing files.
- The [pane](../../ui/src/apps/file-manager/search/search.ts) cancels obsolete requests and hides old results, counts and previews while searching or refreshing. A visible search checks folder metadata every five seconds. A change triggers a fresh listing and search. **Refresh** and browser focus also recheck access. Revocation takes effect on the next request. Already delivered data cannot be recalled.

This bounded guest search runs locally without a persistent index or an external service. Production indexing and broader format support remain open.

## How to test

Use the [guest prerequisites](debian-guest.md#start-and-stop), generated files and one guest at a time. Stop each guest before launching the next.

1. Run `npm run dev -- --server auth-check` for the [Linux checks](../../server/search_linux_test.go). Expect the three search tests to pass, including the removal and replacement of a registered file. SMB deletion is disabled in this review.
2. Run `npm run dev -- --server smb-check` for the [two-client checks](../../scripts/guest/smb-check.py). Expect private results only for the owner, the new revision after an SMB rename and denial after membership removal. The launcher downloads packages before network isolation.
3. For an interactive review, run `npm run dev -- --server desktop`. [Verify the temporary certificate](local-sessions.md#how-to-test) and sign in as Morgan at the [local desktop](https://127.0.0.1:8443/) in Safari. Open **File Manager → inbox**. Upload two generated files, `Shared.txt` containing `Light at buoy-428.` and `Depth.csv` containing `buoy-428,4`.
4. Choose **Contents** and enter `buoy-428`. Expect both files. Choose **CSV** for only `Depth.csv`. Reset the type and filter the name by `Shared` for only `Shared.txt`. Clear the name filter.
5. In another Safari profile, sign in as Robin. Rename `Shared.txt` to `Beacon.txt` and then move it to **transfers**. After each change, check Morgan’s results. [Remove Morgan from Field team](folder-access.md#how-to-test) and confirm. Expect a return to sign-in and only the personal share after signing in again. Press Enter in the launcher to discard the guest.

## Proof of Done

The Linux and SMB checks ran on `9c383a4` based on `main` at `a16a290`. Both disposable guests reported fixture SHA-256 `f7840817a320b675a6ff1d9fd0a934bbe3b974f9b5e758726b9270545f79ee9e` before the checks added generated files. Both ran with only loopback and were discarded.

| Check for `buoy-428` | Expected | Observed |
| --- | --- | --- |
| Robin’s home | Only Robin sees `Personal.txt` | Robin received that match. Morgan received 404. |
| Shared inbox before the rename | Both accounts see `Depth.csv` and `Shared.txt` | Both received exactly those two IDs and revisions. The CSV filter returned only `Depth.csv`. |
| Morgan renames `Shared.txt` over SMB | Both see `Beacon.txt` and `Depth.csv` | Both matched the new revision and the unchanged CSV file. |
| Robin removes Morgan from Field team | Only Robin retains access to the inbox | Robin still found `Beacon.txt` with TXT selected. Morgan received 401, then 404 after a fresh sign-in. |

The Linux tests also checked invalid UTF-8, NUL bytes, the 1 MiB boundary, private drafts, nested scope, a busy writer, hard links, removal and replacement. The denied responses contained no file or result data.

A separate offline desktop guest used the same fixture and revision. Two HTTPS sessions searched the generated cases, including `Home.txt` in Morgan’s home. Each account found its own private file and received 404 for the other home. Neither found the private draft. Safari 27.2 showed Morgan both shared rows, [one CSV result](../images/search-csv.webp) with CSV selected, and only `Shared.txt` with the name filter. A rename from the other HTTPS session replaced the old row with `Beacon.txt`. Moving it out left only `Depth.csv`. The German filter also showed the CSV file.

Removing membership returned Safari to sign-in on the next metadata check, about five seconds later. [Only Morgan’s home remained](../images/search-revoked.webp) after sign-in. These are observations from the guest. The update delay depends on request latency and browser scheduling.
