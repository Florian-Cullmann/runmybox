package main

import (
	"crypto/rand"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/Florian-Cullmann/runmybox/server/containers"
	"github.com/Florian-Cullmann/runmybox/server/processviewer"
	"github.com/Florian-Cullmann/runmybox/server/terminal"
)

const (
	continuePath = terminalPath + "/continue"
	closePath    = terminalPath + "/close"
)

type toolCalls struct{ reads, opens, probes int }

// Nothing is started. These counters and generated rows are the only
// effects an authorized request can have outside the session map.
func (r *review) installToolDoubles() *toolCalls {
	calls := &toolCalls{}
	r.app.tools = operatorTools{
		processes: func() ([]processviewer.Row, error) {
			calls.reads++
			return []processviewer.Row{{PID: 73, State: "running"}}, nil
		},
		terminal: func() *terminal.Connection {
			calls.opens++
			return &terminal.Connection{
				Alive: func() bool { calls.probes++; return true },
				Run:   func(string) (string, bool) { return "/", true },
				Stop:  func() {},
			}
		},
	}
	return calls
}

func (r *review) openTerminal(auth ticket) string {
	r.Helper()
	res := r.check(request("POST", terminalPath, auth, ""), 200)
	var id string
	if json.Unmarshal(res.Body.Bytes(), &id) != nil || !generatedID.MatchString(id) || id == auth.token {
		r.Fatal("expected an opaque terminal reference")
	}
	return strconv.Quote(id)
}

func TestOperatorToolsDefaultDeny(t *testing.T) {
	r := setup(t)
	admin := r.signIn()
	member := r.loginAs("morgan", "morgan-test-only")
	fake := strconv.Quote(rand.Text())
	denied := func(auth ticket, status int) {
		t.Helper()
		for _, req := range []*http.Request{
			request("GET", processesPath, auth, ""), request("POST", terminalPath, auth, ""),
			request("POST", continuePath, auth, fake), request("POST", closePath, auth, fake),
		} {
			res := r.check(req, status)
			var body map[string]any
			if json.Unmarshal(res.Body.Bytes(), &body) != nil || len(body) != 3 ||
				body["status"] != float64(status) || body["code"] == nil || body["requestId"] == nil {
				t.Fatal("expected only a generic problem response")
			}
		}
	}
	denied(ticket{token: admin.token}, 401)
	denied(admin, 403)
	denied(member, 403)

	calls := r.installToolDoubles()
	denied(admin, 403)
	denied(member, 403)
	// A stray grant cannot promote a desktop user.
	r.app.directory.users["morgan"].tools = operatorRights{processes: true, terminal: true}
	denied(member, 403)
	r.app.directory.users["robin"].tools = operatorRights{processes: true, terminal: true}
	denied(ticket{cookie: admin.cookie}, 403)
	denied(ticket{admin.cookie, member.token}, 403)
	for _, req := range []*http.Request{request("GET", processesPath, admin, ""), request("POST", terminalPath, admin, "")} {
		for _, mutate := range []func(*http.Request){
			func(r *http.Request) { r.Header.Add(csrfHeader, admin.token) },
			func(r *http.Request) { r.Header.Set("Origin", "https://other.invalid") },
			func(r *http.Request) { r.Header.Add("Origin", localOrigin) },
			func(r *http.Request) { r.TLS = nil },
			func(r *http.Request) { r.Host = "other.invalid" },
		} {
			invalid := req.Clone(t.Context())
			mutate(invalid)
			r.check(invalid, 403)
		}
		req.AddCookie(member.cookie)
		r.check(req, 401)
	}
	for _, req := range []*http.Request{
		request("GET", processesPath+"?user=robin", admin, ""),
		request("GET", processesPath, admin, `{"args":true}`),
		request("HEAD", processesPath, admin, ""),
		request("POST", terminalPath+"?admin=true", admin, ""),
		request("POST", terminalPath, admin, `{"command":"sample","user":"robin"}`),
		request("POST", continuePath, admin, `{"id":`+fake+`,"input":"sample"}`),
		request("POST", continuePath, admin, fake+fake),
		request("POST", closePath, admin, `""`),
	} {
		r.check(req, 400)
	}
	r.check(request("GET", terminalPath, admin, ""), 405)
	r.check(request("POST", processesPath, admin, ""), 405)
	if *calls != (toolCalls{}) {
		t.Fatal("a denied request reached a tool")
	}
}

func TestOperatorToolsIndependentRevocation(t *testing.T) {
	r := setup(t)
	calls := r.installToolDoubles()
	one, two := r.signIn(), r.signIn()
	s, actor := r.app.sessions, r.app.directory.users["robin"]
	actor.tools.processes = true
	view := r.check(request("GET", processesPath, one, ""), 200)
	if strings.TrimSpace(view.Body.String()) != `[{"pid":73,"state":"running"}]` {
		t.Fatal("process view returned unexpected fields")
	}
	r.check(request("POST", terminalPath, one, ""), 403)
	actor.tools.terminal = true
	first, second := r.openTerminal(one), r.openTerminal(two)
	r.check(request("POST", continuePath, two, first), 403)
	r.check(request("POST", closePath, one, second), 403)
	s.mu.Lock()
	s.revokeToolsLocked(actor, operatorRights{processes: true})
	s.mu.Unlock()
	r.check(request("GET", processesPath, two, ""), 403)
	r.check(request("POST", continuePath, one, first), 204)
	r.check(request("POST", continuePath, two, second), 204)
	actor.tools.processes = true
	s.mu.Lock()
	s.revokeToolsLocked(actor, operatorRights{terminal: true})
	s.mu.Unlock()
	r.check(request("POST", continuePath, one, first), 403)
	r.check(request("POST", continuePath, two, second), 403)
	r.check(request("POST", terminalPath, r.signIn(), ""), 403)
	r.check(request("GET", processesPath, one, ""), 200)
	actor.tools.terminal = true
	r.check(request("POST", continuePath, one, first), 403)
	r.check(request("POST", continuePath, two, second), 403)
	old, next := r.openTerminal(one), r.openTerminal(one)
	r.check(request("POST", continuePath, one, old), 403)
	r.check(request("POST", closePath, one, next), 204)
	r.check(request("POST", continuePath, one, next), 403)
	if *calls != (toolCalls{reads: 2, opens: 4, probes: 2}) {
		t.Fatal("a withdrawn, stale or foreign reference reached a tool")
	}
}

func TestOperatorToolsSessionEnd(t *testing.T) {
	r := setup(t)
	calls := r.installToolDoubles()
	r.app.directory.users["robin"].tools = operatorRights{processes: true, terminal: true}
	one, two := r.signIn(), r.signIn()
	first, second := r.openTerminal(one), r.openTerminal(two)
	ended := func(auth ticket, id string) {
		t.Helper()
		r.check(request("POST", continuePath, auth, id), 401)
		r.check(request("POST", terminalPath, auth, ""), 401)
		r.check(request("GET", processesPath, auth, ""), 401)
		if r.app.sessions.active[auth.cookie.Value].terminal != nil {
			t.Fatal("ended session retained its reference")
		}
	}
	r.check(request("POST", lockPath, one, ""), 204)
	ended(one, first)
	r.check(request("POST", continuePath, two, second), 204)
	unlock := r.check(request("POST", unlockPath, one, unlockJSON), 200)
	var session struct{ CSRF string }
	if json.Unmarshal(unlock.Body.Bytes(), &session) != nil {
		t.Fatal("missing unlocked session")
	}
	fresh := ticket{readCookie(t, unlock.Result(), authCookie), session.CSRF}
	ended(one, first)
	r.check(request("POST", continuePath, fresh, first), 403)
	id := r.openTerminal(fresh)
	r.check(request("DELETE", api, fresh, ""), 204)
	ended(fresh, id)

	login := request("POST", api, r.page(), credentialsJSON)
	login.AddCookie(two.cookie)
	r.check(login, 200)
	ended(two, second)

	auth := r.signIn()
	id = r.openTerminal(auth)
	r.now = r.now.Add(idleTTL - time.Second)
	r.check(request("POST", continuePath, auth, id), 204)
	r.check(request("GET", processesPath, auth, ""), 200)
	r.now = r.now.Add(time.Second)
	ended(auth, id)

	auth = r.signIn()
	id = r.openTerminal(auth)
	end := r.now.Add(absoluteTTL)
	for r.now.Add(idleTTL / 2).Before(end) {
		r.now = r.now.Add(idleTTL / 2)
		r.check(request("POST", api+"/activity", auth, ""), 200)
	}
	r.now = end
	ended(auth, id)
	if *calls != (toolCalls{reads: 1, opens: 5, probes: 2}) {
		t.Fatal("session invalidation failed to prevent work")
	}
}

func TestOperatorToolsAccountLoss(t *testing.T) {
	r := setup(t)
	calls := r.installToolDoubles()
	d := r.app.directory
	operator := d.users["robin"]
	rights := operatorRights{processes: true, terminal: true}
	operator.tools = rights
	one, two := r.signIn(), r.signIn()
	first, second := r.openTerminal(one), r.openTerminal(two)
	// Commit a real membership withdrawal. It signs out every session of
	// the affected user, even the administrator confirming the change.
	removal := change{Revision: d.revision, Action: "membership", Group: d.groups[0].Folder.ID, Members: []string{"morgan"}}
	pending := r.preview(one, removal)
	r.post(one, "confirm", decision{pending.Token}, 200, nil)
	r.check(request("POST", continuePath, one, first), 401)
	r.check(request("POST", continuePath, two, second), 401)
	auth := r.signIn()
	r.check(request("POST", continuePath, auth, first), 403)
	ref := r.openTerminal(auth)
	r.app.containerCall = func(containers.Request) containers.Reply {
		return containers.Reply{SignOut: []string{operator.name}}
	}
	r.check(request("GET", containersPath, auth, ""), 401)
	r.check(request("POST", continuePath, auth, ref), 401)

	auth = r.signIn()
	ref = r.openTerminal(auth)
	operator.desktop = false
	r.check(request("POST", continuePath, auth, ref), 403)
	operator.desktop, operator.tools = true, rights
	r.check(request("POST", continuePath, auth, ref), 403)
	ref = r.openTerminal(auth)
	delete(d.users, operator.name)
	r.check(request("POST", continuePath, auth, ref), 401)
	d.users[operator.name] = operator
	r.check(request("POST", continuePath, auth, ref), 401)

	auth = r.signIn()
	ref = r.openTerminal(auth)
	replacement := *operator
	d.users[operator.name] = &replacement
	r.check(request("POST", continuePath, auth, ref), 401)
	r.check(request("GET", processesPath, auth, ""), 401)
	auth = r.signIn()
	r.check(request("POST", continuePath, auth, ref), 403)

	// A generated administrator loses that role before the actual account
	// disable and re-enable operations.
	member := r.loginAs("morgan", "morgan-test-only")
	target := d.users["morgan"]
	target.admin, target.tools = true, rights
	ref = r.openTerminal(member)
	target.admin = false
	r.check(request("POST", continuePath, member, ref), 403)
	target.admin, target.tools = true, rights
	r.check(request("POST", continuePath, member, ref), 403)
	ref = r.openTerminal(member)
	target.admin = false
	for _, action := range []string{"disable", "enable"} {
		pending := r.preview(auth, change{Revision: d.revision, Action: action, User: target.name})
		r.post(auth, "confirm", decision{pending.Token}, 200, nil)
		r.check(request("POST", continuePath, member, ref), 401)
	}
	if target.tools != (operatorRights{}) || calls.probes != 0 {
		t.Fatal("account loss retained a grant or accepted a reference")
	}
}

func TestOperatorToolsLockedAccountReplacement(t *testing.T) {
	r := setup(t)
	r.installToolDoubles()
	d := r.app.directory
	d.users["robin"].tools = operatorRights{terminal: true}
	first, second := r.signIn(), r.signIn()
	ref := r.openTerminal(first)
	for _, auth := range []ticket{first, second} {
		r.check(request("POST", lockPath, auth, ""), 204)
	}
	// Even a replacement with the same name and password needs a new login.
	replacement := *d.users["robin"]
	d.users["robin"] = &replacement
	r.check(request("POST", unlockPath, first, unlockJSON), 403)
	page := r.check(request("GET", "/login", second, ""), 200)
	login := loginTicket(t, page.Result(), page.Body.String())
	for _, auth := range []ticket{first, second} {
		if _, ok := r.app.sessions.active[auth.cookie.Value]; ok {
			t.Fatal("stale lock survived account replacement")
		}
		r.check(request("POST", continuePath, auth, ref), 401)
	}
	r.check(request("POST", api, login, credentialsJSON), 200)
}

func TestOperatorToolsRestart(t *testing.T) {
	path := filepath.Join(t.TempDir(), "state")
	r := accountReview(t, path, true)
	r.installToolDoubles()
	auth := r.loginAs(testAdmin, adminPassword)
	r.app.directory.users[testAdmin].tools = operatorRights{processes: true, terminal: true}
	ref := r.openTerminal(auth)
	// Force a real policy save with both transient grants present.
	r.post(auth, "groups", createGroupInput{"Sample"}, 200, nil)
	r.app.directory.close()

	r = accountReview(t, path, false)
	calls := r.installToolDoubles()
	r.check(request("POST", continuePath, auth, ref), 401)
	fresh := r.loginAs(testAdmin, adminPassword)
	r.check(request("GET", processesPath, fresh, ""), 403)
	r.check(request("POST", terminalPath, fresh, ""), 403)
	if *calls != (toolCalls{}) {
		t.Fatal("restart restored a transient right")
	}
}

func TestOperatorToolsRevokeDuringRequest(t *testing.T) {
	r := setup(t)
	calls := r.installToolDoubles()
	auth := r.signIn()
	actor := r.app.directory.users["robin"]
	actor.tools.terminal = true
	ref := r.openTerminal(auth)
	req := request("POST", continuePath, auth, ref)
	reader, writer := io.Pipe()
	defer writer.Close()
	req.Body = reader
	res := httptest.NewRecorder()
	done := make(chan struct{})
	go func() {
		defer close(done)
		defer reader.Close()
		r.handler.ServeHTTP(res, req)
	}()
	// A partial request must not hold the policy lock or reserve access.
	if _, err := io.WriteString(writer, ref[:1]); err != nil {
		t.Fatal(err)
	}
	s := r.app.sessions
	s.mu.Lock()
	s.revokeToolsLocked(actor, operatorRights{terminal: true})
	s.mu.Unlock()
	if _, err := io.WriteString(writer, ref[1:]); err != nil {
		t.Fatal(err)
	}
	writer.Close()
	<-done
	if res.Code != 403 || calls.probes != 0 {
		t.Fatal("request read before revocation reached a terminal after withdrawal")
	}
}

func TestOperatorToolsUnavailable(t *testing.T) {
	r := setup(t)
	auth := r.signIn()
	r.app.directory.users["robin"].tools = operatorRights{processes: true, terminal: true}
	r.check(request("GET", processesPath, auth, ""), 503)
	r.check(request("POST", terminalPath, auth, ""), 503)
	rows := make([]processviewer.Row, 257)
	for i := range rows {
		rows[i] = processviewer.Row{PID: int32(i + 1), State: "sleeping"}
	}
	r.app.tools.processes = func() ([]processviewer.Row, error) { return rows[:256], nil }
	r.check(request("GET", processesPath, auth, ""), 200)
	const marker = "sensitive sample"
	for _, source := range []processviewer.Source{
		func() ([]processviewer.Row, error) { return nil, nil },
		func() ([]processviewer.Row, error) { return nil, errors.New(marker) },
		func() ([]processviewer.Row, error) { return []processviewer.Row{{PID: 1, State: marker}}, nil },
		func() ([]processviewer.Row, error) { return []processviewer.Row{{PID: -1, State: "running"}}, nil },
		func() ([]processviewer.Row, error) { return rows, nil },
	} {
		r.app.tools.processes = source
		res := r.check(request("GET", processesPath, auth, ""), 503)
		if strings.Contains(res.Body.String(), marker) {
			t.Fatal("returned untrusted process information")
		}
	}
	r.app.tools.terminal = func() *terminal.Connection { return nil }
	r.check(request("POST", terminalPath, auth, ""), 503)
	r.app.tools.terminal = func() *terminal.Connection {
		return &terminal.Connection{Alive: func() bool { return false }, Run: func(string) (string, bool) { return "", false }, Stop: func() {}}
	}
	ref := r.openTerminal(auth)
	r.check(request("POST", continuePath, auth, ref), 503)
	r.check(request("POST", continuePath, auth, ref), 403)

	calls := r.installToolDoubles()
	ref = r.openTerminal(auth)
	r.app.directory.store = &accountStore{offline: true}
	r.check(request("POST", continuePath, auth, ref), 503)
	r.check(request("GET", processesPath, auth, ""), 503)
	if *calls != (toolCalls{opens: 1}) {
		t.Fatal("tools remained available without account policy")
	}
}

func TestOperatorToolsOverTLS(t *testing.T) {
	r := setup(t)
	calls := r.installToolDoubles()
	ts := httptest.NewTLSServer(r.handler)
	defer ts.Close()
	send := func(method, path string, auth ticket, body string, status int) (*http.Response, string) {
		t.Helper()
		req, err := http.NewRequest(method, ts.URL+path, strings.NewReader(body))
		if err != nil {
			t.Fatal(err)
		}
		req.Host = strings.TrimPrefix(localOrigin, "https://")
		req.Header = request(method, path, auth, body).Header
		res, err := ts.Client().Do(req)
		if err != nil {
			t.Fatal(err)
		}
		defer res.Body.Close()
		data, err := io.ReadAll(res.Body)
		if err != nil || res.StatusCode != status || res.Header.Get("Cache-Control") != "no-store" {
			t.Fatalf("%s %s: expected %d and no-store, got %d", method, path, status, res.StatusCode)
		}
		return res, string(data)
	}
	page, html := send("GET", "/login", ticket{}, "", 200)
	login, data := send("POST", api, loginTicket(t, page, html), credentialsJSON, 200)
	var session struct{ CSRF string }
	if json.Unmarshal([]byte(data), &session) != nil || session.CSRF == "" {
		t.Fatal("missing session token")
	}
	auth := ticket{readCookie(t, login, authCookie), session.CSRF}
	send("POST", terminalPath, auth, "", 403)
	s := r.app.sessions
	s.mu.Lock()
	operator := r.app.directory.users["robin"]
	operator.tools.terminal = true
	s.mu.Unlock()
	_, ref := send("POST", terminalPath, auth, "", 200)
	send("GET", processesPath, auth, "", 403)
	send("POST", continuePath, auth, ref, 204)
	s.mu.Lock()
	s.revokeToolsLocked(operator, operatorRights{terminal: true})
	s.mu.Unlock()
	send("POST", continuePath, auth, ref, 403)
	send("POST", terminalPath, auth, "", 403)
	send("GET", api, auth, "", 200)
	send("DELETE", api, auth, "", 204)
	send("POST", continuePath, auth, ref, 401)
	if *calls != (toolCalls{opens: 1, probes: 1}) {
		t.Fatal("unexpected tool effects over HTTPS")
	}
}
