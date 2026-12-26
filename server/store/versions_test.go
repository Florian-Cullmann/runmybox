package store

import (
	"fmt"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/Florian-Cullmann/runmybox/catalog"
	"github.com/Florian-Cullmann/runmybox/server/containers"
	"github.com/Florian-Cullmann/runmybox/server/store/fixture"
	"github.com/Florian-Cullmann/runmybox/server/store/journal"
)

type journalEngine struct {
	runtime
	images   map[string]int
	files    map[int][]byte
	slot     int
	launches []int

	noSpace, failedDrill, failedMigration bool
	changedStart, writeDuringStop         bool
	badProbe                              int
}

func (e *journalEngine) Available(s containers.Service) bool {
	return s.Platform == "linux/arm64" && e.images[s.Image] > 0
}
func (e *journalEngine) Read(slot, schema int) (journal.Data, error) {
	return journal.Read(e.files[slot], schema)
}
func (e *journalEngine) Stage(slot int, d journal.Data) error {
	if e.noSpace || e.files[slot] != nil {
		return journal.Invalid
	}
	e.files[slot] = d.Encode(1)
	return nil
}
func (e *journalEngine) Remove(id string) error {
	if e.writeDuringStop {
		e.write(1)
	}
	return e.runtime.Remove(id)
}
func (e *journalEngine) Launch(i containers.Instance, slot int) error {
	e.slot = slot
	rev := e.images[i.Definition.Services.App.Image]
	e.launches = append(e.launches, rev)
	if err := e.runtime.Start(i); err != nil {
		return err
	}
	switch rev {
	case 1:
		if e.failedDrill && slot != 0 {
			return journal.Invalid
		}
	case 4:
		if e.changedStart {
			e.write(1)
		}
		return journal.Invalid
	case 5:
		if d, err := e.Read(slot, 1); err == nil {
			e.files[slot] = d.Encode(2)
		}
		if e.failedMigration {
			return journal.Invalid
		}
	}
	return nil
}
func (e *journalEngine) Probe(i containers.Instance, want string) bool {
	rev := e.images[i.Definition.Services.App.Image]
	schema := 1
	if rev == 5 {
		schema = 2
	}
	d, err := e.Read(e.slot, schema)
	return rev != e.badProbe && err == nil && e.running[i.ID] == "running" && e.last.Revision == i.Revision && d.Summary(schema).Health(strconv.Itoa(rev), e.last.Folder != "") == want
}
func (e *journalEngine) write(schema int) {
	d, _ := e.Read(e.slot, schema)
	d.Records = append(d.Records, "Later")
	d.Interval++
	e.files[e.slot] = d.Encode(schema)
}

type versionClient struct {
	*testing.T
	*Versions
	f    *fixture.Fixture
	e    *journalEngine
	auth containers.Request
}

func versions(t *testing.T) *versionClient {
	t.Helper()
	root := t.TempDir()
	f, images, err := fixture.Versions(root, func(n int) ([]byte, error) { return []byte(fmt.Sprintf("test image %d", n)), nil })
	if err != nil {
		t.Fatal(err)
	}
	initial := journal.Data{Records: []string{"A", "B"}, Interval: 5}
	engine := &journalEngine{runtime: runtime{running: map[string]string{}}, images: map[string]int{}, files: map[int][]byte{0: initial.Encode(1)}}
	for n, image := range images {
		engine.images["sha256:"+strings.TrimPrefix(image.Config, "images/")] = n + 1
	}
	s, err := NewVersions(f.Source, root, engine)
	if err != nil {
		t.Fatal(err)
	}
	return &versionClient{t, s, f, engine, containers.Request{Actor: "robin", Users: []string{"robin", "morgan"}, Session: "s1", Directory: 1, Expires: time.Now().Add(time.Hour)}}
}
func (c *versionClient) call(cmd containers.StoreCommand, code string) *VersionView {
	c.Helper()
	r := c.Handle(Request{Auth: c.auth, Command: cmd})
	if code != r.Code {
		c.Fatalf("%s: got %q want %q", cmd.Action, r.Code, code)
	}
	if r.View == nil {
		return nil
	}
	return r.View.Versions
}
func (c *versionClient) view() *VersionView {
	return c.call(containers.StoreCommand{Action: "status"}, "")
}
func (c *versionClient) review(rev int) containers.StoreCommand {
	c.Helper()
	for _, o := range c.view().Choices {
		if o.Revision == strconv.Itoa(rev) {
			v := c.call(containers.StoreCommand{Action: "change", Offer: o.Key}, "")
			if v.Review.Target.Key != o.Key {
				c.Fatal("substituted offer")
			}
			return containers.StoreCommand{Action: o.Action, Token: v.Review.Token}
		}
	}
	c.Fatalf("no offer for revision %d", rev)
	return containers.StoreCommand{}
}
func (c *versionClient) change(rev int) *VersionView { c.Helper(); return c.call(c.review(rev), "") }

func TestVersionsCompatibleAndExpandedAccess(t *testing.T) {
	c := versions(t)
	v := c.view()
	if !v.Healthy || len(v.Choices) != 4 || v.Current.Version != v.Choices[1].Version || len(v.Choices[1].Access) != 1 || v.Choices[1].Action != "grantUpgrade" {
		t.Fatal("missing same-version access change")
	}
	if next := c.change(2); next.Data != v.Data || next.ID != v.ID || !next.Healthy || next.Current.Image == v.Current.Image || next.Choices[0].Action != "rollback" {
		t.Fatal("unexpected compatible change")
	}
	c.e.write(1)
	after := c.view().Data
	if back := c.change(1); !back.Healthy || back.Data != after || after.Count != 3 || after.Interval != 6 || back.Current.Digest != v.Current.Digest {
		t.Fatal("rollback lost later writes")
	}
	unapproved := c.review(3)
	unapproved.Action = "upgrade"
	c.call(unapproved, "REVIEW_EXPIRED")
	cancel := c.review(3)
	cancel.Action = "cancel"
	c.call(cancel, "")
	if c.e.last.Folder != "" {
		t.Fatal("unapproved grant")
	}
	grant := c.review(3)
	c.call(grant, "")
	c.call(grant, "REVIEW_EXPIRED")
	if c.e.last.Folder != containers.ManagedFolder {
		t.Fatal("missing read-only grant")
	}
	if back := c.change(1); !back.Healthy || back.Data != after || c.e.last.Folder != "" {
		t.Fatal("grant survived rollback")
	}
}

func TestVersionsRecheckApprovalAndArtifacts(t *testing.T) {
	c := versions(t)
	grant := c.review(3)
	c.auth.Actor = "morgan"
	c.call(grant, "ACCESS_DENIED")
	if c.view() != nil {
		t.Fatal("disclosed installation")
	}
	c.auth.Actor = "robin"
	c.auth.Session = "s2"
	c.call(grant, "REVIEW_EXPIRED")
	c.auth.Session = "s1"
	c.auth.Directory++
	c.call(grant, "REVIEW_EXPIRED")
	expired := c.review(3)
	a := c.pending[c.auth.Session]
	a.until = time.Now()
	c.pending[c.auth.Session] = a
	c.call(expired, "REVIEW_EXPIRED")
	withdrawn := c.review(3)
	c.e.noFolder = true
	c.call(withdrawn, "REVIEW_EXPIRED")
	c.e.noFolder = false
	upgrade := c.review(2)
	if err := c.f.Publish(6, []catalog.Revocation{{ID: "journal", Revision: 2, Reason: "withdrawn"}}); err != nil {
		t.Fatal(err)
	}
	c.call(upgrade, "REVIEW_EXPIRED")
	if c.view().Choices[0].Block != "REVOKED" {
		t.Fatal("historical release bypassed revocation")
	}
	migrate := c.review(5)
	if err := os.WriteFile(filepath.Join(c.f.Images, c.f.Layer[7:]), []byte("changed"), 0600); err != nil {
		t.Fatal(err)
	}
	c.call(migrate, "REVIEW_EXPIRED")
	if c.e.starts != 1 || !c.view().Healthy || c.e.last.Folder != "" {
		t.Fatal("denial changed deployment")
	}
}

func TestVersionsInterruptedAndUncertain(t *testing.T) {
	c := versions(t)
	before := c.view()
	v := c.change(4)
	if !v.Healthy || v.Outcome != "unchanged" || v.Data != before.Data || v.Current.Digest != before.Current.Digest {
		t.Fatal("interruption was not reconciled")
	}
	for _, mode := range []string{"stop", "write", "failure"} {
		t.Run(mode, func(t *testing.T) {
			c := versions(t)
			c.e.failRemove = mode == "stop"
			c.e.writeDuringStop = mode == "write"
			c.e.changedStart = mode == "failure"
			v := c.change(4)
			if v.Outcome != "blocked" || len(v.Choices) != 0 || (mode != "stop" && (v.Data.Count != 3 || v.Healthy)) {
				t.Fatal("unverified fallback or data reset")
			}
		})
	}
}

func TestVersionsMigrationRequiresVerifiedRecovery(t *testing.T) {
	for _, mode := range []string{"no space", "failed drill", "migration failed after writes"} {
		t.Run(mode, func(t *testing.T) {
			c := versions(t)
			c.e.noSpace = mode == "no space"
			c.e.failedDrill = mode == "failed drill"
			c.e.failedMigration = mode == "migration failed after writes"
			before := c.view()
			v := c.change(5)
			if !v.Healthy || v.Outcome != "unchanged" || v.Data != before.Data || v.Current.Digest != before.Current.Digest {
				t.Fatal("unverified recovery")
			}
			if !c.e.failedMigration {
				for _, rev := range c.e.launches {
					if rev == 5 {
						t.Fatal("incompatible image launched before successful drill")
					}
				}
			} else if _, err := c.e.Read(1, 2); err != nil {
				t.Fatal("failed migration erased")
			}
		})
	}
}

func TestVersionsRestoreIsSeparateAndBoundToBothStores(t *testing.T) {
	c := versions(t)
	before := c.view()
	v := c.change(5)
	if !v.Healthy || v.Data.Schema != 2 || v.Point == nil || v.Point.Data != before.Data || v.Point.At.IsZero() || len(v.Choices) != 1 || v.Choices[0].Action != "restore" {
		t.Fatal("missing recovery details")
	}
	if _, err := c.e.Read(c.e.slot, 1); err == nil {
		t.Fatal("old schema accepted migrated data")
	}
	unsafe := c.review(1)
	unsafe.Action = "rollback"
	c.call(unsafe, "REVIEW_EXPIRED")
	stale := c.review(1)
	c.e.write(2)
	c.call(stale, "REVIEW_EXPIRED")
	later := c.view().Data
	cancel := c.review(1)
	cancel.Action = "cancel"
	if v := c.call(cancel, ""); v.Data != later || !v.Healthy {
		t.Fatal("cancel replaced current records")
	}
	back := c.change(1)
	if back.Outcome != "restore" || !back.Healthy || back.Data != before.Data || back.Current.Digest != before.Current.Digest || back.Point != nil {
		t.Fatal("restore did not verify original data")
	}
	if d, err := c.e.Read(1, 2); err != nil || d.Summary(2) != later {
		t.Fatal("post-migration writes erased")
	}
	c.change(5)
	restore := c.review(1)
	c.e.files[0] = []byte("invalid")
	c.call(restore, "REVIEW_EXPIRED")
	if v := c.view(); !v.Healthy || len(v.Choices) != 0 || v.Current.Revision != "5" {
		t.Fatal("damaged point offered")
	}
}

func TestVersionsWithdrawWithoutCatalog(t *testing.T) {
	c := versions(t)
	v := c.change(3)
	if !v.CanWithdraw {
		t.Fatal("no withdrawal offered")
	}
	if err := os.Remove(filepath.Join(c.f.Cache.Directory, "runmybox.json")); err != nil {
		t.Fatal(err)
	}
	if state := c.view(); !state.CanWithdraw || len(state.Choices) != 0 {
		t.Fatal("withdrawal depends on cache")
	}
	withdraw := func() *VersionView {
		r := c.Handle(Request{Auth: c.auth, Command: containers.StoreCommand{Action: "withdraw", Package: v.ID}})
		if r.Review == nil || !r.Review.Withdraw || r.Review.Installation.Revision != "3" {
			t.Fatal("unsafe review")
		}
		return c.call(containers.StoreCommand{Action: "confirm", Token: r.Review.Token}, "")
	}
	c.e.failRemove = true
	if state := withdraw(); !state.CanWithdraw || state.Outcome != "pending" {
		t.Fatal("forgot possible reader")
	}
	c.e.failRemove = false
	if state := withdraw(); state.CanWithdraw || state.Outcome != "withdrawn" || len(state.Current.Access) != 0 || state.Healthy || state.Data != v.Data {
		t.Fatal("failed to isolate reader or retain contents")
	}
}

func TestVersionsRejectUnknownRecoveryEvidence(t *testing.T) {
	c := versions(t)
	apply := c.review(5)
	// Model an independently accepted, correctly signed build with no
	// compatibility evidence. An authorized publisher alone is insufficient.
	if err := os.Remove(filepath.Join(c.f.Cache.Directory, "runmybox.json")); err != nil {
		t.Fatal(err)
	}
	c.f.Packages[0].Builds[0].Compatibility = "unknown"
	if err := c.f.Publish(5, nil); err != nil {
		t.Fatal(err)
	}
	c.call(apply, "REVIEW_EXPIRED")
	view := c.view()
	for _, choice := range view.Choices {
		if choice.Revision == "5" {
			t.Fatal("unproven migration offered")
		}
	}
	if !view.Healthy || c.e.starts != 1 {
		t.Fatal("catalog change modified running service")
	}
}

func TestVersionsHealthMismatchAfterActivation(t *testing.T) {
	c := versions(t)
	original := c.view()
	c.e.badProbe = 2
	if v := c.change(2); v.Outcome != "unchanged" || v.Data != original.Data || !v.Healthy {
		t.Fatal("failed activation reported healthy")
	}
	c.e.badProbe = 0
	migrated := c.change(5)
	c.e.badProbe = 1
	if v := c.change(1); v.Outcome != "unchanged" || v.Data != migrated.Data || v.Current.Revision != "5" || !v.Healthy {
		t.Fatal("failed recovery reported successful")
	}
}
