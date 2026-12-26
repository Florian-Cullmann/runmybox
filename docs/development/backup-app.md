# Restricted app destination

[Issue #42](https://github.com/Florian-Cullmann/runmybox/issues/42) · [BACKUP-02 and BACKUP-03](../requirements.md#storage-and-recovery) · [APP-05](../requirements.md#applications-and-virtualization) · [CORE-05](../requirements.md#project-principles-and-operating-context)

**Sample Vault** is a third, opt-in destination in the [#41 recovery review](backup-restore.md). It can store encrypted copies of the generated Reports folder. Targets A and B still cover all sample items. The app follows the [#32 grant model](custom-containers.md#enforcement) in a separate sandboxed Mac process. This review uses no Docker, guest, external service, real user files or real destination credentials.

**All copies share this Mac.** The app's key and list of verified objects live only in the review service's memory. Stopping the app preserves them. Exiting the review removes all test data. These copies cannot protect against loss of the server.

## How to test

1. Follow the [Mac review prerequisites and sign-in](backup-restore.md#how-to-test). Run `./scripts/backup-review.sh`, verify the certificate fingerprint and open [the local desktop](https://localhost:8741/) in Safari. Open **Settings → Backups → Destinations**. Expected initial state is **No access** for Sample Vault, with both built-in targets online.
2. Choose **Review access**, compare the [app SHA-256](../images/backup-app-approval.webp) with the terminal, verify the Reports scope and cancel. Check that the app still has no access. Repeat, check the box and choose **Allow and start**.
3. Choose **Back up now** for Sample Vault and B. In **File versions**, choose **Overwrite samples**. Return to **Destinations**. Choose **Test partial upload** for Sample Vault. At 50% choose **Stop app**, then back up A. Expect [one incomplete upload and both built-in targets available](../images/backup-app-stopped.webp).
4. Choose **Withhold source**, **Start app** and the app's **1 backup**. Expand [Included items](../images/backup-app-items.webp). Expect one recovery point containing only Reports and its two files. Restore the folder to **Recovery folder**. Check [the verified result](../images/backup-app-restore.webp) and `recovered/Reports/brief.txt` under the printed review directory. It should contain `Report revision 1`.
5. Reconnect the source. Start another partial upload, choose **Withdraw access** and confirm. Back up B again. Expect [two backups on B and no app access](../images/backup-app-de.webp). Grant access again to recover the earlier copy or use **Finish upload** on a new partial transfer. Press Enter in the launcher to discard the review.

Run `go test -count=1 -v ./server/backup/... -run 'TestVault|TestObjectBoundary'` on a Mac with `/usr/bin/sandbox-exec` and its system loader profile. Run `go test ./server -run TestBackupAuthorization` and `npm test -- apps/settings/modules/backups i18n` for the HTTP and UI checks.

## Destination interface and permissions

The [launcher](../../scripts/backup-review.sh) builds the [sample app](../../server/backup/sampleapp/main.go) privately and pins its SHA-256. The [service](../../server/backup/vault_process.go) owns the name, scope, executable, sandbox and private object directory. It checks the build and directory identity again on every start. The app and browser cannot register an executable, claim an identity, supply a path or expand the scope.

[Backup requests](../../server/backups.go) require an active administrator session and request token. Grant and withdrawal have separate, single-use [confirmations](../../server/backup/vault.go) bound to the registered app, action, actor, session and policy revision for two minutes. Stop terminates and reaps the process. Withdrawal also disables its schedule and blocks start, capture and restore until a new grant. Neither operation erases previous copies. The existing [replacement checks](backup-restore.md#policies-and-boundaries) also apply to app restores.

The app starts with an empty environment and private pipes. The macOS sandbox permits its runtime, executable and disposable object directory. It denies network access and direct access to source, recovery, built-in targets and credentials. Before accepting requests the app tries to open generated private notes, a credential, both folders' sample files and both targets, and tries to listen on loopback. Startup requires permission denials.

The [protocol](../../server/backup/internal/vault/protocol.go) carries one newline-delimited JSON request and reply at a time, with a 90 KiB frame limit, a 64 KiB object limit and a two-second deadline per exchange. Only a read returns bytes. No account, password, key, session, share name or source path is sent.

| Operation | Input | Result |
| --- | --- | --- |
| `ping` | None | Acknowledge readiness |
| `begin` | Object ID and first half | Write and close an exclusive partial file |
| `finish` | Same ID and remaining bytes | Append, close and rename the partial file |
| `get` | Object ID | Return the sealed object |
| `remove` | Object ID | Remove an old object after a verified capture |

RunMyBox captures only Reports and seals it using AES-256-GCM with a fresh random nonce. The object ID is the SHA-256 of those sealed bytes. After a successful finish, RunMyBox reads back the object and checks its ID, authentication, archive scope and metadata before publishing the ID and applying retention. Recovery repeats these checks. Supplying an unpublished ID cannot select an unfinished upload.

A failed cleanup has its own warning and retries after the next verified upload. A blocked or broken channel stops the app. **Test partial upload** pauses the same transfer after the first acknowledgement so the reviewer can stop it or withdraw access between writes.

## Proof of Done

On 26 December 2026 on an Apple silicon Mac, Safari 27.2 showed the launcher's build digest. Cancelling left access off. Stopping and withdrawing during separate transfers each left a 177-byte partial file. After the first restart there was one selectable 355-byte object. With the source disconnected, Reports restored with mode 0750 and both files with mode 0640 and their original modification times. The source retained revision 2. The restored revision 1 hashes began with `12ac86947edf` for the brief and `0426af135e20` for the CSV. A succeeded while the app was stopped. B reached two copies after withdrawal. German controls fit a 735 px window. The launcher discarded the generated trees.

[Process tests](../../server/backup/vault_darwin_test.go) checked denied reads and networking, build substitution, stale and cancelled consent, scheduled backups, scope, damaged readback, crash, timeout, cleanup failure and retry. A stopped process timed out while B still completed. [Protocol tests](../../server/backup/sampleapp/main_test.go) rejected paths, unknown operations, oversized messages and reads of partial objects. [HTTP tests](../../server/backups_test.go) rejected non-administrators, invalid request tokens and extra fields. [Panel tests](../../ui/src/apps/settings/modules/backups/Panel.test.tsx) covered both languages, consent, interruption and distinct failure messages.

The launcher, build and Mac account are trusted. The sandbox depends on macOS system facilities and has no unrestricted fallback. This exercise cannot establish production isolation for third-party code, durable key or index recovery, physical independence or remote service behavior. Those remain open under [Q-17 and A-08](../open-questions.md#storage-and-recovery).
