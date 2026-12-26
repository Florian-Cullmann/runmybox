package backup

import (
	"bytes"
	"encoding/json"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"syscall"
	"testing"
	"time"
)

var vaultRequest = Request{Store: appStore}

func approve(t *testing.T, r *Review, action string) State {
	t.Helper()
	p := do(t, r, action, vaultRequest).Access
	return do(t, r, "confirm-access", Request{Store: appStore, Token: p.Token, Acknowledge: true})
}

func reject(t *testing.T, r *Review, action string, req Request, want string) {
	t.Helper()
	if _, code := r.Apply(action, req, admin, start); code != want {
		t.Fatalf("%s returned %q, want %q", action, code, want)
	}
}

func TestVault(t *testing.T) {
	t.Setenv("REVIEW_SECRET", "must-not-reach-child")
	bin := filepath.Join(t.TempDir(), "vault")
	build := exec.Command("go", "build", "-trimpath", "-buildvcs=false", "-o", bin, "./sampleapp")
	build.Env = append(os.Environ(), "CGO_ENABLED=0")
	if out, err := build.CombinedOutput(); err != nil {
		t.Fatalf("%v: %s", err, out)
	}
	image, err := os.ReadFile(bin)
	must(t, err)
	id := digest(image)
	newReview := func(t *testing.T) *Review {
		r := setup(t)
		must(t, r.RegisterVault(bin, id))
		t.Cleanup(r.Close)
		return r
	}

	t.Run("approval", func(t *testing.T) {
		r := newReview(t)
		s := r.State().Stores[4]
		if s.Online || s.App.Granted || s.App.Revision != id || s.App.Scope != "Reports" || s.Next != nil {
			t.Fatal("app started or received access without consent")
		}
		reject(t, r, "backup", vaultRequest, Invalid)
		reject(t, r, "plan", Request{Store: appStore, Plan: &Plan{1, 2}}, Invalid)
		reject(t, r, "start", vaultRequest, Unavailable)
		p := do(t, r, "review-grant", vaultRequest).Access
		if !p.Grant || p.Token == "" || r.State().Access != nil {
			t.Fatal("invalid or leaked confirmation")
		}
		req := Request{Store: appStore, Token: p.Token, Acknowledge: true}
		for _, other := range []Actor{{User: "other", Revision: 1}, {User: admin.User, Revision: 2},
			{User: admin.User, Revision: 1, Session: [32]byte{1}}} {
			if _, code := r.Apply("confirm-access", req, other, start); code != Changed {
				t.Fatal("confirmation not bound to actor, policy and session")
			}
		}
		if _, code := r.Apply("confirm-access", req, admin, start.Add(2*time.Minute)); code != Changed {
			t.Fatal("expired confirmation accepted")
		}
		req.Acknowledge = false
		reject(t, r, "confirm-access", req, Changed)
		do(t, r, "cancel-access", req)
		req.Acknowledge = true
		reject(t, r, "confirm-access", req, Changed)
		state := approve(t, r, "review-grant")
		if !state.Stores[4].Online || !state.Stores[4].App.Granted {
			t.Fatal("expected sandbox and denial probes to pass")
		}
		t.Log("empty environment and denied private files, credential, source, A, B and loopback listener")
		reject(t, r, "attach", vaultRequest, Invalid)
		reject(t, r, "detach", vaultRequest, Invalid)
	})

	t.Run("scoped recovery and interruption", func(t *testing.T) {
		r := newReview(t)
		approve(t, r, "review-grant")
		before, err := capture(r.root, "source", covered("Reports"))
		must(t, err)
		do(t, r, "plan", Request{Store: appStore, Plan: &Plan{1, 1}})
		do(t, r, "plan", Request{Store: "B", Plan: &Plan{1, 2}})
		state := do(t, r, "backup", vaultRequest)
		p := state.Stores[4].Points[0]
		blob, err := r.root.ReadFile("objects/" + p.ID + ".blob")
		must(t, err)
		secret, err := r.root.ReadFile("private/credential")
		must(t, err)
		if digest(blob) != p.ID || !slices.Equal(p.Items, covered("Reports")) || bytes.Contains(blob, []byte("Reports")) ||
			bytes.Contains(blob, before[1].Data) || bytes.Contains(blob, secret) {
			t.Fatal("unsealed or excessive payload")
		}
		raw, err := r.app.fetch(p.ID)
		must(t, err)
		var a archive
		must(t, json.Unmarshal(raw, &a))
		if !equal(a.Entries, before) {
			t.Fatal("unexpected data sent to app")
		}
		req := Request{Store: appStore, Point: p.ID, Destination: "recovered"}
		for _, req.Item = range []string{"Surveys", "ledger.json", "settings.json", "../private/credential"} {
			reject(t, r, "restore", req, Invalid)
		}
		req.Item = "Reports"
		do(t, r, "edit", Request{})
		s := do(t, r, "pause-upload", vaultRequest).Stores[4]
		partial := r.app.pending.id
		part, err := r.root.ReadFile("objects/" + partial + ".partial")
		must(t, err)
		if len(part) == 0 || !s.App.Uploading || len(s.Points) != 1 {
			t.Fatal("first half not staged separately")
		}
		do(t, r, "backup", Request{Store: "A"})
		s = do(t, r, "stop", vaultRequest).Stores[4]
		if s.Online || !s.App.Granted || !s.Failed || s.Incomplete != 1 || len(s.Points) != 0 || r.app.worker != nil {
			t.Fatal("interruption not reported")
		}
		reject(t, r, "restore", req, RestoreFailed)
		r.Tick(1)
		if len(points(t, r, "A")) != 1 || len(points(t, r, "B")) != 1 {
			t.Fatal("other targets affected by stopped app")
		}
		do(t, r, "detach", Request{Store: "source"})
		s = do(t, r, "start", vaultRequest).Stores[4]
		if len(s.Points) != 1 || s.Points[0].ID != p.ID || s.Incomplete != 1 {
			t.Fatal("failed transfer pruned or replaced the last verified backup")
		}
		if _, err := r.read(appStore, partial); err == nil {
			t.Fatal("accepted unfinished upload by ID")
		}
		result := do(t, r, "restore", req).Restored
		after, err := capture(r.root, "recovered", covered("Reports"))
		must(t, err)
		if result == nil || !equal(after, before) {
			t.Fatal("recovered scope mismatch")
		}
		t.Logf("%d bytes interrupted, %d verified entries with original metadata, brief SHA-256 %s", len(part), len(after), digest(after[1].Data))
		do(t, r, "attach", Request{Store: "source"})
		r.Tick(1)
		if s = r.State().Stores[4]; s.Failed || len(s.Points) != 1 || s.Points[0].ID == p.ID {
			t.Fatal("schedule did not recover")
		}
		if _, err := r.root.Stat("objects/" + p.ID + ".blob"); !os.IsNotExist(err) {
			t.Fatal("retention did not remove old object")
		}
		req.Point = s.Points[0].ID
		token := do(t, r, "restore", req).Confirmation.Token
		do(t, r, "pause-upload", vaultRequest)
		s = approve(t, r, "review-revoke").Stores[4]
		if s.Online || s.App.Granted || s.Next != nil || s.Plan.Every != 0 || s.Incomplete != 2 || r.app.worker != nil {
			t.Fatal("withdrawal left app, schedule or transfer active")
		}
		reject(t, r, "start", vaultRequest, Unavailable)
		reject(t, r, "restore", req, RestoreFailed)
		reject(t, r, "backup", vaultRequest, Invalid)
		do(t, r, "backup", Request{Store: "A"})
		r.Tick(1)
		if len(points(t, r, "A")) != 2 || len(points(t, r, "B")) != 2 {
			t.Fatal("revocation affected built-in targets")
		}
		approve(t, r, "review-grant")
		reject(t, r, "confirm", Request{Token: token, Acknowledge: true}, Changed)
	})

	t.Run("failed readback and crash", func(t *testing.T) {
		r := newReview(t)
		approve(t, r, "review-grant")
		do(t, r, "pause-upload", vaultRequest)
		first := do(t, r, "finish-upload", vaultRequest).Stores[4].Points[0]
		do(t, r, "pause-upload", vaultRequest)
		id := r.app.pending.id
		must(t, r.root.WriteFile("objects/"+id+".partial", []byte("altered"), 0600))
		reject(t, r, "finish-upload", vaultRequest, Unavailable)
		s := do(t, r, "start", vaultRequest).Stores[4]
		if !s.Failed || len(s.Points) != 1 || s.Points[0].ID != first.ID || s.Incomplete != 1 {
			t.Fatal("unverified upload published")
		}
		if _, err := r.read(appStore, id); err == nil {
			t.Fatal("accepted unpublished object")
		}
		must(t, r.root.WriteFile("objects/"+first.ID+".blob", []byte("bad"), 0600))
		reject(t, r, "restore", Request{Store: appStore, Point: first.ID, Item: "Reports", Destination: "recovered"}, RestoreFailed)
		if s = r.State().Stores[4]; s.Corrupt != 1 || len(s.Points) != 0 {
			t.Fatal("damaged object selectable")
		}
		do(t, r, "pause-upload", vaultRequest)
		must(t, r.app.worker.cmd.Process.Kill())
		if s = r.State().Stores[4]; s.Online || !s.Failed || s.Incomplete != 2 {
			t.Fatal("worker exit not detected")
		}
		do(t, r, "backup", Request{Store: "A"})
	})

	t.Run("invalid metadata cannot displace a valid backup", func(t *testing.T) {
		r := newReview(t)
		approve(t, r, "review-grant")
		do(t, r, "plan", Request{Store: appStore, Plan: &Plan{Keep: 1}})
		first := do(t, r, "backup", vaultRequest).Stores[4].Points[0]
		must(t, r.root.Chmod("source/Reports/brief.txt", 0644))
		reject(t, r, "backup", vaultRequest, Unavailable)
		s := do(t, r, "start", vaultRequest).Stores[4]
		if !s.Failed || s.Incomplete != 1 || len(s.Points) != 1 || s.Points[0].ID != first.ID {
			t.Fatal("invalid archive published or valid archive pruned")
		}
	})

	t.Run("retention failure", func(t *testing.T) {
		r := newReview(t)
		approve(t, r, "review-grant")
		do(t, r, "plan", Request{Store: appStore, Plan: &Plan{Keep: 1}})
		first := do(t, r, "backup", vaultRequest).Stores[4].Points[0]
		// A nonempty directory cannot be removed as an old object.
		path := "objects/" + first.ID + ".blob"
		must(t, r.root.Remove(path))
		must(t, r.root.Mkdir(path, 0700))
		must(t, r.root.WriteFile(path+"/unexpected", []byte("fixture"), 0600))
		s := do(t, r, "backup", vaultRequest).Stores[4]
		if !s.App.PruneFailed || s.Failed || len(s.Points) != 1 || s.Corrupt != 1 {
			t.Fatal("retention failure obscured the verified backup")
		}
		must(t, r.root.Remove(path+"/unexpected"))
		must(t, r.root.Remove(path))
		s = do(t, r, "backup", vaultRequest).Stores[4]
		if s.App.PruneFailed || s.Failed || len(s.Points) != 1 || s.Corrupt != 0 {
			t.Fatal("retention retry failed")
		}
	})

	t.Run("unresponsive app", func(t *testing.T) {
		r := newReview(t)
		approve(t, r, "review-grant")
		do(t, r, "pause-upload", vaultRequest)
		must(t, r.app.worker.cmd.Process.Signal(syscall.SIGSTOP))
		state := do(t, r, "backup", Request{Store: "B"})
		s := state.Stores[4]
		if s.Online || !s.Failed || s.Incomplete != 1 || r.app.worker != nil || len(state.Stores[3].Points) != 1 {
			t.Fatal("worker timeout affected another destination")
		}
	})

	t.Run("pin", func(t *testing.T) {
		r := setup(t)
		if r.RegisterVault(bin, strings.Repeat("0", 64)) == nil {
			t.Fatal("accepted unverified build")
		}
		must(t, r.RegisterVault(bin, id))
		t.Cleanup(r.Close)
		p := do(t, r, "review-grant", vaultRequest).Access
		must(t, os.WriteFile(bin, []byte("replaced"), 0700))
		reject(t, r, "confirm-access", Request{Store: appStore, Token: p.Token, Acknowledge: true}, Unavailable)
		if r.app.granted || r.app.worker != nil {
			t.Fatal("substituted app inherited grant")
		}
	})
}
