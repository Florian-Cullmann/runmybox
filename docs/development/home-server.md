# Rehearse the first home server deployment

[Issue #109](https://github.com/Florian-Cullmann/runmybox/issues/109) · [First home server milestone](plan.md#m9-first-home-server-deployment) · [Requirements](../requirements.md#storage-and-recovery)

This is an isolated rehearsal on generated media. **Do not install this review build on a home server or attach existing drives.** The physical test is still open. One USB image carries the Debian kernel, RAM filesystem, boot supervisor, recovery program and two RunMyBox slots. The desktop, file view and update checks use the same signed service in each release.

## How to test

1. Use the [Apple silicon prerequisites](debian-guest.md#start-and-stop), at least 24 GiB of free space, [prepared UI dependencies](../../CONTRIBUTING.md#local-ui-quickstart) and cached Go modules. End any other guest review.
2. Run `python3 -B -m unittest discover -s scripts/guest/boot/deployment` for the offline guards. These tests require no VM.
3. Run `bash scripts/guest/boot.sh --confirm-disposable-images --deployment`. The [launcher](../../scripts/guest/boot.sh) accepts no device names or image paths. Only run it when it is safe to create and discard a fresh guest and its test images.
4. Check for the nonempty disk rejection, verified client reads, drive and capacity alerts, successful update, interrupted trial, console recovery, rejected archive digest, clean restore and final guest disposal. A failed assertion or early exit invalidates the run. Follow the [cleanup procedure](debian-guest.md#repeat-a-review) after an interruption.

The launcher fetches the pinned Debian image and Debian packages before [disconnecting the guest](../../scripts/guest/isolate.sh). It extracts the test tools without starting services in Lima. The [builder](../../scripts/guest/boot/deployment/build.sh) runs unprivileged in a network namespace with no external interfaces. The nested QEMU machine has no NIC, shared host directories, physical disks or forwarded ports. Its private serial channel carries certificate-verified HTTPS. The signed SMB client and server use only its loopback interface. There is no interactive browser endpoint in this test.

## Test layout

| Device | Use |
| --- | --- |
| Emulated removable USB | UEFI and GRUB load a 128 MiB EFI partition. A separate 64 MiB ext4 partition holds the two signed release slots and recovery reserve. |
| 32 MiB NVMe | Local identity, certificate, permissions, desktop preferences and private folders. This single test device has no redundancy. |
| 48, 64 and 80 MiB virtio disks | Linux MD RAID5 with 32 MiB per member and ext4 for the shared Transfers folder. A fourth 80 MiB disk is available as a replacement. They stand in for HDDs. |
| 32 MiB reference image | Read-only generated inputs for the clients and checksum comparisons. |
| 32 MiB recovery image | Attached for an offline checkpoint, then attached read-only to a new NVMe and new member images. Absent during normal operation and the interrupted trial. |

The sizes bound this experiment. They do not set a minimum, a capacity quota or a production layout. The [storage comparison](storage-comparison.md) and [expansion test](storage-expansion.md) track the provisional MD choice. No device in this test is physically independent of the development machine.

## What the checks establish

- **Enrollment.** [Early userspace](../../scripts/guest/boot/deployment/init) checks test identities, sizes and access modes before use. It compares all bytes of each new array member against zeros. A single nonzero byte at the end of one candidate must stop setup with all five destination hashes unchanged. The supervisor records the two ext4 UUIDs and checks the pair on every subsequent start. An explicit restore registers the new filesystems separately from the restored user data. The client verifies the certificate against the console and uses the [one-time setup flow](persistent-accounts.md). The second account joins Studio. Share projection starts only on a subsequent boot.
- **Access.** The [signed test build](../../server/deployment_linux.go) uses the [persistent file view](persistent-lan.md), registered mount IDs and a pre-mounted FUSE descriptor. The service runs without root privileges. Samba authenticates two generated accounts with separate test credentials. An administrator may access the shared folder and must be denied the member's private folder on both paths. Old session cookies and a second setup attempt must fail.
- **Writes.** Both File Manager and SMB [create the file](../../server/lan_linux.go) outside the exported tree. Before returning success the service [syncs](https://man7.org/linux/man-pages/man2/fsync.2.html) the staged file and the two directories involved in publishing its name. SMB writes sync the file before returning success. A same-folder rename syncs its directory. If a directory sync fails after a rename, the operation returns an error and persistent access stops. Inspect the re-indexed file before retrying. An unsuccessful write can have left bytes on disk.
- **Failure.** The [client](../../scripts/guest/boot/deployment/review.py) writes through both protocols, marks member C faulty and removes it, checks the alert and reads from the surviving array. It writes through both paths while degraded and checks all files again after D restores protection. The local interval includes fault injection, client checks, rebuild and final reads. A second fault fills only the small array and checks for a critical warning, HTTP 507, no published HTTP file and a recovery event after clearing the filler. [Partial SMB writes](persistent-lan.md#proof-of-done) remain possible.
- **Updates.** A local administrator reviews and confirms a [signed offline release](system-updates.md). The next trial is interrupted after the loader announces it. The [console](console-recovery.md) must reject the member and a wrong administrator password, then accept the local administrator's password and explicit confirmation. The recovered desktop must report the interrupted update alongside pool health. A consumed FUSE mount requires a fresh boot for another attempt.
- **Restore.** After stopping the writers, the guest archives the generated account state, TLS identity, Samba test credentials, private folders and shared data. The harness keeps the archive digest separately. It first presents an incorrect digest and checks that every restore target remains unchanged. It then verifies the archive before extraction and compares a separate inventory of names, contents, modes, user IDs and group IDs before starting the recovered service. The original state and RAID members are absent. The USB system and read-only input fixtures remain attached.

The generated archive is unencrypted, contains test credentials and stays inside the disposable guest. It is not a production backup format. The [two-target restore review](backup-restore.md) separately covers selective recovery and the example app checkpoint.

### Expected shared files

The clients compare all bytes with the fixed inputs below. The full recovery inventory also includes randomly generated account IDs and credentials, so its digest must match within a run only.

| File in Transfers | Written via | Bytes | Expected SHA-256 |
| --- | --- | ---: | --- |
| `client.bin` | SMB before removal | 720896 | `1b30d19f1117b9210a0c2ed99a580426853fadd42fbace4e2d21a8134688ff10` |
| `web.bin` | HTTPS before removal | 262144 | `2312394bd99545d9de131c24efb781e765ac1aec243f2ed9347597a793a415e9` |
| `journal.json` | SMB while degraded | 36 | `eb6d22070b8e3ab6f70bab8be9f6eb222f46db212d1ee33e2086988c9228b3d0` |
| `after.txt` | HTTPS while degraded | 35 | `312b399407a07e3369c0f64bf6d65f5e98e78d3c286bbfc64b178cbe16e4e4ec` |

## Physical acceptance still required

Use a documented, isolated machine only after its expendable media have been approved and all live drives have been disconnected. Record hardware classes, capacities, firmware, release digest, start and stop times and workload without serial numbers, credentials or private paths. Verify the USB boot path, real NVMe and HDD registration, local setup in Safari, access from a second SMB client and a sustained offline restart on that same build.

Repeat the failure, full-target, update and console exercises with verified test-only controls. Compare all acknowledged writes and permissions after each recovery. Measure from replacement availability to restored service and protection against [DISK-04](../requirements.md#storage-and-recovery). Test a physically independent restore without access to the original data, keys or indexes. Stop on any unexpected device, identity, permission, hash or recovery result. Keep [#109](https://github.com/Florian-Cullmann/runmybox/issues/109) open until that evidence is available. The [broader workload](https://github.com/Florian-Cullmann/runmybox/issues/49) has a separate scope.
