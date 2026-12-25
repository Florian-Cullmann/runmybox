# Add a drive in Settings

[Issue #40](https://github.com/Florian-Cullmann/runmybox/issues/40) · [DISK-01 to DISK-04](../requirements.md#storage-and-recovery) · [ACCESS-04](../requirements.md#access-and-sharing) · [OPS-01](../requirements.md#system-administration) · [Q-14, Q-18 and A-07](../open-questions.md#storage-and-recovery)

**Disposable drives only.** On 26 December 2026 the owner chose Linux MD RAID5 with ext4 for this first expansion test. The [comparison](storage-comparison.md) leaves the production storage design open. This test never attaches a host device. File Manager, SMB and persistent accounts do not use this test pool.

## How to test

Use the [Debian guest prerequisites](debian-guest.md#start-and-stop), Go 1.25 or newer, at least 24 GiB free on the Mac and an available loopback port 8443. Use generated data only. The launcher downloads Debian packages before isolating the guest, then extracts the tools without installing assembly hooks.

1. Run `npm run dev -- --server storage`. Match the HTTPS certificate fingerprint to the console before using the [Safari sign-in steps](local-sessions.md#how-to-test). Use the temporary **robin** account. Leave the terminal open.
2. Open **Start → Settings → Storage**. **Expert details** identifies the three members. The 511 MiB drive cannot be added. Select **Review** for the empty 896 MiB drive. Compare its masked ID and estimated capacity. **Add drive** should be disabled.
3. Select **Cancel**. Expect three members and the same free space. Review the same drive, check the box naming it and choose **Add drive**. Keep the guest running. After confirmation there is no undo. Check progress, the final capacity and the file and permission result. Refresh to see the same result.
4. Press Enter in the terminal to discard the guest. Separately run `npm run dev -- --server storage-check` for the HTTPS checks in a fresh guest. Expect the refusal, cancellation and expansion checks to pass and the guest to be discarded.

## What the numbers mean

- A, B and C have 512, 640 and 1,280 MiB. The [MD component](https://manpages.debian.org/trixie/mdadm/mdadm.8.en.html) is limited by the smallest member. D has 896 MiB. E cannot fit both the component and the initial data offset. This eligibility check applies only to the generated layout.
- **Usable** and **free** use the mounted filesystem's total and available blocks. The estimate scales usable capacity by 3/2 as RAID5 grows from two to three data components plus parity. Actual ext4 overhead changes during [online growth](https://manpages.debian.org/trixie/e2fsprogs/resize2fs.8.en.html).
- **Data offset** is the space before member data. **Unused space after components** totals the bytes after the component on all members. Neither establishes a safe rebuild reserve. The [previous measurement](storage-comparison.md#measurements) found redistribution of all 768 MiB. The expansion keeps those files on the array throughout.
- [MD status](https://docs.kernel.org/admin-guide/md.html) supplies the degraded count, synchronization action and completed sectors. The percentage applies only to redistribution. Other stages report their name. Capacity is updated after filesystem growth and verification.

## Authorization and limits

The [Go service](../../server/storage.go) runs without administrative privileges. It checks the session, CSRF token and administrator role before each request. Only the storage launcher passes a private socket to the [helper](../../scripts/guest/storage_worker.py), which operates in private network and mount namespaces. It accepts only the fixture administrator and IDs generated for this guest. It never accepts a device path, shell command or capacity from the browser.

A review expires after two minutes. It binds one expansion to the session, administrator, policy revision and target. Cancellation consumes the review without changing the pool. Confirmation requires explicit consent and rechecks the filesystem identity, membership, geometry, health, write counters, loop bindings and absence of signatures on the candidate. A stale review or changed device stops the operation. Only one expansion can start. Refresh after an uncertain response. A failed expansion leaves the guest for inspection and blocks another attempt.

The helper checks the set of 96 generated files, SHA-256 contents, owners, groups and modes. Linux permission probes cover an owner, group member, outsider and the desktop service. These are local permission checks. LAN access is tracked in [#107](https://github.com/Florian-Cullmann/runmybox/issues/107). Power interruption, a failure during reshape, production durability and the 48-hour service restoration target remain unverified. Keep real server data disconnected.

## Proof of Done

On 26 December 2026 the automated review ran on Debian 13.8 ARM64, kernel 6.12.118, with two virtual CPUs and 4 GiB RAM. It denied the member, insufficient workspace, cancelled and reused approvals, changed policy and substituted target. After the filesystem flush, MD took another 380 ms to reach `clean`, writing 512 bytes per member. The review takes its baseline after that transition. All five write counters were unchanged after keeping the review open for five seconds and cancelling it. The API reported adding, redistributing and checking. Resizing completed between samples.

| Measured in MiB | Before | Estimated after | After |
| --- | ---: | ---: | ---: |
| Filesystem total | 987.45 | 1,481.17 | 1,489.93 |
| Available | 203.18 | — | 705.66 |
| Data offset per drive | 1 | — | 0.8125 |

The 511 MiB component remained constant. The gain was **502.48 MiB**. The filesystem total includes blocks outside the file payload and available space, unlike the sum of those two figures in the [comparison](storage-comparison.md#growth). Adding D through the final checks took **3.419 seconds**. This measures a small virtual array.

All 96 files matched before and after. The independently calculated SHA-256 manifest was `ac200a552356ee49689679a6992a939a36dccebd3964a1fffe761c16027a9d19`. Robin retained read and write access to both probes. Morgan could read only the group file. Alex and the desktop service could access neither.

A separate Safari 27.2 run on `9759491` matched the console certificate before sign-in. It showed [eligible and undersized drives](../images/storage-drives.webp), required the [target-specific confirmation](../images/storage-confirm.webp) and allowed cancellation. After a second review it showed [progress](../images/storage-progress.webp) and [four verified members](../images/storage-expert.webp). The helper measured 3.253 seconds. Reloading the browser preserved the result. Both guests were discarded.

For the host checks run `go test ./server -run TestStorage`, `python3 -B -m unittest discover -s scripts/guest -p 'test_storage_worker.py'` with Python 3.11 or newer, and `npm test -- apps/settings`. The host checks include simulated expiry during inspection, reduced protection and a changed candidate signature.
