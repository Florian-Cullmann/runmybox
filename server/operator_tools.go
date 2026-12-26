package main

import (
	"encoding/json"
	"net/http"

	"github.com/Florian-Cullmann/runmybox/server/processviewer"
	"github.com/Florian-Cullmann/runmybox/server/terminal"
)

const (
	processesPath = "/api/v1/operator/processes"
	terminalPath  = "/api/v1/operator/terminal"
)

// Both the account rights and the adapters are unset outside tests.
// Neither account management nor a desktop session can grant access.
type operatorRights struct {
	processes, terminal bool
}

type operatorTools struct {
	processes processviewer.Source
	terminal  terminal.Open
}

// Callers hold sessions.mu. Withdrawing one right leaves the other
// untouched. Regranting access can never reactivate a previous reference.
func (s *sessions) revokeToolsLocked(a *account, remove operatorRights) {
	if remove.processes {
		a.tools.processes = false
	}
	if remove.terminal {
		a.tools.terminal = false
		for handle, entry := range s.active {
			if entry.owner == a && entry.terminal != nil {
				entry.terminal.Close()
				entry.terminal = nil
				s.active[handle] = entry
			}
		}
	}
}

func (app *service) operatorRoutes(mux *http.ServeMux) {
	mux.HandleFunc("GET "+processesPath, app.operatorTool)
	mux.HandleFunc("POST "+terminalPath, app.operatorTool)
	mux.HandleFunc("POST "+terminalPath+"/continue", app.operatorTool)
	mux.HandleFunc("POST "+terminalPath+"/close", app.operatorTool)
	mux.HandleFunc("POST "+terminalPath+"/run", app.operatorTool)
}

func (app *service) operatorTool(w http.ResponseWriter, r *http.Request) {
	// Keep references out of URLs. Continue and close take a single JSON
	// string. No operation accepts identity, permissions or command text.
	var input struct {
		ID     string
		Action string
	}
	if r.URL.RawQuery != "" || r.URL.RawPath != "" || r.Method == http.MethodHead {
		problem(w, 400, "INVALID_REQUEST")
		return
	}
	switch r.URL.Path {
	case terminalPath + "/continue", terminalPath + "/close":
		if !decodeInput(w, r, &input.ID) || !generatedID.MatchString(input.ID) {
			problem(w, 400, "INVALID_REQUEST")
			return
		}
	case terminalPath + "/run":
		if !decodeInput(w, r, &input) || !generatedID.MatchString(input.ID) || !terminal.Supported(input.Action) {
			problem(w, 400, "INVALID_REQUEST")
			return
		}
	default:
		if r.ContentLength != 0 || len(r.TransferEncoding) != 0 {
			problem(w, 400, "INVALID_REQUEST")
			return
		}
	}
	result, code := app.operatorOperation(r, input.ID, input.Action)
	switch code {
	case "":
		if result == nil {
			w.WriteHeader(http.StatusNoContent)
			return
		}
		w.Header().Set("Content-Type", "application/json")
		json.NewEncoder(w).Encode(result)
	case "SIGN_IN_REQUIRED", "SESSION_LOCKED":
		problem(w, 401, code)
	case "INVALID_REQUEST_TOKEN", "ACCESS_DENIED":
		problem(w, 403, code)
	default:
		problem(w, 503, "ACCESS_UNAVAILABLE")
	}
}

// Serialize bounded local operations with login, lock, logout
// and policy changes. Never read or write to the network while holding mu.
func (app *service) operatorOperation(r *http.Request, id, action string) (any, string) {
	s := app.sessions
	s.mu.Lock()
	defer s.mu.Unlock()
	handle := cookie(r, authCookie)
	entry, code := app.authenticateLocked(r, handle)
	if code != "" {
		return nil, code
	}
	origins := r.Header.Values("Origin")
	if len(origins) > 1 || len(origins) == 1 && origins[0] != app.origin ||
		len(r.Header.Values(csrfHeader)) != 1 || !validToken(entry, r.Header.Get(csrfHeader)) {
		return nil, "INVALID_REQUEST_TOKEN"
	}
	actor := entry.owner
	if !actor.admin {
		s.revokeToolsLocked(actor, actor.tools)
		return nil, "ACCESS_DENIED"
	}

	if r.URL.Path == processesPath {
		if !actor.tools.processes {
			return nil, "ACCESS_DENIED"
		}
		rows, ok := app.tools.processes.Snapshot()
		if !ok {
			return nil, "ACCESS_UNAVAILABLE"
		}
		return rows, ""
	}
	if !actor.tools.terminal {
		return nil, "ACCESS_DENIED"
	}
	if r.URL.Path == terminalPath {
		entry.terminal.Close()
		entry.terminal = nil
		s.active[handle] = entry
		ref := app.tools.terminal.Start()
		if ref == nil {
			return nil, "ACCESS_UNAVAILABLE"
		}
		entry.terminal = ref
		s.active[handle] = entry
		return ref.ID(), ""
	}
	current := entry.terminal
	if current == nil || current.ID() != id {
		return nil, "ACCESS_DENIED"
	}
	if r.URL.Path == terminalPath+"/run" {
		if output, ok := current.Run(action); ok {
			return struct {
				Output string `json:"output"`
			}{output}, ""
		}
		code = "ACCESS_UNAVAILABLE"
	} else if r.URL.Path == terminalPath+"/continue" {
		if current.Continue() {
			return nil, ""
		}
		code = "ACCESS_UNAVAILABLE"
	}
	entry.terminal.Close()
	entry.terminal = nil
	s.active[handle] = entry
	return nil, code
}
