# Operator tool access

[Issue #45](https://github.com/Florian-Cullmann/runmybox/issues/45) · [Local accounts](folder-access.md#enforcement-and-scope) · [OPS-03](../requirements.md#system-administration) · [ACCESS-02](../requirements.md#access-and-sharing) · [CORE-05](../requirements.md#project-principles-and-operating-context) · [APP-07](../requirements.md#applications-and-virtualization)

**Review only.** The [desktop test](../../server/operator_review_linux_test.go) enables the two tools on a disposable Debian guest. Ordinary builds have no process source, terminal connection or grant mechanism. All accounts start without access.

## Approved scope

The owner approved separate grants for each active local administrator in this test. Only the local review console can grant or withdraw a right. The browser cannot grant access. See [Q-22](../open-questions.md#applications-and-virtualization) for the remaining questions.

| Account or session | Process Viewer | Terminal |
| --- | --- | --- |
| Member, inactive account or administrator without grants | Denied | Denied |
| Administrator with the process grant | Private test process IDs and states | Denied |
| Administrator with the terminal grant | Denied | Restricted test shell |
| Administrator with both grants | Private test process IDs and states | Restricted test shell |
| Locked, expired or signed out | Denied | Denied |

- [Process Viewer](../../ui/src/apps/process-viewer/Window.tsx) refreshes every two seconds. The [server](../../server/processviewer/processes.go) returns only positive process IDs and known states. No names, arguments, owner details or raw errors are returned.
- [Terminal](../../ui/src/apps/terminal/Window.tsx) requires a deliberate start. It shows the six accepted commands. Typed input is matched locally. Only a fixed action identifier is sent. The [worker](../../scripts/guest/operator/worker.py) maps identifiers to literal commands for a private Debian dash process. Changing directory persists within that shell. Arbitrary command text, pasted scripts and file writes are outside this review.
- Both apps discard output on access loss. They never save their contents in [desktop layouts](../../server/layout.go). A new terminal in the same session ends the previous one. Closing the window requests termination. A disconnected browser leaves a worker lease of at most about 60 seconds.

## Authorization and isolation

The [handlers](../../server/operator_tools.go) require a [local session](local-sessions.md#what-is-protected) and a matching request token even for reads. The service validates the account object, desktop access, administrator status and individual right under the same lock as session removal and grant withdrawal. Tool requests never extend the desktop idle deadline. The server stops a [connection](../../server/terminal/reference.go) on lock, sign-out, expiry, replacement, disablement, administrative sign-out or terminal withdrawal. Regranting access cannot revive it. Revoking only the process grant leaves a live terminal intact.

The [launcher](../../scripts/guest/operator-tools.sh) starts the pinned [Debian guest](debian-guest.md). It checks the absence of host shares and network routes before [preparing the test files](../../scripts/guest/operator/setup.sh). It uses the guest's existing programs. The [supervisor](../../scripts/guest/operator/launch.py) separates the HTTPS service and worker identities. Only the former has access to the disposable accounts and certificate. Their private control socket carries operations and bounded replies.

The worker starts in its own [PID](https://man7.org/linux/man-pages/man7/pid_namespaces.7.html), [network](https://man7.org/linux/man-pages/man7/network_namespaces.7.html), mount, IPC and UTS namespaces. Before accepting requests it changes to a read-only [filesystem root](https://man7.org/linux/man-pages/man2/chroot.2.html), drops groups and root privileges, sets [no new privileges](https://man7.org/linux/man-pages/man2/PR_SET_NO_NEW_PRIVS.2const.html) and applies a [seccomp filter](https://man7.org/linux/man-pages/man2/seccomp.2.html). It checks the effective capabilities, UID, GID and blocked socket creation. The worker keeps a descriptor to the private process filesystem for status checks. The shell receives only three standard pipes. It has no network interface in use, server directories, mounted process filesystem, host devices or Docker socket. Its root contains only dash, three utilities, loader dependencies and a generated text sample.

## How to test

1. Follow the [Apple silicon prerequisites](debian-guest.md#start-and-stop), prepare the [UI](../../CONTRIBUTING.md#local-ui-quickstart) and cache Go dependencies. Stop other guest reviews.
2. Run `go test -race -count=1 -run '^TestOperatorTools' ./server` and `npm test -- ui/src/apps/process-viewer ui/src/apps/terminal`. These checks use test doubles and a local HTTPS listener.
3. Run `bash scripts/guest/operator-tools.sh --check`. The real isolated shell must retain its working directory. Denied requests must have no effect. Expect zero remaining shells after lock, terminal withdrawal and sign-out, then guest disposal.
4. Run `bash scripts/guest/operator-tools.sh --desktop` and open [the local desktop](https://127.0.0.1:8443/) in a private Safari window. Compare the SHA-256 certificate fingerprint with the console **before signing in**. Use only the temporary credentials displayed by the launcher.
5. Sign in as `robin`. Enter `grant robin processes` in the launcher. Open Process Viewer. Terminal must still deny access. Enter `grant robin terminal`, open the terminal and run `id -u`, `cd /samples`, `pwd`, `ls` and `cat /samples/note.txt`. Expect UID 15102, the updated directory and the generated note.
6. Enter `revoke robin processes`. Process Viewer should clear while Terminal continues working. Enter `revoke robin terminal`. Expect the transcript to disappear, a denied reconnect and `status` in the launcher to report zero active shells. Regrant the terminal, then repeat with desktop lock and sign-out.
7. The second administrator `casey` needs independent grants. The ordinary member `morgan` is ineligible. Close the private Safari window and submit a blank line in the launcher. Wait for `Operator guest discarded.` All accounts and test files disappear with the guest.

## Proof of Done

The [authorization tests](../../server/operator_tools_test.go) cover independent grants, rejection of forged inputs and loss of access after lock, logout, idle and absolute expiry, account removal or replacement, and forced sign-out. Withdrawing access while a request body was still arriving blocked the pending check. The [lifecycle tests](../../server/operator_review_test.go) exercise termination, invalid actions, rejected output and refusal to persist either tool's context.

On 26 December 2026 the automated check and interactive desktop ran in separate disposable Debian 13 ARM64 guests on Apple silicon with macOS 27.2.1 and Lima 2.3.1. The worker checked its isolation before starting. The automated test denied the ordinary member, verified all six actions and counted only the worker after each termination. We checked the temporary HTTPS fingerprint before signing in with Safari 27.2.

| Safari check | Observed result |
| --- | --- |
| [Process grant alone](../images/operator-processes.webp) | Only PID 1 and its state were visible. Terminal access was denied. |
| [Separate terminal grant](../images/operator-terminal.webp) | UID 15102, the changed working directory, the sample file and its contents matched. The console counted one shell. |
| [Independent withdrawal](../images/operator-withdrawn.webp) | Withdrawing process access cleared the list and left the shell running. Withdrawing terminal access cleared the transcript and left zero shells. |
| Lock and sign-out | The console counted zero shells after locking and after unlocking. An explicit reconnect started one shell. Sign-out left zero. |
| [Second administrator, German at 715 px](../images/operator-denied-de.webp) | The second account had no access despite the first administrator's grant. |

Both guests were discarded. No production data was used. This limited test does not authorize network access, production commands, host process inspection or a general-purpose server shell.
