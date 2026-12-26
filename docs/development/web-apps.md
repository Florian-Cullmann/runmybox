# Web app launch and recovery

[Issue #36](https://github.com/Florian-Cullmann/runmybox/issues/36) · [APP-02 and APP-04](../requirements.md#applications-and-virtualization) · [DESK-08](../requirements.md#personal-desktop) · [Q-22 and A-10](../open-questions.md#applications-and-virtualization)

This review uses the [App Store](store-installation.md) and [desktop layout](desktop-layout.md) in one disposable Debian guest. Clock supports both opening modes. Field reader blocks framing. Worker has only a health probe.

## How to test

1. Follow the [guest prerequisites](debian-guest.md#start-and-stop). Run `npm run dev -- --server store-check`. Expect the web policy and access checks to pass and the guest to be discarded.
2. Run `npm run dev -- --server store`. Verify the [certificate fingerprint](local-sessions.md#how-to-test) and sign in as **robin** in [Safari](https://127.0.0.1:8443/). In **App Store → Catalog**, install Clock and Worker. For Field reader, select **5 s**, review the generated folder and approve read access. Check [Installed](../images/web-app-installed.webp).
3. Open Clock in a **Desktop window**. Move and resize it. Enter a sample note. Switch to the Store, change Clock to **New tab** and open it. Also follow the tab link for Field reader. Worker should have no launch action. Close the tabs and leave the Clock window open.
4. Sign out. In a separate Safari session on the same Mac, sign in at a smaller window size. Expect Clock to fit, with an empty note. Widen Safari to check the original bounds. **Installed** should retain Clock's tab preference. No tab should open automatically.
5. Close the Clock window, sign out and type `check` twice at least five seconds apart in the launcher. Each independent client should see increasing ticks for all three services. Sign in again to check that the closed window stays closed. Press Enter on an empty launcher line to discard the guest.

## Access and recovery

- The [helper](../../server/store/web.go) accepts only the generated Clock and Field reader profiles from the reviewed source. It checks the current owner's or administrator's inventory, running state and catalog revocations on each read. A [fixed command](../../server/containers/helper/web_linux.go) runs as the service user and reads the root page from that container's loopback interface. The browser supplies no target URL, Docker options or forwarded credentials. Docker publishes no port.
- The [desktop](../../server/web.go) requires a session and request token for metadata. A document requires an authenticated same-origin browser navigation. Both paths use the instance ID and recheck access. The helper accepts only bounded HTML responses with the review's explicit policies. Unknown policies, redirects and malformed responses fail closed.
- The response retains the service's CSP and X-Frame-Options. A separate [sandbox policy](https://developer.mozilla.org/en-US/docs/Web/HTTP/Reference/Headers/Content-Security-Policy/sandbox) restricts both display modes. The additional `frame-ancestors` directive denies framing whenever the service blocks it, including an [X-Frame-Options restriction](https://cheatsheetseries.owasp.org/cheatsheets/Clickjacking_Defense_Cheat_Sheet.html#limitations). The [Store](../../ui/src/apps/store/Web.tsx) keeps a tab link visible even if the policy changes between checking and loading a frame.
- The account saves package IDs for **New tab** and defaults to **Desktop window** where allowed. An open embedded window saves only the opaque service ID alongside normal window data. The desktop never reads form fields or playback state. Closing a view sends no stop command. A separate tab owns its loaded page. Lock or logout blocks new reads and cannot recall already delivered content.

## Proof of Done

On 26 December 2026 the isolated Debian ARM64 review used Docker 26.1.5, starting fixture SHA-256 `f7840817a320b675a6ff1d9fd0a934bbe3b974f9b5e758726b9270545f79ee9e` and generated image `sha256:fbf4118fca432696a325371ab75355492525960b3daa13aa58d27959a9f36b6c`. Both guests had no external routes or host shares during testing. The automatic check denied Morgan both web views and denied the reader after withdrawal.

Safari 27.2 used separate automation sessions on one Mac after a fingerprint comparison. With the [sample note present](../images/web-app-wide.webp), Clock measured 632 × 525 CSS pixels at (670, 163). The [980 × 697 viewport](../images/web-app-compact.webp) fitted it at (348, 126) with an empty note. [Widening Safari](../images/web-app-restored.webp) restored the exact original bounds. The [German Store](../images/web-app-tab-de.webp) retained the tab preference. Morgan saw an empty inventory and inherited no windows.

| Service | Launch result | Independent probes after closing views and signing out |
| --- | --- | --- |
| Clock | Window and [new tab](../images/web-app-tab-clock.webp) | 102 → 115 ticks, no folder access |
| Field reader | `DENY` and `frame-ancestors 'none'` allowed only the [new tab](../images/web-app-tab-reader.webp) | 20 → 23 ticks, read access |
| Worker | No web action | 102 → 115 ticks, no folder access |

Both tabs had an empty referrer and no opener. The closed window stayed closed after sign-in. Both guests were discarded. The checks cover generated, script-free pages on one machine. See the [separate reference app tests](reference-services.md) for upstream services on different origins. Real devices and third-party sign-in through the Store remain unverified.
