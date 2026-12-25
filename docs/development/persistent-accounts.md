# Set up the first administrator offline

[Issue #106](https://github.com/Florian-Cullmann/runmybox/issues/106) · [ACCESS-01 and ACCESS-02](../requirements.md#access-and-sharing) · [CORE-03 and CORE-05](../requirements.md#project-principles-and-operating-context) · [OPS-01](../requirements.md#system-administration)

In the **accounts** review, the operator checks the server certificate fingerprint at the console, then creates the first administrator in Safari with a one-time code. The service keeps accounts and settings through restarts. **Ending the guest deletes the entire test environment.** Use generated data only.

This mode exposes the desktop and [Settings → Accounts](folder-access.md) over loopback. Use **My folders** in Settings to verify access to a folder's generated note. The [temporary desktop](local-sessions.md) still supports its original sample accounts and File Manager. Persistent LAN access through File Manager and SMB belongs to [#107](https://github.com/Florian-Cullmann/runmybox/issues/107).

## How to test

1. Follow the [Debian guest prerequisites](debian-guest.md#start-and-stop). Use Go 1.25 or newer and a free port 8443 on a trusted Mac. From the repository root, run `npm run dev -- --server accounts`. The initial build and image download may need internet access. Setup begins after network isolation.
2. Open [the local desktop](https://127.0.0.1:8443/) in Safari. Inspect the certificate and compare its full SHA-256 fingerprint with the server console. Stop if they differ or you cannot verify it. Use the certificate only for this review.
3. Enter the console code, a new username and a test password of at least 15 characters. Choose **Create administrator**. Keep the console private. The code lasts ten minutes. Before setup succeeds, typing `restart` in the launcher rotates the code. Reload after a restart.
4. Create an ordinary user and a group in **Settings → Accounts**. Review and confirm membership. As the new user, open the group note and change the desktop theme. Type `restart` in the launcher, wait for the same fingerprint and reload. Expect sign-in, the saved theme and access to the same note.
5. Sign back in as the administrator and revoke membership. Confirm the change and restart again. The ordinary user should still be able to sign in, with no access to the group folder. Setup must stay closed.
6. Press Enter on an empty line to discard the guest. Run `npm run dev -- --server auth-check` separately to test concurrent claims, storage failures and recovery on disposable files.

## State and recovery

The [account server](../../server/account_server.go) uses an unprivileged process and a private state directory. Only an explicit local first start with `-initialize` and a new `-state` path may issue a [random code](https://pkg.go.dev/crypto/rand#Text). The launcher's `restart` recreates the HTTPS service and sessions. Once claimed, it reopens the existing store without initialization. The [setup request](../../server/first_start.go) requires HTTPS, the expected origin, an anonymous cookie, its request token and the current code. It shares the sign-in attempt limit. A second claim cannot replace the administrator.

The [account store](../../server/account_store.go) holds an exclusive [file lock](https://man7.org/linux/man-pages/man2/flock.2.html) on the state directory. It saves salted password verifiers, grants, group membership, folder IDs and confirmed desktop layouts. Sessions and pending confirmations stay in memory. A write uses a private file, synchronization, rename and [directory synchronization](https://man7.org/linux/man-pages/man2/fsync.2.html) before acknowledgement. The format is versioned and currently limited to 16 MiB per account database. Its checksum detects accidental damage. Anyone with control over the service account or storage must be trusted.

If the account file is unavailable, has unsafe permissions or fails validation, startup stops. During operation the service checks for changes before writes and every 30 seconds. A failed check blocks access and stops the listener.

1. At the trusted console, stop any other writer. Verify the original storage is mounted and the service owns the private directory and account file. Their expected modes are 0700 and 0600 respectively. Preserve damaged state and all user folders.
2. Restore access to the original, intact state. Restart with the same `-state` path **without** `-initialize`. Verify the fingerprint, administrator login and previously revoked permissions before resuming use.
3. If the original state is lost or corrupt, leave the service stopped. An older copy could restore withdrawn permissions. There is no automatic fallback or reset. Independent restoration belongs to [#41](https://github.com/Florian-Cullmann/runmybox/issues/41). Certificate rotation and deployment storage remain open under [Q-29](../open-questions.md#development-and-testing) and [Q-02](../open-questions.md#scope-and-distribution).

## Proof of Done

On 25 December 2026 Safari 27.2 showed the [English setup](../images/first-setup.webp) and [narrow German setup](../images/first-setup-de.webp) without scrolling. The test compared the presented certificate with the console fingerprint before opening Safari, then used a session-only certificate exception for the self-signed guest. Safari created the administrator and reached the desktop.

A separate HTTPS client verified the same certificate across two service restarts in the isolated Debian guest. The initial grant, note contents and theme survived the first restart. A revoked grant stayed revoked after the second. Old sessions and a second setup request were rejected.

[Account tests](../../server/account_store_test.go) restored access to the original file after simulated unavailability and rejected damaged, redirected and improperly protected state. [First-start tests](../../server/first_start_test.go) exercised competing claims and expired codes. These checks cover service restarts on test storage. They do not establish recovery after media loss, power failure or a hardware reboot.
