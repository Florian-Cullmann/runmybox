# Guest links

In the [disposable Debian guest](debian-guest.md), Robin can share one saved file for download or invite uploads into one folder. **Guest links are disabled by default.** Enabling them changes only the local review service. HTTPS stays on loopback and the guest network stays isolated. Plain `npm run dev` uses sample data without this feature.

This review covers [#23](https://github.com/Florian-Cullmann/runmybox/issues/23), [ACCESS-03 and ACCESS-04](../requirements.md#access-and-sharing) and [CORE-04 and CORE-05](../requirements.md#project-principles-and-operating-context). Production exposure, delegation, retention and abuse controls remain open under [Q-13](../open-questions.md#files-and-permissions).

## Access rules

- **Settings → Sharing** controls new and existing links. Only a signed-in, unlocked administrator can enable sharing, review a link, confirm it or revoke it. An ordinary file grant, SMB access or the viewer credential gives no sharing authority. The administrator also needs current access to the precise source or destination.
- **File Manager** requests a password of at least 15 characters and at most 512 bytes. The server calculates the expiry from the start of review, between one minute and seven days. The confirmation shows the operation, full path, consequences and expiration in local time. Each session can have one pending link review. It expires after two minutes or at the earlier link deadline. Cancelling, locking the desktop, signing out, starting a newer review or changing policy invalidates the approval. Confirmation checks the account, permissions, policy and target again.
- **Download only** returns the selected saved version as an attachment, up to 1 MiB. The service checks the registered file ID, revision, location, filesystem identity and a digest of the reviewed bytes. An active writer, rename, move, replacement or changed version blocks access. Private editor drafts stay outside the link.
- **Upload only** accepts one new file per request, up to 1 MiB, into the reviewed directory. The guest supplies a [single portable name](smb.md#file-api) and bytes. No folder selection, listing, reads, replacements or folder creation are available. The [upload publisher](../../server/upload_linux.go) checks the 128-entry limit, rejects occupied names including case variants and commits staged bytes on the destination mount without overwrite. Moving a folder, even away and back, invalidates the link.
- **Revoke** removes one link. **Disable and revoke all** invalidates issued links and pending approvals. Enabling sharing again requires fresh links. The service rechecks the issuer’s role, current rights and grant history on every operation. Losing a grant invalidates that account’s earlier links even after access returns. Signing out leaves confirmed links usable until expiry or revocation. Already delivered copies remain with their recipients.

## Credentials and limits

The [management API](../../server/links_linux.go) uses the desktop session, request token and origin checks. Confirmation returns a random link secret once. The service retains its digest and a separately salted password verifier in memory. Settings lists revocation IDs, scopes and deadlines. It cannot retrieve the link secret or password.

The [guest page](../../ui/src/sharing/Guest.tsx) consumes the URL fragment and clears it from the address bar. Reopening requires the original link. It posts the secret and password in the HTTPS body to one [guest operation](../../server/guest_linux.go) with no cookies. Guests receive no session. Unknown links, wrong passwords, expired or withdrawn access and filename collisions disclose no resource details. Five failed password attempts block further attempts on that link for the rest of the one-minute window.

This review limits active links to 128. It uses the service clock, temporary identities and generated files. All link state disappears with the service. Remote routing, public certificates, persistent secrets, content screening and production quotas are outside this review.

## How to test

1. Follow the [guest prerequisites](debian-guest.md#start-and-stop). Run `npm run dev -- --server auth-check` for the [Linux link tests](../../server/links_linux_test.go). Wait for cleanup. For interactive checks start `npm run dev -- --server desktop` or the [SMB guest](smb.md#how-to-test) and verify the certificate before opening the [local desktop](https://127.0.0.1:8443/) in Safari.
2. Sign in as Robin. Under **Settings → Sharing**, check that links are off and enable them. In **File Manager → robin → Documents**, select **Field log.txt** and choose **Share file**. Use a fresh test password. Review and cancel. Settings should list no links. Repeat with **1 minute**, check the path and expiration, then choose **Create link**. Copy the link before closing the dialog. Keep the password separate.
3. Open the link in a separate private Safari window. An incorrect password should fail. With the correct password the file should contain the generated trail note. After the deadline the same request should fail.
4. Select **Empty** in **Documents** and choose **Create upload link**. Review the upload-only scope and confirm. In the private window upload a generated file. Refresh File Manager and verify its name and bytes in **Empty**. Repeat with different content under the same name. The original must remain intact. Guests should see no folder contents.
5. Issue fresh links, revoke one in Settings, then disable sharing. Retry both and attempt to create another. All should fail. Re-enable sharing and check that the old links still fail. Sign in as Morgan and verify that access to **inbox** alone gives no sharing controls. Press Enter in the launcher to discard the guest.

## Proof of Done

Application revision `60bc0f8` was built from `216d603`. The disposable Debian checks used fixture SHA-256 `f7840817a320b675a6ff1d9fd0a934bbe3b974f9b5e758726b9270545f79ee9e`. The following results omit credentials, link fragments and management IDs.

| Condition | Download link | Upload link |
| --- | --- | --- |
| Sharing off, or ordinary user with file access | Creation denied | Creation denied |
| Cancelled, stale, expired or replayed confirmation | No new link | No new link |
| Correct password, enabled, before deadline | Only the reviewed bytes | New file in the approved folder |
| Wrong password, revoked, or at expiry | Denied | Denied |
| Disable, then enable again | Old link denied | Old link denied |
| Switch operation or browse neighbouring shares | Denied | Denied |
| Issuer loses access and later regains it | Old link denied | Old link denied |
| Change the saved version or move the destination away and back | Changed bytes denied | Moved destination denied |

- All 58 Linux tests passed in `auth-check`. They include a cookie-free TLS client, the exact expiry boundary, session and role checks, password throttling, a changed inode and in-place edits, and upload sizes at 1 MiB and one byte over.
- Safari 27.2 showed the [download confirmation](../images/link-confirm.webp) with Cancel focused, [upload review in German](../images/link-upload-de.webp), [active links](../images/link-settings.webp) and [guest upload page](../images/link-guest-de.webp). Automation checked fragment removal, an incorrect password, the generated download bytes and filename before OS save, a successful upload, a refused duplicate, revocation and disabling. The guest certificate fingerprint matched the launcher. SafariDriver accepted the temporary certificate for this session.
- A separate unprivileged client in Debian checked the Safari upload in the selected nested folder. A guest without cookies downloaded an SMB-created file and uploaded 65,792 generated bytes. HTTPS and SMB agreed on SHA-256 `120c518a83325c66464701a6ee080302f332bc768ea3f60473b209f1bfb091df`. Traversal, changing the destination, swapping operations, browsing and exact or case-only name collisions failed. Original bytes remained unchanged.
- With the service clock running normally, one-minute links worked before the deadline and failed after it for both operations. Renaming a file away and back through SMB also blocked the old download. Disabling sharing blocked fresh reviews and issued links. Re-enabling restored neither link and produced no extra files.
