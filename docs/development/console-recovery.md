# Recover an interrupted update at the server console

This [OPS-04](../requirements.md#system-administration) review uses [signed system slots](system-updates.md) and a separate [local account store](persistent-accounts.md). An active local administrator can cancel an interrupted update and start the last verified release without the browser. The trial never upgrades user data. Recovery does not rewind settings, files or application data.

## Local procedure

1. At the generated machine's **Boot mode?** prompt choose `recover`. Use the original boot and state media. Leave user data attached only in the isolated review. Do not select initialization.
2. Enter the local administrator name and password at the console. Input is hidden. Enter `RECOVER` to cancel the pending update and start the last verified release. Any other answer stops the operation.
3. Check **Starting verified version** and the HTTPS fingerprint on the console. Sign in again. In **Settings → System updates**, check the running version and interrupted update warning. Check **System health** for boot storage, then verify the affected files and permissions.
4. If the boot volume is critical, pause further updates. Check the original medium locally. Do not delete either slot or the account directory. After resolving the capacity problem, review a compatible signed update again.

If the account store is unavailable, locked or invalid, recovery stops before sign-in. Check the original state drive, mount and permissions locally with the service stopped. Follow the [state recovery procedure](persistent-accounts.md#state-and-recovery). Do not initialize a new account store. No default password or browser override exists. If the last release fails verification, stop and check the original boot medium. Replacing it requires a trusted compatible release and the intact state drive. Do not select a pending package to work around a verification failure.

## How to test

Use the [USB test prerequisites](usb-boot.md) on an Apple silicon Mac. Start with a free Lima slot and at least 24 GiB free. Use only the generated images. The launcher accepts no disk path.

```sh
go test ./server/update ./server -run 'TestConsole|TestBootFallback|TestSystemUpdate'
bash scripts/guest/boot.sh --confirm-disposable-images --recovery
```

The [test driver](../../scripts/guest/boot/updates.py) enters the credentials and confirmation on the emulated serial console. It uses no browser, virtual NIC or host port. Expect two forced stops of the inner QEMU process, successful recovery and a clean restart after each, then refusal of a damaged account file. The outer guest is discarded.

## Recovery boundary

- Both USB update modes include the [Linux console program](../../server/console_main_linux.go) in the RAM environment. Only the recovery test includes the fault control. PID 1 starts it unprivileged with the [system console](https://docs.kernel.org/admin-guide/devices.html) on all three standard descriptors and [terminal echo](https://man7.org/linux/man-pages/man3/termios.3.html) disabled. It has no HTTP route, shell or user-selected file path. Each prompt times out. Three unsuccessful sign-ins stop the attempt.
- [Authorization](../../server/console_recovery.go) locks the medium and account store before reading credentials. It uses the same password verification as desktop sign-in, checks current administrator access and rechecks the account file and both locked directory identities before committing the choice.
- [Selection](../../server/update/recovery.go) verifies the active slot against its recorded digest and the boot public key before changing the selector. A full volume can prevent even this small write. Approved updates allocate 64 KiB for this case. On a space error the selector write can release that allocation and retry. A failed write stops recovery. No release or user file is removed.
- The [system health monitor](system-health.md) measures [blocks available to the service](https://manpages.debian.org/trixie/manpages-dev/statfs.2.en.html) on the boot filesystem in this review. A 90% warning escalates at 98%. Updates that do not finish trigger a local warning for administrators. The interrupted version remains visible in System updates across restarts until a new trial succeeds. Existing browser sessions expire on restart.

## Proof of Done

The [tested build](https://github.com/Florian-Cullmann/runmybox/commit/718c9bd3114fb9ca37650031ae4f0571027f802c) ran through eight starts under QEMU 10.0.13 with 512 MiB of RAM. The first update from 0.0.1 to 0.0.2 took 13.628 seconds from approval to verified desktop. The operator approved 0.0.3 twice. The test stopped the virtual machine at two distinct points.

| Fault | Time to verified desktop | Boot volume after recovery |
| --- | ---: | --- |
| Candidate selected and trial started before health confirmation | 17.752 s | 40% used, healthy, allocation retained |
| Candidate staged and filesystem filled to a real space error | 18.581 s | 99% used, critical, allocation consumed |

The intervals start when the inner machine is killed. They include boot, two refused attempts, a successful administrator login, confirmation, HTTPS sign-in and desktop asset checks. Automated input excludes human response time.

- Both trials rejected the ordinary member and an incorrect administrator password. The verified release was 0.0.2 each time. Both subsequent cold starts retained it without setup or another recovery prompt.
- The admin account, member, group permissions, shared access, private note, denied private access, preferences, certificate and all 23 desktop assets matched. Old sessions failed. The read-only data image, file, drive map, ledger and boot partition retained their SHA-256 digests. The five clean shutdowns reported zero data writes. The two forced stops used hash comparisons without shutdown counters.
- Both clean restarts preserved the interrupted version. At critical capacity another valid update returned HTTP 507 and left the selected release unchanged. After the last clean restart the test damaged an account block on the generated state image. The console refused access before a credential or setup prompt.
- Focused tests also exercise cancellation, three failures, a locked or missing store, a detached account directory or corrupted file during confirmation, a damaged verified release, notification acknowledgement, successful retry and clearing the warning.

### Desktop evidence

For the local UI check, run `npm run check` and `./scripts/update-review.sh` and follow the [Safari steps](system-updates.md#how-to-test). After the failed trial, open the notification center and **Settings → System health**. Acknowledge **System update**. The version and reason remain available in **System updates**.

Safari 27.2 showed the [two local notifications](../images/recovery-desktop.webp) and [separate acknowledgement buttons](../images/recovery-health.webp). Acknowledging the update kept its version visible. This separate Mac run used the intentionally unbootable 0.0.4 file and the actual storage reading for the launcher's temporary directory. The console test above uses a different signed build and emulated USB filesystem. Component tests cover the interrupted wording and critical capacity.

## Limits

The fault is a stopped QEMU process on generated ext4 media. The test interrupts activation after staging. It cannot certify physical power-loss behavior, firmware, flash retention or every interrupted sector write. The signed release updates the service and desktop. The drive map and ledger are read-only fixtures, not a live database or a storage migration. The boot environment and account storage must be trustworthy. A lost boot medium, lost account data or a desktop defect in the last confirmed release can require separate repair. [Hardware validation](https://github.com/Florian-Cullmann/runmybox/issues/109) remains open.
