# Virtual machine host check

[#48](https://github.com/Florian-Cullmann/runmybox/issues/48) · [VM-01](../requirements.md#applications-and-virtualization) · [OPS-01](../requirements.md#system-administration) · [ACCESS-02](../requirements.md#access-and-sharing) · [CORE-02](../requirements.md#project-principles-and-operating-context) · [Q-24](../open-questions.md#applications-and-virtualization)

The [local command](../../scripts/guest/vm/main.go) checks the Linux KVM interface for the account running it. Guest management is disabled for everyone. The check creates no VM, attaches no storage or network and never falls back to software emulation. The [USB boot review for #46](usb-boot.md) used an emulator and supplies no evidence of hardware acceleration.

## How to test

From the repository root with Go and the module dependencies available, run these checks as the intended account without elevating privileges.

1. Run `go test ./server/vm ./scripts/guest/vm`. The tests use fake KVM responses and, on Linux, temporary filesystem entries. They need no KVM access.
2. Run `go run ./scripts/guest/vm check`. Expect one JSON report with the probe platform, a KVM result and `managementEnabled` set to `false`. Only `KVM_API_AVAILABLE` exits successfully.
3. Run `go run ./scripts/guest/vm start`. Expect a disabled message and a nonzero exit. The same applies to `create`, `inspect` and `stop`. The command rejects management requests before probing the host or reading guest details.

### Optional Debian check on Apple silicon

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

On 26 December 2026 the following checks passed.

- On macOS ARM64, the command returned `KVM_NOT_LINUX` and denied all four management commands. The command and tests also cross-compiled for Linux AMD64.
- On isolated Debian ARM64, the [node tests](../../server/vm/device_linux_test.go) rejected a regular file, a directory, a FIFO and a symbolic link. The unprivileged probe found no `/dev/kvm`, returned `KVM_UNAVAILABLE` with `managementEnabled` set to `false` and exited with status 1. The launcher discarded the environment and released the reservation.
- On both systems, the [fake device](../../server/vm/probe_test.go) exercised denied access, different API versions, query failures and reported or unknown vCPU limits. The [command tests](../../scripts/guest/vm/main_test.go) confirmed that even a successful probe leaves management disabled. Access to a working KVM device remains unverified.

The owner still needs to decide the guest, devices, storage, network and management permissions in Q-24. After that decision, #48 needs a representative server, a disposable guest and generated files. Verify approved operations from the desktop, check denial for an unrelated account and compare the files after a host restart. None of those lifecycle checks has run.
