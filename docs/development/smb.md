# Shared files over SMB and HTTPS

The [#18](https://github.com/Florian-Cullmann/runmybox/issues/18) review uses real files in a disposable Debian guest. A desktop session, an SMB3 client and a restricted app can read the same Inbox bytes. Changing Field team membership in [Settings](folder-access.md) affects both protocols. File Manager still uses samples until [#19](https://github.com/Florian-Cullmann/runmybox/issues/19).

## How to test

Use the [Apple silicon guest prerequisites](debian-guest.md#start-and-stop), Go 1.25 or newer and one free review slot. Keep other worktrees out of the guest. Use generated data only.

1. Run `npm run dev -- --server auth-check` for the Linux service tests, including competing renames, identity checks and replacement of a registered file. Wait for guest cleanup.
2. Run `npm run dev -- --server smb-check`. This [paired test](../../scripts/guest/smb-check.py) creates a file through Samba, reads and renames it over authenticated HTTPS, then checks the original client again. It repeats permission checks before and after revocation. Expect the [results below](#proof-of-done) and a discarded guest.
3. For an interactive run, use `npm run dev -- --server smb`. Verify the certificate as in the [sign-in review](local-sessions.md#how-to-test). Use Robin’s **desktop** password at the [local desktop](https://127.0.0.1:8443/). Open **Settings → Accounts → My folders** and read the Field team note.
4. In a second terminal on the Mac, run the command below and enter Morgan’s **SMB** password from the launcher. Keep the temporary credentials private.

```sh
LIMA_HOME="$HOME/.runmybox-lima" limactl shell --workdir / review smbclient //127.0.0.1/inbox -U morgan
```

At the SMB prompt, run `ls`, then `get "Read me.txt" -`. Expect the same field notes. In Settings as Robin, remove Morgan from Field team, review the impact and confirm. Repeat the read and reconnect. Both attempts should fail. Use `quit` to leave the client. Press Enter in the launcher to discard the guest.

Only the two SMB modes need access to Debian package repositories on **each** fresh run. The [launcher](../../scripts/guest/review.sh) downloads signed repository metadata and packages during boot. It disables the guest network before installing the packages, generating data or starting services. The [guest supervisor](../../scripts/guest/smb-review.py) verifies that Samba listens only on guest loopback. The interactive mode forwards HTTPS to Mac loopback. No SMB port is forwarded. Existing desktop and Linux checks do not install Samba.

## Identities and paths

| Principal | HTTPS identity | Samba identity | Accessible shares |
| --- | --- | --- | --- |
| Robin | Local session for `robin` | Guest UID for `robin` | `robin`, plus `inbox` and `transfers` as a Field team member |
| Morgan | Local session for `morgan` | Guest UID for `morgan` | `morgan`, plus the same two group shares while a member |
| Inbox viewer | Separate, temporary bearer token | Guest UID for `inboxviewer` | `inbox` read-only, independent of the team |
| Other identities | No file mapping | No valid share login | None |

The two protocols have independent credentials. The app token cannot start a desktop session. The file API rejects mixed session and viewer credentials. Account administration alone grants no file rights. Additional accounts and groups created in Settings do not provision new SMB mappings in this review.

Each [Samba share](../../scripts/guest/smb.conf) points at a flat directory under `/srv/exports`. The [FUSE view](../../server/export_linux.go) checks the calling UID for file operations. There is no common forced Samba user. The unprivileged Go process owns the private backing tree and also checks the HTTP session or app identity. Both paths use [one store](../../server/store_linux.go) and the [same membership policy](../../server/directory.go). The private notes and Inbox note are the ones in Settings. Transfers starts empty. The separate Linux shell fixtures under `/srv/review` are never exported.

Only registered regular files are visible. Share IDs map to server-generated directories. The store accepts single names, opens files relative to the private root with [openat2](https://man7.org/linux/man-pages/man2/openat2.2.html) and rejects links, mount crossings, multiple hard links and unexpected inodes. The store is the sole writer. Under the policy lock, a rename checks the source, opens the parent and uses [RENAME_NOREPLACE](https://man7.org/linux/man-pages/man2/rename.2.html). No rename crosses shares or replaces a destination.

## File API

Use the [local session](local-sessions.md#what-is-protected) and send its request token and origin on mutations. The [HTTP handlers](../../server/files_linux.go) use the following paths under `/api/v1`. Encode names as single URL components.

| Method and path | Request or result |
| --- | --- |
| `GET /shares` | Accessible share IDs |
| `GET /shares/{share}/entries` | Sorted entries with `name`, `size` and opaque `revision` |
| `GET /shares/{share}/entries/{name}` | Current metadata for one file |
| `GET /shares/{share}/entries/{name}/content` | Bytes as a download |
| `POST /files/create` | JSON fields `share`, `name`, `content` (base64). Returns metadata. |
| `POST /files/rename` | JSON fields `share`, `name`, `newName`, `revision`. Returns updated metadata. |

An invalid session returns 401. A disallowed mutation returns 403. Hidden or missing resources return 404. A stale revision, a busy writer or an existing destination returns 409. Refresh before deciding whether to retry. Names are case-sensitive and use up to 120 ASCII letters, digits, spaces, dots, underscores or hyphens. Start with a letter, digit or underscore and avoid trailing spaces or dots.

**Scope.** These disposable shares allow creation, reading and same-share renaming. Only the creating SMB handle may write a new file. The API withholds it until close. Bytes accepted before interruption can remain after close. The original notes cannot be renamed. No in-place overwrite, deletion, subdirectories or persistent indexing are provided. The review bounds each file at 1 MiB and each share at 128 entries to keep tests small. These are fixture limits. The production storage design remains open.

## Proof of Done

Observed in the isolated Debian 13 ARM64 guest with Samba 4.22.11. The original SMB client and HTTPS clients agreed on the binary payload, including a zero byte and a non-UTF-8 byte. Its SHA-256 was `ca8a9e873f60a63764c69137fdb9adb09d68588c8b44e2c890bc7cfc791c4c38`.

| Case | HTTPS | SMB3 |
| --- | --- | --- |
| Shared file | Morgan read Robin’s bytes and renamed `Log.txt` to `log.txt`. A new `Log.txt` held distinct bytes. | Robin saw the case-only rename in the original connection and read both distinct files. |
| Private homes | Each owner created and read files. The other user and viewer had no access. | Each owner read and wrote. Other identities could not connect to that home. |
| Viewer | Listed Inbox alone. Create and rename were denied. | Read Inbox. Write, rename and connection to Transfers were denied. |
| Concurrent changes | A busy file, a stale rename after an intervening rename pair and a name collision returned 409. | The writer’s bytes survived. Neither existing case variant was overwritten. |
| Remove Morgan | The old session returned 401. After sign-in, Inbox returned 404 and the private file remained readable. | A held read and write, a fresh open and a reconnect failed. Robin and the viewer retained access. Re-grant allowed a fresh read without reviving the old handle. |
| Boundary fixtures | A symlink, a multiply linked file and a file bind mount disappeared from listings and could not be read or replaced. Settings also denied the mounted note. | The same names were hidden. Reads and writes failed. The outside file was unchanged. |

The review’s [Samba settings](https://www.samba.org/samba/docs/current/man-html/smb.conf.5.html) disable leases, oplocks and durable handles. The view requests [direct I/O](https://www.kernel.org/doc/html/latest/filesystems/fuse/fuse-io.html) and checks each open handle against the actor’s current grant generation. Losing access invalidates the actor’s old handles. New opens need a current grant. This does not recall delivered bytes or terminate a whole SMB transport. LAN clients, arbitrary Linux users, app deployment, app grant withdrawal, persistent recovery and production worker isolation remain outside this test. See [Q-12 and A-05](../open-questions.md#files-and-permissions).
