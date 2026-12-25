# Review local sign-in

The [#16](https://github.com/Florian-Cullmann/runmybox/issues/16) review serves the compiled desktop and its session API from a disposable Debian guest. The standard [UI preview](../../CONTRIBUTING.md#local-ui-quickstart) still runs independently without authentication.

## How to test

Use the [guest prerequisites](debian-guest.md#start-and-stop), **Go 1.25 or newer** and a free local TCP port 8443. Use a trusted Mac with no unrelated HTTPS services on the same host. [Cookies do not isolate ports](https://www.rfc-editor.org/rfc/rfc6265.html#section-8.5). The first build and image download may need internet access. After boot, the launcher disables the guest network interface and verifies that the guest has no external routes or host mounts.

1. From the repository root, run `npm run dev -- --server desktop`. Wait for the certificate fingerprint, address and temporary credentials. Keep this terminal private.
2. Open [the local desktop](https://127.0.0.1:8443/) in Safari. The guest creates a fresh self-signed certificate. Compare its SHA-256 fingerprint with the terminal before proceeding for this review only. Stop if they differ or you cannot verify it. Do not install a trusted root or change system trust settings.
3. Change the language at the bottom right and check that the date and field labels follow it. Switch back to English. Enter **robin** and an incorrect password, then press Enter. Expect a generic message and a cleared password field. Try the temporary password printed for **robin** by the launcher and select the arrow in the password field. Never save it or include it in a report.
4. Open File Manager. The taskbar shows **robin**. In **robin → Documents**, [rename a file](smb.md#file-manager) and reload the page. Sign-in and the [window layout](desktop-layout.md) should survive. File Manager reopens at **Shares**. Return to **Documents** to verify the new name. Open the desktop in a second tab.
5. Try [locking both tabs](#lock-the-desktop), then select **Sign out** beside the account name and confirm. Both tabs should return to sign-in. Visit the desktop URL again. It should still require sign-in.
6. Press **Enter** in the terminal and wait for the guest to be discarded. The next run creates new credentials. See [interrupted cleanup](debian-guest.md#repeat-a-review) if needed.

For an automated review, run `go test ./...` on the host. Run `npm run dev -- --server auth-check` separately to test the same handlers with the compiled UI in isolated Debian. Expect the session and [folder access tests](folder-access.md#proof-of-done) to pass and the guest to be discarded. The expiry tests advance a test clock without changing system time.

## Lock the desktop

[Issue #79](https://github.com/Florian-Cullmann/runmybox/issues/79) covers DESK-17 and the saved layout part of DESK-06. **Lock desktop** covers all tabs and windows sharing the current session cookie. A separate sign-in on another device or in a different browser profile remains active, even for the same account. SMB clients and external sites have their own sessions.

1. In two Safari tabs sharing a sign-in, preview a generated file and open Notes. Enter sample text. Choose the padlock on the taskbar or in [Apps on a phone](phone.md) and confirm. Wait for **Desktop locked** before leaving. If the server cannot confirm the lock, reconnect and retry.
2. Both tabs should hide the desktop, account name and file contents. Reload or open the desktop in another tab. Expect the same password-only screen. A wrong password should clear the field and leave the desktop hidden.
3. Enter the original account's password. The desktop should reopen the [last saved layout](desktop-layout.md). File Manager starts at **Shares** and Notes opens empty. Lock again, choose **Sign out** and sign in as the other account. Only that account's windows should appear.
4. Lock **morgan** and use an independent **robin** session to [disable the account](folder-access.md#how-to-test). The old form must no longer unlock. Reload to sign in again.

Locking hides the desktop immediately and cancels pending layout saves without waiting for them. Unsaved input and unconfirmed layout changes can be lost across all covered tabs. Operations already authorized on the server may finish. Review the result after unlocking before repeating a change. [Editor drafts](https://github.com/Florian-Cullmann/runmybox/issues/25) and a policy for long-running transfers remain open.

## What is protected

The [Go service](../../server/http.go) checks the expected HTTPS host, validates the session and checks the current desktop grant before returning desktop HTML or session details. The compiled assets and sign-in page are public. They must contain no private user data. The [access model](server-access.md#desktop-service-contract) describes future file and administration operations.

| Request | Behavior |
| --- | --- |
| `GET /login` | Show the password-only form for a locked session. Otherwise issue or reuse a five-minute anonymous cookie and matching request token. Reload a stale form. |
| `POST /api/v1/session` | Verify credentials and replace the anonymous session and any previous browser session with a new handle and token. Five failed attempts in a minute trigger a temporary pause across the guest, including attempts under different usernames. |
| `GET /` and `GET /api/v1/session` | Require desktop access. An invalid session redirects the page to sign-in and returns 401 on the API. A withdrawn grant returns 403. Reads leave the idle deadline unchanged. |
| `POST /api/v1/session/activity` | Renew the idle deadline after user input. The desktop sends at most one renewal per minute. Focus checks use a read. |
| `POST /api/v1/session/lock` | Block protected requests, discard pending confirmations and retain the current expiry deadlines. The desktop URL redirects to the lock screen. Protected APIs return 401. |
| `POST /api/v1/session/unlock` | Verify the locked account's password and current desktop access with the sign-in attempt limit. Success replaces the session handle and request token. Expired or revoked sessions require a new sign-in. |
| `DELETE /api/v1/session` | Invalidate the handle on the server and expire the cookie. A user who lost the desktop grant can still sign out. Retry a failed sign-out after reconnecting. |

All changes require a matching origin and a session-bound request token. The [session store](../../server/sessions.go) keeps signed handles and deadlines in memory. Cookies are host-only, Secure, HttpOnly and SameSite Strict. The review uses a 30-minute idle timeout and an eight-hour absolute limit. A restart invalidates all sessions. The service derives a salted verifier with [Go's PBKDF2](https://pkg.go.dev/crypto/pbkdf2) and 600,000 HMAC-SHA-256 iterations following the [OWASP work factor guidance](https://cheatsheetseries.owasp.org/cheatsheets/Password_Storage_Cheat_Sheet.html#pbkdf2).

## Account and service boundaries

- **Desktop users.** The launcher prints separate credentials for **robin** (account administrator) and **morgan** (ordinary user). The [Settings review](folder-access.md) uses local password verifiers. It never authenticates against Linux or assumes the identities of the similarly named Linux fixtures. A desktop login grants no shell, SSH or administrative access. File Manager reads [authorized guest shares](smb.md#file-manager) over HTTPS.
- **Service.** The [launcher](../../scripts/guest/desktop.sh) uses guest privileges for setup. It runs the service as a dedicated non-login user with no effective capabilities and with privilege gains disabled. It cannot read the private or team fixture directories and has no Docker socket. Only the interactive review forwards guest loopback to Mac loopback via SSH over the VM socket.
- **Open work.** The [SMB review](smb.md) tests fixed local identities. Provisioning a distinct OS identity for each RunMyBox account remains part of the [proposed mapping](server-access.md#request-paths). [First setup and service restarts](persistent-accounts.md) have a separate review. Certificate rotation, recovery after storage loss and production timeouts remain open under [Q-13](../open-questions.md#files-and-permissions) and [Q-29](../open-questions.md#development-and-testing).

## Proof of Done

### Desktop lock

On 25 December 2026 Safari 27.2 used the compiled UI and the Go HTTPS test server on loopback. Two tabs hid a generated private note from Settings, an unsaved Notes entry and Stopwatch. The [lock screen](../images/session-lock.webp) showed no account or window details. Reload, direct navigation and a wrong password kept it locked. Correct authentication restored the three window positions and sizes without the note contents. Signing out from the lock screen allowed the other account to open its own empty desktop. Revoking that account in the test fixture prevented unlock.

The [Go tests](../../server/lock_test.go) received 401 for session, activity, layout, account and folder requests while locked. The old handle stayed invalid after unlock. A separate session for the same account retained access. [UI tests](../../ui/src/session/Lock.test.tsx) covered browser page restoration, suspended tabs, failed lock requests and pending saves. This run excluded the Debian guest and SMB.

### Local sign-in

On 24 December 2026 the isolated Debian 13 ARM64 guest passed the TLS login, protected page, logout and replay checks. Handler tests rejected unsigned, modified and expired sessions, missing or mismatched request tokens, unexpected origins and access after permission withdrawal. The running service had no effective capabilities, no extra groups and no external routes.

Safari 27.2 showed the [sign-in page](../images/session-login.webp), displayed a [localized error in a narrow window](../images/session-login-de.webp) after an incorrect password, loaded the [desktop and sample files](../images/session-desktop.webp), retained authentication across reload and returned both tabs to sign-in after logout. The automated browser session accepted the disposable certificate for this run. A separate HTTPS check trusted only the guest certificate and confirmed the redirect. These checks cover local sign-in on an isolated guest. They do not establish production trust, SMB access or persistent user data.
