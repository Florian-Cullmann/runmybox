# Custom containers in Debian

[#32](https://github.com/Florian-Cullmann/runmybox/issues/32) · [APP-02, APP-03, APP-05, CTR-01](../requirements.md#applications-and-virtualization), [ACCESS-02](../requirements.md#access-and-sharing), [CORE-05](../requirements.md#project-principles-and-operating-context).

**Scope.** This disposable review runs a local operator image under the [package policy](package-trust.md). Installation records last for the helper's lifetime. They survive desktop logout and browser closure. Discarding the guest removes everything. There is no registry pull, catalog installation, update, elevated permission or published web interface.

## How to test

Use the [guest prerequisites](debian-guest.md#start-and-stop), Go 1.25 or newer and a free loopback port 8443 for the interactive review. Run one review at a time. Each fresh guest downloads Debian packages and installs them only after network isolation. The launcher imports a [generated sample](../../server/containers/sample/main.go) from a static binary in Debian. No Docker installation on the Mac is needed.

1. Run `npm run dev -- --server containers-check`. Expect denial of an unauthorized install and a host mount, successful probes after logout, removal on revocation, a restart without data, then **Guest discarded**.
2. Run `npm run dev -- --server containers`. Follow the [certificate and sign-in checks](local-sessions.md#how-to-test) in Safari at [the local desktop](https://127.0.0.1:8443/). Use only the temporary accounts printed by this run. As **morgan**, open **Containers** and check that installation is unavailable. Sign out.
3. As **robin**, open **Containers → New container**. Leave the local sample image selected. Choose **1 s**, switch to **Compose JSON** and add `"volumes": ["/:/data:ro"]` alongside `"image"`. Choose **Review installation**. Expect rejection with the text intact. Remove the field and return to **Guided setup**. The interval stays selected.
4. Choose **Review installation**, verify the image ID, revision and access, then **Install this version**. The new service is stopped. Review and confirm **Allow field notes** separately. Review and confirm **Start**. Close and reopen Containers. Expect **Running**.
5. Close the Safari review window. In the launcher terminal type `check` and press Enter. Repeat after two seconds. A new HTTPS client checks the service and a guest-only probe reports increasing ticks and `data read`.
6. Sign back in as **robin** if needed. Review and confirm **Withdraw access**. Expect **Stopped**. Start again and type `check` in the terminal. Expect `data none`. Stop the service and press Enter on an empty launcher line to discard the guest.

Under **Installers**, try allowing **morgan** directly or granting **Field team**. Review the affected accounts before confirming. Remove Morgan from the group in [Settings](folder-access.md#how-to-test) to test membership changes. A direct grant still applies after signing in again. With no remaining grant, new installations and starts are denied.

## Configuration comparison

| Guided setup | Restricted Compose JSON |
| --- | --- |
| Local sample ID | `services.app.image` holds the exact local SHA-256 ID |
| Fixed platform | `services.app.platform` equals `linux/arm64` |
| Sample interval of 1, 5 or 10 seconds | `services.app.environment.INTERVAL_SECONDS` as a string. Image default omits the entire environment. |

Both modes submit JSON text to [one parser](../../server/containers/definition.go). Switching back to the form requires successful server validation. The revision is SHA-256 over the canonical typed definition, independent of JSON whitespace and key order. An edit creates a new installation with a fresh identity and no grants. The service runs the image entry point with no host commands or interpolation. The parser rejects duplicate keys, additional services and unsupported fields including includes, builds, files, volumes, commands, devices, capabilities, networks and ports.

A pinned repository such as `registry.example.invalid/demo/gallery@sha256:` followed by 64 lowercase hex characters validates as interchange with [#34](https://github.com/Florian-Cullmann/runmybox/issues/34). Repository names, including the registry, are limited to 255 bytes (327 with the digest). This guest can run only an already imported local `sha256:` image ID. It lacks verified registry manifests. Missing images, wrong platforms and declared image volumes block execution. A successful parse grants no authority.

## Enforcement

- The [desktop endpoint](../../server/containers.go) checks the authenticated session, request token and origin for changes. It serializes requests with logout, locking and [directory changes](folder-access.md). Only the launcher supplies the private socket pair. The desktop supplies the account, current membership list, session binding and expiry through that channel. It has no Docker access. The helper receives no password, cookie or browser-selected identity.
- The [helper](../../server/containers/helper/main.go) alone holds Docker group access. It [checks](../../server/containers/manager.go) the current directory and its own user and group grants. The initial explicit installer is Robin, the disposable administrator. Reviews last two minutes, are single-use and bind the actor, session, action, target, definition, policy and directory revisions. The helper rechecks the local image at installation and start. Cancellation, expiry, logout and stale approvals cannot execute changes.
- Each installation has a separate numeric UID and GID. The guest accommodates eight installations, with a read-only system, no external network, no published ports by default, dropped capabilities, no privilege gains and bounded CPU, memory and process counts. **Stop** removes the runtime container and its temporary state. **Start** uses the saved revision and current grant. For private volumes, guest-only readiness ports and diagnostics, see [Container management](container-management.md).
- Robin can approve **Field notes** by its managed ID only for a stopped installation. The grant covers one root-owned, read-only generated directory at `/data`. The helper validates its single file, ownership, permissions, links and mount boundaries before a nonrecursive read-only bind. No arbitrary path or SMB share is accepted. Withdrawing the grant blocks restart, removes the running instance including open descriptors and verifies absence. If removal cannot be confirmed, the helper attempts to pause the reader. Access may persist until removal succeeds. Retry the pending withdrawal or discard the guest. Previously delivered bytes cannot be recalled.
- An installer's session and an app's grant are independent. Removing the last installation right signs out affected users and blocks new installs and starts. It does not withdraw the app's separate access. The sample has no user-facing web interface. Its probe listens only on loopback inside its own network namespace. The guest verifies the actual process, image, mount, mode and response without passing a session to the app.

## Proof of Done

On 25 December 2026 the implementation at `c0a0c1a` on `7b51b5b` ran in Debian 13 ARM64 with Docker 26.1.5. The starting fixture SHA-256 was `f7840817a320b675a6ff1d9fd0a934bbe3b974f9b5e758726b9270545f79ee9e`. Image IDs are per import. The isolated guest had no host shares or external routes. The desktop account could neither control Docker nor read the generated folder directly.

| Check | Observation |
| --- | --- |
| [Installation rights](../images/containers-rights.webp) | Morgan received HTTP 403 for installation and self-grant. Group authorization allowed installation. Removing the sole grant blocked the next install. Withdrawing the direct grant invalidated the active session. |
| [Denied mount](../images/containers-denied.webp) | A host mount returned 400. An image declaring its own volume returned 409. Neither created a container. An installer could not approve data and an arbitrary folder ID failed even for Robin. |
| [Separate approval](../images/containers-grant.webp) | Installation alone left no running container and no grant. A second authenticated client after logout verified a live reader, ticks 0 then 1 and a read-only mount. Withdrawal removed the reader. A fresh start had no mount and reported `data none`. |

In Safari 27.2, [guided setup](../images/containers-guided.webp) and [German JSON editing](../images/containers-json-de.webp) preserved the same image, platform and one-second interval. A 255-byte pinned repository name round-tripped. A 256-byte name failed validation. After closing and reopening the [management window](../images/containers-running.webp), then closing Safari's automation session, independent probes returned ticks 0 and 2 with read access. After withdrawal and a new start the probe returned `data none`. The automation session accepted the disposable certificate after a separate fingerprint check. Both guests were discarded.

The [policy tests](../../server/containers/manager_test.go) cover cancellation, replay, stale grants and failed removal. The [HTTP tests](../../server/containers_test.go) cover session binding, lock, logout and membership changes. The [UI tests](../../ui/src/apps/containers/Window.test.tsx) cover editing, explicit confirmation, denied controls and cancellation. The existing session and SMB reviews also passed with the same starting fixture.
