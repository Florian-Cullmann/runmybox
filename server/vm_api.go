package main

import (
	"encoding/json"
	"net/http"

	"github.com/Florian-Cullmann/runmybox/server/vm"
)

const vmPath = "/api/v1/vm"

type vmView struct {
	vm.View
	KVM string `json:"kvm"`
}

// Only the dedicated test executable registers these routes. The capability
// probe is diagnostic. It never grants access or selects an accelerator.
func (app *service) enableVMReview(c *vm.Controller, capability vm.Capability) {
	app.vmRoutes = func(mux *http.ServeMux) {
		handle := func(w http.ResponseWriter, r *http.Request) {
			op := vm.Request{Action: "inspect"}
			if r.Method == http.MethodPost {
				op = vm.Request{}
				if !decodeInput(w, r, &op) {
					problem(w, 400, "INVALID_REQUEST")
					return
				}
			} else if r.Method != http.MethodGet || r.ContentLength != 0 {
				problem(w, 400, "INVALID_REQUEST")
				return
			}
			if r.URL.RawQuery != "" || r.URL.RawPath != "" {
				problem(w, 400, "INVALID_REQUEST")
				return
			}
			view, status, code := app.vmOperation(c, r, op)
			if code != "" {
				problem(w, status, code)
				return
			}
			json.NewEncoder(w).Encode(vmView{view, capability.Code})
		}
		mux.HandleFunc("GET "+vmPath, handle)
		mux.HandleFunc("POST "+vmPath, handle)
	}
}

func (app *service) vmOperation(c *vm.Controller, r *http.Request, op vm.Request) (vm.View, int, string) {
	app.sessions.mu.Lock()
	defer app.sessions.mu.Unlock()
	entry, code := app.authenticateLocked(r, cookie(r, authCookie))
	switch code {
	case "":
	case "ACCESS_UNAVAILABLE":
		return vm.View{}, 503, code
	case "SIGN_IN_REQUIRED", "SESSION_LOCKED":
		return vm.View{}, 401, code
	default:
		return vm.View{}, 403, code
	}
	a := app.directory.users[entry.user]
	if !a.admin || !validToken(entry, r.Header.Get(csrfHeader)) {
		return vm.View{}, 403, "ACCESS_DENIED"
	}
	// home.ID is generated once and survives reboot, independently of the
	// login name. No client input is ever used to select another account.
	view, err := c.Apply(a.home.ID, op)
	switch err {
	case nil:
		return view, 200, ""
	case vm.ErrConflict:
		return vm.View{}, 409, "VM_CHANGED"
	case vm.ErrDenied:
		return vm.View{}, 403, "ACCESS_DENIED"
	case vm.ErrRequest:
		return vm.View{}, 400, "INVALID_REQUEST"
	default:
		return vm.View{}, 503, "VM_UNAVAILABLE"
	}
}
