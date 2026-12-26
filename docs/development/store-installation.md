# App Store installation

[Issue #35](https://github.com/Florian-Cullmann/runmybox/issues/35) · [APP-02, APP-03, APP-05, APP-06](../requirements.md#applications-and-virtualization) · [CORE-03](../requirements.md#project-principles-and-operating-context) · [UX-03](../requirements.md#project-principles-and-operating-context)

This disposable review connects the [signed catalog](app-catalog.md) to the [container service](custom-containers.md). It uses generated packages and a temporary review key. Services and their installation records outlive the browser session and end with the guest. The custom installer remains a separate review.

## How to test

Use the [Debian guest prerequisites](debian-guest.md#start-and-stop), Go 1.25 or newer and Safari. Reserve one guest at a time. The launcher fetches the Debian packages before isolating the guest. All installation checks run offline. No host Docker installation, image registry or LAN access is needed.

1. Run `npm run dev -- --server store-check`. Expect failed requests for missing permissions, conflicting access and incomplete images, followed by independent probes after logout, an unchanged data hash and **Guest discarded**.
2. With loopback port 8443 free, run `npm run dev -- --server store`. Follow the [certificate check](local-sessions.md#how-to-test) at [the local desktop](https://127.0.0.1:8443/). Use only this run's credentials. As **morgan**, open **App Store**. Expect no install controls. Sign out.
3. As **robin**, inspect **App Store → Catalog**. **Report** needs a busy guest port. **Timer** lacks a verified manifest. Neither can start. Select **Install** for **Clock** once. Under **Installed**, check the running version, interval and absence of folder access.
4. Return to **Catalog**. For **Field reader**, select **5 s** and **Review access**. Compare the current and requested access. Cancel once. Review again and choose **Allow read access and install**. Under **Installed**, verify the read-only destination. Sign out.
5. In the launcher, type `check` twice, at least five seconds apart. A new client and a guest-only HTTP probe should show increasing ticks for both services and read access only for Field reader. Sign in again, review and confirm **Withdraw access**. The reader stops. Clock keeps running. Press Enter on an empty launcher line to discard the guest.

## What the helper enforces

- The [desktop endpoint](../../server/store.go) authenticates the session and request token under the same lock as directory changes. It sends a session binding and current memberships to an [isolated helper](../../server/containers/helper/store_linux.go) through an inherited socket. The desktop has no Docker access. The browser cannot supply credentials for the helper, definitions, image IDs, mounts or grants.
- The [adapter](../../server/store/installer.go) uses the container manager's installer policy. It accepts only the system source, verifies the cached release and checks revocations, Linux ARM64 support and identity conflicts. A changed release or newly expired metadata invalidates the displayed offer. A warning precedes reuse of expired verified bytes. A shared lock excludes refresh during execution.
- The [image check](../../server/store/image.go) requires the pinned platform manifest, its index when declared, the configuration and one uncompressed layer. Each digest and descriptor size is checked. The layer must match the configuration's diff ID, and the configuration digest must be the actual local Docker image ID. Execution uses that ID with pulling disabled.
- The signed fixture optionally supplies `intervalSeconds` as `1`, `5`, `10` or `required` and can request TCP port 18080 on guest loopback. A real guest-only listener occupies that port. Even if free, publishing is outside this review. Services run with isolated networking, no capabilities, a read-only root and distinct numeric identities. The probe enters only their network namespace.
- The only accepted data request is read-only `field-notes` at `/data/field-notes`. An administrator approves the exact installation, resolved settings and folder separately. The one-use approval expires after two minutes and binds the session, actor, directory, policy and package. Withdrawal uses the existing stop and removal checks. A failed start cleans up only its own instance. An uncertain removal reserves the identity and requires a withdrawal retry.
- A refresh never replaces a service or changes a grant. The catalog flags changed access, other revisions and known revocations. The verified inventory remains available if the cache cannot be read. Upgrades, production signing, broader image formats and additional access types remain outside the [review profile](package-trust.md#installation-and-permissions).

## Proof of Done

The automated review ran on Debian 13 ARM64 with Docker 26.1.5. Starting fixture SHA-256 was `f7840817a320b675a6ff1d9fd0a934bbe3b974f9b5e758726b9270545f79ee9e`. Docker loaded `sha256:508e76f8b7cf7ff83c37c66ba6012ad757d45da59fe5a1ae9e42a2f6027b3c4b`. Both running services reported **1.4.2 r3** in the inventory and the process probes returned version 1.4.2. Image IDs identify this review build.

| Check | Observation |
| --- | --- |
| Missing requirements | The helper rejected Morgan's install, a missing interval, an unapproved read request, occupied port 18080 and a missing manifest. Withholding the layer between review and confirmation blocked the start even with a loaded Docker image. |
| Existing data and service | Only the original Clock container remained after those failures. The generated note retained SHA-256 `886841dbf66743bc59b2fcd735ac789c291a46d10798c91ce84392d16bfa146d`. Its hash also matched after withdrawal. |
| Independent probes | A fresh client after logout found the same Clock instance with ticks increasing from 0 to 1 and no data access. Field reader reported a five-second interval and read access. Docker inspection confirmed a single read-only mount. Replaying approval failed and withdrawal removed only the reader. |

In Safari 27.2 the [restricted account](../images/store-denied.webp) had no installation controls. The administrator used **Install** once for Clock in the [catalog](../images/store-catalog.webp), cancelled the first folder review, then switched to [German during the second approval](../images/store-review-de.webp). Both services [ran with their selected access](../images/store-running.webp). After sign-out the independent probes advanced from 18 to 23 ticks for Clock and from 1 to 2 for Field reader. After signing back in and [withdrawing access](../images/store-stopped.webp), only Clock responded at 37 ticks. The disposable certificates were checked against the launcher fingerprints. The guests were discarded.

For focused checks, run `go test -race ./catalog ./server/containers ./server/store`, `go test ./server -run TestStore` and `npm test -- apps/store`. The [adapter tests](../../server/store/installer_test.go) also simulate a failed start, uncertain removal, changed permissions, stale approvals, tampering and revocation. The [UI tests](../../ui/src/apps/store/Window.test.tsx) check the command sequence and prevent automatic retries.
