# Operator tool access

**Server checks for [#45](https://github.com/Florian-Cullmann/runmybox/issues/45).** Both tools are disabled for everyone. Only tests supply permissions, generated process rows and an in-memory terminal stand-in. The tool handlers cannot grant either right, read host processes or start a shell.

This work builds on the [account checks for #17](folder-access.md#enforcement-and-scope) and covers [OPS-03](../requirements.md#system-administration), [ACCESS-02](../requirements.md#access-and-sharing), [CORE-05](../requirements.md#project-principles-and-operating-context) and [APP-07](../requirements.md#applications-and-virtualization).

## Identity proposal

[Q-22](../open-questions.md#applications-and-virtualization) remains open. The proposal would limit eligibility to active local administrators and require a separate, explicit grant per account for each tool. No identity has been approved. A future test terminal would need an isolated, unprivileged environment without network, sudo, host files or Docker access.

| Test case | Process viewer | Terminal |
| --- | --- | --- |
| Ordinary account or administrator without grants | Denied | Denied |
| Test administrator with only the process grant | Generated rows | Denied |
| Test administrator with only the terminal grant | Denied | Open, check and close a reference |
| Locked, expired or signed-out session | Denied | Denied |

## Request and revocation checks

The [handlers](../../server/operator_tools.go) use the [local session](local-sessions.md#what-is-protected) and require its request token even for reads. The server checks the current account object, desktop access, administrator status and the individual right under the same lock used for revocation. Tool requests never extend the idle deadline.

- The [process viewer](../../server/processviewer/processes.go) accepts up to 256 generated rows with a positive process ID and a fixed state. Names, arguments, owner details and source errors stay out of responses.
- The [terminal](../../server/terminal/reference.go) accepts no commands. Opening a reference replaces the previous one in that session. A check or close requires the current reference in the request body. Another session of the same account cannot reuse it.
- Withdrawing the terminal right clears references across that account's sessions. Withdrawing process access leaves the terminal right unchanged. Locking clears only the locked session's reference. Signing in again or restoring a grant cannot revive an old reference.
- Account disablement removes both grants. Losing a session through expiry, logout, replacement or administrative sign-out also ends its access. A replacement account must sign in again, even if it has the original name and password. Neither grants nor references survive a service restart.

## How to test

From the repository root, run `go test -count=1 -run '^TestOperatorTools' ./server`. Repeat with `-race` to check concurrent access. The [tests](../../server/operator_tools_test.go) use temporary accounts, local HTTP handlers and a loopback HTTPS server. Expect denied requests to leave the test doubles untouched. No VM or browser is needed.

## Proof of Done

On 26 December 2026 the Go tests verified independent rights, rejection of forged inputs and denial after lock, logout, idle and absolute expiry, account removal or replacement, and forced sign-out. Withdrawing access while a request body was still arriving blocked the pending check. HTTPS returned 403 for continuation and reopening after withdrawal while the desktop remained available. A restart with saved accounts restored neither right.

The tests cover authorization and reference lifetime. They cannot establish isolation or termination of a running process. Identity approval, real tool implementations, desktop modules and redacted Safari evidence remain open.
