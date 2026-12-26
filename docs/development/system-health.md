# Local system warnings

Open **Settings → System health** on an administrator desktop. The [Settings module](../../ui/src/apps/settings/modules/health/Panel.tsx) shows each resource, its latest state and the next step for active problems. Search Settings for “warnings” or “backup”. This review covers [#44](https://github.com/Florian-Cullmann/runmybox/issues/44), [OPS-01 and OPS-02](../requirements.md#system-administration), [UX-03 and CORE-03](../requirements.md#project-principles-and-operating-context).

## Warning policy

The owner approved these signals and local channels for the first test under [Q-19](../open-questions.md#operations). The desktop checks immediately after sign-in and every three seconds while mounted. It reports a failure on the first observation. **Refresh** requests a new reading.

| Signal | Warning | Critical | Recovery |
| --- | --- | --- | --- |
| Storage used | 90% to below 98% | 98% or more | Below 90% |
| Missing drive | — | Drive unavailable | Drive available |
| Service failure | — | Service check failed | Check succeeds |
| Backup failure | — | Backup failed | Backup succeeds |

The [notification center](notifications.md) and banner are on by default. Turn off **Show warnings and recoveries on the desktop** to keep checks in Settings only. This choice follows the [account layout](desktop-layout.md) and its save and conflict rules. There are no external channels.

- Reading or dismissing a desktop message leaves the incident active. The same reading does not create another message.
- **Acknowledge** clears the desktop warning for that operator. Settings keeps the severity and guidance visible. A change of severity or a new incident needs a new acknowledgement.
- A healthy reading after a fault shows **Recovered** with the transition time. Missing measurements keep unresolved faults marked **Last known state**. A stale warning cannot be acknowledged.
- The [Go service](../../server/health.go) keeps one latest transition per resource and acknowledgements in memory until restart. It checks the session, token and administrator role on every request. Reads leave the session deadline unchanged. Alerts use fixed resource labels and bundled translations. No credentials, account names, device identifiers, paths or helper errors appear in them.

## Signal sources

| Mode | Inputs |
| --- | --- |
| [Health review](../../server/health_review_test.go) | Four simulated checks on generated fixtures. Console commands change memory only. There is no fault injection endpoint. |
| [Storage review](storage-expansion.md) | The read-only status call reports helper availability, reduced pool protection and the last measured capacity and free space. A reduced pool identifies the affected pool, without guessing the failed member. The helper measures capacity on setup and after verified expansion. |
| [Signed update and recovery reviews](console-recovery.md) | The boot filesystem supplies available blocks and capacity. The 90% and 98% thresholds apply to the generated slot volume. |
| Other signed-in desktops | The service checks the filesystem behind its registered folders via an open directory descriptor. Usage is the percentage of blocks unavailable to the service, rounded down. No device scan or file-content access is needed. |

**Not monitored** means no source is connected. The scheduled backup signal is simulated only. Production backup jobs, physical drives and arbitrary system services are outside this review. A closed or suspended desktop can miss brief changes between observations. Diagnosis without a working desktop remains open under [A-09](../open-questions.md#operations).

## How to test

1. From the repository root with [Node and npm](../../CONTRIBUTING.md#local-ui-quickstart) and Go 1.25 or newer, run `npm run check` and `./scripts/health-review.sh`. The [launcher](../../scripts/health-review.sh) needs a free loopback port 8444. On macOS with `sandbox-exec`, it denies outbound connections from the test service. For a disconnected review, disable internet access on an isolated test machine after building.
2. Open [the local review](https://127.0.0.1:8444/) in a fresh private Safari window. Check the temporary certificate fingerprint against the terminal before continuing. Sign in as `robin` with the printed temporary password. Expect **Simulated signals** in **Settings → System health**.
3. Enter `90` in the terminal and wait for **Warning**. Dismiss the message at the bell. Acknowledge it in Settings. Enter `98` and expect **Critical** with a new acknowledgement button. Enter `100`, `missing`, `service` and `backup` on separate lines. Expect four active problems.
4. Acknowledge each problem, then enter `recover`. Expect four recoveries. Turn off desktop warnings and enter `backup` again. The failed job stays visible in Settings with no new badge.
5. Sign out and sign in as `morgan`. Expect no health notices or access to the checks. Close the private window and press Enter on a blank terminal line to discard the review.

## Proof of Done

Safari 27.2 completed two runs against the local HTTPS test service. Outbound connections from the Go process were denied. The test tab simulated offline status and blocked external fetches. No external fetch was attempted. The host network stayed connected.

- The [90% warning](../images/health-warning.webp) arrived automatically. Dismissal kept the fault in Settings. Acknowledgement at 90% did not hide escalation at 98%.
- The [bell showed all four failures](../images/health-center.webp). The [acknowledged drive](../images/health-ack.webp) stayed critical. All four checks then [reported recovery](../images/health-recovered.webp).
- With desktop delivery off, the [German view at 560 px](../images/health-narrow.webp) still showed a failed backup. The second account had no warning or health data.

Run `go test ./server -run '^TestHealth'` for thresholds, simultaneous failures, stale inputs, authorization, privacy and preference recovery. Run `npm test -- apps/settings/modules/health desktop/NotificationCenter i18n` for desktop delivery, dismissal, translation and access loss. The pool integration uses generated status replies in these checks. No filesystem was filled or drive removed.
