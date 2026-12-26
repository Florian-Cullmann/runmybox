# System updates from Settings

This [OPS-04](../requirements.md#system-administration) review uses one installation, two slots and offline files. A local administrator selects a file, checks the target version, data impact and restart, then confirms **Install and restart**. There is no automatic installation. The regular preview has no update medium.

## How to test

On an Apple silicon Mac, follow the [contributor quickstart](../../CONTRIBUTING.md#local-ui-quickstart) and prepare the Go dependencies. Use generated credentials and files only.

1. Run `npm run check` and `./scripts/update-review.sh`. In Safari open [the local review](https://127.0.0.1:8443/). Compare the certificate fingerprint with the terminal before entering the one-time setup code. Create a test admin.
2. Open **Settings → System updates**. Expect version 0.0.1. Use **Choose update file** in the temporary package directory printed in the terminal. Try `damaged.rmb` and `migration.rmb`. Both must fail before installation.
3. Choose `0.0.2.rmb`, cancel, check that 0.0.1 is still ready, then choose the file again. Confirm the restart. Sign back in with the same account. Verify 0.0.2 and the previous version. Repeat with `0.0.3.rmb`.
4. Choose `0.0.4.rmb` and approve the restart. This signed test executable intentionally cannot start. Expect 0.0.3 and a warning that 0.0.4 failed. Press Enter in the terminal when done to remove this installation and its packages.
5. For actual cold starts, follow the [USB test prerequisites](usb-boot.md) with 24 GiB free and no other Lima review. Run `bash scripts/guest/boot.sh --confirm-disposable-images --updates`. Expect four offline boots, two upgrades, automatic recovery and guest removal. The launcher downloads Debian tools before isolation. It accepts no device path.

The Mac launcher restarts the local service. The [USB check](../../scripts/guest/boot/updates.py) drives the same HTTPS operations directly in a new guest. The two launchers use separate keys, builds and state.

## What changes on disk

- Each launch creates an ephemeral [Ed25519](https://pkg.go.dev/crypto/ed25519) signing key. Only the public key goes into the boot environment. The [package verifier](../../server/update/package.go) authenticates the header, Go executable and zipped desktop, including the OS, architecture, sequence and state schema. The review accepts the next release only, at most 24 MiB. No migration runs.
- The [USB emulation](https://www.qemu.org/docs/master/system/devices/usb.html) uses a generated 129 MiB disk with a partition table, 64 MiB of FAT for UEFI, GRUB, Debian kernel and RAM environment, and 64 MiB of ext4 for `/media/A.rmb`, `/media/B.rmb` and selection metadata. The host review uses a private directory. Neither replaces firmware, kernel, bootloader or installed apps.
- [Approval](../../server/system_updates.go) lasts two minutes and binds the exact file to the administrator, session and account revision. Installation rechecks authorization, signature, compatibility, the current slot and free space for staging plus 4 MiB. Approval also provisions 64 KiB for saving a recovery selection if the volume fills. Canceling consumes approval. Selecting another file invalidates the old approval for that session.
- The [slot store](../../server/update/media.go) writes the inactive slot, synchronizes it, renames it and [synchronizes the directory](https://man7.org/linux/man-pages/man2/fsync.2.html). It reads the file back before selecting a trial. The [supervisor](../../cmd/system-review/main.go) verifies it at boot, records that the trial has started, checks the expected version and requests the local HTTPS login page against the installed certificate. A failed trial returns to the last confirmed slot. Staging replaces the older inactive release. These slots do not protect user data.
- The [account store](persistent-accounts.md) is separate. Sessions end at restart. Test data are mounted read-only. App updates and independent backups are separate procedures.

## Proof of Done

Safari 27.2 exercised the local service, signature and schema rejection, cancellation, each confirmation, fresh sign-ins and automatic fallback. The test supplied real package bytes to the file input. It did not automate the native file chooser.

[Rejected file](../images/update-rejected.webp) · [Review](../images/update-review.webp) · [Updated system](../images/update-ready.webp) · [Failed start](../images/update-fallback.webp)

| Approved change | Running after cold start | Approval to verified desktop |
| --- | --- | ---: |
| 0.0.1 → 0.0.2 | 0.0.2 | 13.545 s |
| 0.0.2 → 0.0.3 | 0.0.3 | 13.383 s |
| 0.0.3 → unusable 0.0.4 | 0.0.3 with warning | 13.115 s |

The intervals include uploading the confirmation, staging, shutdown, starting QEMU again, a fresh login and reading the desktop assets. They bound the interruption in this test. They are not measurements of physical hardware downtime.

Each boot checked the certificate, account and group configuration, admin access, a member's shared access and private denial, the private note, desktop preferences and all 23 assets. The old session and repeated setup were refused. Read-only sample files, a drive assignment fixture and an app ledger fixture retained their hashes. The data disk received zero write bytes. The boot partition hash stayed unchanged while the slot partition was writable.

Go tests cover a non-admin, another session, expired, changed, canceled or reused approval, malformed and oversized files, wrong signing key, incompatible schema, insufficient space, read-back and trial recovery. The space test injects the reported free byte count.

## Limits

This is a RunMyBox service and desktop update on generated media. Production release signing, key rotation, boot-chain protection, physical USB behavior, real drive mappings and live application databases remain unverified. A healthy login endpoint does not prove that the desktop renders. [Recovery without the desktop](console-recovery.md) covers interruptions and full storage separately. Do not use this launcher on a home server.
