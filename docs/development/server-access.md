# Server access model

**Proposed design for [#3](https://github.com/Florian-Cullmann/runmybox/issues/3).** The [Go service](../technical-direction.md#backend), SMB and apps must enforce one access policy on the same files. Each path authenticates its own caller. Only a separate, authorized operation can change server configuration. The local UI preview uses fictional data. The [Debian session review](local-sessions.md) implements sign-in and desktop access checks. The [Settings review](folder-access.md) also enforces access to generated folders. The [shared file review](smb.md) exercises SMB and a limited file API against one generated tree. General file operations and privileged administration remain proposals.

The design covers [CORE-05](../requirements.md#project-principles-and-operating-context), [FILE-01](../requirements.md#files-and-collaboration), [ACCESS-01, ACCESS-02 and ACCESS-04](../requirements.md#access-and-sharing) and [REVIEW-04](../requirements.md#contribution-and-development).

## Who can do what

Use the [sample workspace](sample-workspace.md#starting-tree). Robin and Morgan belong to **Field team**. For this review only, Robin can manage membership of that group. **Inbox viewer** is a fictional service with its own read-only grant to one subfolder.

### Access matrix

| Identity | Robin’s home | Morgan’s home | Field team / Inbox | Field team / Transfers | Restricted | Administration |
| --- | --- | --- | --- | --- | --- | --- |
| Robin | Read/write | Deny | Read/write | Read/write | Deny | Field team membership only |
| Morgan | Deny | Read/write | Read/write | Read/write | Deny | None |
| Morgan after removal from Field team | Deny | Read/write | Deny | Deny | Deny | None |
| Inbox viewer | Deny | Deny | Read | Deny | Deny | None |
| Inbox viewer after grant withdrawal | Deny | Deny | Deny | Deny | Deny | None |

**Read** permits traversal within the grant, listing, metadata, content and previews. **Write** permits creation, edits, renames and removal subject to the [operation checks](#file-operations). Neither grants permission to share, change access or administer hardware. A denied folder reveals no children, counts, thumbnails or search hits. The app starts at Inbox and cannot enumerate its parent.

The team grants read/write access to its folder and descendants. Removing Morgan withdraws that grant alone. If a separate direct read grant existed, Morgan would retain read access unless an explicit denial applied.

### Effective rights

1. Resolve an active local identity by stable ID. A group supplies grants to its current members and cannot sign in. Renaming an account preserves its ID. Recreating a name must never recover the old grants.
2. Combine applicable user and current group grants for each action on the target. An explicit denial wins. Deny by default when no grant applies, an identity is unknown or policy cannot be verified. Private homes start with access for their owner alone. A management role conveys no file access.
3. Limit that result to the entry point’s allowed operations and the underlying filesystem permissions. Explain the effective grant and its source to authorized managers. An ordinary writer cannot change ownership or access rules to bypass a restriction.
4. An autonomous app receives only its own approved grants. Installing it, opening its web UI or signing out of the desktop does not change those grants. When a service acts on behalf of a user, require **both** the service grant and the user’s current access. Apply this rule to indexed search results too.

## Request paths

| Entry point | Authentication and enforcement |
| --- | --- |
| Desktop and built-in tools | Browser → unprivileged Go service → file worker acting with the caller’s scoped filesystem credentials → approved share. Derive the actor from the server session. Reject attempts to override identity, groups or privileges. |
| SMB | SMB client → Samba authenticates the local user → same share under the mapped user and groups. SMB requests bypass the Go HTTP handlers. Enforce the same restrictions at the share and filesystem boundaries. |
| Server app | Workload → distinct service identity → scoped file access. Expose only approved roots and modes. A desktop session cookie never goes to an app. |
| Administration | Desktop → Go service → separately authorized local helper for the named operation. The ordinary file worker cannot invoke that helper. |

Keep one local record of accounts, memberships, grants and their revisions. Map each user and service to a distinct OS identity. Apply changes to the exported shares and filesystem permissions before enabling access. Keep an export unavailable if its effective permissions cannot match the policy.

[Samba’s `force user`](https://www.samba.org/samba/docs/current/man-html/smb.conf.5.html) can collapse users into one identity. Avoid that configuration. Verify [Linux access control lists](https://man7.org/linux/man-pages/man5/acl.5.html), including owner permissions, group masks and inheritance on newly created files. In particular, a file Morgan created in Inbox must not remain accessible through an ownership override after removal from the team.

## Desktop service contract

Serve the desktop and API together over local HTTPS without a cloud dependency. Keep untrusted web content off the desktop host. A [different port alone](https://www.rfc-editor.org/rfc/rfc6265.html#section-8.5) cannot isolate cookies. Built-in UI code may hide unavailable actions for clarity. The service [authorizes every request](https://cheatsheetseries.owasp.org/cheatsheets/Authorization_Cheat_Sheet.html).

The [session endpoints](local-sessions.md#what-is-protected) under `/api/v1` are available in the guest. The [review endpoints](smb.md#file-api) support individual file names within registered directories identified by opaque IDs. This table describes the longer-term proposal. IDs identify resources and never grant access.

| Request | Inputs and successful result |
| --- | --- |
| `POST /session` | Verify local credentials with rate limiting and [generic failure messages](https://cheatsheetseries.owasp.org/cheatsheets/Authentication_Cheat_Sheet.html). Replace the anonymous session with a fresh server session. Return the current user, expiry and a new request token. |
| `GET /session` · `DELETE /session` | Get the current user, expiry and request token, or log out by invalidating the server session, clearing the cookie and cancelling pending confirmations. |
| `POST /session/activity` | Renew the idle deadline after user input, subject to the absolute deadline and current access. |
| `GET /shares` · `GET /shares/{share}/entries/{entry}` | List accessible roots and their entry IDs, or return an authorized listing or file metadata with a revision. Append `/content` to stream an authorized file. |
| `POST /files/create` · `POST /files/write` | Supply the share and either a parent, single name and entry type for creation or an entry, expected revision and content for a write. Return the resulting entry and revision. |
| `POST /files/copy` · `POST /files/move` | Supply source share, entry and revision, destination share, parent, name and conflict choice. A replacement must identify the expected target and revision. A rename is a move. Return the outcome and resulting reference per item. |
| `POST /files/delete` | Supply the share, entry and revision. Report the actual disposition. Permanent deletion requires the confirmation flow below. |

Use a signed opaque session handle in a host-only `Secure`, `HttpOnly`, `SameSite=Strict` cookie. Keep identity, idle and absolute deadlines on the server. Rotate the handle on sign-in and privilege changes. Reject unsigned, forged, expired, disabled or logged-out sessions before looking up files. Background polling must not keep an idle session alive. Require a fresh sign-in after expiry. Never replay a pending write automatically. Follow [OWASP session guidance](https://cheatsheetseries.owasp.org/cheatsheets/Session_Management_Cheat_Sheet.html).

Check the expected origin and a session-bound [CSRF token](https://cheatsheetseries.owasp.org/cheatsheets/Cross-Site_Request_Forgery_Prevention_Cheat_Sheet.html) on every state change, including login and logout. Bootstrap a short-lived anonymous token with the sign-in page. Keep reads free of mutations. Prevent caching of session responses and serve untrusted files as downloads or isolated previews.

### Errors

Use [HTTP status semantics](https://www.rfc-editor.org/rfc/rfc9110.html#section-15.5) and [problem details](https://www.rfc-editor.org/rfc/rfc9457.html) with a stable code and a request ID. The desktop maps codes to [localized recovery steps](localization.md#write-an-error). Exclude credentials, host paths, stack traces and hidden metadata from responses. [Redact logs](https://cheatsheetseries.owasp.org/cheatsheets/Logging_Cheat_Sheet.html) as well.

| Status and example code | Handling |
| --- | --- |
| 400 `INVALID_REQUEST` | Correct the invalid name or request. |
| 401 `SIGN_IN_REQUIRED` | The service returns a sign-in challenge. Prompt for a new session. |
| 403 `ACCESS_DENIED` | Request permission for a known resource or action. Reject failed request integrity checks before processing. |
| 404 `NOT_FOUND` | Refresh the parent. Use the same response for missing and undiscoverable objects. |
| 409 `CONFLICT` | Refresh changed items and review the conflict before retrying. |
| 503 `ACCESS_UNAVAILABLE` | Stop while policy or storage cannot be verified. Check the operation result before retrying. |

## File operations

Resolve each share ID to a server-owned directory handle. Check traversal and the effective rights at both ends, including nested items in a selection. Reject absolute paths, parent traversal and invalid name components. Resolve references again at execution. A path or revision cached by the browser may be stale.

| Action | Required checks before changing data |
| --- | --- |
| Create or edit | Create in a writable parent. For edits check target write access and revision. A replacement also needs authority to remove the existing entry. |
| Copy | Read the source and create at the destination. Check any replacement separately. Never silently overwrite a conflict. |
| Rename or move | Require source read and write access, removal rights on its parent and all destination checks. Across authorized shares, verify the copy and recheck both ends before removing the source. Report a retained source explicitly if removal fails. |
| Delete | Check target write access, removal rights in its parent and the scope of any recursive operation. Stop if the target or affected set changed. |

Reject an unauthorized destination **before** creating a copy or removing the source. A valid cross-share move names two approved roots explicitly. Recheck authorization and revisions before publication. Retain the source on uncertainty and report completed items separately. Do not promise atomic moves across filesystems.

**Links and mounts.** Restrict ordinary operations to directories and regular files. Reject symbolic and magic links, nested mounts including bind mounts, special files and hard-link creation. Reject multiply linked regular files unless isolation can be proven. [Hard links](https://man7.org/linux/man-pages/man2/link.2.html) can name the same file from different directories. Apply the same restrictions to SMB and app views. [Docker bind mounts](https://docs.docker.com/engine/storage/bind-mounts/) can include submounts by default.

**Implementation to verify.** [Go directory roots](https://pkg.go.dev/os#Root) alone allow mount traversal. Evaluate Linux [`openat2`](https://man7.org/linux/man-pages/man2/openat2.2.html) with `RESOLVE_BENEATH`, `RESOLVE_NO_SYMLINKS` and `RESOLVE_NO_XDEV` for opening entries and parents. Use checked parent handles for [renames](https://man7.org/linux/man-pages/man2/rename.2.html). Opening a parent does not freeze its children. Guard the final operation against [concurrent path changes](https://go.dev/blog/osroot) across every writer. Refuse operations whose containment cannot be guaranteed.

## Administration and confirmation

Keep raw disks, the [Docker daemon](https://docs.docker.com/engine/security/), its socket and administrative credentials out of the browser, HTTP service, ordinary workers and apps. Use separate local helpers with only the privileges for their task. Authenticate the calling service and independently verify the actor, grant, typed action and server-resolved target. Reject arbitrary commands, host paths, raw daemon calls and unreviewed container definitions. Installation permission alone cannot grant new data access.

Require additional confirmation for **formatting storage, removing drives, permanently deleting data, public sharing and broad permission changes**. For this design, broad includes changing group membership, whole-share or recursive grants, app data access or delegated administration. Include revocations. Treat irreversible replacement like permanent deletion.

1. Authorize the requested action before disclosing its scope. Return a `confirmation_required` result with the exact target, affected users or apps, consequences and a short-lived, single-use reference. Bind it on the server to the actor, session, action, scope, target revision and policy revision. Change no target data.
2. The user reviews the scope and confirms or cancels. On confirmation, resubmit the same operation with the reference. The executor [checks authorization again](https://cheatsheetseries.owasp.org/cheatsheets/Transaction_Authorization_Cheat_Sheet.html) and consumes the reference once. Reject changes to the bound details, expiry or replay. Cancellation invalidates the reference.
3. Enforce this rule on every path. If an SMB client or app cannot obtain confirmation, deny the irreversible operation. A recoverable deletion is an option only after recovery has been demonstrated. Keep public access subject to operator policy even after confirmation.

## Revocation

Block new use of withdrawn grants immediately in the policy. Invalidate stale authorization results, affected sessions and confirmations. Recompute remaining rights from other grants. Disabling an account blocks all its sessions. Expiring one desktop session leaves separately authenticated SMB users and autonomous apps alone.

Stop affected transfers and workers, disconnect affected SMB clients and remove revoked app access, stopping the workload if necessary. [Open file descriptors](https://man7.org/linux/man-pages/man2/open.2.html) can survive path removal. [Samba connection controls](https://www.samba.org/samba/docs/current/man-html/smbcontrol.1.html) are a candidate for disconnecting clients. Until old handles, reconnects and fresh requests are checked, report revocation as **pending**, isolate the affected export or workload and surface failures. A server cannot recall copies already delivered.

## Review walkthrough

Use a fresh [starting tree](sample-workspace.md#starting-tree) for each row. These are design scenarios. See the [paired client results](smb.md#proof-of-done) for the subset tested in the guest.

| Case | Expected observation |
| --- | --- |
| Private and denied | Robin can read the pier note in Home/Documents. Morgan and Inbox viewer cannot discover it. Morgan can write to Morgan’s home. All three are denied in Restricted. |
| Shared | Robin creates a file in Inbox over SMB. Morgan can read and rename it via the API. Robin sees the new name. The viewer can read it but cannot rename it or list Transfers. |
| Membership | Have Robin cancel a request to remove Morgan. Access stays unchanged. Confirm a fresh request and finish revocation. Test Morgan’s old handle, a reconnect and a new desktop session. Team reads, writes and search hits are gone. Morgan keeps access to Morgan’s home. Robin and the viewer retain their grants. |
| App grant | Withdraw the viewer’s grant with an authorized app administrator. After enforcement both existing and restarted instances lack Inbox access. Both users keep theirs. |
| Session | Expire Robin’s desktop session before a write. Expect 401, no change and no automatic retry after login. Robin’s separate SMB connection still has its own access. |
| Invalid move | As Robin, move Inbox/Notes.txt to Restricted, then repeat with a destination link or nested mount leading outside the share. Each attempt fails. The paper-map note stays in Inbox and no destination appears. |
| Administration | Morgan cannot change membership. Robin cannot format a disk. Neither can submit a daemon command. Have Robin confirm a membership change once. Replaying that approval has no effect. |

## Open risks

- The [offline checks for #16](local-sessions.md#proof-of-done) use disposable accounts, a self-signed certificate and provisional timeouts. [First administrator setup](persistent-accounts.md) checks trust on loopback. Certificate lifecycle and LAN access remain open. [#23](https://github.com/Florian-Cullmann/runmybox/issues/23) covers guest credentials and link expiry.
- The [#17 checks](folder-access.md#proof-of-done) verify membership changes through the local service. The [#18 checks](smb.md#proof-of-done) cover fixed identities, existing handles, filesystem isolation and conflicting changes. In-place edits remain open. Denying irreversible deletes may affect clients that save by replacing files. Test that workflow explicitly.
- The [package trust policy](package-trust.md) covers package permissions and device access. An app with an independent grant can redistribute what it reads. Its own authentication and data handling need review.
