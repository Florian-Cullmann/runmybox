// Command vm performs a local, read-only host check.
package main

import (
	"encoding/json"
	"fmt"
	"io"
	"os"
	"runtime"

	"github.com/Florian-Cullmann/runmybox/server/vm"
)

const disabled = "VM management is disabled. This build only supports the local KVM check."

type report struct {
	Platform          string        `json:"platform"`
	KVM               vm.Capability `json:"kvm"`
	ManagementEnabled bool          `json:"managementEnabled"`
}

func main() {
	os.Exit(run(os.Args[1:], os.Stdout, os.Stderr, vm.Probe))
}

func run(args []string, out, errOut io.Writer, probe func() vm.Capability) int {
	// Never parse guest or identity arguments, or probe the host, for a
	// management request. Even a successful check grants no authority.
	if len(args) > 0 {
		switch args[0] {
		case "create", "inspect", "start", "stop":
			fmt.Fprintln(errOut, disabled)
			return 1
		}
	}
	if len(args) != 1 || args[0] != "check" {
		fmt.Fprintln(errOut, "Expected a local check. Run vm check without additional arguments.")
		return 2
	}
	result := report{Platform: runtime.GOOS + "/" + runtime.GOARCH, KVM: probe(), ManagementEnabled: false}
	if err := json.NewEncoder(out).Encode(result); err != nil {
		fmt.Fprintln(errOut, "The report could not be written. Check the output destination.")
		return 1
	}
	if result.KVM.Code != vm.APIAvailable {
		return 1
	}
	return 0
}
