package vm

import (
	"crypto/rand"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"sync/atomic"
	"testing"
	"time"
)

type testDriver struct {
	failPrepare, wrongDigest, crashed bool
	starts                            atomic.Int32
}

func (d *testDriver) Prepare(f *os.File, id string) error {
	if d.failPrepare {
		return ErrUnavailable
	}
	_, err := f.WriteAt([]byte(id), 0)
	return err
}
func (d *testDriver) Run(f *os.File, r Record, ready func(string, bool) bool, stop <-chan struct{}) error {
	d.starts.Add(1)
	buf := make([]byte, len(r.ID))
	if _, err := f.ReadAt(buf, 0); err != nil || string(buf) != r.ID {
		return ErrUnavailable
	}
	sum := MarkerDigest(r.ID)
	if d.wrongDigest {
		sum = strings.Repeat("0", 64)
	}
	if !ready(sum, true) || d.crashed {
		return ErrUnavailable
	}
	<-stop
	return nil
}

func fixture(t *testing.T, driver Runner) (*Controller, *os.Root, string) {
	t.Helper()
	root, err := os.OpenRoot(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	c := New(root, driver)
	t.Cleanup(func() { c.Close(); root.Close() })
	return c, root, rand.Text()
}
func await(t *testing.T, c *Controller, owner, state string) View {
	t.Helper()
	limit := time.Now().Add(4 * time.Second)
	for {
		v, err := c.Apply(owner, Request{Action: "inspect"})
		if err != nil {
			t.Fatal(err)
		}
		if v.State == state {
			return v
		}
		if time.Now().After(limit) {
			t.Fatalf("expected %s, got %s", state, v.State)
		}
		time.Sleep(time.Millisecond)
	}
}
func TestPrivateGuestLifecycle(t *testing.T) {
	driver := &testDriver{}
	c, root, owner := fixture(t, driver)
	other := rand.Text()
	op := Request{Action: "create", Network: "off"}
	first, err := c.Apply(owner, op)
	if err != nil || first.State != "creating" || first.ID == "" {
		t.Fatal("not creating", err)
	}
	await(t, c, owner, "stopped")
	if _, err = c.Apply(owner, op); !errors.Is(err, ErrConflict) {
		t.Fatal("duplicate creation")
	}
	second, err := c.Apply(other, Request{Action: "create", Network: "isolated"})
	if err != nil || first.ID == second.ID {
		t.Fatal("guest identities not separate", err)
	}
	await(t, c, other, "stopped")
	c.Close()
	if _, err = c.Apply(owner, op); err != ErrUnavailable {
		t.Fatal("closed controller accepted request")
	}
	c = New(root, driver)
	defer c.Close()
	for actor, id := range map[string]string{owner: first.ID, other: second.ID} {
		view := await(t, c, actor, "stopped")
		if view.ID != id || view.Network != map[string]string{owner: "off", other: "isolated"}[actor] {
			t.Fatal("changed on restart")
		}
	}
	for _, action := range []string{"inspect", "start", "stop"} {
		if _, err := c.Apply(other, Request{Action: action, ID: first.ID}); err != ErrDenied {
			t.Fatal("wrong owner", action)
		}
	}
	start := Request{Action: "start", ID: first.ID}
	if _, err = c.Apply(owner, start); err != nil {
		t.Fatal(err)
	}
	if _, err = c.Apply(owner, start); err != ErrConflict {
		t.Fatal("second start accepted")
	}
	if v := await(t, c, owner, "running"); v.Digest != MarkerDigest(first.ID) {
		t.Fatal("unverified file")
	}
	stop := Request{Action: "stop", ID: first.ID}
	if _, err = c.Apply(other, stop); err != ErrDenied {
		t.Fatal("another admin stopped the guest")
	}
	if _, err = c.Apply(owner, stop); err != nil {
		t.Fatal(err)
	}
	await(t, c, owner, "stopped")
	if _, err = c.Apply(owner, stop); err != ErrConflict {
		t.Fatal("duplicate stop")
	}
	if driver.starts.Load() != 1 {
		t.Fatal("unexpected guest launches")
	}
}

func TestGuestFailClosed(t *testing.T) {
	for name, d := range map[string]*testDriver{
		"incomplete": {failPrepare: true}, "digest": {wrongDigest: true}, "aborted": {crashed: true},
	} {
		t.Run(name, func(t *testing.T) {
			c, root, owner := fixture(t, d)
			create := Request{Action: "create", Network: "off"}
			v, err := c.Apply(owner, create)
			if err != nil {
				t.Fatal(err)
			}
			if !d.failPrepare {
				await(t, c, owner, "stopped")
				if _, err := c.Apply(owner, Request{Action: "start", ID: v.ID}); err != nil {
					t.Fatal(err)
				}
			}
			await(t, c, owner, "failed")
			if _, err := c.Apply(owner, create); err != ErrConflict {
				t.Fatal("failed disk replaced")
			}
			c.Close()
			if d.failPrepare {
				next := New(root, d)
				defer next.Close()
				if _, err := next.Apply(owner, create); err != ErrUnavailable {
					t.Fatal("replaced abandoned disk")
				}
			}
		})
	}
}

func TestGuestRejectsChangedFiles(t *testing.T) {
	for _, kind := range []string{"missing", "metadata", "symbolic link", "hard link", "unrelated image", "size", "permissions"} {
		t.Run(kind, func(t *testing.T) {
			driver := &testDriver{}
			c, root, owner := fixture(t, driver)
			create := Request{Action: "create", Network: "off"}
			if _, err := c.Apply(owner, create); err != nil {
				t.Fatal(err)
			}
			await(t, c, owner, "stopped")
			c.Close()
			disk := owner + ".raw"
			check := func(err error) {
				t.Helper()
				if err != nil {
					t.Fatal(err)
				}
			}
			switch kind {
			case "missing":
				check(root.Remove(disk))
			case "metadata":
				check(root.WriteFile(owner+".json", []byte(strings.Repeat("x", 130)), 0600))
			case "symbolic link":
				check(root.Rename(disk, "other"))
				check(root.Symlink("other", disk))
			case "hard link":
				check(root.Link(disk, "other"))
			case "unrelated image":
				check(root.Rename(disk, "older"))
				check(root.WriteFile(disk, []byte("external"), 0600))
				check(os.Truncate(filepath.Join(root.Name(), disk), DiskBytes))
			case "size":
				check(os.Truncate(filepath.Join(root.Name(), disk), 1))
			case "permissions":
				check(root.Chmod(disk, 0644))
			}
			next := New(root, driver)
			defer next.Close()
			if _, err := next.Apply(owner, create); err != ErrUnavailable || driver.starts.Load() != 0 {
				t.Fatal("accepted changed private data")
			}
		})
	}
}

func TestGuestRefusesExternalConfiguration(t *testing.T) {
	d := &testDriver{}
	c, root, owner := fixture(t, d)
	for _, op := range []Request{
		{Action: "create", ID: rand.Text(), Network: "off"}, {Action: "create", Network: "bridge"}, {Action: "create", Network: ""},
		{Action: "start", Network: "isolated"}, {Action: "delete"}, {Action: "mount"}, {Action: "inspect", Network: "off"},
	} {
		if _, err := c.Apply(owner, op); err != ErrRequest {
			t.Fatal("unexpected operation", op, err)
		}
	}
	if _, err := c.Apply("../external", Request{Action: "create", Network: "off"}); err != ErrDenied {
		t.Fatal("trusted client identity")
	}
	entries, err := os.ReadDir(root.Name())
	if err != nil || len(entries) != 0 || d.starts.Load() != 0 {
		t.Fatal("invalid input affected host")
	}
}
