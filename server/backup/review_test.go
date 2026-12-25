package backup

import (
	"crypto/sha256"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"reflect"
	"slices"
	"testing"
	"time"
)

var start = time.Date(2026, 1, 1, 14, 0, 0, 0, time.UTC)
var admin = Actor{User: "review", Revision: 1}

func must(t *testing.T, err error) {
	t.Helper()
	if err != nil {
		t.Fatal(err)
	}
}

func fresh(t *testing.T) *os.Root {
	t.Helper()
	root, err := os.OpenRoot(t.TempDir())
	must(t, err)
	t.Cleanup(func() { root.Close() })
	return root
}

func setup(t *testing.T) *Review {
	t.Helper()
	r, err := New(fresh(t), start)
	must(t, err)
	return r
}

func do(t *testing.T, r *Review, action string, req Request) State {
	t.Helper()
	state, code := r.Apply(action, req, admin, start)
	if code != "" {
		t.Fatalf("%s: %s", action, code)
	}
	return state
}

func points(t *testing.T, r *Review, store string) []Point {
	t.Helper()
	h, err := r.inspect(store)
	must(t, err)
	return h.Points
}

func TestRetentionBoundaries(t *testing.T) {
	var versions []Point
	for _, age := range []int{0, 46, 47, 48, 49, 71, 72, 767, 768, 769} {
		versions = append(versions, Point{ID: fmt.Sprint(age), Created: start.Add(-time.Duration(age) * time.Hour)})
	}
	var dropped []string
	for _, p := range expired(versions, start, Policy{1, 48, 30}) {
		dropped = append(dropped, p.ID)
	}
	if !slices.Equal(dropped, []string{"49", "72", "768", "769"}) {
		t.Fatal("wrong 48-hour or 30-day cutoff", dropped)
	}
	r := setup(t)
	first := points(t, r, "Surveys")[0]
	if r.local["Reports"] != (Policy{1, 48, 30}) || r.local["Surveys"] != (Policy{1, 48, 30}) {
		t.Fatal("unexpected defaults")
	}
	do(t, r, "policy", Request{Store: "Surveys", Policy: &Policy{2, 4, 1}})
	r.Tick(1)
	if len(points(t, r, "Reports")) != 2 || len(points(t, r, "Surveys")) != 1 {
		t.Fatal("folder schedules are coupled")
	}
	for i := 1; i < 28; i++ {
		r.Tick(1)
	}
	if len(points(t, r, "Reports")) != 29 {
		t.Fatal("default changed")
	}
	if _, err := r.read("Surveys", first.ID); err == nil {
		t.Fatal("expired point still retrievable by ID")
	}
	if got := points(t, r, "Surveys"); len(got) != 4 {
		t.Fatalf("want two recent and two daily versions, got %d", len(got))
	}
	r.Tick(8)
	if got := points(t, r, "Reports"); len(got) != 30 || got[0].Created.Sub(got[1].Created) != 8*time.Hour {
		t.Fatal("missed hours must stay missing")
	}
}

func TestDefaultRetentionOnDisk(t *testing.T) {
	r := setup(t)
	first := points(t, r, "Reports")[0]
	r.Tick(1)
	second := points(t, r, "Reports")[0]
	r.Tick(47)
	// At 48 hours the first point is daily and the second is still hourly.
	_, err := r.read("Reports", first.ID)
	must(t, err)
	r.Tick(1)
	if _, err := r.read("Reports", first.ID); err == nil {
		t.Fatal("older point on the same UTC day was not thinned")
	}
	r.Tick(719)
	_, err = r.read("Reports", second.ID)
	must(t, err)
	r.Tick(1)
	if _, err := r.read("Reports", second.ID); err == nil {
		t.Fatal("point still accessible at 48 hours plus 30 days")
	}
}

func TestScheduledDestinations(t *testing.T) {
	r := setup(t)
	r.Tick(4)
	for _, id := range targets {
		if len(points(t, r, id)) != 0 {
			t.Fatal("unexpected automatic backup")
		}
	}
	do(t, r, "plan", Request{Store: "A", Plan: &Plan{1, 2}})
	do(t, r, "plan", Request{Store: "B", Plan: &Plan{2, 1}})
	r.Tick(1)
	first := points(t, r, "A")[0]
	if len(points(t, r, "B")) != 0 {
		t.Fatal("B ran early")
	}
	do(t, r, "detach", Request{Store: "A"})
	r.Tick(1)
	if !r.failed["A"] || r.State().Stores[2].Online || len(points(t, r, "B")) != 1 {
		t.Fatal("offline target leaked or blocked peer")
	}
	do(t, r, "attach", Request{Store: "A"})
	do(t, r, "detach", Request{Store: "B"})
	r.Tick(1)
	r.Tick(1)
	if !r.failed["B"] || r.failed["A"] || len(points(t, r, "A")) != 2 {
		t.Fatal("wrong status or count")
	}
	if _, err := r.read("A", first.ID); err == nil {
		t.Fatal("old point survived retention")
	}
	do(t, r, "attach", Request{Store: "B"})
	do(t, r, "plan", Request{Store: "A", Plan: &Plan{Keep: 2}})
	last := points(t, r, "A")[0]
	r.Tick(2)
	if points(t, r, "A")[0].ID != last.ID || len(points(t, r, "B")) != 1 || r.failed["B"] {
		t.Fatal("opt-out or retry")
	}
}

type fingerprint struct {
	Mode     os.FileMode
	Modified time.Time
	Hash     [32]byte
}

func compareAt(t *testing.T, root *os.Root, base, name string) fingerprint {
	t.Helper()
	file := filepath.Join(root.Name(), base, name)
	info, err := os.Lstat(file)
	must(t, err)
	var data []byte
	if !info.IsDir() {
		data, err = os.ReadFile(file)
		must(t, err)
	}
	return fingerprint{info.Mode(), info.ModTime(), sha256.Sum256(data)}
}

func TestIndependentRecovery(t *testing.T) {
	r := setup(t)
	want := map[string]fingerprint{}
	for _, name := range scope {
		want[name] = compareAt(t, r.root, "source", name)
	}
	for _, store := range targets {
		do(t, r, "backup", Request{Store: store})
	}
	do(t, r, "edit", Request{})
	for _, name := range []string{"Reports/brief.txt", "Surveys/notes.txt"} {
		if compareAt(t, r.root, "source", name).Hash == want[name].Hash {
			t.Fatal("missing overwrite")
		}
	}
	do(t, r, "detach", Request{Store: "A"})
	do(t, r, "detach", Request{Store: "source"})
	// Move only B to a completely new root. No keys, original files,
	// selection, policies, cached manifest or source-side index travel with it.
	clean := fresh(t)
	must(t, os.Rename(filepath.Join(r.root.Name(), "B"), filepath.Join(clean.Name(), "B")))
	must(t, r.root.RemoveAll("offline-source"))
	must(t, r.root.RemoveAll("offline-A"))
	r = &Review{root: clean, hour: start.Add(3 * time.Hour)}
	must(t, clean.Mkdir("recovered", 0700))
	p := points(t, r, "B")[0]
	if !slices.Equal(p.Items, scope) {
		t.Fatal("scope")
	}
	for _, item := range []string{"Reports/brief.txt", "Surveys", "settings.json", "ledger.json"} {
		state := do(t, r, "restore", Request{Store: "B", Point: p.ID, Item: item, Destination: "recovered"})
		result := state.Restored
		if result == nil || result.AgeHours != 3 || len(result.Verified) != len(covered(item)) {
			t.Fatal("wrong recovery point or item count")
		}
		for _, name := range covered(item) {
			got := compareAt(t, clean, "recovered", name)
			if !reflect.DeepEqual(got, want[name]) {
				t.Fatal("mismatch", name)
			}
			t.Logf("%s  age %d h  selection %d µs  %04o  %v  %x", name, result.AgeHours, result.ElapsedUS, got.Mode.Perm(), got.Modified.UTC(), got.Hash)
		}
		if _, err := clean.Lstat("recovered/Reports/count.csv"); !os.IsNotExist(err) {
			t.Fatal("unselected sibling")
		}
	}
	data, err := clean.ReadFile("recovered/ledger.json")
	must(t, err)
	app, err := openLedger(data)
	must(t, err)
	if !slices.Equal(app.Entries, []int{12, 1}) || app.Total != 13 {
		t.Fatal("wrong committed records")
	}
	app.commit(3)
	data, err = json.Marshal(app)
	must(t, err)
	must(t, clean.WriteFile("recovered/ledger.json", data, 0600))
	data, err = clean.ReadFile("recovered/ledger.json")
	must(t, err)
	app, err = openLedger(data)
	must(t, err)
	if app.Total != 16 || !slices.Equal(app.Entries, []int{12, 1, 3}) {
		t.Fatal("new commit missing")
	}
}

func TestRestoreConflict(t *testing.T) {
	r := setup(t)
	for _, item := range []string{"Reports/brief.txt", "Surveys"} {
		folder := covered(item)[0]
		if item == "Reports/brief.txt" {
			folder = "Reports"
		}
		req := Request{Store: folder, Point: points(t, r, folder)[0].ID, Item: item, Destination: "source"}
		do(t, r, "edit", Request{})
		before, err := capture(r.root, "source", covered(item))
		must(t, err)
		review := func() Request {
			s := do(t, r, "restore", req)
			if s.Confirmation == nil || s.Confirmation.Item != item || s.Restored != nil {
				t.Fatal("no review")
			}
			return Request{Token: s.Confirmation.Token, Acknowledge: true}
		}
		confirm := review()
		do(t, r, "cancel", Request{Token: confirm.Token})
		if _, code := r.Apply("confirm", confirm, admin, start); code != Changed {
			t.Fatal("cancelled token accepted")
		}
		confirm = review()
		if _, code := r.Apply("confirm", confirm, admin, start.Add(2*time.Minute)); code != Changed {
			t.Fatal("expired token accepted")
		}
		confirm = review()
		for _, actor := range []Actor{{User: "other", Revision: 1}, {User: "review", Revision: 2}, {User: "review", Revision: 1, Session: [32]byte{1}}} {
			if _, code := r.Apply("confirm", confirm, actor, start); code != Changed {
				t.Fatal("wrong actor")
			}
		}
		still, err := capture(r.root, "source", covered(item))
		must(t, err)
		if !equal(still, before) {
			t.Fatal("premature replacement")
		}
		do(t, r, "edit", Request{})
		if _, code := r.Apply("confirm", confirm, admin, start); code != Changed {
			t.Fatal("stale replacement")
		}
		confirm = review()
		if do(t, r, "confirm", confirm).Restored == nil {
			t.Fatal("not restored")
		}
		if _, code := r.Apply("confirm", confirm, admin, start); code != Changed {
			t.Fatal("replay")
		}
		restored, err := capture(r.root, "source", covered(item))
		must(t, err)
		a, err := r.read(folder, req.Point)
		must(t, err)
		for _, e := range restored {
			if !slices.ContainsFunc(a.Entries, func(v entry) bool { return equal([]entry{e}, []entry{v}) }) {
				t.Fatal("wrong replacement")
			}
		}
	}
}

func TestDamagedPointsAndUnsafePaths(t *testing.T) {
	r := setup(t)
	do(t, r, "backup", Request{Store: "B"})
	p := points(t, r, "B")[0]
	name := "B/" + p.ID + ".json"
	a, err := r.read("B", p.ID)
	must(t, err)
	must(t, r.root.WriteFile(name, []byte("truncated"), 0600))
	must(t, r.root.WriteFile("B/write.partial", []byte("partial"), 0600))
	// Even a correctly checksummed archive must contain a usable app export.
	a.Entries[7].Data = []byte(`{"Version":1,"Unit":"units","Entries":[3],"Total":4}`)
	bad, err := json.Marshal(a)
	must(t, err)
	must(t, r.root.WriteFile("B/"+digest(bad)+".json", bad, 0600))
	state := r.State().Stores[3]
	if len(state.Points) != 0 || state.Incomplete != 1 || state.Corrupt != 2 {
		t.Fatal("damage not classified", state)
	}
	req := Request{Store: "B", Point: p.ID, Item: "settings.json", Destination: "recovered"}
	for _, id := range []string{p.ID, digest(bad), "../source/ledger.json"} {
		req.Point = id
		if _, code := r.Apply("restore", req, admin, start); code != RestoreFailed {
			t.Fatal("bad restore accepted")
		}
	}
	if _, err := r.root.Lstat("recovered/settings.json"); !os.IsNotExist(err) {
		t.Fatal("published bad restore")
	}
	do(t, r, "backup", Request{Store: "B"})
	req.Point = points(t, r, "B")[0].ID
	must(t, r.root.Symlink("../source/settings.json", "recovered/settings.json"))
	if _, code := r.Apply("restore", req, admin, start); code != RestoreFailed {
		t.Fatal("symlink accepted")
	}
	must(t, r.root.RemoveAll("B"))
	if _, code := r.Apply("backup", Request{Store: "B"}, admin, start); code != Unavailable || r.State().Stores[3].Online {
		t.Fatal("missing target recreated")
	}
	must(t, r.root.Link("source/Reports/brief.txt", "alias"))
	if _, code := r.Apply("backup", Request{Store: "A"}, admin, start); code != Unavailable || len(points(t, r, "A")) != 0 {
		t.Fatal("hard link accepted")
	}
}

func TestReviewRejectsExistingDataAndUnlistedChildren(t *testing.T) {
	root := fresh(t)
	must(t, root.WriteFile("untouched", []byte("existing"), 0600))
	if _, err := New(root, start); err == nil {
		t.Fatal("adopted existing root")
	}
	if _, err := root.Lstat("source"); !os.IsNotExist(err) {
		t.Fatal("modified nonempty root")
	}
	r := setup(t)
	store := "Reports"
	req := Request{Store: store, Point: points(t, r, store)[0].ID, Item: "Reports/brief.txt", Destination: "recovered"}
	do(t, r, "restore", req)
	must(t, r.root.WriteFile("recovered/Reports/extra.txt", []byte("unlisted"), 0600))
	req.Item = "Reports"
	if _, code := r.Apply("restore", req, admin, start); code != RestoreFailed {
		t.Fatal("offered to drop unlisted files")
	}
	must(t, r.root.Remove("recovered/Reports/extra.txt"))
	c := do(t, r, "restore", req).Confirmation
	if c == nil || c.Count != 2 {
		t.Fatal("partial folder conflict missing")
	}
	if do(t, r, "confirm", Request{Token: c.Token, Acknowledge: true}).Restored == nil {
		t.Fatal("approved partial folder not restored")
	}
}
