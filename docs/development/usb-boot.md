# Boot and replace an emulated USB stick

[Issue #46](https://github.com/Florian-Cullmann/runmybox/issues/46) · [HOST-02 and CORE-03](../requirements.md#project-principles-and-operating-context) · [ACCESS-04](../requirements.md#access-and-sharing) · [DISK-04](../requirements.md#storage-and-recovery) · [Q-02 and A-01](../open-questions.md#scope-and-distribution)

The test boots a minimal Debian system from emulated USB into the [local account service](persistent-accounts.md). The OS runs from RAM. An independent HTTPS client checks the compiled desktop after setup, a cold restart and stick replacement. **Use only the generated images.** Physical compatibility and the location of production state remain open.

## How to test

1. Use the [Debian guest prerequisites](debian-guest.md#start-and-stop), at least 24 GiB free, the [UI dependencies](../../CONTRIBUTING.md#local-ui-quickstart) already available and Go 1.25 or newer with the repository modules cached. End any other guest review first.
2. From the repository root, run `bash scripts/guest/boot.sh --confirm-disposable-images`. The flag authorizes creating, formatting and discarding new test images in a fresh guest. The [launcher](../../scripts/guest/boot.sh) accepts no device or file arguments. The Lima image and Debian test packages require network access during preparation.
3. Expect two successful offline starts on the first stick. On the replacement, expect refusal with the state disk absent, then the same desktop with it reattached. Check the memory and byte counts, unchanged hashes and final `Boot guest discarded.` message. If interrupted, follow the [guest cleanup procedure](debian-guest.md#repeat-a-review).

Only the launcher builds the test environment. Running it again starts a separate experiment from empty images. Compare the sample digest across runs. Filesystem metadata, package versions, test credentials and build timestamps can change other hashes.

## What boots and where writes go

The [pinned Debian guest](../../scripts/guest/debian.yaml) downloads tools using [APT archive verification](https://manpages.debian.org/trixie/apt/apt-secure.8.en.html). After [isolation](debian-guest.md#isolation-and-limits), an unprivileged process extracts them and runs QEMU in a network namespace with no external interfaces. No host filesystems, physical devices or host ports are shared.

| Test medium | Contents and permitted writes |
| --- | --- |
| 64 MiB FAT image on [emulated USB](https://www.qemu.org/docs/master/system/devices/usb.html) | UEFI loads `EFI/BOOT/BOOTAA64.EFI`. [Standalone GRUB](https://manpages.debian.org/trixie/grub-common/grub-mkstandalone.1.en.html) loads the embedded Debian kernel and [initramfs](https://docs.kernel.org/filesystems/ramfs-rootfs-initramfs.html). QEMU receives no kernel or initial RAM disk arguments. The stick is read-only except during the second start to measure writes without enforced protection. |
| RAM | [Early userspace](../../scripts/guest/boot/init) runs Debian BusyBox, the Go server and the built UI. Sessions, setup code, console traffic and runtime files are temporary. The image includes no USB storage driver for runtime writes. |
| 32 MiB writable virtio image | Test TLS key and certificate, administrator, private folder, access state and confirmed desktop preferences. Filesystem metadata also writes here. |
| 32 MiB read-only virtio image | An existing generated file. Linux mounts the filesystem with [`ro,noload`](https://manpages.debian.org/trixie/mount/mount.8.en.html) to skip journal replay. The test checks the file contents and the entire image. No OS installation occurs. |

The [builder](../../scripts/guest/boot/build.sh) uses the guest kernel and matching modules. The [test harness](../../scripts/guest/boot/check.py) populates the virtio images with [mke2fs](https://manpages.debian.org/trixie/e2fsprogs/mke2fs.8.en.html) before boot. These ext4 filesystems are test fixtures only. QEMU has [no network adapter](https://manpages.debian.org/trixie/qemu-system-arm/qemu-system-aarch64.1.en.html). A private serial channel carries HTTPS to guest loopback. The server runs without root privileges. The client verifies the console fingerprint and TLS certificate before submitting the one-time setup code.

The separate [system update review](system-updates.md) uses a writable second partition and a Debian kernel with USB storage drivers. The [combined rehearsal](home-server.md) adds signed SMB, a writable NVMe image and a small RAID5 pool. The zero-write measurements here apply only to the replacement test.

## Replacement procedure

1. Shut down the service and unmount both disks. Keep the original state and data images. Leave the first USB image detached.
2. Prepare a new FAT image from the same EFI payload without reading the first stick. First attach only the replacement and the data disk. The missing state disk must stop boot before setup.
3. Reattach the original state disk and resume without `-initialize`. Verify the original certificate, a fresh sign-in, private note and settings. Reject the old session and a second setup request. Compare the whole data image with its pre-boot hash.

If the original state is unavailable or damaged, keep the service stopped and follow [account recovery](persistent-accounts.md#state-and-recovery). Never use a fresh setup to recover existing accounts. This procedure assumes a trusted copy of the system payload and intact state.

## Proof of Done

On 26 December 2026 the review used the service and UI from `8e3add8` with the #46 scripts. The outer guest ran Debian 13.8 ARM64 under Lima 2.3.1. The inner target was [QEMU virt](https://www.qemu.org/docs/master/system/arm/virt.html) 10.0.13 with one emulated ARM64 CPU (TCG), 512 MiB RAM, xHCI USB, Debian UEFI 2025.02-8+deb13u1, GRUB 2.12-9+deb13u4 and Linux 6.12.118+deb13-cloud-arm64. The EFI payload was 42,274,816 bytes including a 10,653,889-byte compressed initramfs.

Each successful boot served the authenticated index and all 23 assets byte for byte. The administrator, private note, dark theme and Iris wallpaper survived both transitions. Old sessions and repeated setup were rejected. A separate boot with the replacement and no state disk stopped before setup and left the data and USB hashes unchanged.

| Cold start | USB read / written (bytes) | State written (bytes) | Linux total / available (KiB) | Server peak RSS (KiB) |
| --- | ---: | ---: | ---: | ---: |
| Initial setup | 42,468,352 / 0 | 76,800 | 477,900 / 416,056 | 13,948 |
| Same stick, writable | 42,468,352 / 0 | 11,264 | 477,900 / 415,972 | 13,996 |
| Replacement with original disks | 42,468,352 / 0 | 9,216 | 477,904 / 416,028 | 13,932 |

[Linux memory counters](https://docs.kernel.org/filesystems/proc.html) were sampled after the HTTPS checks, before stopping the service. Available memory is an estimate. The server high-water mark excludes other processes and firmware. [QEMU block counters](https://www.qemu.org/docs/master/interop/qemu-qmp-ref.html#command-QMP-block-core.query-blockstats) cover firmware through guest poweroff, excluding image preparation. Each successful boot read 764,928 bytes from the data disk and wrote zero.

| Artifact | SHA-256 before and after the applicable boots |
| --- | --- |
| Generated sample | `1b30d19f1117b9210a0c2ed99a580426853fadd42fbace4e2d21a8134688ff10` |
| Entire data disk | `017177a692ea570499025ed9bddc026a820384246757970ee724b728cd2c0e2a` |
| First stick | `901b18aeea60433288acce900959441947395bc4d1cf5f3f9d8bb5c615da5f62` |
| Replacement | `c4bc778c8c4fa374659fc38b7d54553ef3a40259cc436f68e093f7ed88a2f3a3` |

This establishes service availability over HTTPS in the emulator. It leaves browser rendering, physical firmware and USB wear, hardware memory sizing, prolonged offline use, data-drive failure, signed updates and interrupted updates unverified. No physical target or production storage design has been selected.
