package backup

import (
	"fmt"
	"os"
	"slices"
	"testing"
	"time"
)

// The guest controller records its comparison data before the overwrite.
// The clean recovery process receives only the read-only B filesystem.
func TestFaultOverwrite(t *testing.T) {
	phase := os.Getenv("RUNMYBOX_FAULT_TEST")
	if phase != "versions" && phase != "backup" && phase != "recover" {
		t.Skip("requires the disposable fault review")
	}
	root, err := os.OpenRoot(".")
	must(t, err)
	defer root.Close()
	items := []string{"Reports/brief.txt", "Surveys"}
	var r *Review
	if phase == "recover" {
		for _, name := range []string{"source", "A", "recovered"} {
			if _, err := root.Lstat(name); !os.IsNotExist(err) {
				t.Fatalf("unexpected recovery input %s", name)
			}
		}
		r = &Review{root: root, hour: start.Add(time.Hour)}
		must(t, root.Mkdir("recovered", 0700))
		items = append(items, "settings.json", "ledger.json")
	} else {
		r, err = New(root, start)
		must(t, err)
		before := map[string]fingerprint{}
		for _, name := range scope {
			before[name] = compareAt(t, root, "source", name)
		}
		// New requires an empty directory and creates its own A and B.
		// Pause before capture so the parent can mount fresh media there.
		fmt.Println("Fixture ready")
		var command string
		_, err = fmt.Fscanln(os.Stdin, &command)
		must(t, err)
		if command != "continue" {
			t.Fatal("missing fixture acknowledgement")
		}
		if phase == "backup" {
			for _, target := range targets {
				do(t, r, "backup", Request{Store: target})
				if len(points(t, r, target)) != 1 {
					t.Fatalf("missing backup on %s", target)
				}
			}
		}
		do(t, r, "edit", Request{})
		for name, original := range before {
			if !original.Mode.IsDir() && compareAt(t, root, "source", name).Hash == original.Hash {
				t.Fatalf("did not overwrite %s", name)
			}
		}
		if phase == "backup" {
			return // Exit before the original, version history and A disappear.
		}
		r.Tick(1) // Make the earlier revision distinguishable from the newest.
		sibling := compareAt(t, root, "source", "Reports/count.csv")
		defer func() {
			if compareAt(t, root, "source", "Reports/count.csv") != sibling {
				t.Error("version recovery changed an unselected sibling")
			}
		}()
	}

	for _, item := range items {
		store, destination := "B", "recovered"
		if phase == "versions" {
			store, destination = "Reports", "source"
			if item == "Surveys" {
				store = item
			}
		}
		history := points(t, r, store)
		if phase == "versions" && len(history) != 2 || phase == "recover" && len(history) != 1 {
			t.Fatalf("unexpected %s history: %d points", store, len(history))
		}
		req := Request{Store: store, Point: history[len(history)-1].ID, Item: item, Destination: destination}
		started := time.Now()
		state := do(t, r, "restore", req)
		if phase == "versions" {
			if state.Confirmation == nil || state.Restored != nil || state.Confirmation.Item != item {
				t.Fatal("expected confirmation before replacing", item)
			}
			state = do(t, r, "confirm", Request{Token: state.Confirmation.Token, Acknowledge: true})
		}
		result := state.Restored
		if result == nil || result.AgeHours != 1 || len(result.Verified) != len(covered(item)) {
			t.Fatal("wrong recovery point or selection", item)
		}
		t.Logf("%s -> %s/%s, age %d h, restore %d µs, total %d µs",
			store, destination, item, result.AgeHours, result.ElapsedUS, time.Since(started).Microseconds())
	}
	if phase == "recover" {
		if _, err := root.Lstat("recovered/Reports/count.csv"); !os.IsNotExist(err) {
			t.Fatal("restored an unselected sibling")
		}
		data, err := root.ReadFile("recovered/ledger.json")
		must(t, err)
		app, err := openLedger(data)
		must(t, err)
		if !slices.Equal(app.Entries, []int{12, 1}) || app.Total != 13 {
			t.Fatal("incorrect sample checkpoint")
		}
	}
}
