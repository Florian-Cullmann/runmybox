# Reference services in isolation

[Issue #38](https://github.com/Florian-Cullmann/runmybox/issues/38) · [APP-04, APP-05, APP-06, CTR-03](../requirements.md#applications-and-virtualization) · [DESK-08](../requirements.md#personal-desktop) · [Q-22, A-10, A-11](../open-questions.md#applications-and-virtualization)

**Catalog decision.** Keep all three out of the reviewed catalog. These are direct installations of pinned upstream images in a test guest. They need service-specific startup and storage rules. The [Store launch path](web-apps.md#access-and-recovery) accepts only two generated, script-free pages. Its access checks and saved window bounds do not extend to these services.

## How to test

Use an Apple silicon Mac with the [guest prerequisites](debian-guest.md#start-and-stop), Go 1.25 or newer, the [UI dependencies](../../CONTRIBUTING.md#local-ui-quickstart) and at least 24 GiB free. Each run downloads six Linux ARM64 images, about 2.3 GB compressed, plus Debian packages. Leave all real data and network settings alone.

1. For checks without Docker run `python3 -B -m unittest discover -s scripts/guest/references`. For the complete noninteractive test run `npm run dev -- --server references-check`. Expect one failed candidate and a healthy previous release per app, a rejected desktop session after logout, successful independent probes and guest cleanup.
2. To repeat with Safari, run `npm run dev -- --server references` instead. Use a trusted single-user test Mac. Only this mode opens temporary Mac loopback ports. Wait for the URLs. Compare the [desktop certificate fingerprint](local-sessions.md#how-to-test) and sign in as **robin** at the [test desktop](https://127.0.0.1:8443/).
3. Open [Service views](http://127.0.0.1:18038/) in a separate tab. Test each frame and its **New tab** link. These are separate HTTP origins over a local VM socket. They bypass the Store installation flow and use the apps' own onboarding and access controls. Do not enter real credentials or connect devices. Do not weaken browser security if a frame stays empty.
4. Close the app views, sign out of the desktop and type `check` in the launcher. Expect HTTP 200 from each page and both DNS transports to return the same test address. Press Enter on an empty line to discard the guest and its files.

## Installation and access

The [download script](../../scripts/guest/references/fetch.sh) pins each platform manifest by SHA-256, preserves its digest with [Skopeo](https://github.com/containers/skopeo/blob/main/docs/skopeo-copy.1.md) and checks it on disk. [Isolation](../../scripts/guest/isolate.sh) disables the network interface before installing Docker and starting any container. [The test](../../scripts/guest/references/run.py) imports the images locally, checks the config ID, OS, architecture and version label, and runs by ID with pulling disabled. Docker 26 cannot import the zstd layers directly. The guest recompresses those layers with gzip and verifies the unchanged config ID.

Each app gets a separate [internal bridge](https://docs.docker.com/reference/cli/docker/network/create/), no default route, no published Docker ports, no devices, no Docker socket and no access to the generated unrelated folder. IP forwarding stays disabled. All three profiles drop capabilities by default and use `no-new-privileges`. The [interactive launcher](../../scripts/guest/desktop.sh) forwards only web ports through SSH. It never binds DNS or DHCP on the Mac.

| Service | Tested settings | Limits |
| --- | --- | --- |
| [Jellyfin](https://jellyfin.org/docs/general/installation/container/) | UID 61001, private writable `/config` and `/cache`, generated read-only `/media`, TCP 8096 forwarded to 18096. The bundled media probe recognized a silent PCM file. Creation beside it failed. | A 96 MiB cache failed the 2 GiB free-space check. The final cache uses the guest disk. No GPU, transcoding, library scan or playback test. |
| [Home Assistant Container](https://www.home-assistant.io/installation/linux/) | UID 61002, private `/config`, Python entry point with package installation disabled, frontend, HTTP and API on TCP 8123 forwarded to 18123. Onboarding worked without privileged mode, host networking, radios or D-Bus. | No LAN discovery or device support inferred. [Bluetooth](https://www.home-assistant.io/integrations/bluetooth/) needs a host adapter, BlueZ and D-Bus. Full management also requires additional capabilities. Host networking, bus access and individual device grants need separate review. |
| [Pi-hole](https://docs.pi-hole.net/docker/configuration/) | Private `/etc/pihole`, random read-only password file, TCP 80 forwarded to 18080. Startup uses container root and FTL runs as UID 1000. The explicit capabilities are CHOWN, DAC_OVERRIDE, FOWNER, KILL, NET_BIND_SERVICE, SETFCAP, SETGID, SETUID and SETPCAP. | Initial block list download required DNS. The offline test initializes the shipped empty database schema. No public resolution or filtering claim. [DHCP](https://docs.pi-hole.net/docker/dhcp/) was off, with no NET_ADMIN grant. No LAN DNS, upstream DNS or DHCP service was changed. |

## Recovery procedure

A clean stop must return zero before copying any state. The original directory remains in place. The test checks paths, modes, numeric ownership and regular file hashes against the trial copy. It rejects symlinks, special files and occupied destinations. The newer release starts on this copy. After its first successful probes the harness deliberately kills it, confirms exit 137 and refuses to promote it. The original must still match before restarting the pinned previous image. No old binary opens the changed files.

All copies exist solely in the disposable Debian guest `lima-review` to test a failed update without risking the original generated configuration.

| Service | Stopped original | Isolated update copy |
| --- | --- | --- |
| Jellyfin | `/srv/references/jellyfin/state` | `/srv/references/jellyfin/trial` |
| Home Assistant | `/srv/references/assistant/state` | `/srv/references/assistant/trial` |
| Pi-hole | `/srv/references/pihole/state` | `/srv/references/pihole/trial` |

Jellyfin uses separate disposable caches. Pi-hole can keep its own configuration revisions under `config_backups/` in each directory. Guest deletion removes everything. The procedure does not protect against host loss, power failure during migration or concurrent user writes. For the separate operator confirmation flow, see [app upgrades and recovery](app-upgrades.md).

## Proof of Done

On 26 December 2026 the interactive launcher ran the code at [7358dda](https://github.com/Florian-Cullmann/runmybox/commit/7358ddad9bb857db1f02ea5b973441058e347ecd) on Apple silicon with Debian 13.8 ARM64, two vCPUs, 4 GiB RAM, 16 GiB guest disk, Docker 26.1.5 with overlay2, Skopeo 1.18.0 and Safari 27.2. The guest fixture SHA-256 was `f7840817a320b675a6ff1d9fd0a934bbe3b974f9b5e758726b9270545f79ee9e`.

| Service | Versions tested in order | Web access | Recovery after the forced stop |
| --- | --- | --- | --- |
| Jellyfin | 12.3 → 12.4 → 12.3 | [New tab](../images/reference-jellyfin-tab.webp) and [cross-origin frame](../images/reference-jellyfin-frame.webp) showed the setup wizard. No frame restriction on that page. | 25 entries unchanged. The configured name and server ID matched. |
| Home Assistant | 2026.12.2 → 2026.12.3 → 2026.12.2 | [New tab](../images/reference-assistant-tab.webp) reached onboarding. `X-Frame-Options: SAMEORIGIN` prevented the cross-origin frame. | 28 entries unchanged. Checked the release marker and Lab configuration. |
| Pi-hole | 2026.11.0 → 2026.12.0 → 2026.11.0 | [New tab](../images/reference-pihole-tab.webp) reached login. `DENY` and CSP `frame-ancestors 'none'` prevented the frame. | 12 entries unchanged. A fresh API login confirmed the local record and disabled DHCP. |

All three protected configuration endpoints returned HTTP 401 without credentials. A second bind failed on 53/TCP, 53/UDP and 80/TCP in the Pi-hole namespace. Port 67/UDP was free. A direct query to that instance returned `192.0.2.123` for `sample.test` over both transports.

The desktop session returned HTTP 401 after logout. The test compared a SHA-256 of `56d4af65701c26df20bd4021eda95b6e830348ce3a746086079fe89285548dc9` for the one-second silent media file before and after the trials. A separate unprivileged client reached all three web pages with HTTP 200 after logout. Container IDs, start times and restart counts matched. These results cover the initial pages and local probes. Full upstream accounts, completed migrations with real workloads, amd64, LAN clients and production upgrades remain untested.

The first full launch exposed a timing issue between the desktop instructions and the TLS listener. The launcher now retries only connection refusal on the first read. A fresh interactive run passed the shared automated checks and the manual probes. The separate noninteractive entry point was not run end to end.

Safari 27.2 showed all three pages in new tabs. Some automated clicks did not create a tab. A separate keyboard pass opened all three links with no opener or referrer. After closing them and confirming desktop sign-out, all three independent probes passed again with the same processes. The launcher discarded the guest and the loopback listeners closed.
