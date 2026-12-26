# Persistent files over a private test LAN

[Issue #107](https://github.com/Florian-Cullmann/runmybox/issues/107) · [CORE-03 to CORE-05](../requirements.md#project-principles-and-operating-context) · [FILE-01, FILE-02 and FILE-08](../requirements.md#files-and-collaboration) · [ACCESS-01 and ACCESS-02](../requirements.md#access-and-sharing)

Use two local accounts to read and change the same files through File Manager and SMB. The guest keeps its volumes for one offline restart. **Ending the review destroys both test volumes.** Use generated data only. No shares are opened on the home network.

## How to test

Use the [Apple silicon guest setup](debian-guest.md#start-and-stop), Go 1.25 or newer and at least 24 GiB free. Run one guest at a time. Each run downloads Debian packages before isolation.

1. Run `npm run dev -- --server lan-check`. Expect matching hashes in both directions, a restart with a missing drive check, a full-volume test, denied group access and guest cleanup.
2. For Safari, create a generated file in an empty scratch directory using `python3 -c 'open("Safari.bin", "xb").write(bytes(range(256)) * 8192)'`. Run `npm run dev -- --server lan` from the repository root. Wait until the offline restart has finished and the console prints temporary credentials.
3. Open the [local desktop](https://127.0.0.1:8443/) in a private Safari window. Compare the full SHA-256 certificate fingerprint with the console **before signing in**. Stop on any mismatch. Sign in as `hazel`. Open **File Manager → inbox**, rename `Client.txt` to `Browser.txt` and upload `Safari.bin`.
4. Type `check` in the launcher. Expect confirmation that a separate SMB client read the renamed file and all 2 MiB. Close the private Safari window and press Enter on a blank line. The final check withdraws the second account's group access. Wait for guest cleanup and remove the generated local file.

## Boundaries

- The [launcher](../../scripts/guest/lan.sh) masks automatic Samba startup. Lima needs its management interface at boot. The [reboot configuration](https://manpages.debian.org/trixie/systemd/systemd.network.5.en.html) excludes DHCP routes, gateway and DNS. The launcher checks for unexpected routes and an open SMB port, then disables the interface before mounting the data again.
- The [supervisor](../../scripts/guest/lan.py) connects two [Linux network namespaces](https://man7.org/linux/man-pages/man7/network_namespaces.7.html) by a virtual Ethernet pair inside Debian. Each has only the peer subnet. It checks listeners and routes. [Samba](https://www.samba.org/samba/docs/current/man-html/smb.conf.5.html) binds only to the private interface, requires signed SMB3 and denies guest access. HTTPS also accepts loopback for the Safari tunnel over the VM socket. No SMB port is forwarded. Public links and the sample viewer identity are disabled.
- The first boot checks the certificate fingerprint and uses the [one-time setup flow](persistent-accounts.md) to create the administrator. It adds one member and confirms group access. The launcher enrolls just these two names, with separate generated Samba and desktop passwords. Only the guest supervisor can read the temporary password file. Changing a desktop password does not rotate a Samba password.
- The supervisor registers two preallocated ext4 images (96 and 48 MiB) by filesystem UUID and checks their loop bindings. Account state, private folders and the group's `inbox` use the first. The same group controls `transfers` on the second. The [service](../../server/lan_linux.go) checks the expected identities, pins [mount IDs](https://man7.org/linux/man-pages/man2/statx.2.html) and opens paths [relative to registered directories](https://man7.org/linux/man-pages/man2/openat2.2.html). It re-indexes the enrolled roots with fresh revisions on startup. Both protocols check the current grant and mounts under the same lock.
- The test advertises an 8 MiB file limit to File Manager. The [original SMB review](smb.md) keeps its 1 MiB limit. Existing editor, archive and aggregate transfer limits still apply. The test does not combine these images with the [MD expansion review](storage-expansion.md).

## Write acknowledgement

On the persistent file view, the service [stages new files](../../server/lan_linux.go) outside the exported tree. It syncs the inode before publication and [syncs both directories](../../server/upload_linux.go) after moving the name into place. The same rule covers the empty file that starts an SMB upload. Each accepted [SMB write](../../server/export_linux.go) syncs the opened file. A successful same-folder rename also syncs the parent.

If publication succeeds but its directory sync fails, the name may already be visible. The service reports failure and stops serving the persistent store. Check the original volumes and the re-indexed contents before retrying. These checks cover file creation and same-folder renames. They do not establish atomicity for streaming SMB transfers or every multi-file action. See the [combined rehearsal](home-server.md#what-the-checks-establish) for drive removal and recovery.

Direct creates use exact names. Batch uploads also reject case-insensitive collisions. On an orderly stop, the service drains HTTP requests and removes only its own unfinished uploads. Completed files remain available. After a crash, inspect any unclaimed staging directories separately.

## Proof of Done

Debian 13.8 ARM64, Samba client and server `4.22.11-Debian-4.22.11+dfsg-0+deb13u3`, Safari 27.2. Base revision `ceb5a73`, guest fixture SHA-256 `f7840817a320b675a6ff1d9fd0a934bbe3b974f9b5e758726b9270545f79ee9e`. The [unprivileged client](../../scripts/guest/lan_client.py) compared bytes over signed SMB and certificate-verified HTTPS on both sides of a cold Debian restart and during the full-volume check.

| Generated transfer | Bytes | SHA-256 |
| --- | ---: | --- |
| SMB to HTTPS, renamed `Received.bin` in File Manager's API | 2,097,152 | `91d3beb88a9b2f778a6c44a1c53b63d3c79931845a9aef84b3fb414610bd1938` |
| HTTPS to SMB, renamed `Transferred.bin` over SMB | 3,145,728 | `6b141a46703879fb759da021fc28525295532ceb4ee3d87dd770ffe8004c3b6c` |

- [Safari after the restart](../images/lan-files.webp) shows the rename and a second 2 MiB upload. SMB verified the new name, original text and every uploaded byte. The independent client also copied the 3 MiB file across mounts to its private folder and verified that the copy survived reboot and revocation.
- HTTPS returned 409 while an SMB writer held the file. One run also saw this immediately after SMB reported close, before the [file view](../../server/export_linux.go) released its writer. The client now waits up to two seconds for metadata after a close and never retries a write.
- An HTTPS upload stayed hidden after 64 KiB and resumed under a new login. A second unfinished upload was discarded at clean shutdown. No staging directory or published file remained after restart.
- With either image unmounted in turn, startup reported `Registered drives unavailable. No shares opened.` The directory beneath the mount stayed empty. Remounting both original images restored access.
- Filling only the second image returned HTTP 507 for both chunked and single-request uploads. Neither file appeared. SMB reported `NT_STATUS_DISK_FULL`. **SMB writes can leave a partial file.** In two runs, the client had received success for 131,072 bytes. After it closed the handle, both paths showed the same 180,224-byte prefix of the 2 MiB file. The client chose the name `Interrupted.part`. Always check the transfer result and compare contents before treating a file as complete.
- The administrator could not read the member's private file. Withdrawing group membership denied reads and writes through existing SMB handles and access from new connections. The old web session received 401. A fresh login saw only the private folder and received 404 for the group file. The denial and the bytes written before revocation survived another service restart.

[Linux tests](../../server/lan_linux_test.go) cover re-indexing, invalid roots, links, oversized entries and denied access. Run `npm run dev -- --server auth-check` separately.

## Remaining work

The client has a separate network stack on the same kernel. Physical drives, a second machine, cached clients and sudden power loss still need testing. Enrollment, credential rotation and recovery of unfinished writes remain open under [Q-09, Q-11, Q-12 and A-05](../open-questions.md#files-and-permissions) and [Q-29](../open-questions.md#development-and-testing). Use [#109](https://github.com/Florian-Cullmann/runmybox/issues/109) for the isolated hardware check.
