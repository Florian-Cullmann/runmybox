package store

import (
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/Florian-Cullmann/runmybox/catalog"
	"github.com/Florian-Cullmann/runmybox/server/containers"
	"github.com/Florian-Cullmann/runmybox/server/store/fixture"
)

type runtime struct {
	running                               map[string]string
	last                                  containers.Instance
	image                                 string
	noFolder, free, failStart, failRemove bool
	starts                                int
}

func (d *runtime) Available(s containers.Service) bool {
	return s.Platform == "linux/arm64" && s.Image == d.image
}
func (d *runtime) States() (map[string]string, error) { return d.running, nil }
func (d *runtime) Start(i containers.Instance) error {
	d.starts++
	d.last = i
	d.running[i.ID] = "running"
	if d.failStart {
		return errors.New("unknown start")
	}
	return nil
}
func (d *runtime) Remove(id string) error {
	if d.failRemove {
		return errors.New("unknown removal")
	}
	delete(d.running, id)
	return nil
}
func (d *runtime) FolderAvailable() bool     { return !d.noFolder }
func (d *runtime) PortFree(port uint16) bool { return port == 18080 && d.free }

type client struct {
	*testing.T
	*fixture.Fixture
	*Installer
	auth   containers.Request
	engine *runtime
}

func setup(t *testing.T) *client {
	t.Helper()
	f, err := fixture.New(t.TempDir(), []byte("generated test bytes"))
	if err != nil {
		t.Fatal(err)
	}
	d := &runtime{running: map[string]string{}, image: f.Image}
	auth := containers.Request{Actor: "robin", Session: "one", Directory: 1, Users: []string{"robin", "morgan"}, Expires: time.Now().Add(time.Hour)}
	return &client{t, f, New(f.Source, f.Cache, f.Images, d), auth, d}
}

func (c *client) call(cmd containers.StoreCommand, code string) Result {
	c.Helper()
	res := c.Handle(Request{Auth: c.auth, Command: cmd})
	if res.Code != code {
		c.Fatalf("%s %s: got %q want %q", cmd.Action, cmd.Package, res.Code, code)
	}
	return res
}

func (c *client) view() *View { return c.call(containers.StoreCommand{Action: "status"}, "").View }

func (c *client) offer(id, block string) containers.StoreCommand {
	c.Helper()
	for _, o := range c.view().Offers {
		if o.ID == id {
			if o.Block != block {
				c.Fatalf("%s: got block %q want %q", id, o.Block, block)
			}
			return containers.StoreCommand{Action: "install", Package: id, Offer: o.Key}
		}
	}
	c.Fatalf("missing offer %s", id)
	return containers.StoreCommand{}
}

func (c *client) approve() containers.StoreCommand {
	c.Helper()
	cmd := c.offer("reader", "")
	cmd.Action, cmd.Interval = "review", "5"
	review := c.call(cmd, "").Review
	if review.Installation.Interval != "5" || review.Installation.Instance.Folder != "field-notes" || review.Installation.Instance.State != "stopped" {
		c.Fatal("incomplete access review")
	}
	return containers.StoreCommand{Action: "confirm", Token: review.Token}
}

func TestOfflineInstallAndFailureIsolation(t *testing.T) {
	c := setup(t)
	if err := os.Rename(c.Source.Directory, c.Source.Directory+".offline"); err != nil {
		t.Fatal(err)
	}
	cmd := c.offer("clock", "")
	view := c.call(cmd, "").View
	i := view.Installed[0]
	if i.Version != "1.4.2" || i.Revision != "3" || i.Instance.State != "running" || i.Instance.UID != 61001 ||
		i.Instance.Folder != "" || c.engine.last.Definition.Services.App.Image != c.Image || c.engine.last.Definition.Services.App.Environment.Interval != "1" {
		t.Fatal("wrong version, service, settings or grant")
	}
	c.call(cmd, "ALREADY_INSTALLED")
	for id, block := range map[string]string{"report": "PORT_BUSY", "timer": "MANIFEST_UNAVAILABLE"} {
		c.call(c.offer(id, block), block)
	}
	c.engine.free = true
	c.call(c.offer("report", "PORT_UNAPPROVED"), "PORT_UNAPPROVED")
	c.engine.failStart = true
	c.call(c.approve(), "START_FAILED")
	c.auth.Session = "fresh"
	if len(c.view().Installed) != 1 || len(c.engine.running) != 1 || c.engine.running[i.Instance.ID] != "running" || c.engine.starts != 2 {
		t.Fatal("lost original or left a failed service behind")
	}
}

func TestExplicitReadAccess(t *testing.T) {
	c := setup(t)
	cmd := c.offer("reader", "")
	c.call(cmd, "SETTING_REQUIRED")
	cmd.Interval = "2"
	c.call(cmd, "SETTING_REQUIRED")
	cmd.Interval = "5"
	c.call(cmd, "APPROVAL_REQUIRED")
	token := c.approve()
	c.auth.Session = "different"
	c.call(token, "REVIEW_EXPIRED")
	c.auth.Session = "one"
	cancel := token
	cancel.Action = "cancel"
	c.call(cancel, "")
	c.call(token, "REVIEW_EXPIRED")
	token = c.approve()
	c.auth.Directory++
	c.call(token, "REVIEW_EXPIRED")
	token = c.approve()
	a := c.pending[c.auth.Session]
	a.until = time.Now().Add(-1)
	c.pending[c.auth.Session] = a
	c.call(token, "REVIEW_EXPIRED")
	token = c.approve()
	c.engine.noFolder = true
	c.call(token, "FOLDER_UNAVAILABLE")
	c.engine.noFolder = false
	c.call(token, "REVIEW_EXPIRED")
	if c.engine.starts != 0 {
		t.Fatal("unapproved access")
	}
	token = c.approve()
	view := c.call(token, "").View
	c.call(token, "REVIEW_EXPIRED")
	i := view.Installed[0].Instance
	if i.Folder != "field-notes" || i.UID != 61002 || c.engine.last.Definition.Services.App.Environment.Interval != "5" {
		t.Fatal("unbound install")
	}
	if err := os.Remove(filepath.Join(c.Cache.Directory, "runmybox.json")); err != nil {
		t.Fatal(err)
	}
	if v := c.view(); !v.Unavailable || len(v.Installed) != 1 {
		t.Fatal("inventory coupled to feed")
	}
	r := c.call(containers.StoreCommand{Action: "withdraw", Package: i.ID}, "").Review
	if !r.Withdraw || len(c.engine.running) != 1 {
		t.Fatal("withdrawal before review")
	}
	view = c.call(containers.StoreCommand{Action: "confirm", Token: r.Token}, "").View
	if len(c.engine.running) != 0 || view.Installed[0].Instance.Folder != "" || view.Installed[0].Instance.State != "stopped" {
		t.Fatal("reader not withdrawn")
	}
}

func TestInstallerRightsFromManager(t *testing.T) {
	c := setup(t)
	clock, reader := c.offer("clock", ""), c.offer("reader", "")
	admin := c.auth
	c.auth.Actor = "morgan"
	c.auth.Session = "two"
	if v := c.view(); v.Installer || len(v.Offers) > 0 {
		t.Fatal("installation disclosed")
	}
	c.call(clock, "ACCESS_DENIED")
	admin.Command = containers.Command{Action: "allowGroup", Target: "team"}
	admin.Groups = []containers.Group{{ID: "team", Name: "Field team", Members: []string{"morgan"}}}
	admin.Command = containers.Command{Action: "confirm", Token: c.manager.Handle(admin).Result.Review.Token}
	if c.manager.Handle(admin).Result.Code != "" {
		t.Fatal("grant")
	}
	c.auth.Groups = admin.Groups
	c.call(reader, "ADMIN_REQUIRED")
	c.call(clock, "")
	c.auth.Groups = nil
	c.call(clock, "ACCESS_DENIED")
	c.auth.Expires = time.Now()
	c.call(clock, "ACCESS_DENIED")
}

func TestRecheckSignedOfferAndArtifacts(t *testing.T) {
	for _, tc := range []struct {
		name, code string
		change     func(*client) error
	}{
		{"index", "INDEX_UNAVAILABLE", func(c *client) error { return os.Remove(filepath.Join(c.Images, c.Index[7:])) }},
		{"manifest", "MANIFEST_UNAVAILABLE", func(c *client) error { return os.Remove(filepath.Join(c.Images, c.Manifest[7:])) }},
		{"config", "CONFIG_UNAVAILABLE", func(c *client) error { return os.Remove(filepath.Join(c.Images, c.Image[7:])) }},
		{"layer", "LAYER_UNAVAILABLE", func(c *client) error {
			return os.WriteFile(filepath.Join(c.Images, c.Layer[7:]), []byte("other"), 0600)
		}},
		{"runtime", "IMAGE_UNAVAILABLE", func(c *client) error { c.engine.image = ""; return nil }},
		{"source", "ACCESS_DENIED", func(c *client) error { c.source.ID = "community"; return nil }},
		{"signature", "CATALOG_UNAVAILABLE", func(c *client) error { c.source.PublicKey = make([]byte, 32); return nil }},
		{"refresh", "REVIEW_EXPIRED", func(c *client) error { return c.Publish(2, nil) }},
		{"expired", "REVIEW_EXPIRED", func(c *client) error {
			c.cache.Now = func() time.Time { return time.Now().Add(48 * time.Hour) }
			return nil
		}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			c := setup(t)
			token := c.approve()
			if err := tc.change(c); err != nil {
				t.Fatal(err)
			}
			c.call(token, tc.code)
			if c.engine.starts != 0 {
				t.Fatal("started without evidence")
			}
		})
	}
}

func TestPlatformAccessAndRevocation(t *testing.T) {
	c := setup(t)
	c.Packages[0].Revision++
	c.Packages[0].Builds[0].Compose.Services.App.Platform = "linux/amd64"
	c.Packages[1].Revision++
	c.Packages[1].Access[0].Mode = "read-write"
	c.Packages[3].Revision++
	c.Packages[3].Builds[0].Compose.Services.App.Image = "registry.example.invalid/review/timer@sha256:" + strings.Repeat("a", 64)
	c.Packages[3].IndexDigest = c.Index
	if err := c.Publish(2, nil); err != nil {
		t.Fatal(err)
	}
	for id, code := range map[string]string{"clock": "PLATFORM_UNSUPPORTED", "reader": "ACCESS_UNSUPPORTED", "timer": "INDEX_UNAVAILABLE"} {
		c.call(c.offer(id, code), code)
	}
	c = setup(t)
	c.cache.Now = func() time.Time { return time.Now().Add(48 * time.Hour) }
	if !c.view().Stale {
		t.Fatal("missing freshness warning")
	}
	c.call(c.offer("clock", ""), "")
	if err := c.Publish(2, []catalog.Revocation{{ID: "clock", Revision: 3, Reason: "withdrawn"}, {ID: "reader", Revision: 3, Reason: "withdrawn"}}); err != nil {
		t.Fatal(err)
	}
	c.call(c.offer("reader", "REVOKED"), "REVOKED")
	if v := c.view(); !v.Installed[0].Revoked || v.Installed[0].Instance.State != "running" {
		t.Fatal("revocation not flagged or running service changed")
	}
}

func TestUncertainStartReservesIdentityUntilCleanup(t *testing.T) {
	c := setup(t)
	c.engine.failStart, c.engine.failRemove = true, true
	c.call(c.approve(), "REVOCATION_PENDING")
	i := c.view().Installed[0].Instance
	if i.State != "revoking" || i.Folder != "" {
		t.Fatal("lost uncertain reader")
	}
	c.offer("reader", "ALREADY_INSTALLED")
	c.engine.failRemove = false
	r := c.call(containers.StoreCommand{Action: "withdraw", Package: i.ID}, "").Review
	c.call(containers.StoreCommand{Action: "confirm", Token: r.Token}, "")
	if len(c.engine.running) != 0 {
		t.Fatal("possible reader left behind")
	}
}

func TestRefreshFlagsNewAccessWithoutChangingInstallation(t *testing.T) {
	c := setup(t)
	initial := c.call(c.offer("clock", ""), "").View.Installed[0]
	p := &c.Packages[0]
	p.Revision++
	p.Access = []catalog.Access{{Folder: "field-notes", Destination: "/data/field-notes", Mode: "read-write", Purpose: "Edit field notes"}}
	if err := c.Publish(2, nil); err != nil {
		t.Fatal(err)
	}
	view := c.view()
	if !view.Offers[0].AccessChanged || view.Offers[0].Block != "OTHER_REVISION" ||
		view.Installed[0].Revision != initial.Revision || view.Installed[0].Instance.Folder != "" {
		t.Fatal("catalog request did not stay distinct from installed access")
	}
	c.call(c.offer("clock", "OTHER_REVISION"), "OTHER_REVISION")
	if c.engine.starts != 1 {
		t.Fatal("unexpected upgrade")
	}
}
