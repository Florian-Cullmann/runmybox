# Virtual machine lifecycle

[#48](https://github.com/Florian-Cullmann/runmybox/issues/48) · [VM-01](../requirements.md#applications-and-virtualization) · [OPS-01](../requirements.md#system-administration) · [ACCESS-02](../requirements.md#access-and-sharing) · [CORE-02](../requirements.md#project-principles-and-operating-context) · [Q-24](../open-questions.md#applications-and-virtualization)

[VM-01](../requirements.md#applications-and-virtualization) authorizes the first test with a private Debian ARM64 guest. Only the local administrator who created it can inspect, start or shut it down. Networking starts off. The only other choice is a virtual network without an uplink. No device passthrough or host folders are available.

The normal server registers no VM management route. The [local probe](../../scripts/guest/vm/main.go) checks the caller's KVM access without creating or changing a guest. An explicit [disposable launcher](../../scripts/guest/vm/review.sh) enables a separate test executable in Lima. The test uses QEMU software emulation even when diagnosing an unavailable KVM device. It cannot certify hardware acceleration.

## How to test

1. Run `go test ./server/vm ./scripts/guest/vm`, `go test -run '^TestVMAPI' ./server` and `npm test -- apps/settings/modules/virtual-machines` for storage, permissions and UI checks without a VM.
2. On Apple silicon use the [Debian review setup](debian-guest.md#start-and-stop), 24 GiB free, cached Go dependencies and the [UI dependencies](../../CONTRIBUTING.md#local-ui-quickstart). Reserve the guest slot by ending any previous review. Run `bash scripts/guest/vm/review.sh --lifecycle-check`. This creates and discards a new Debian test host. Expect one newly written and one retained file digest for each of the two test accounts, a changed host boot ID, matching identities and cleanup.
3. For the interactive check, use `bash scripts/guest/vm/review.sh --lifecycle` instead. It repeats the checks, then creates a fresh demo account in the same disposable host. Verify the printed certificate fingerprint before entering the temporary credentials in [Safari](https://127.0.0.1:8443/). Open **Settings → Virtual machines** and check that networking is **Off**. Choose **Create VM**, then **Start**. After the test file appears, choose **Shut down**. Start again and compare the file digest. Signing out must leave a running guest alone. Sign in as the member and check that no VM or control is exposed. To try the isolated network in the UI, use a fresh run and choose it before creation.
4. Close the test session and press Enter in the launcher. Wait for `Debian review discarded.` The guest, its private test disks, test accounts and credentials disappear with the test host. Never supply live storage or an external image.

### Boundaries

The [launcher](../../scripts/guest/vm/review.sh) downloads Debian packages before isolating the host. The [builder](../../scripts/guest/vm/build.sh) extracts them without starting a service. The [Linux test runner](../../server/vm_desktop_linux_test.go) launches an unprivileged QEMU process with a fixed [Arm virt](https://www.qemu.org/docs/master/system/arm/virt.html) configuration. Each guest has 384 MiB of RAM, a 32 MiB ext4 data disk and a minimal Debian kernel and RAM filesystem with BusyBox. The test sizes and single machine per profile bound this fixture only. It does not boot a full installer or a general-purpose Debian disk.

The guest disk is created exclusively. The runner passes [QEMU file descriptors](https://www.qemu.org/docs/master/system/invocation.html) for the same pinned image in read-only and writable modes. The command accepts no other drives, arbitrary arguments, passthrough devices, user networking or directory shares. With networking off the guest sees only loopback. The optional [hub port](https://www.qemu.org/docs/master/system/invocation.html) connects a single virtual NIC to a private in-process hub with no other port or connection to the host. This tests isolation, not connectivity between guests.

The [API](../../server/vm_api.go) checks the current session, request token, desktop access and administrator role before allowing an operation. The [controller](../../server/vm/controller.go) selects the private record by the creator's persistent, server-generated home ID. A guest ID alone grants no access. Each record binds the guest, owner, network and disk inode. An incomplete create, missing or substituted image, or damaged record blocks access. The [Settings module](../../ui/src/apps/settings/modules/virtual-machines/Panel.tsx) polls status without resending the command. The service reports a running guest only after checking its network mode and the SHA-256 of a file written by the [guest](../../scripts/guest/vm/init). A clean stop requires unmount and process exit.

The persistent account format currently allows one administrator. The [HTTPS check](../../scripts/guest/vm/check.py) opens two separate generated account directories in succession against the same VM storage. Each has an admin and a member. This keeps the account format unchanged and checks that another valid administrator cannot use a known guest ID. A [separate handler test](../../server/vm_api_test.go) also simulates two administrators within a single directory.

### Read-only probe

From the repository root with Go and the module dependencies available, run these checks as the intended account without elevating privileges.

1. Run `go test ./server/vm ./scripts/guest/vm`. The tests use fake KVM responses and, on Linux, temporary filesystem entries. They need no KVM access.
2. Run `go run ./scripts/guest/vm check`. Expect one JSON report with the probe platform, a KVM result and `managementEnabled` set to `false`. Only `KVM_API_AVAILABLE` exits successfully.
3. Run `go run ./scripts/guest/vm start`. Expect a disabled message and a nonzero exit. The same applies to `create`, `inspect` and `stop`. The command rejects management requests before probing the host or reading guest details.

### Optional probe-only Debian check

With the [Debian review prerequisites](debian-guest.md#start-and-stop), cached Go dependencies, 24 GiB free and the shared guest slot available, run `bash scripts/guest/vm/review.sh --check-debian`. The [launcher](../../scripts/guest/vm/review.sh) starts one disposable Lima environment, [isolates it](../../scripts/guest/isolate.sh) and runs the tests and probe without privileges. It expects no `/dev/kvm`, two passing test binaries, `KVM_UNAVAILABLE`, disabled management and cleanup. It starts no nested guest.

## Interpreting the report

The [Linux probe](../../server/vm/device_linux.go) uses [openat2](https://man7.org/linux/man-pages/man2/openat2.2.html) to pin `/dev/kvm` without following links. It checks the character device number (10, 232) and [effective read and write permissions](https://man7.org/linux/man-pages/man2/access.2.html). It opens the verified node read-only through `/proc/self/fd`.

The [two queries](../../server/vm/probe.go) check [KVM API version 12 and the maximum vCPU count](https://docs.kernel.org/virt/kvm/api.html). When the kernel reports a maximum per VM, `maxVCPUs` preserves it unchanged. An omitted maximum means the extension returned no value or the check did not complete. The probe sets no CPU or memory limit.

| Result | Meaning |
| --- | --- |
| `KVM_API_AVAILABLE` | Both queries succeeded. VM creation, guest compatibility and available resources still need verification. |
| `KVM_NOT_LINUX` | This command needs a Linux server for the device check. |
| `KVM_UNAVAILABLE` | The process cannot reach KVM. Check virtualization support, kernel configuration and device visibility. A missing node alone cannot identify the cause. |
| `KVM_ACCESS_DENIED` | Permissions or isolation policy blocked access. Check the intended service account and its environment. |
| `KVM_INVALID_DEVICE` or `KVM_INCOMPATIBLE` | The node failed verification or the API version differs from 12. |
| `KVM_PROBE_UNSUPPORTED` or `KVM_CHECK_FAILED` | A required system call is unavailable or the check failed. Review the local system logs. |

## Proof of Done

The [tested implementation](https://github.com/Florian-Cullmann/runmybox/commit/ff0f6d408043eae4ff9ec61294bf698c28048d84) ran on 26 December 2026 using Apple silicon, the [pinned Debian ARM64 host](../../scripts/guest/debian.yaml) with two vCPUs and 4 GiB RAM and QEMU 10.0.13 with TCG. The kernel SHA-256 was `3598a5e41476e7bf141a1245edbf15d156ede4466b76f43e2bcb899f98d3647e`. The test RAM image SHA-256 was `9d8b1e421afdac7d2775e138f30d32955a784e057d72dafc7fe595f87ee76ba7`. Test files contain a new random guest ID on every run. Compare values within one run.

| Network | File SHA-256 before and after the host restart | Result |
| --- | --- | --- |
| Off | `02f887dc8468862cfef401a04a787edcd25ec587439379942111a28edc88bb57` | Matched |
| Isolated hub | `f45df8d607922ec6dfb53ca5a6d284ab7e3f4c0ea819e2fe849792eaee4041f1` | Matched |

- Both guests started and stopped cleanly on each side of the [host restart](../../scripts/guest/vm/lifecycle.sh). The boot ID changed. The VM IDs and network selections persisted. Members could neither create nor control VMs. The other administrator's requests for the first guest returned HTTP 403. The reverse check also passed after restart. Logout prevented further control with that session and the guest continued running.
- Safari 27.2 showed [creation with networking off](../images/vm-create.webp), [running](../images/vm-running.webp), [clean shutdown](../images/vm-stopped.webp), [file verification on restart in German at 745 px](../images/vm-restart-de.webp) and [denied member access](../images/vm-denied.webp). The isolated hub was exercised by the automated HTTPS check.
- Two earlier, discarded attempts exposed a missing read-only probe descriptor and an unnecessary network boot ROM. The final run supplied both access modes and disabled the ROM. The launcher discarded all three hosts and their generated data.

### Host capabilities

- On macOS ARM64, the command returned `KVM_NOT_LINUX` and denied all four management commands. The command and tests also cross-compiled for Linux AMD64.
- On isolated Debian ARM64, the [node tests](../../server/vm/device_linux_test.go) rejected a regular file, a directory, a FIFO and a symbolic link. The unprivileged probe found no `/dev/kvm`, returned `KVM_UNAVAILABLE` with `managementEnabled` set to `false` and exited with status 1. The launcher discarded the environment and released the reservation.
- On both systems, the [fake device](../../server/vm/probe_test.go) exercised denied access, different API versions, query failures and reported or unknown vCPU limits. The [command tests](../../scripts/guest/vm/main_test.go) confirmed that even a successful probe leaves management disabled. Access to a working KVM device remains unverified.

Physical server hardware and working KVM remain untested. The cold restart covered the disposable Debian host after orderly guest shutdown. Power loss, live restart, guest autostart, full operating system installations and data recovery after disk failure remain outside this result. Keep [#48](https://github.com/Florian-Cullmann/runmybox/issues/48) open for representative hardware evidence.
