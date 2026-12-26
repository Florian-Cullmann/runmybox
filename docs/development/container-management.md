# Container management in Debian

[#33](https://github.com/Florian-Cullmann/runmybox/issues/33) · [CTR-02, CTR-03, APP-05](../requirements.md#applications-and-virtualization), [OPS-01](../requirements.md#system-administration), [CORE-05](../requirements.md#project-principles-and-operating-context).

This review extends [custom containers](custom-containers.md) with two installations of the generated ARM64 service. Each has its own identity, optional private files and optional readiness port. All records and files disappear when the guest is discarded.

## How to test

Use the [custom container prerequisites](custom-containers.md#how-to-test). Run one guest at a time. Only Debian runs Docker. The launcher fetches Debian packages before isolating the guest and imports the sample locally.

1. Run `npm run dev -- --server containers-check`. Expect two different private file hashes, the same pair after rejected changes and restart, denials for unauthorized diagnostics, released ports and **Guest discarded**.
2. Run `npm run dev -- --server containers`. Follow the [certificate check](local-sessions.md#how-to-test) in Safari at [the local desktop](https://127.0.0.1:8443/). Sign in as **robin** with this run’s temporary credentials. Open **Containers → New container**, review the default sample and install it twice.
3. For the first stopped service, approve **Allow field notes**. Under **Storage and network**, select the private volume and port **18080**. Choose **Review settings**, compare **Before** and **After**, then **Apply settings**. Review and confirm **Start**.
4. Try port **18080** on the second installation. Expect **Port in use**. Choose **18081**, enable its private volume and confirm the change. Start it without Field notes. Type `check` in the launcher. Expect one reader with `data read` and another with `data none`.
5. Open **Diagnostics** for each running service. Check CPU, memory, process count and recent log events. In **App console**, run **Check health** and **Check storage**. Expect a responding service and a verified private file. Stop and start one service. Refresh its diagnostics and look for **Private file reopened**.
6. Stop both services. Close the Safari review and press Enter on an empty launcher line to discard the guest.

## Access and retention

- The [manager](../../server/containers/management.go) permits inspection and console commands for the administrator or the installer of that service with a current direct or group grant. A former installer can still stop their service. The helper checks the session deadline again before releasing results.
- Only the administrator can change mappings on a stopped service. [Single-use reviews](custom-containers.md#enforcement) bind both choices to the installation and current policy. The helper validates the candidate at review and confirmation before replacing either setting. Start rechecks the mount and binds the port before Docker runs. A failed start leaves the approved settings intact.
- The private read/write volume at `/state` belongs to the installation’s UID and GID. The launcher creates a separate directory for each identity under a root-owned parent. The [helper](../../server/containers/helper/management_linux.go) checks the directory, owner, mode and mount boundary. No path or other service’s identity is accepted. Stop, withdrawal of Field notes and detachment preserve private files. Reattaching restores access to the same files. The read-only `/data` grant remains separate.
- A port is optional. The helper reserves each configured TCP port (18080–18087) across installations, including stopped services. While running, only guest loopback accepts `GET /health`. The helper checks the sample inside its network namespace and returns an empty 204 or 503. It forwards no request data. Docker keeps `--network=none`. The Mac and LAN have no route to this port.
- The [sample](../../server/containers/sample/diagnostics.go) supports only `health` and `storage` through the console. The helper executes a fixed binary as the service UID inside the running sandbox, with no shell or interactive input. It verifies the returned identity and [filters results](../../server/containers/diagnostics.go) to fixed codes. The desktop receives numeric resource readings and recognized timestamped events from the last eight stdout lines. Only the generated sample enables a bounded Docker log, private storage, the console and readiness ports. No environment, raw log text, file contents or command errors are returned.

## Proof of Done

On 26 December 2026 the implementation at `c4fa80a` on `3341ac1` ran on Debian 13 ARM64, Docker 26.1.5 and fixture SHA-256 `f7840817a320b675a6ff1d9fd0a934bbe3b974f9b5e758726b9270545f79ee9e`. Independent Docker inspection verified the images, distinct identities, read-only roots, mount sources and absence of Docker port bindings.

| Service | Approved configuration before and after restart | Private file SHA-256 before and after |
| --- | --- | --- |
| 61001 | Field notes read-only, private volume, TCP 18080 | `360ec4bd836b67687a7bd974ea12250aaa548b47ccfd25a82304f621a813679e` |
| 61002 | Private volume, TCP 18081 | `f93051b4e69dd7bb23400b15f96eee1f5e45369ae9310b5c8434216ad29ecc0f` |

The [guest check](../../scripts/guest/containers.py) compared both records after a rejected change and restarted 61002 while 61001 remained live. It verified the retained file, detached it, checked that the console could no longer see it and reattached it. Stop and grant withdrawal released both ports.

| Attempt | Result |
| --- | --- |
| Another installer’s diagnostics or console, former installer’s own diagnostics or console, non-admin mapping change | HTTP 403 |
| Arbitrary path, traversal, desktop port or unlisted command | HTTP 400 |
| Duplicate port, port taken between review and confirmation, changed directory permissions, busy port at start | HTTP 409, previous configuration and both files intact |

In Safari 27.2, the [settings review](../images/container-settings.webp) showed the exact volume and port change before confirmation. [Both services](../images/container-pair.webp) ran with separate ports. An independent guest probe reported `data read` for 61001 and `data none` for 61002. A [conflicting port](../images/container-port.webp) left 61002 on 18081. The [first console](../images/container-diagnostics.webp) verified readiness. The [German console after restart](../images/container-restart-de.webp) verified the second private file, and the log showed it had reopened. The automation session accepted the temporary certificate after a separate fingerprint check. Both services stopped and the launcher discarded the guest.

The [policy tests](../../server/containers/management_test.go) cover review binding, expiry during inspection and rejection of raw diagnostic output. The [UI tests](../../ui/src/apps/containers/Window.test.tsx) cover confirmation, conflicts, translated log events and clearing results after denial. These checks cover container restarts within one guest. They do not establish persistence across guest replacement, general shell access or LAN publishing.
