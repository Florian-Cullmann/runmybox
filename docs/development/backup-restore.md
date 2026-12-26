# File versions and backup recovery

[Issue #41](https://github.com/Florian-Cullmann/runmybox/issues/41) · [BACKUP-01 to BACKUP-03](../requirements.md#storage-and-recovery) · [OPS-01](../requirements.md#system-administration) · [Q-16, Q-17 and A-08](../open-questions.md#storage-and-recovery)

**Review scope agreed on 26 December 2026.** Use two separately detachable test destinations. Keep automatic backups off until the operator enables them. Restore a file, a folder, settings and a consistent sample app checkpoint separately. Require confirmation before replacing existing data.

**Both test destinations share the Mac’s storage. Losing that storage can destroy both copies.** This review checks recovery using only one destination. It cannot prove physical independence. The [storage expansion review](storage-expansion.md) is the prerequisite for #41. This test runs separately from that pool, persistent accounts, File Manager, SMB and installed apps.

The Mac launcher also lists [Sample Vault](backup-app.md), an optional app destination for Reports. Leave its access off for the two built-in destinations below.

## How to test

Use an ordinary account on a Mac with Go 1.25 or newer, [the UI prerequisites](../../CONTRIBUTING.md#local-ui-quickstart) and loopback port 8741 free. The [launcher](../../scripts/backup-review.sh) builds the UI and a test executable. It only uses generated data in a new private temporary directory. It needs no guest, disk setup or external backup service.

1. Run `./scripts/backup-review.sh` from the repository root. Open [the local review](https://localhost:8741/) in Safari. Verify the SHA-256 certificate fingerprint against the terminal before continuing. Do not change system trust. Sign in as **robin** with the temporary password. Open **Start → Settings → Backups**.
2. In **File versions**, leave Reports unchanged. Set Surveys to every 2 hours, keep all for 24 hours, then daily for 7 days. Choose **Save**, then **Advance 1 h**. Expect [two Reports versions and one Surveys version](../images/backup-policies.webp).
3. Open **Destinations**. Both schedules start off. Choose **Back up now** for A. Enable **Automatic backups** for B, set the interval to 1 hour and keep the last 3. Save, disconnect A and advance 1 hour. Expect [A unavailable and one backup on B](../images/backup-targets.webp).
4. In **File versions**, choose **Overwrite samples** to write the next generated revision in both folders, settings and the ledger. Open the Reports versions. Select **Reports/brief.txt** and **Original location**. Choose **Restore**, then [cancel the replacement](../images/backup-confirm.webp). The sample still reads `Report revision 2`. Repeat the selection, check the box and choose **Replace**. Expect revision 1. The terminal prints the review directory. Inspect only the sample under `source/Reports/brief.txt` there.
5. In **Destinations**, choose **Withhold source**, then advance 1 hour. The scheduled capture should fail and leave B’s previous backup available. Open that backup and expand **Included items**. Restore **Reports/brief.txt**, **Surveys**, **settings.json** and **ledger.json** separately into **Recovery folder**. Use **Restore another item** between selections. Check the [verification results](../images/backup-recovery.webp) and the generated files under `recovered`. The unselected Reports CSV should be absent.
6. Press Enter in the terminal. The test service stops and discards all sample data, copies and sessions. Run `go test -count=1 -v ./server/backup`, `go test ./server -run TestBackupAuthorization` and `npm test -- apps/settings/modules/backups` for repeatable recovery, authorization and interaction checks.

## Policies and boundaries

- **Versions.** Start with one local capture per folder. By default capture hourly, keep all points younger than 48 hours and then keep the newest available point per UTC date for a further 30 days. At age 768 hours a point expires. For this trial the interval is 1–24 hours, the recent window is at least one interval and at most 72 hours, and daily retention is 1–60 days. Each folder has its own policy.
- **Destinations.** Each target can be backed up manually or every 1–168 hours. Keep the last 1–20 verified captures per target. Prune only after successfully writing and reading back a new point. Failed or missed captures never generate substitute history. Disconnecting renames the test directory out of reach. A missing target is never recreated during a backup.
- **Time.** The launcher checks for a new UTC hour every minute while running. **Advance 1 h** moves the review clock through the same scheduler without changing the Mac’s clock or session expiry. Changing a schedule starts a new interval. After missed intervals the scheduler captures the current state once. Review policies last until shutdown.
- **Scope.** Each built-in backup contains the two generated folders with two files each, theme and language settings, and a versioned ledger checkpoint with its unit, committed entries and total. The [sample writer](../../server/backup/sample.go) publishes a whole checkpoint under the same lock as capture. Restore checks its format and recomputes the total. No account data, keys, private files or running databases participate.
- **Integrity.** Each built-in destination supplies its own [archives and discovery data](../../server/backup/points.go). An unfinished write remains separate. Discovery and restore check the complete archive against its SHA-256 filename, allowed names, metadata and data formats. This detects accidental damage. It does not authenticate a destination controlled by an attacker.
- **Replacement.** The [desktop endpoint](../../server/backups.go) checks the authenticated administrator and request token. The browser selects fixed items and destinations. [Restore](../../server/backup/restore.go) stages and verifies the selection before publication. A conflicting restore requires a single-use two-minute confirmation bound to the session, actor, policy revision, point, selection, destination and current contents and metadata. Cancellation discards it. A changed target blocks replacement. Folder exchange also rejects unexpected children.

## Proof of Done

On 26 December 2026 the Go tests on an Apple silicon Mac moved only B into a fresh root, removed the original source and A and started recovery without the original review state. All four selections matched the original bytes, permission bits and modification times. The known file time was **2026-01-01 13:59:01 UTC**, the folder time **14:00:00 UTC**. The point was three review hours old. These single-run times cover selection, staging, publication and readback of tiny generated items. They do not predict service recovery time.

| Restored item | Mode | Matching SHA-256 prefix | Elapsed per selection |
| --- | --- | --- | --- |
| Reports/brief.txt | 0640 | `12ac86947edf` | 0.649 ms |
| Surveys with both files | 0750 | Directory | 0.940 ms |
| Surveys/notes.txt | 0600 | `7ba52531ef7d` | Included above |
| Surveys/depth.csv | 0600 | `b76e3819bd06` | Included above |
| settings.json | 0600 | `cfa7f090315f` | 0.362 ms |
| ledger.json | 0600 | `68c599b97c95` | 0.368 ms |

The app reopened entries 12 and 1, committed 3 and reopened with total 16. The tests covered both retention boundaries, a folder override, missed intervals, independent opt-out, both disconnections, missing storage, stale and cancelled replacements, unlisted children, links, damaged archives and a correctly checksummed but inconsistent ledger.

Safari 27.2 completed the steps above. A separate filesystem comparison against B verified all six selected entries, including the folder. After an interrupted write and a damaged sample were added to B, [only the verified point remained selectable](../images/backup-excluded.webp). Damaging that point after selection caused a restore error. Refresh showed no valid points. Switching to German translated the failure and excluded counts. The destination controls fit a 735 px Safari window. The launcher removed each review directory on exit.

Unverified areas include independent hardware, production credential and key management, hostile writers, power loss, ownership and ACL migration, production scheduling and real app recovery. Physical recovery and storage faults need the [separate recovery tests](plan.md#m9-first-home-server-deployment).
