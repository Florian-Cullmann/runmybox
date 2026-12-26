# Disposable Debian guest

Use this [#6](https://github.com/Florian-Cullmann/runmybox/issues/6) environment to review real Linux file operations against the [sample workspace](sample-workspace.md#starting-tree). The guest is separate from the [local UI preview](../../CONTRIBUTING.md#local-ui-quickstart). The [session modes](local-sessions.md) run the Go service or its tests. The optional [shared file](smb.md) and [isolated LAN](persistent-lan.md) modes download Samba packages and run SMB inside the guest. The [container modes](custom-containers.md) run generated images. The separate [reference review](reference-services.md) downloads pinned upstream images with Skopeo. Both start Docker only after isolation. The [storage modes](storage-expansion.md) extract MD tools for a separate, bounded virtual drive test.

## Start and stop

On an Apple silicon Mac, use the project's Node.js and npm versions and [install Lima](https://lima-vm.io/docs/installation/) 2.3 or later (`brew install lima` with Homebrew). Check available space first. The first run downloads a Debian cloud image. Lima caches the image separately and the guest’s sparse disk can grow to 16 GiB. Keep space for macOS too.

From the repository root, run `npm run dev -- --server`. Wait for the shell as **robin** in `/srv/review`. Try these commands **inside the guest**.

```sh
ls -l "Home/Documents" "Field team/Inbox"
mv "Home/Documents/Field log.txt" "Field team/Inbox/"
cat "Field team/Inbox/Field log.txt"
exit
```

The file should say “The trail is clear.” **Exiting discards the entire guest**, including any other edits. Start again for a fresh disk. The field log should be back in Documents. Never put personal data in the guest.

## Repeat a review

1. Record the branch and commit (`git rev-parse HEAD`). Run `npm run dev -- --server check`. It creates the tree, checks permissions, moves the field log and compares the destination bytes. A manual move on this filesystem preserves the private file mode. The check explicitly assigns the moved file to the team group with mode 0660, then verifies that Morgan can read it and Alex cannot. This is a fixture step, independent of the proposed server policy.
2. Wait for the cleanup message. Run the same command in the next checkout. Compare the printed SHA-256 values **before** the move. A changed fixture or failed access check stops the run.
3. Record both revisions, hashes and outcomes in the pull request. Share only redacted results. Lima logs can contain local paths and network details.

One per-user directory, `~/.runmybox-lima`, reserves the review slot across checkouts. A second start refuses to use an existing directory. If a run is interrupted, check the owning terminal and inspect `LIMA_HOME="$HOME/.runmybox-lima" limactl list`. Leave active or unfamiliar state alone. Only after confirming the review ended and its data is disposable, stop a remaining `review` instance with `LIMA_HOME="$HOME/.runmybox-lima" limactl stop review`, then use `LIMA_HOME="$HOME/.runmybox-lima" limactl delete review`. Inspect any remaining directory before removing it. Never clear your normal Lima home.

## Isolation and limits

- **Storage.** The [profile](../../scripts/guest/debian.yaml) pins the Debian 13 ARM64 image and digest from [Lima’s image list](https://github.com/lima-vm/lima/blob/v2.3.1/templates/_images/debian-13.yaml). It uses Apple’s [VZ driver](https://lima-vm.io/docs/config/vmtype/vz/) and [plain mode](https://lima-vm.io/docs/config/plain/). No host folders, raw devices or SSH agent are shared. If the upstream image expires, review a replacement URL and digest together. Never silently fall back to an unverified image.
- **Network.** Lima uses its user-mode network during boot. The profile disables host loopback access and proxy propagation. Before loading fixtures the [isolation checks](../../scripts/guest/isolate.sh) require SSH over a VM socket, disable the virtual network interface and verify the mount and device lists. File review commands run in a [new network namespace](https://man7.org/linux/man-pages/man7/network_namespaces.7.html) with only loopback. The session review uses guest loopback after isolation. The LAN review connects a separate client namespace by a private virtual Ethernet pair and repeats isolation after a guest restart. Interactive desktop modes forward TCP 8443 to `127.0.0.1` on the Mac through the VM socket. The [reference service test](reference-services.md#installation-and-access) adds four loopback web ports in interactive mode. Guest setup uses guest-local privileges. The review shell has no administrative role.
- **Data.** The [fixture script](../../scripts/guest/fixtures.sh) generates the text files and 1 MiB sample in Debian. The launcher streams the bundled lake image through standard input. The manifest covers relative names, types, modes, owners, groups and file hashes under `/srv/review`. It excludes timestamps and inode numbers. Robin and Morgan belong to the field group. Alex is outside it. All three are denied in Restricted.
- **Scope.** These are local Linux permission checks. The [SMB checks](smb.md) use a separate set of generated files and credentials. Treat the guest as a controlled file review environment. Filling its disk can consume real Mac storage. Drive failure, full-disk, update and recovery tests need separately bounded media and a host free-space guard before they can be run safely.

## Reset and isolation evidence

On 24 December 2026 two sequential checks used separate fresh disks. Each produced the same 10 directories (including the root) and nine files, with manifest SHA-256 `f7840817a320b675a6ff1d9fd0a934bbe3b974f9b5e758726b9270545f79ee9e`. A separate calculation using the documented tree and expected modes matched the guest. Both moves, byte comparisons and permission checks passed. The reservation disappeared after each review. A concurrent start was rejected.

During an interactive run the guest saw only the virtual system disk and read-only boot ISO. A generated file in the Mac home directory was absent at the same path in the guest. A temporary loopback listener accepted a Mac self-check. From Robin’s isolated network namespace the attempt to reach that listener via Lima’s host alias returned `ENETUNREACH`. The listener saw zero guest connections. No personal files or production endpoints were used as probes.

## Resource measurements

Run `npm run dev -- --server measure` on an otherwise settled Mac. Keep the machine awake and allow about 21 minutes after the image is cached. The [sampler](../../scripts/guest/measure.mjs) records four five-minute windows. It excludes boot and allows 30 seconds to settle. During the busy window, each loop copies 1 MiB without cloning, compares bytes, replaces the previous output and waits 250 ms.

Host CPU is the busy fraction across all logical CPUs from [Node CPU counters](https://nodejs.org/api/os.html#oscpus), including unrelated Mac activity. Guest CPU uses [Linux CPU counters](https://man7.org/linux/man-pages/man5/proc_stat.5.html) across both vCPUs, counting idle and I/O wait as inactive. Every five seconds the sampler records the macOS pressure level, swap usage and allocated space reported by `du -sk` for the private Lima home. Disk figures include the VM files and exclude the shared image cache. Filesystem sharing can make these figures differ from the change in free space.

**Observed on 24 December 2026.** Apple M4 Pro, 14 logical CPUs, 24 GiB RAM, macOS 27.2.1, Lima 2.3.1 and Debian 13.8 ARM64. The image was already cached. Each window lasted 300 seconds. The busy phase completed 1,149 verified copies.

| Phase | Host CPU | Guest CPU | Pressure | Swap change | Guest allocation, start → end | Sampled peak |
| --- | ---: | ---: | --- | ---: | ---: | ---: |
| Stopped | 13.48% | — | Normal | 0 MiB | 0 → 0 MiB | 0 MiB |
| Idle | 13.17% | 0.04% | Normal | 0 MiB | 1,005.60 → 1,008.03 MiB | 1,008.03 MiB |
| Copy and verify | 10.14% | 1.86% | Normal | 0 MiB | 1,008.03 → 1,018.03 MiB | 1,029.03 MiB |
| Idle again | 14.64% | 0.04% | Normal | 0 MiB | 1,009.03 → 1,008.98 MiB | 1,009.06 MiB |

The guest returned to its original idle CPU level. Host activity varied across windows, so the change in total host CPU cannot be attributed to the guest alone. All samples returned [pressure level](https://github.com/apple-oss-distributions/xnu/blob/main/bsd/kern/kern_memorystatus_notify.c#L1754-L1768) [1 (normal)](https://github.com/apple-oss-distributions/xnu/blob/main/bsd/sys/event_private.h#L276). The review disk was discarded. Lima retained about 1.31 GiB in its image cache.

**Accepted baseline for file reviews · Q-25.** The owner accepted two vCPUs and 4 GiB RAM for this workload. These measurements provide a reference for future comparisons. Container workloads, other hardware and parallel development still need [separate evaluation](../open-questions.md#development-and-testing).
