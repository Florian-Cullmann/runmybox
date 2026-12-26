# App upgrades and recovery

[Issue #37](https://github.com/Florian-Cullmann/runmybox/issues/37) · [CTR-04, APP-05, APP-06](../requirements.md#applications-and-virtualization) · [CORE-05](../requirements.md#project-principles-and-operating-context) · [Q-23 and A-11](../open-questions.md#applications-and-virtualization)

This separate [App Store](store-installation.md) review preinstalls one generated **Journal** in an isolated Debian guest. The app keeps its records and interval setting in one file. Each decision starts from a verified version. Opening the store or refreshing the view never applies an update.

## How to test

Use the [guest prerequisites](debian-guest.md#start-and-stop), Go 1.25 or newer and Safari. Run one guest at a time. The launcher fetches Debian packages before isolating the guest. The tests need no host Docker, registry, physical disks or personal files.

1. Run `npm run dev -- --server versions-check`. Expect HTTP 200 probes, comparisons of every generated record and the setting, denial of an unsafe rollback, a confirmed recovery and **Guest discarded**.
2. With port 8443 free, run `npm run dev -- --server versions`. Follow the [certificate check](local-sessions.md#how-to-test) at [the local desktop](https://127.0.0.1:8443/). Sign in as **robin** with this run's credentials. Open **App Store**. Expect two records and a five-second interval. **morgan** cannot see the installation or start a review.
3. Choose **Review change** for r3. Check both versions, package and image digests, and the change to read-only access. Cancel once. Review again and choose **Allow read access and upgrade**. Use **Review rollback → Roll back** to return to r1 without the grant.
4. Upgrade to r2. Type `write` in the launcher to add a generated record and change the interval. Refresh and roll back. Expect three records and six seconds. Try r4. After the failed start, expect the same r1 data. Use `check` in the launcher to inspect the live image, mounts, HTTP response and disk contents.
5. Upgrade to r5. Type `write`, refresh and choose **Review recovery**. Compare four records and seven seconds with the dated restore point. Cancel and check that all four records remain. Review again, acknowledge the effect on later writes and choose **Restore records and settings**. Expect r1 with three records and six seconds. Press Enter on an empty launcher line to discard the guest.

### Version and compatibility matrix

| From 1.0 r1 to | Effective change | Return to 1.0 r1 |
| --- | --- | --- |
| 1.1 r2 | New image, same private records and settings, no folder access | Direct rollback keeps current contents, including later writes. |
| 1.0 r3 | Same version label, new revision and image. Read-only `field-notes` at `/data/field-notes` requires administrator approval. | Direct rollback removes the mount. **Withdraw access** instead stops the reader while preserving the volume, even without the catalog. |
| 1.2 r4 | The process exits during startup after reading format 1. | Restart r1 only after verified removal and a match with the exact contents before the attempt. |
| 2.0 r5 | Numbered entries and milliseconds replace strings and seconds. No new folder access. | Direct rollback is blocked. Only a separate, confirmed switch to the checked restore point can reactivate r1. |

### What is protected

- The [version adapter](../../server/store/versions.go) reuses the authenticated store endpoint and the [isolated helper](../../server/containers/helper/versions_linux.go). The helper verifies the signed source, exact revision pair, Linux ARM64 image, access, recovery procedure and current revocations. A single-use approval binds the session, actor, policy, directory, source and target digests, action and current contents for at most two minutes. A changed grant or intervening write requires a new review.
- The [transition](../../server/store/transition.go) stops the sole writer and checks the contents again. Before r5 can start, r1 must run on a separate working copy, return the expected health response and leave the copy byte-identical. The original stays offline. A missing copy, unknown migration or failed drill blocks migration. A failed start never triggers an automatic data replacement.
- The previous signed package, configuration and pinned image stay available in the guest. A successful return requires the matching Docker image, the app's HTTP health response and an independent file comparison. An uncertain removal blocks further changes. Retry a pending withdrawal to remove a possible reader.

### Guest paths and lifetime

All paths below are inside the disposable **lima-review** guest. Only one private directory is mounted at `/state` at a time. The desktop has no Docker access or direct access to either directory.

| Guest path | Purpose |
| --- | --- |
| `/srv/container-data/journal/slot-0/journal.json` | Original records and configuration. This stopped, verified file becomes the pre-migration restore point. It becomes active again only on confirmation after a successful migration. |
| `/srv/container-data/journal/slot-1/journal.json` | Working copy for the first recovery test and migration. Later writes remain here even after recovery. Further attempts use a new numbered slot and never reuse an old one. |
| `/run/runmybox/versions/release-1` through `release-5` and `/run/runmybox/versions/images` | Read-only signed release caches and content-addressed image bytes, separate from the app. |

Discarding the guest removes every slot, image and test key. The helper keeps the active installation and approvals in memory. The interruption test covers an app process exiting during activation. Host power loss, helper restart, long-term backups, other apps and other architectures remain unverified. See the [package recovery policy](package-trust.md#upgrades-and-recovery).

## Proof of Done

The implementation at `eefcfea` on `57ce028` ran on Debian 13 ARM64 with Docker 26.1.5. Starting workspace SHA-256 was `f7840817a320b675a6ff1d9fd0a934bbe3b974f9b5e758726b9270545f79ee9e`. The [guest checks](../../scripts/guest/versions.py) compared independent HTTP 200 responses with the running image, actual mounts, every generated record and the interval on disk.

| Observation | Records, interval | Journal SHA-256 |
| --- | --- | --- |
| Initial r1, cancelled grant, approved r3, returned r1 and new r2 | 2, 5 s | `915502b73265f3ae01c01955bd56a6869958c749c97589d04891163430a26645` |
| Write on r2, rollback, r4 exit 42 and verified r1 restart | 3, 6 s | `7ed834777990d5ea89c357e792afb876fa628c3f60a5107e0350792c85512611` |
| Migrated r5 | 3, 6000 ms | `0528c31d81401b5ff42e9a37a72ae1595f00d5c9ce8428cda5326641bd17b176` |
| Later write on r5, rejected stale confirmation and cancellation | 4, 7000 ms | `800bec9778b3e01df6dd4727cd7d39ab5a9eb682456a4ddfe61b64606e9137e6` |
| Confirmed recovery to r1, then r3 and withdrawal | 3, 6 s | `7ed834777990d5ea89c357e792afb876fa628c3f60a5107e0350792c85512611` |

The previous image accepted the format 1 bytes and rejected format 2 with exit 22 in a separate read-only container fed through stdin. Direct rollback and replayed recovery were rejected. After recovery the inactive file still matched the four-record result. Withdrawal removed the reader and left the three-record file intact.

In Safari 27.2 the administrator cancelled the [German read-access prompt](../images/versions-grant-de.webp), then granted access and returned to r1. The [narrow comparison](../images/versions-narrow-full.webp) fit at 565 CSS pixels. Expanding both digest sections introduced no horizontal scrolling. The [interrupted start](../images/versions-interrupted.webp) left three records and a six-second interval active. After the [migration warning](../images/versions-migration.webp) and another generated write, [recovery](../images/versions-recovery.webp) showed the two data sets and disabled the action until acknowledgement. Cancelling preserved the later write. On confirmation, the [restored service](../images/versions-restored.webp) returned HTTP 200 and the original three-record hash. Both disposable guests were discarded, including both journal files. The temporary Safari session used the launcher certificate after a separate fingerprint check.

Run `go test -race ./catalog ./server/containers ./server/store/...` and `npm test -- apps/store i18n` for focused checks. The [adapter tests](../../server/store/versions_test.go) also cover unavailable space, a failed recovery drill, changed settings, image tampering, revocation, an uncertain stop and withdrawal with a missing catalog.
