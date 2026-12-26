package main

import (
	"encoding/json"
	"net/http"
	"strings"
	"testing"
	"time"

	"github.com/Florian-Cullmann/runmybox/server/terminal"
)

// Local review console only. Administrators do not grant themselves rights
// through the browser. Always start with both grants absent.
func (app *service) operatorPermission(line string) bool {
	tokens := strings.Fields(line)
	if len(tokens) != 3 || (tokens[0] != "grant" && tokens[0] != "revoke") {
		return false
	}
	sessions := app.sessions
	sessions.mu.Lock()
	defer sessions.mu.Unlock()
	actor := app.directory.users[tokens[1]]
	if app.directory.unavailable() || actor == nil || !actor.desktop || !actor.admin {
		return false
	}
	rights := operatorRights{processes: tokens[2] == "processes", terminal: tokens[2] == "terminal"}
	if rights == (operatorRights{}) {
		return false
	}
	if tokens[0] == "revoke" {
		sessions.revokeToolsLocked(actor, rights)
	} else if rights.processes {
		actor.tools.processes = true
	} else {
		actor.tools.terminal = true
	}
	return true
}

func (app *service) reapTerminals() {
	s := app.sessions
	s.mu.Lock()
	defer s.mu.Unlock()
	for handle, entry := range s.active {
		if entry.terminal == nil {
			continue
		}
		if app.directory.unavailable() || app.directory.users[entry.user] != entry.owner ||
			!s.now().Before(entry.expires()) {
			s.removeLocked(handle)
		} else if !entry.owner.desktop || !entry.owner.admin {
			s.revokeToolsLocked(entry.owner, entry.owner.tools)
		}
	}
}

func operatorRequest(auth ticket, quotedRef, action string) *http.Request {
	body, _ := json.Marshal(map[string]any{"id": json.RawMessage(quotedRef), "action": action})
	return request("POST", terminalPath+"/run", auth, string(body))
}

func TestOperatorToolsLiveRevocation(t *testing.T) {
	r := setup(t)
	r.app.directory.users["morgan"].admin = true
	first, second, other := r.signIn(), r.signIn(), r.loginAs("morgan", "morgan-test-only")
	open, runs := 0, 0
	r.app.tools.terminal = func() *terminal.Connection {
		open++
		return &terminal.Connection{
			Alive: func() bool { return true },
			Run:   func(action string) (string, bool) { runs++; return "/samples", true },
			Stop:  func() { open-- },
		}
	}
	for _, line := range []string{"grant unknown terminal", "grant robin both", "grant robin terminal now", "permit robin processes"} {
		if r.app.operatorPermission(line) {
			t.Fatal("unexpected grant", line)
		}
	}
	if !r.app.operatorPermission("grant robin terminal") {
		t.Fatal("grant refused")
	}
	ref := r.openTerminal(first)
	r.check(operatorRequest(first, ref, "location"), 200)
	for _, invalid := range []string{"", "pwd", "location;print", "list\n", "identity /"} {
		r.check(operatorRequest(first, ref, invalid), 400)
	}
	r.check(operatorRequest(other, ref, "location"), 403)
	r.check(request("POST", terminalPath, other, ""), 403)
	r.check(operatorRequest(second, ref, "location"), 403)
	next := r.openTerminal(first)
	r.check(operatorRequest(first, ref, "location"), 403)
	r.openTerminal(second)
	if open != 2 || runs != 1 {
		t.Fatal("unexpected number of shells or executions")
	}
	r.app.operatorPermission("revoke robin processes")
	if open != 2 {
		t.Fatal("process revocation affected shell access")
	}
	r.app.operatorPermission("revoke robin terminal")
	if open != 0 {
		t.Fatal("withdrawal left a running shell")
	}
	r.app.operatorPermission("grant robin terminal")
	r.check(operatorRequest(first, next, "location"), 403)
	ref = r.openTerminal(first)
	r.check(request("POST", closePath, first, ref), 204)
	if open != 0 {
		t.Fatal("close did not stop the shell")
	}
	r.openTerminal(first)
	r.now = r.now.Add(idleTTL + time.Second)
	r.app.reapTerminals()
	if open != 0 {
		t.Fatal("no polling request should be needed to end an expired shell")
	}
}

func TestOperatorToolsOutputAndRecovery(t *testing.T) {
	r := setup(t)
	auth := r.signIn()
	r.app.operatorPermission("grant robin terminal")
	closed := 0
	for _, output := range []string{"private\x1b[2J", strings.Repeat("x", 513)} {
		r.app.tools.terminal = func() *terminal.Connection {
			return &terminal.Connection{
				Alive: func() bool { return true },
				Run:   func(string) (string, bool) { return output, true },
				Stop:  func() { closed++ },
			}
		}
		ref := r.openTerminal(auth)
		res := r.check(operatorRequest(auth, ref, "location"), 503)
		if strings.Contains(res.Body.String(), "private") {
			t.Fatal("untrusted output was displayed")
		}
		r.check(operatorRequest(auth, ref, "location"), 403)
	}
	if closed != 2 {
		t.Fatal("failed outputs did not close the respective shell")
	}
	for _, appID := range []string{"process-viewer", "terminal"} {
		layout := strings.Replace(sampleLayout, "browser", appID, 1)
		r.check(request("PUT", layoutPath, auth, layout), 400)
	}
}
