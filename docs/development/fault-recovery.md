# Fault and recovery tests

[Issue #43](https://github.com/Florian-Cullmann/runmybox/issues/43) · [DISK-04, BACKUP-01 and BACKUP-03](../requirements.md#storage-and-recovery) · [TEST-04 and CORE-05](../requirements.md) · [Q-15, A-07 and A-08](../open-questions.md#storage-and-recovery)

A single virtual member failed during local writes. Every acknowledged file survived on the original array and in a separate run after near-full expansion. A full destination stopped a move without changing either share. After an overwrite, local versions and a separate backup both restored the selected data.

These checks use the [first MD RAID5 and ext4 trial](storage-expansion.md), [File Manager transfers](smb.md#file-transfers) and [generated backup review](backup-restore.md). The storage architecture remains open. **All test media share the same physical host.** The measurements cannot establish production service recovery or physical backup independence.

## How to test

Use an Apple silicon Mac with Lima 2.3+, Go 1.25+ and at least 24 GiB free. The first boot needs the [pinned Debian image](../../scripts/guest/debian.yaml). The two array tests also download Debian packages. The other cases cross-compile Linux tests offline using the Go module cache. Reserve the [single guest slot](debian-guest.md#repeat-a-review) and run from the repository root.

```sh
bash scripts/guest/fault-recovery.sh before &&
bash scripts/guest/fault-recovery.sh expanded &&
bash scripts/guest/fault-recovery.sh full &&
bash scripts/guest/fault-recovery.sh versions &&
bash scripts/guest/fault-recovery.sh backup
```

Each command runs **one** trial on a fresh disk. Expect the commit, isolation checks, the results below, `<trial> fault checks passed` and `Fault guest discarded.` before the next start. Run an individual case with its name, for example `bash scripts/guest/fault-recovery.sh full`. Stop on an error, report the failed step and follow the guest guide for interrupted cleanup. Compare hashes and invariants across runs. Exact timing and probe counts vary.

For the rejection checks alone, run `python3 -B -m unittest discover -s scripts/guest -p 'test_fault_recovery.py'` with Python 3.11+. They need no guest privileges or block devices.

### Isolation and bounds

The [launcher](../../scripts/guest/fault-recovery.sh) accepts five fixed cases and refuses an occupied review slot. The 24 GiB host guard covers the 16 GiB guest, image cache and headroom. It [disables networking](../../scripts/guest/isolate.sh) after setup. The [controller](../../scripts/guest/fault_recovery.py) requires private mount and network namespaces and [verifies the guest](../../scripts/guest/storage.py), including its only writable disk, read-only boot ISO, absence of host shares and at least 12 GiB free.

Each device starts as an exclusive, preallocated guest file. The controller checks its identity, loop binding, size and mount before use. The largest array trial uses 4,608 MiB including the blank replacement. Move and restore tests use at most four 32 MiB ext4 images and run the Go tests under an unprivileged numeric identity. Only the small move destination gets a filler file. No caller supplies a disk, path or size. Success requires all loops, the array and mappings to be gone. The launcher discards the guest on exit, including on failure.

## Proof of Done

Measured on 26 December 2026 on base `e0d1b1f` with this change, Lima 2.3.1, Debian 13.8 ARM64, kernel 6.12.118+deb13-cloud-arm64, two vCPUs and 4 GiB RAM. Each row used a fresh guest. The full-destination case passed twice. All six guests were discarded.

| Fault | Measured result | Objective |
| --- | --- | --- |
| One member lost before expansion | 0 of 132 files lost or changed, longest probe gap 285 ms, verified in 4.296 s | Zero acknowledged loss and local checks within 48 h |
| One member lost after expansion | 0 of 132 files lost or changed, longest gap 351 ms, verified in 4.199 s | Same local checks passed |
| Full destination during move | Second staged copy failed with `ENOSPC`, API returned 507 | Both shares unchanged |
| Overwrite with local versions | Restored one file and one folder, 4 entries matched | Unselected sibling stayed at revision 2 |
| Overwrite followed by loss of source and A | Restored file, folder, settings and app checkpoint from B alone, 6 entries matched | Unselected sibling absent |

### Single-drive loss

A/B/C were 512/640/1,280 MiB. Both trials started with 116 generated 8 MiB files and a one-byte probe. Available space fell from 971.18 to 43.18 MiB. Starting growth with at most 5% of the initial free space left exercises a tight fit. The 24 MiB lower guard leaves room for 16 MiB of live writes and metadata. These are fixture bounds. There is no minimum capacity target. In `expanded`, adding D (896 MiB), reshaping RAID5 and resizing ext4 took 2.759 s and raised free space to 545.66 MiB. The original hashes matched before and after growth.

The seed files were individually flushed, followed by a filesystem sync. The writer recorded each of the 16 new 1 MiB files in memory after file and directory `fsync`. The [live fault](storage-comparison.md#live-member-fault) changed only C's mapping to return I/O errors. In both runs one write finished before the switch command, two overlapped it and 13 began afterwards. MD marked C faulty. After recovery, C's disconnected backing file still held 80 and 79 of the last prior write's 256 distinct block markers, respectively.

The blank 1,280 MiB replacement was ready at injection, so waiting time was zero. Times below are cumulative from the start of the switch command, except the two gaps. The controller stopped the array to exclude C, reassembled only the survivors, checked all files, added the replacement, waited for full membership and idle synchronization, then stopped and reassembled again.

| Local measurement | Before | Expanded |
| --- | ---: | ---: |
| Switch command | 29.02 ms | 16.18 ms |
| First read, write and flush after reassembly without C | 0.383 s | 0.406 s |
| All files verified without C | 0.859 s | 0.856 s |
| Protection restored | 3.563 s | 3.456 s |
| First successful probe after final reassembly | 3.829 s | 3.764 s |
| All files and a fresh read/write probe verified | 4.296 s | 4.199 s |
| Successful probes | 479 | 489 |
| Gaps across first / final reassembly | 285 / 266 ms | 351 / 307 ms |

The probe opens, reads, rewrites and flushes one byte, waiting 5 ms between attempts. Sampling pauses across intentional unmounts. Each gap includes the interval from the last successful probe before shutdown to the first successful one after mounting. The longest gap includes scheduling. Shorter interruptions can escape sampling. No probe failed.

All files retained owner and group 0 and mode 0640. The [manifest format](storage-comparison.md#fixture-checksums) includes the probe. SHA-256 was `c6d562d9f2151b8f77f9639eb6b223c5cd1fce21e50b29f2801d5d67ac7bf90d` for the seed and `b1f342808e2ccb377353ae108a2efd6dc0c20ce67b97e62bb106676d070c5b9a` for all 133 entries on the survivors and again after replacement in both runs.

### Full destination

The [move test](../../server/fault_transfer_linux_test.go) left 1,570,816 bytes free after writing two occupied 512 KiB targets. It attempted to move two 1 MiB files between distinct ext4 mounts, requesting **Keep both** for the conflict on `Taken.bin`. The first staged inode existed. The second copy hit kernel `ENOSPC` after 4.017 ms. A retry through the authenticated in-process handler returned HTTP 507 in 1.740 ms. This separate error check distinguishes real exhaustion from application limits.

After each attempt the test enumerated both directories and checked registration, identifiers, revisions, inodes, owner and group 43043, mode 0600, SHA-256 and API bytes. Three sources including the existing note and two occupied targets matched. No staged directory, renamed duplicate or partial second file remained.

### Recovery after overwrite

The [restore test](../../server/backup/fault_recovery_linux_test.go) verified that all six generated files changed. In `versions`, it advanced the review clock one hour, chose the older of two points and confirmed each replacement. In `backup`, it captured both destinations before the overwrite and exited. The controller detached A and the entire source, including local versions. A new process on a clean filesystem discovered the one-hour-old backup on read-only B. Only the controller retained comparison fingerprints.

| Selection | Mode | SHA-256 prefix | Earlier version | Backup B |
| --- | --- | --- | ---: | ---: |
| Reports/brief.txt | 0640 | `12ac86947edf` | 244 µs | 123 µs |
| Surveys | 0750 | Directory | 369 µs | 140 µs |
| Surveys/notes.txt | 0600 | `7ba52531ef7d` | Included | Included |
| Surveys/depth.csv | 0600 | `b76e3819bd06` | Included | Included |
| settings.json | 0600 | `cfa7f090315f` | Outside folder history | 78 µs |
| ledger.json | 0600 | `68c599b97c95` | Outside folder history | 73 µs |

Times cover each restore request through return, including automatic confirmation in the version test. Discovery, mounting, operator delay and the controller's final comparison are excluded. Both runs matched the original full hashes, owner and group 43043, modes and modification times. The sample ledger reopened with entries 12 and 1 and total 13. The same account wrote and restored the files. The archive format does not encode ownership.

<details>
<summary>Generated recovery points and cleanup</summary>

Each trial used its own disposable Debian guest named `lima-review`. Only generated test data was copied. The version trial kept both revisions to prove selective recovery after an overwrite. The first point in each folder held revision 1.

```text
/var/tmp/fault-recovery/original/work/source/versions-Reports/0bdb2a40bd907a329b17383013e06342a654d96716b802e617f1be3419aa8495.json
/var/tmp/fault-recovery/original/work/source/versions-Reports/c7bf11733272c07c69723a279137e1a982e53bec117f30979dcde907030e5282.json
/var/tmp/fault-recovery/original/work/source/versions-Surveys/b0b50ab8f000b20a093d1c0ffa8fadde2eabfbeab82314d03ddd18b8cda0c8be.json
/var/tmp/fault-recovery/original/work/source/versions-Surveys/d330643a17a72a6f4718d3cf8305a11391873cac66ef517338c884dec7a9589b.json
```

The backup trial created initial local versions automatically. It wrote A to test loss of one destination and B to recover without A or any original data. The final path shows the same B archive remounted read-only. Recovery output went to `/var/tmp/fault-recovery/clean/work/recovered`.

```text
/var/tmp/fault-recovery/original/work/source/versions-Reports/0bdb2a40bd907a329b17383013e06342a654d96716b802e617f1be3419aa8495.json
/var/tmp/fault-recovery/original/work/source/versions-Surveys/b0b50ab8f000b20a093d1c0ffa8fadde2eabfbeab82314d03ddd18b8cda0c8be.json
/var/tmp/fault-recovery/original/work/A/744e81e396b78d4decf586131b0a5404202800f157357ba6643fb3f5b54dbc76.json
/var/tmp/fault-recovery/original/work/B/667f039a841a3af2a1264f0f703ab3b92bced2d9d6eb49bddeecd917ebf1f1a3.json
/var/tmp/fault-recovery/clean/work/B/667f039a841a3af2a1264f0f703ab3b92bced2d9d6eb49bddeecd917ebf1f1a3.json
```

Both guests and all test copies were discarded after verification. These are the observed guest paths. Capture order can change later archive names.

</details>

### Missed objectives and limits

No measured local objective was missed. [DISK-04](../requirements.md#storage-and-recovery) still requires proof of client acknowledgements and full service restoration within 48 hours after replacement becomes available. The ten-minute test timeout bounds this fixture. It cannot qualify production capacity, SMB or app availability, heavy load, power loss or a second failure. No separate restore deadline was set for versions or backups.

The existing [retention checks](backup-restore.md#proof-of-done) cover the default boundaries. This trial uses one hour of simulated history. Other identities, ACLs, physically independent storage, keys, production app consistency and interrupted system updates remain unverified here.
