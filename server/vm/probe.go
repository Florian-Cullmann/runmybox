// Package vm separates read-only KVM checks from test guest lifecycle control.
package vm

import (
	"errors"
	"syscall"
)

// Capability describes the probing process's access, never permission to run a guest.
type Capability struct {
	Code       string `json:"code"`
	Message    string `json:"message"`
	APIVersion int    `json:"apiVersion,omitempty"`
	MaxVCPUs   int    `json:"maxVCPUs,omitempty"`
}

// APIAvailable means the KVM system queries succeeded.
const APIAvailable = "KVM_API_AVAILABLE"

// Linux UAPI, include/uapi/linux/kvm.h. Both requests are system queries.
const (
	getAPIVersion  = 0xae00
	checkExtension = 0xae03
	capMaxVCPUs    = 66
)

type device interface {
	query(request, arg uintptr) (int, error)
	close()
}

var errWrongDevice = errors.New("unexpected KVM device")

func probeLinux(open func(string) (device, error)) Capability {
	dev, err := open("/dev/kvm")
	if err != nil {
		return failure(err)
	}
	defer dev.close()

	version, err := dev.query(getAPIVersion, 0)
	if err != nil {
		return failure(err)
	}
	if version != 12 {
		return Capability{Code: "KVM_INCOMPATIBLE", APIVersion: version,
			Message: "This KVM interface is incompatible. Check for a kernel with KVM API version 12."}
	}
	maxVCPUs, err := dev.query(checkExtension, capMaxVCPUs)
	if err != nil {
		return failure(err)
	}
	// Zero means the kernel does not report this extension. Do not invent a limit.
	return Capability{Code: APIAvailable, APIVersion: version, MaxVCPUs: maxVCPUs,
		Message: "The KVM API responded. Guest startup remains untested."}
}

func failure(err error) Capability {
	switch {
	case errors.Is(err, syscall.EACCES), errors.Is(err, syscall.EPERM):
		return Capability{Code: "KVM_ACCESS_DENIED",
			Message: "KVM access was denied. Review the current account's device permissions and isolation policy."}
	case errors.Is(err, syscall.ENOENT), errors.Is(err, syscall.ENODEV), errors.Is(err, syscall.ENXIO):
		return Capability{Code: "KVM_UNAVAILABLE",
			Message: "KVM is unavailable here. Check hardware virtualization, kernel support and device visibility."}
	case errors.Is(err, errWrongDevice), errors.Is(err, syscall.ELOOP), errors.Is(err, syscall.ENOTTY):
		return Capability{Code: "KVM_INVALID_DEVICE",
			Message: "The KVM device could not be verified. Check the server's device configuration."}
	case errors.Is(err, syscall.ENOSYS):
		return Capability{Code: "KVM_PROBE_UNSUPPORTED",
			Message: "A required system call is unavailable. Check kernel support and isolation policy."}
	default:
		return Capability{Code: "KVM_CHECK_FAILED",
			Message: "The KVM check failed. Review the local system logs before retrying."}
	}
}
