package containers

import (
	"errors"
	"strings"
	"testing"
	"time"
)

type fakeEngine struct {
	running                        map[string]string
	last                           Instance
	unavailable, failStop, offline bool
	checks                         int
}

func (f *fakeEngine) Available(s Service) bool { f.checks++; return !f.unavailable && s.Image == image }
func (f *fakeEngine) States() (map[string]string, error) {
	if f.offline {
		return nil, errors.New("offline")
	}
	return f.running, nil
}
func (f *fakeEngine) Start(i Instance) error { f.running[i.ID] = "running"; f.last = i; return nil }
func (f *fakeEngine) Remove(id string) error {
	if f.failStop {
		return errors.New("busy")
	}
	delete(f.running, id)
	return nil
}

func guest() (*Manager, *fakeEngine, Request) {
	f := &fakeEngine{running: map[string]string{}}
	m := NewManager(f, image)
	r := Request{Actor: "robin", Session: "one", Directory: 1, Expires: time.Now().Add(time.Hour), Users: []string{"morgan", "robin"}, Groups: []Group{{"team", "Field team", []string{"morgan", "robin"}}}}
	return m, f, r
}

func call(t *testing.T, m *Manager, r Request, c Command, want string) Reply {
	t.Helper()
	r.Command = c
	res := m.Handle(r)
	if res.Result.Code != want {
		t.Fatalf("%s: got %q want %q", c.Action, res.Result.Code, want)
	}
	return res
}

func review(t *testing.T, m *Manager, r Request, c Command) Command {
	t.Helper()
	res := call(t, m, r, c, "")
	return Command{Action: "confirm", Token: res.Result.Review.Token}
}

func commit(t *testing.T, m *Manager, r Request, c Command) Reply {
	t.Helper()
	return call(t, m, r, review(t, m, r, c), "")
}

var install = Command{Action: "install", Definition: minimal}

func TestBoundSingleUseApprovals(t *testing.T) {
	m, f, r := guest()
	now := time.Now()
	m.now = func() time.Time { return now }
	other := r
	other.Session = "two"
	confirm := review(t, m, r, install)
	call(t, m, other, confirm, stale)
	call(t, m, r, Command{Action: "cancel", Token: confirm.Token}, "")
	call(t, m, r, confirm, stale)
	confirm = review(t, m, r, install)
	now = now.Add(2 * time.Minute)
	call(t, m, r, confirm, stale)
	confirm = review(t, m, r, install)
	r.Directory++
	call(t, m, r, confirm, stale)
	confirm = review(t, m, r, install)
	commit(t, m, other, Command{Action: "allowUser", Target: "morgan"})
	call(t, m, r, confirm, stale)
	confirm = review(t, m, r, install)
	f.unavailable = true
	call(t, m, r, confirm, missing)
	f.unavailable = false
	call(t, m, r, confirm, stale)
	if len(m.instances) != 0 || len(f.running) != 0 {
		t.Fatal("stale confirmation applied")
	}
	call(t, m, r, Command{Action: "install", Definition: strings.Replace(minimal, image, "registry.example.invalid/demo/gallery@"+image, 1)}, missing)
	checks := f.checks
	call(t, m, r, Command{Action: "install", Definition: strings.Replace(minimal, `"image"`, `"volumes":["/:/data"],"image"`, 1)}, "INVALID_DEFINITION")
	if checks != f.checks {
		t.Fatal("disallowed definition reached engine")
	}
}

func TestInstallationDoesNotGrantData(t *testing.T) {
	m, f, admin := guest()
	user := admin
	user.Actor, user.Session = "morgan", "two"
	call(t, m, user, install, denied)
	commit(t, m, admin, Command{Action: "allowGroup", Target: "team"})
	app := commit(t, m, user, install).Result.View.Instances[0]
	start := Command{Action: "start", Target: app.ID}
	grant := Command{Action: "grant", Target: app.ID, Folder: ManagedFolder}
	revoke := Command{Action: "revoke", Target: app.ID, Folder: ManagedFolder}
	call(t, m, user, grant, denied)
	call(t, m, admin, Command{Action: "grant", Target: app.ID, Folder: "/tmp"}, bad)
	if app.Folder != "" || app.State != "stopped" {
		t.Fatal("implicit grant")
	}
	old := review(t, m, user, start)
	commit(t, m, admin, grant)
	call(t, m, user, old, stale)
	commit(t, m, user, start)
	if f.last.Folder != ManagedFolder {
		t.Fatal("missing approved folder")
	}
	other := commit(t, m, user, install).Result.View.Instances[1]
	if other.ID == app.ID || app.UID == other.UID || other.Folder != "" {
		t.Fatal("reused grant or identity")
	}
	f.failStop = true
	call(t, m, admin, review(t, m, admin, revoke), "REVOCATION_PENDING")
	call(t, m, user, start, stale)
	if m.instances[0].State != "revoking" || m.instances[0].Folder != "" {
		t.Fatal("effective grant after withdrawal")
	}
	f.failStop = false
	commit(t, m, admin, revoke)
	if len(f.running) != 0 {
		t.Fatal("old service survived")
	}
	commit(t, m, user, start)
	if f.last.Folder != "" {
		t.Fatal("revoked access returned")
	}
	f.offline = true
	call(t, m, user, Command{Action: "status"}, unavailable)
}

func TestCurrentMembershipAndOverlappingGrants(t *testing.T) {
	m, _, admin := guest()
	user := admin
	user.Actor, user.Session = "morgan", "two"
	commit(t, m, admin, Command{Action: "allowGroup", Target: "team"})
	approval := review(t, m, user, install)
	user.Groups = nil
	call(t, m, user, approval, denied)
	call(t, m, user, install, denied)
	commit(t, m, admin, Command{Action: "allowUser", Target: "morgan"})
	if len(commit(t, m, admin, Command{Action: "removeGroup", Target: "team"}).SignOut) != 0 {
		t.Fatal("lost direct grant")
	}
	commit(t, m, user, install)
	res := commit(t, m, admin, Command{Action: "removeUser", Target: "morgan"})
	if len(res.SignOut) != 1 || res.SignOut[0] != "morgan" {
		t.Fatal("stale installer session")
	}
	call(t, m, user, install, denied)
}
