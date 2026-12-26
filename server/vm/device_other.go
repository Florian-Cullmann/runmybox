//go:build !linux

package vm

// Probe does not inspect devices on non-Linux systems.
func Probe() Capability {
	return Capability{Code: "KVM_NOT_LINUX",
		Message: "KVM requires Linux. Run the check on the Linux server."}
}
