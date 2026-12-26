package containers

import (
	"encoding/json"
	"errors"
	"testing"
	"time"
)

type managedEngine struct {
	*fakeEngine
	err     error
	checked Instance
	reads   int
}

func (f *managedEngine) CheckMappings(i Instance) error { f.checked = i; return f.err }
func (f *managedEngine) Inspect(i Instance) (Diagnostics, error) {
	f.reads++
	f.checked = i
	return Diagnostics{Processes: 3}, f.err
}
func (f *managedEngine) Console(i Instance, operation string) (string, error) {
	f.reads++
	f.checked = i
	return "healthy", f.err
}

func TestMappingReviewIsAtomic(t *testing.T) {
	m, f, admin := guest()
	d := &managedEngine{fakeEngine: f}
	m.engine = d
	first := commit(t, m, admin, install).Result.View.Instances[0]
	second := commit(t, m, admin, install).Result.View.Instances[1]
	set := Command{Action: "configure", Target: first.ID, Mappings: &Mappings{Volume: "private", Port: 18080}}
	for _, invalid := range []Mappings{{Volume: "../state"}, {Volume: "field-notes"}, {Port: 8443}, {Port: 18088}, {Port: -1}, {}} {
		call(t, m, admin, Command{Action: "configure", Target: first.ID, Mappings: &invalid}, "INVALID_MAPPING")
	}
	if d.checked.ID != "" {
		t.Fatal("invalid input reached the engine")
	}
	approval := review(t, m, admin, set)
	set.Mappings.Port = 18081
	saved := call(t, m, admin, approval, "").Result.View.Instances[0]
	if saved.Mappings != (Mappings{Volume: "private", Port: 18080}) || d.checked != saved {
		t.Fatal("confirmed a different mapping")
	}
	conflict := Command{Action: "configure", Target: second.ID, Mappings: &Mappings{Port: 18080}}
	call(t, m, admin, conflict, "PORT_BUSY")
	for err, code := range map[error]string{ErrPortBusy: "PORT_BUSY", ErrStorage: "STORAGE_UNAVAILABLE", errors.New("private"): unavailable} {
		approval = review(t, m, admin, set)
		d.err = err
		call(t, m, admin, approval, code)
		call(t, m, admin, approval, stale)
		d.err = nil
		if m.instances[0] != saved || m.instances[1] != second {
			t.Fatal("failed change modified the installation")
		}
	}
	approval = review(t, m, admin, set)
	commit(t, m, admin, Command{Action: "start", Target: first.ID})
	call(t, m, admin, approval, stale)
	call(t, m, admin, set, stale)
	if f.last != saved {
		t.Fatal("start did not use approved mappings")
	}
}

func TestOperatorAndConsoleBoundaries(t *testing.T) {
	m, f, admin := guest()
	d := &managedEngine{fakeEngine: f}
	m.engine = d
	owner := admin
	owner.Actor, owner.Session = "morgan", "second"
	commit(t, m, admin, Command{Action: "allowGroup", Target: "team"})
	other := commit(t, m, admin, install).Result.View.Instances[0]
	app := commit(t, m, owner, install).Result.View.Instances[0]
	call(t, m, owner, Command{Action: "configure", Target: app.ID, Mappings: &Mappings{Port: 18080}}, denied)
	inspect := Command{Action: "inspect", Target: app.ID}
	console := Command{Action: "console", Target: app.ID, Operation: "health"}
	call(t, m, owner, inspect, stale)
	call(t, m, owner, console, stale)
	commit(t, m, owner, Command{Action: "start", Target: app.ID})
	for _, c := range []Command{inspect, console} {
		c.Target = other.ID
		call(t, m, owner, c, denied)
	}
	for _, op := range []string{"", "/bin/sh", "health; env", "storage\n", "--privileged", "health /data"} {
		call(t, m, owner, Command{Action: "console", Target: app.ID, Operation: op}, bad)
	}
	call(t, m, owner, Command{Action: "inspect", Target: app.ID, Folder: "/data"}, bad)
	if d.reads != 0 {
		t.Fatal("ran unauthorized diagnostics")
	}
	if call(t, m, owner, inspect, "").Result.Diagnostics.Processes != 3 ||
		call(t, m, admin, console, "").Result.Console != "healthy" || d.checked.ID != app.ID {
		t.Fatal("incorrect diagnostic target")
	}
	owner.Groups = nil
	call(t, m, owner, inspect, denied)
	call(t, m, owner, console, denied)
	if d.reads != 2 {
		t.Fatal("retained diagnostic access after membership change")
	}
	d.err = errors.New("secret")
	if res := call(t, m, admin, inspect, unavailable); res.Result.Diagnostics != nil {
		t.Fatal("partial output on failure")
	}
}

func TestDiagnosticDeadlineAndImageScope(t *testing.T) {
	m, f, admin := guest()
	d := &managedEngine{fakeEngine: f}
	m.engine = d
	app := commit(t, m, admin, install).Result.View.Instances[0]
	commit(t, m, admin, Command{Action: "start", Target: app.ID})
	for _, c := range []Command{{Action: "inspect", Target: app.ID}, {Action: "console", Target: app.ID, Operation: "health"}} {
		reads := d.reads
		m.now = func() time.Time {
			if d.reads > reads {
				return admin.Expires
			}
			return admin.Expires.Add(-time.Second)
		}
		result := call(t, m, admin, c, denied).Result
		if d.reads != reads+1 || result.Diagnostics != nil || result.Console != "" {
			t.Fatal("released results after the session expired")
		}
	}
	m.now = time.Now
	m.sample = "another image"
	call(t, m, admin, Command{Action: "console", Target: app.ID, Operation: "health"}, denied)
	commit(t, m, admin, Command{Action: "stop", Target: app.ID})
	call(t, m, admin, Command{Action: "configure", Target: app.ID, Mappings: &Mappings{Volume: "private"}}, "INVALID_MAPPING")
}

func TestSafeDiagnosticOutput(t *testing.T) {
	stamp := "2026-12-26T14:30:15.135792468Z "
	data, err := ReadDiagnostics("0.25% 512KiB / 128MiB 4\n", stamp+"started\n"+stamp+"secret\n"+stamp+"heartbeat token=secret\n"+stamp+"retained\n")
	if err != nil || data.CPU != .25 || data.MemoryMiB != .5 || data.Processes != 4 ||
		len(data.Logs) != 2 || data.Logs[1].Event != "retained" || data.Logs[0].Time.Nanosecond() != 135792468 {
		t.Fatal("unsafe or malformed diagnostic result")
	}
	if _, err := ReadDiagnostics("secret 4MiB / 128MiB 5", ""); err == nil {
		t.Fatal("accepted nonnumeric stats")
	}
	for _, value := range []string{"61002 healthy\n", "61001 healthy\nsecret", "61001 token=secret\n", "61001 mounted\n"} {
		if result, err := ConsoleResult(Instance{UID: 61001}, "health", value); err == nil || result != "" {
			t.Fatal("unverified console result")
		}
	}
}

func TestStrictMappingProtocol(t *testing.T) {
	for _, raw := range []string{`{"volume":"private"}`, `{"port":0}`, `{"port":0,"volume":null}`,
		`{"port":0,"volume":"","path":"/"}`, `{"port":0,"volume":"","port":1}`, `{"Port":0,"volume":""}`} {
		var c Command
		if json.Unmarshal([]byte(`{"action":"configure","mappings":`+raw+`}`), &c) == nil {
			t.Fatalf("accepted %s", raw)
		}
	}
	var command Command
	if json.Unmarshal([]byte(`{"action":"configure","mappings":{"port":0,"volume":""}}`), &command) != nil ||
		command.Mappings == nil || *command.Mappings != (Mappings{}) {
		t.Fatal("could not disable both mappings")
	}
}
