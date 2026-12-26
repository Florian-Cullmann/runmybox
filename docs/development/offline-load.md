# Offline workload with one to five active accounts

[Issue #49](https://github.com/Florian-Cullmann/runmybox/issues/49) · [CORE-01–04, HOST-01 and UX-02](../requirements.md#project-principles-and-operating-context) · [TEST-05](../requirements.md#contribution-and-development) · [Q-03, Q-04 and A-02](../open-questions.md#scope-and-distribution)

This experiment measures the local desktop, signed SMB3 and an installed Docker service across a Debian restart. The client mix, pacing and sample sizes are provisional. The project has no agreed response targets or user ceiling.

## How to test

Use the [Apple silicon guest setup](debian-guest.md#start-and-stop), 24 GiB free, Go 1.25 or newer and cached Go and [UI dependencies](../../CONTRIBUTING.md#local-ui-quickstart). Keep the Mac awake and the shared guest slot free. The full run also needs an already authorized SafariDriver, a free Safari automation session and TCP 8443 on loopback. The launcher creates and discards a new guest with generated data only.

1. From the repository root run `node --test scripts/guest/workload/metrics.test.mjs` to check the matrix and calculations without a guest.
2. Run `./scripts/guest/workload.sh`. For a short Safari check, add `--quick` to repeat the three-round reference after reboot. If Safari is busy, leave the other session alone. Use `./scripts/guest/workload.sh --api-only` for the full server checks without a browser or host tunnel. The JSON rows report `"safari":false` and omit browser timings. Prefix any command with `RUNMYBOX_WORKLOAD_RAW=1` for individual measurements and resource samples. Record the revision, fixture hashes and both sets of seven JSON rows. Keep local logs private.
3. Expect the same files and installed container after a cold restart. The three desktop-only accounts must retain nonzero layout revisions. Look for both backup test passes, an intact recovery from B and `Workload guest discarded.` A missing sample, a changed access decision, incorrect bytes, a service restart during a phase or an isolation failure stops the check.

## Workload

The [launcher](../../scripts/guest/workload.sh) uses the [persistent LAN setup](persistent-lan.md#boundaries) with two vCPUs and 4 GiB RAM. It performs the one-time setup offline, checks the guest certificate and fetches the authenticated desktop and its linked local assets. The full run uses a temporary Safari session on each boot. SafariDriver accepts the test certificate for its session only. No system trust changes are needed.

Each phase starts with 15 seconds of idle sampling. Every five seconds, the [host](../../scripts/guest/workload/host.mjs) starts a Safari action and the [peer](../../scripts/guest/workload/client.py) releases its active workers together. Each row adds one identity. Logins happen before sampling.

| Active accounts | Additional work in each round |
| ---: | --- |
| 1 | Hazel checks the desktop layout, lists inbox and verifies a 512 KiB HTTPS download. In the full run Hazel also keeps Notes open in Safari, opens File Manager, opens inbox, checks Peer.bin and closes File Manager. |
| 2 | River uses SMB only. Write a new 512 KiB private file and verify the preceding file. Verify the last write at shutdown. |
| 3, 4, 5 | Add Aspen, Birch and Cedar in turn. Each uses a separate HTTPS session to read, change and verify its own desktop theme. |

Only Hazel and River are enrolled for files. The [LAN registration](../../server/lan_linux.go) accepts exactly two names in this review. The extra three users operate the desktop API and must see no shares. River has a local account, with no browser session or desktop API requests during the workload. Idle connections and additional sessions for the same person do not increase the count.

The first boot provides a short local reference with three rounds per row. The second runs 24 rounds per row. Each phase ends with 15 seconds of idle sampling after the backup or restore. Both phases are isolated. There is no live internet control.

## Reading the measurements

- The [Safari probe](../../scripts/guest/workload/safari.mjs) uses DOM clicks and a mutation observer. `windowMs` runs from the shortcut click until the focused frame has a width. `listMs` runs from the same click until the inbox row for Peer.bin has a width. `closeMs` measures removal of the window. `hidden` counts samples that Safari reported as hidden. These timings exclude the driver round trip and do not measure displayed frames or physical input lag.
- `entriesMs` and `httpsMs` time the authenticated list and file requests from the peer, including TLS. `layoutMs` pools the additional users' read, write and verification cycles. The [calculations](../../scripts/guest/workload/metrics.mjs) report nearest-rank p50 and p95 in milliseconds. With three observations p95 is the slowest sample.
- SMB throughput divides the bytes in each direction by time inside the corresponding SMB operations. It excludes the five-second pacing gaps. The client shares the guest kernel with the server, so this measures neither a physical network nor maximum sustained throughput.
- CPU is the busy fraction across all cores over a row, with guest I/O wait counted as idle. Samples at row boundaries and after each round record the macOS pressure level and swap, Debian available memory and swap, and cumulative guest memory stall time from `/proc/pressure/memory`. Host readings include other applications.

## External dependencies

The pinned Debian image and signed Debian packages for Samba and Docker must be available during preparation. The host builds use cached dependencies. After the download the launcher disables the guest network interface before installation. The management connection uses a VM socket. On reboot the management interface has no configured internet gateway and is disabled again before opening shares.

The [guest supervisor](../../scripts/guest/workload/guest.py) checks routes and service identity after each row. SMB binds only to the private virtual link. The HTTPS tunnel binds only to host loopback. Guest links are absent from this profile. See the [separate sharing review](share-links.md) for operator opt-in and withdrawal.

The generated [Docker service](../../server/containers/sample/main.go) runs without networking, published ports, extra capabilities or a writable root filesystem. The launcher starts the same installed container after reboot and checks its private state and local health endpoint. [Backup recovery](../../server/backup/fault_recovery_linux_test.go) uses generated reports, surveys, settings and a ledger checkpoint in the same guest. Separate directories on the guest disk stand in for destinations A and B. The recovery process can read only B among these inputs.

## Proof of Done

On 26 December 2026 two independent runs used base revision `37e4585` plus this harness. The host was an Apple M4 Pro with 14 logical CPUs, 24 GiB RAM, macOS 27.2.1 and Lima 2.3.1. Each fresh Debian 13.8 ARM64 guest ran Linux 6.12.118, Samba 4.22.11 and Docker 26.1.5. The longer run used `--api-only`. The second used `--quick` with dedicated Safari 27.2 sessions.

| Generated data | SHA-256 |
| --- | --- |
| [Guest fixture](../../scripts/guest/fixtures.sh) | `f7840817a320b675a6ff1d9fd0a934bbe3b974f9b5e758726b9270545f79ee9e` |
| Peer.bin and each 524,288-byte SMB sample | `33bc8aab40703678c3ebe94d2dd8f2afff285dd901f9234e841e4679f8204fd5` |

### API-only measurements

The isolated reference covered 105.065 s, including 75.041 s of paced load. After the cold boot the isolated intervals totalled **630.055 s**, including **600.042 s of paced load**. These sums exclude setup, reboot, probe and recovery gaps. The [individual samples](offline-load-samples.csv) contain the raw operation times and five-second resource samples. Round zero starts each interval. CPU, host swap and guest stall columns give differences since the preceding sample. Empty cells indicate operations outside that round.

All 135 rounds verified the list and 512 KiB download. The 108 SMB rounds read and wrote 54 MiB in each direction. The three desktop clients completed 162 layout changes with readback. The short first-boot sample includes the first timed SMB write. Different sample counts and concurrent host activity limit direct comparisons.

| Boot | Active | List p50 / p95 (ms) | HTTPS p50 / p95 (ms) | Layout p50 / p95 (ms) | SMB read / write (MiB/s) |
| --- | ---: | ---: | ---: | ---: | ---: |
| First | 1 | 1.42 / 1.61 | 1.48 / 2.74 | — | — |
| First | 2 | 1.04 / 1.23 | 1.28 / 1.49 | — | 207.93 / 12.81 |
| First | 3 | 1.09 / 1.92 | 2.70 / 3.51 | 12.71 / 16.95 | 210.76 / 42.76 |
| First | 4 | 2.95 / 3.97 | 1.21 / 4.55 | 16.30 / 18.08 | 256.15 / 55.59 |
| First | 5 | 5.20 / 8.33 | 2.05 / 2.85 | 17.55 / 28.01 | 231.88 / 50.01 |
| Restart | 1 | 1.34 / 1.82 | 1.38 / 2.16 | — | — |
| Restart | 2 | 0.75 / 1.20 | 0.93 / 1.78 | — | 252.61 / 46.70 |
| Restart | 3 | 1.61 / 3.06 | 1.82 / 3.59 | 14.91 / 23.05 | 244.63 / 48.73 |
| Restart | 4 | 2.45 / 5.54 | 2.93 / 6.84 | 10.51 / 26.85 | 250.60 / 49.42 |
| Restart | 5 | 2.66 / 5.22 | 2.17 / 4.60 | 10.26 / 26.85 | 271.79 / 50.50 |

Resource pairs show the first boot followed by the restart. macOS pressure was already at level 2 before the reference load and returned to 1 during the two-account run after restart. Host swap fell by 16 MiB across the sampled rows of each phase. Guest swap stayed at zero. The guest recorded 1 µs of memory stalls at idle after restart and none under load.

| Active | Host CPU (%) | Guest CPU (%) | Minimum available guest RAM (MiB) |
| --- | ---: | ---: | ---: |
| Idle | 11.30 / 21.39 | 0.20 / 0.03 | 3568.00 / 3603.33 |
| 1 | 14.97 / 14.87 | 0.23 / 0.23 | 3550.33 / 3592.57 |
| 2 | 13.07 / 12.69 | 0.23 / 0.28 | 3535.81 / 3553.07 |
| 3 | 24.10 / 13.22 | 0.43 / 0.32 | 3544.59 / 3564.13 |
| 4 | 21.80 / 11.98 | 0.27 / 0.33 | 3530.78 / 3558.51 |
| 5 | 13.24 / 10.98 | 0.33 / 0.33 | 3523.70 / 3540.57 |
| After load | 24.02 / 11.54 | 0.17 / 0.07 | 3541.53 / 3540.16 |

### Safari measurements

The [short Safari run](offline-load-safari.csv) measured three rounds per account count on each boot. Isolated sampling covered 105.054 s before and 105.046 s after reboot, including 75.041 s and 75.028 s of paced load respectively. Safari reported a hidden tab for all 30 interactions. **These are DOM timings.** The list time includes opening File Manager, fetching share metadata and opening inbox. The first measured round includes the first File Manager launch on each boot. The longer API run had no browser workload.

| Boot | Active | Window median / max (ms) | List median / max (ms) | Close median / max (ms) | Host / guest CPU (%) |
| --- | ---: | ---: | ---: | ---: | ---: |
| First | 1 | 5 / 14 | 192 / 350 | 7 / 11 | 11.53 / 0.30 |
| First | 2 | 5 / 5 | 124 / 214 | 8 / 12 | 12.66 / 0.30 |
| First | 3 | 8 / 8 | 37 / 128 | 7 / 10 | 12.30 / 0.30 |
| First | 4 | 11 / 13 | 113 / 132 | 8 / 10 | 10.95 / 0.40 |
| First | 5 | 5 / 12 | 147 / 157 | 3 / 4 | 11.98 / 0.37 |
| Restart | 1 | 6 / 16 | 200 / 397 | 6 / 23 | 12.11 / 0.30 |
| Restart | 2 | 4 / 5 | 87 / 197 | 4 / 4 | 10.75 / 0.33 |
| Restart | 3 | 5 / 5 | 26 / 117 | 4 / 6 | 10.84 / 0.40 |
| Restart | 4 | 6 / 6 | 131 / 209 | 5 / 11 | 11.11 / 0.37 |
| Restart | 5 | 4 / 4 | 149 / 398 | 5 / 8 | 11.94 / 0.53 |

After restart, guest CPU rose from 0.13% at idle to 0.53% with five active accounts and returned to 0.17% after the workload. At least 3,562 MiB remained available in the guest during those five rows. The CSV includes SMB, HTTPS, layout and resource samples from the same rounds. Neither run measured foreground rendering or the full ten-minute workload with Safari.

### Offline checks

- The boot ID changed. The test rechecked both filesystem identities, signed in locally, fetched the bundled assets and verified the files via both protocols. The three desktop-only layouts retained nonzero revisions. Cross-account reads stayed blocked. The links endpoint returned 404. Signed-out API sessions received 401.
- The guest started the existing Docker container with its original private marker. The probe checked its health, identity, start time and restart count before and after the load. Neither the service nor the peer had an internet route.
- The [overwrite test](../../server/backup/fault_recovery_linux_test.go) created two generated captures before reboot. After reboot, B restored the report, Surveys folder, settings and ledger. Six entries matched the original hashes or directory type, ownership, permissions and modification times. The unselected CSV stayed absent. The guest discarded both captures and all generated files on exit.

### Test archive paths

Each disposable Debian guest `lima-review` created two local versions during setup and two backups to check recovery from B without access to the source or A. The final path is the same B archive mounted read-only. Both guests and all test data were discarded.

- `/srv/workload-capture/source/versions-Reports/0bdb2a40bd907a329b17383013e06342a654d96716b802e617f1be3419aa8495.json`
- `/srv/workload-capture/source/versions-Surveys/b0b50ab8f000b20a093d1c0ffa8fadde2eabfbeab82314d03ddd18b8cda0c8be.json`
- `/srv/workload-capture/A/744e81e396b78d4decf586131b0a5404202800f157357ba6643fb3f5b54dbc76.json`
- `/srv/workload-capture/B/667f039a841a3af2a1264f0f703ab3b92bced2d9d6eb49bddeecd917ebf1f1a3.json`
- `/srv/workload-restore/B/667f039a841a3af2a1264f0f703ab3b92bced2d9d6eb49bddeecd917ebf1f1a3.json`

### Limits

The exercised paths required local credentials only. No payment, activation, online lease or hardware eligibility check appeared in the tested sign-in, file and layout paths. The review has deliberate fixture limits, including two enrolled file users, an 8 MiB file limit, a one-day test certificate and [session expiry](../../server/sessions.go). A short run on one guest cannot establish indefinite use or rule out restrictions in other components.

The service check covers the generated sample started by the harness. It does not cover automatic app startup, the [three upstream services](reference-services.md), remote destinations, catalog refresh, real external links or missing external downloads in the UI. Physical clients, a live connected comparison, heavier sustained traffic, longer outages and owner-approved targets remain open under [Q-03, Q-04 and A-02](../open-questions.md#scope-and-distribution).
