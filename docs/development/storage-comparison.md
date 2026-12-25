# Mixed-drive storage comparison

[Issue #39](https://github.com/Florian-Cullmann/runmybox/issues/39) · [DISK-01 to DISK-04 and BACKUP-01 to BACKUP-03](../requirements.md#storage-and-recovery) · [Q-14 to Q-18, A-07 and A-08](../open-questions.md#storage-and-recovery) · [REVIEW-04](workflow.md#technical-recommendations)

**The storage architecture remains open.** Both designs recovered every locally acknowledged file after one member failed during writes. Btrfs avoided moving existing file blocks during growth but failed to replace B at two fill levels. MD completed each rebuild but redistributed the entire starting payload. Neither demonstrated standby or production service recovery.

For the first [guided expansion on disposable drives](storage-expansion.md), the owner selected Linux MD RAID5 with ext4. This trial leaves the final choice open.

## Owner decisions

| Decision · 25 December 2026 | Acceptance and remaining evidence |
| --- | --- |
| Expansion · Q-14 | Maximize protected usable capacity without a fixed minimum percentage. Add one unequal drive without moving files off the server. Move as little existing data as possible. Later, allow placement on as few drives as protection permits so unused drives can stay in standby. The trade-off between additional capacity and redistribution, and limits on workspace, load and time, remain open. |
| Expert mode · Q-18 | Show reserve, health and progress. Define how to measure reserve and which indicators should inform a decision to expand or replace a drive. |
| Single-drive loss · Q-15 | Lose **zero acknowledged writes**. Define durable acknowledgement for each file, SMB and app path, then verify every acknowledged operation after a failure under load. |
| Outage · Q-15 | Restore service within **48 hours from availability of the replacement drive**. Record any time spent waiting for the drive separately. Measure first readable data, restored protection and usable services separately at supported sizes and loads. |
| Overwrite · Q-16 | Restore one file or folder. Defaults are hourly versions for 48 hours, then daily versions for 30 days, adjustable per folder. Exercise both retention boundaries and conflicting restores. [Local snapshots can share blocks with the original](https://btrfs.readthedocs.io/en/latest/Subvolumes.html). |
| Independent restore · Q-17 | Each operator chooses whether to back up, the destination, schedule and retention. Show whether a copy survives loss of **all** server storage. Restore files, folders, settings and consistently captured app data separately. The version defaults do not impose a backup schedule. |

For a future [restore test](plan.md#m9-first-home-server-deployment), withhold the original server storage, including indexes, credentials and keys held only there. Recover on a clean system. Compare contents, permissions, timestamps and settings with known state. A separate path on the same pool fails the independence test. A remote destination with an unavailable key cannot establish recoverability either. Record unverified independence explicitly.

For each app, identify compatible software, configuration, volumes and consistency requirements. Restore an application-supported export or coordinated recovery point, start the app and check committed records and new writes. For example, [PostgreSQL documents](https://www.postgresql.org/docs/current/backup-file.html) why a running database cannot be validated by copying individual files. Neither version retention nor independent restore was exercised here.

**Additional expert controls · Q-18, proposal only.** Show verified membership and allocation per drive. Consider validated load limits and maintenance windows. Keep protection checks and [confirmation for consequential changes](../requirements.md#access-and-sharing) in every mode.

## Candidates and trade-offs

- **Btrfs RAID1** keeps [two copies per block group](https://btrfs.readthedocs.io/en/latest/mkfs.btrfs.html) on different drives. The test mirrors data, metadata and system blocks. [Device addition](https://btrfs.readthedocs.io/en/latest/btrfs-device.html) leaves existing data in place. Space on the new drive needs a matching extent elsewhere. A separate [balance](https://btrfs.readthedocs.io/en/latest/btrfs-balance.html) can move data and needs workspace. A [degraded mount](https://btrfs.readthedocs.io/en/latest/btrfs-man5.html) and [device replacement](https://btrfs.readthedocs.io/en/latest/btrfs-replace.html) test different outcomes.
- **Linux MD RAID5 with ext4** stripes data and distributes parity. The [smallest member limits component size](https://manpages.debian.org/trixie/mdadm/mdadm.8.en.html). Changing the width rewrites the array, followed by [ext4 expansion](https://manpages.debian.org/trixie/e2fsprogs/resize2fs.8.en.html). [Dirty, degraded arrays](https://docs.kernel.org/admin-guide/md.html) and the [parity write hole](https://docs.kernel.org/driver-api/md/raid5-cache.html) need separate work before any safety claim.
- **Excluded as sole protection.** An unreplicated pool loses data with a member. [SnapRAID](https://www.snapraid.it/manual) can lose changes since the last sync on a failed member. Neither meets DISK-04. Older versions and optional independent backups cannot substitute for protecting acknowledged writes.

### Standby and separate groups

A [first-eligible placement policy](https://manpages.debian.org/trixie/mergerfs/mergerfs.1.en.html) over separate protected filesystems could confine new file data and metadata to one group. Within an [MD mirror](https://manpages.debian.org/trixie/mdadm/md.4.en.html), both members must receive writes. A new protected pair needs two independent drives. One addition could unlock capacity if another drive already had suitable unpaired space. Using shared members would couple wake-ups across groups. Otherwise a single spare adds no protected payload, and extending the existing parity group entails redistribution. This alternative was not built or tested.

Placement alone cannot establish standby. Btrfs [superblock updates](https://github.com/torvalds/linux/blob/v6.12/fs/btrfs/disk-io.c#L3748-L3820) can touch members without new file blocks. A [filesystem scrub](https://btrfs.readthedocs.io/en/latest/btrfs-scrub.html), directory scans, monitoring, spare checks or rebuilds can wake drives. Test physical power states, idle intervals and wake latency with these workloads before claiming an energy benefit.

## Measurements

**Setup · 25 December 2026.** Fresh Debian 13.8 ARM64 guests, kernel 6.12.118+deb13-cloud-arm64, two vCPUs, 4 GiB RAM, btrfs-progs 6.14, mdadm 4.4 and e2fsprogs 1.47.2. All sizes below are MiB unless marked otherwise. Three members A/B/C of 512/640/1,280 grew by D of 896, from 2,432 to 3,328 raw. A separate blank 1,280 replacement was ready before loss and contributed no capacity.

### Growth

The starting set was 96 deterministic 8 MiB files plus a one-byte probe. The SHA-256 manifest matched before and after growth. Neither design needed external scratch space or an off-array copy.

| Metric at 768 MiB of files | Btrfs RAID1, add only | MD RAID5, reshape and resize ext4 |
| --- | ---: | ---: |
| Ideal protected ceiling before → after, excluding overhead | 1,152 → 1,664 | 1,024 → 1,536 |
| Reported available before → after | 252.44 → 381.44 | 203.18 → 705.66 |
| Files plus reported available before → after | 1,020.44 → 1,149.44 | 971.18 → 1,473.66 |
| Lowest sampled available during growth | 252.44 | 203.18 |
| Original payload observed at changed positions | None | All 768 |
| Growth time in the 1,024 MiB run | 0.016 s | 2.645 s |
| Successful probes / largest gap in that run | 2 / 8.9 ms | 214 / 81.7 ms |
| Member writes during growth, A/B/C/D | 0.02 / 0.17 / 0.17 / 4.02 | 513.70 / 512.96 / 513.76 / 512.73 |

The mirror ceiling is the smaller of half the raw bytes and the sum outside the largest device. For parity use the smallest member times the number of data chunks per stripe. These ceilings ignore metadata, rounding and existing allocation. [Available bytes](https://manpages.debian.org/trixie/manpages-dev/statvfs.3.en.html) use `f_bavail × f_frsize`. Btrfs changed its estimate as it allocated chunks. The written and verified payload is a lower bound, and the sum with reported free space is an estimate. Neither is a safe fill limit.

**Implication for Q-14.** Adding D increased reported available space by 129 MiB with Btrfs and 502.48 MiB with MD. Preserving existing block positions and gaining the most immediately available space favored different designs in this layout.

**Temporary space.** Btrfs [allocated block groups](https://btrfs.readthedocs.io/en/latest/btrfs-man5.html) totalled 2,036.25 MiB physically at first sample, peak and end. MD moved the [data offset](https://github.com/md-raid-utilities/mdadm/blob/mdadm-4.4/Grow.c#L2418-L2436) from 1,024 to 832 KiB on each member, using 192 KiB per disk from the existing front gap. That shift is distinct from additional operator-provided storage. Neither sampled free-space series dipped below its starting value. Short-lived allocations may escape sampling. Different MD layouts can require separate reshape storage.

**Method.** Growth starts with the new member already attached. It includes membership checks, filesystem expansion where needed and sync. A concurrent loop reads, rewrites and flushes one byte, waiting 5 ms between probes. Gaps include scheduling, start and end. [Member writes](https://docs.kernel.org/block/stat.html) count 512-byte sectors including parity, metadata and probes. Compare the first 16 bytes of every aligned 4 KiB payload block at each member offset in the backing files before and after growth. Stale copies or parity can produce extra matches. This measures location changes independently of full-file SHA-256 checks.

Both pools stayed mounted and every probe completed. Two successful probes during addition cannot rule out a short pause. In a separate exploratory run with C reduced to 768 MiB, adding D raised the Btrfs estimate by only 1 MiB. An attempt at a full balance on that geometry failed with a read-only filesystem error. The repeatable tests below use addition without balancing.

### Placement and reserve

The following pairs show **1,024 / 1,152 MiB** of files immediately before loss. Btrfs reports physical allocation by device and free file space across the pool. Unallocated device bytes have yet to be assigned to block groups. They cannot be treated as free file space on that drive.

| Member | Data block groups | Metadata + system groups | Unallocated | Matches for the final 64 MiB file |
| --- | ---: | ---: | ---: | ---: |
| A | 511 / 511 | 0 / 0 | 1 / 1 | 0 / 0 |
| B | 377.5625 / 509.4375 | 129.5625 / 129.5625 | 132.875 / 1 | 0 / 32 |
| C | 1,149.4375 / 1,149.4375 | 129.5625 / 129.5625 | 1 / 1 | 64 / 32 |
| D | 260.875 / 392.75 | 0 / 0 | 635.125 / 503.25 | 64 / 64 |

B and C each held 121.5625 MiB of metadata groups and 8 MiB of system groups. The pool reported 257.3125 / 129.3125 MiB available. With the smaller payload, B received 3.375 MiB of writes after expansion even though none of the new payload markers appeared there. Keeping file contents off a drive did not keep it idle.

MD used 511 MiB of each member. This left 1 / 129 / 769 / 385 MiB outside the components on A/B/C/D respectively, including offsets and padding. ext4 reported 449.66 / 321.66 MiB available across the pool. Each member carried array metadata and about 16 MiB of the last file. File blocks, [ext4 metadata and its journal](https://docs.kernel.org/filesystems/ext4/journal.html) share the same array. Each stripe update also writes [distributed parity](https://manpages.debian.org/trixie/mdadm/md.4.en.html). No member remained untouched.

### Single-drive loss

#### Offline removal

Write additional 8 MiB files and finish with one 64 MiB file flushed in 8 MiB increments. Acknowledgement here means [fsync on the file and containing directory](https://manpages.debian.org/trixie/manpages-dev/fsync.2.en.html). Confirm the last file has blocks on the selected member. At least two seconds after acknowledgement, start the outage clock, unmount cleanly, stop MD or forget the Btrfs devices, detach the selected member and mount the remaining three. Verify the entire manifest. Replace the missing member, check membership, profiles or MD synchronization, unmount, reassemble, remount, verify again and test a fresh write.

| Design | Payload | Lost | Seconds from acknowledgement to detach | All files readable | Rebuild complete | Verified after remount |
| --- | ---: | --- | ---: | ---: | ---: | ---: |
| Btrfs | 1,024 | C | 2.056 | 0.524 s | 1.223 s | 1.731 s |
| MD | 1,024 | C | 2.192 | 0.827 s | 3.696 s | 4.477 s |
| Btrfs | 1,152 | C | 2.034 | 0.577 s | 1.434 s | 2.029 s |
| MD | 1,152 | C | 2.192 | 0.876 s | 3.734 s | 4.609 s |
| Btrfs | 1,144 | B | 2.044 | 0.537 s | Failed at 0.569 s | Unverified |
| MD | 1,144 | B | 2.195 | 0.910 s | 3.882 s | 4.725 s |
| Btrfs | 1,152 | B | 2.058 | 0.586 s | Failed at 0.621 s | Unverified |
| MD | 1,152 | B | 2.197 | 0.932 s | 3.859 s | 4.671 s |

The last three columns give cumulative times from taking the pool offline with the replacement available. All eight degraded reads matched the complete manifest, including the last file. Observed loss was zero bytes. Rebuild completion means that the replacement operation finished with all four members present, RAID1 profiles intact or MD synchronized and idle. The last column also requires a fresh mount, matching hashes and a successful write and read.

**Failed replacement.** Losing B at 1,152 MiB left 129.3125 MiB reported available on Btrfs. Removing one 8 MiB file from the workload raised this to 137.3125 MiB. B still held markers for 24 MiB of the last file, down from 32 MiB. In both layouts only D had more than 1 MiB unallocated among the survivors. The blank 1,280 MiB target was twice B’s size and met the [replacement size requirement](https://btrfs.readthedocs.io/en/latest/btrfs-replace.html). Starting replacement of missing device ID 2 failed at `DEV_REPLACE_START` with `ENOSPC` at both fill levels. A second read of all 138 or 137 files still matched. The tests stopped without restored protection or proof of a restart.

The 1,144 MiB case reproduced the same error in two fresh guests. The table shows the second run. Losing C at 1,152 MiB had succeeded with the same reported availability as losing B. Free file space alone cannot establish a replacement reserve for expert mode. The cause and a safe reserve remain open.

#### Live member fault

Start with the 1,024 MiB workload, then create 16 more files of 1 MiB each. One writer records each acknowledgement in memory after file and directory `fsync`. While it runs, switch only C from a linear mapping of its generated disk to a full-device error target. [Device mapper](https://manpages.debian.org/trixie/dmsetup/dmsetup.8.en.html) waits for mapped I/O to finish and rejects subsequent I/O. The test requests no filesystem freeze or sync for the switch. It keeps C failed through unmount, removes the mapping, detaches C and repeats the survivor and replacement checks.

In each design, one file was acknowledged before the switch command started, two file operations overlapped the command and 13 began after it returned. The exact kernel switch time within the command is unknown. All 16 writes were acknowledged. **Zero files were missing or changed** across all 138 files on the three survivors and again after the rebuilt pool was remounted.

| Design | Last prior acknowledgement to command | Command duration | Last prior file’s 4 KiB markers on C | All files readable | Rebuild complete | Verified after remount |
| --- | ---: | ---: | ---: | ---: | ---: | ---: |
| Btrfs | 1.62 ms | 18.40 ms | 256 / 256 | 0.610 s | 1.437 s | 1.932 s |
| MD | 2.33 ms | 17.67 ms | 64 / 256 | 0.945 s | 3.766 s | 4.619 s |

The last three columns start at command invocation and include the remaining writes. Btrfs recorded 116 [write errors](https://btrfs.readthedocs.io/en/latest/btrfs-device.html) on C. [MD](https://docs.kernel.org/admin-guide/md.html) marked C faulty and reported one degraded member. The marker count comes from inspecting C’s backing file **after** recovery. Only surviving members and the blank drive participated in recovery. A preliminary run without this final marker check also recovered the same manifest.

### Fixture checksums

The [test](../../scripts/guest/storage.py) generates bytes from the filename. Each manifest hashes lines sorted by filename in the form `<SHA-256>  <filename>` with a final newline. The probe is included. Times and device numbers are excluded.

| SHA-256 input | Digest |
| --- | --- |
| 97 files before and after growth | `cad0c6a55dcbc3ff23e07b3e94c2cc4eefc0e2b51144e7140947a75c7c25de94` |
| 122 files at 1,024 MiB | `1fcf60cbbb214944f27ffd0ff292470d5fbda79f850bdd825bf61ddd031ec268` |
| 138 files at 1,040 MiB after the live fault | `afba56a60650079c8de2c2bcb653631e75a27685da55e218819da630d36f6961` |
| 137 files at 1,144 MiB | `d4149587c070ef2981bae05c70f756c719c6c5ddf16e86eda5d6accf0a845cec` |
| 138 files at 1,152 MiB | `a23c010e8152db86dc654da5f24cee9b62ffee03f1a4919a94a23c01fef0648c` |
| Last 64 MiB file alone | `430acb01e9c3272b47684281a46302caea6c480c1680042ea5cebde5261e0433` |

### Limits

The live fault covers a short sequence of local file creations and a controlled unmount after the fault. All members share one guest disk. Power loss, abrupt interruption of mapped I/O, latent corruption, an interrupted reshape, a guest reboot and a second failure remain untested. Verify durable acknowledgements for overwrites, renames, SMB and app transactions under sustained load. Time service recovery separately from these local checks. **These data cannot establish the 48-hour target or an operating reserve for production hardware.**

## How to test

1. Use the [disposable guest prerequisites](debian-guest.md#start-and-stop), at least 24 GiB free on the Mac and network access to Debian for setup. Reserve one review at a time. Record `git rev-parse HEAD`. From the repository root run `bash scripts/guest/storage.sh`.
2. After `Storage guest discarded.`, run `bash scripts/guest/storage.sh --larger` for the second payload in a fresh guest. Both runs remove C. Expect `Both comparisons passed` and the [matching hashes](#fixture-checksums).
3. Run `bash scripts/guest/storage.sh --live-loss` in a fresh guest. Expect writes before, during and after the switch, a fault recorded by each design, the matching 1,040 MiB manifest twice per design, markers on C and `Both comparisons passed`. Counts and timings can vary.
4. Run `bash scripts/guest/storage.sh --larger-loss-b` and, after cleanup, `bash scripts/guest/storage.sh --loss-b-1144`. Both remove B offline. Expect a verified MD remount, Btrfs `DEV_REPLACE_START` reporting `No space left on device`, matching degraded reads before and after the error, **exit 1** and cleanup. An unrelated failure does not reproduce this finding. Record any different outcome.
5. For an interrupted launch follow the [review reservation checks](debian-guest.md#repeat-a-review). Never point these scripts at existing media. Share redacted results only.

The [launcher](../../scripts/guest/storage.sh) accepts only the five fixed cases. It reserves a new private Lima home, uses the [pinned image](../../scripts/guest/debian.yaml) and downloads Debian packages. After the [isolation checks](../../scripts/guest/isolate.sh), it extracts tools without starting services and runs in private network and mount namespaces. No host mounts, raw devices or forwarded service ports are used.

The [guest test](../../scripts/guest/storage.py) rejects unexpected guest identity, devices, mounts, routes and less than 12 GiB free. It preallocates exclusive files in private guest directories, at most 9 GiB total across both designs. It validates each [loop binding](https://manpages.debian.org/trixie/mount/losetup.8.en.html) against its backing file, inode, device number and size, checks membership and refuses an occupied target. The live test rejects existing mappings and verifies the device number, name and complete mapping table before and after switching C. Detachment occurs only after unmount. The launcher discards its guest on exit, including on failure.
