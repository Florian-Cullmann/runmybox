package catalog

import (
	"bytes"
	"crypto/ed25519"
	"crypto/rand"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"syscall"
	"testing"
	"time"
)

type fixture struct {
	t      *testing.T
	cache  Cache
	source Source
	key    ed25519.PrivateKey
	now    time.Time
	header Release
	index  Index
	app    Package
}

func setup(t *testing.T) *fixture {
	t.Helper()
	pub, key, err := ed25519.GenerateKey(rand.Reader)
	must(t, err)
	now := time.Date(2026, 1, 1, 12, 0, 0, 0, time.UTC)
	app := Service{Image: "registry.example.invalid/demo/gallery@sha256:" + strings.Repeat("a", 64), Platform: "linux/arm64"}
	f := &fixture{
		t: t, now: now, key: key,
		source: Source{ID: "runmybox", Publisher: "RunMyBox", PublicKey: pub, Directory: t.TempDir()},
		header: Release{Format: 1, Source: "runmybox", Version: 1, Expires: now.Add(48 * time.Hour)},
		index:  Index{Packages: map[string]File{}, Revocations: []Revocation{}},
		app: Package{
			ID: "gallery", Name: "Gallery", Revision: 1, UpstreamVersion: "1.0", Identity: "1000:1000", Access: []Access{},
			Builds: []Build{{
				Compose: Compose{Services: Services{App: app}}, TestedAt: now,
				Changes: "Initial", Compatibility: "unknown", Recovery: "Recreate",
			}},
		},
	}
	f.cache = Cache{Directory: t.TempDir(), Now: func() time.Time { return f.now }}
	must(t, os.Mkdir(filepath.Join(f.source.Directory, "packages"), 0700))
	f.publish()
	return f
}

func must(t *testing.T, err error) {
	t.Helper()
	if err != nil {
		t.Fatal(err)
	}
}

func (f *fixture) write(name string, data []byte) {
	f.t.Helper()
	must(f.t, os.WriteFile(filepath.Join(f.source.Directory, name), data, 0600))
}

func (f *fixture) publish() {
	f.t.Helper()
	app, err := json.Marshal(f.app)
	must(f.t, err)
	f.write("packages/gallery.json", app)
	f.index.Packages["gallery"] = Describe(app)
	f.sign()
}

func (f *fixture) sign() {
	f.t.Helper()
	idx, err := json.Marshal(f.index)
	must(f.t, err)
	f.write("index.json", idx)
	f.header.Index = Describe(idx)
	header, err := json.Marshal(f.header)
	must(f.t, err)
	f.write("release.json", header)
	f.write("release.sig", ed25519.Sign(f.key, header))
}

func (f *fixture) inspect() Snapshot {
	f.t.Helper()
	// A new reader has only the independently configured root and local state.
	restarted := Cache{Directory: f.cache.Directory, Now: f.cache.Now}
	snap, err := restarted.Inspect(f.source)
	must(f.t, err)
	return snap
}

func (f *fixture) refresh() Snapshot {
	f.t.Helper()
	ran, err := f.cache.Refresh(f.source, false)
	must(f.t, err)
	if !ran {
		f.t.Fatal("manual check skipped")
	}
	return f.inspect()
}

func (f *fixture) reject(reason string) Snapshot {
	f.t.Helper()
	ran, err := f.cache.Refresh(f.source, false)
	if !ran || err == nil || !strings.Contains(err.Error(), reason) {
		f.t.Fatalf("expected rejection %q, got %v", reason, err)
	}
	snap := f.inspect()
	if !strings.Contains(snap.Failure, reason) {
		f.t.Fatalf("missing persisted failure %q", reason)
	}
	return snap
}

func TestRejectInvalidCandidateWithoutReplacingCache(t *testing.T) {
	cases := map[string]func(*fixture){
		"untrusted release signature": func(f *fixture) { f.write("release.sig", make([]byte, ed25519.SignatureSize)) },
		"wrong source":                func(f *fixture) { f.header.Source = "other"; f.sign() },
		"expired release":             func(f *fixture) { f.header.Expires = f.now; f.sign() },
		"digest mismatch for index":   func(f *fixture) { f.write("index.json", []byte("{}")) },
		"digest mismatch for packages": func(f *fixture) {
			raw, _ := json.Marshal(f.app)
			f.write("packages/gallery.json", bytes.ReplaceAll(raw, []byte("Gallery"), []byte("Invalid")))
		},
		"gallery.json unavailable": func(f *fixture) { must(f.t, os.Remove(filepath.Join(f.source.Directory, "packages/gallery.json"))) },
		"invalid length":           func(f *fixture) { f.index.Packages["gallery"] = File{Length: maxPackage + 1}; f.sign() },
		"invalid package ID":       func(f *fixture) { f.index.Packages["../other"] = File{}; f.sign() },
		"same catalog version":     func(f *fixture) { f.header.Version = 1; f.sign() },
		"changed package revision": func(f *fixture) { f.app.Revision = 1; f.publish() },
		"invalid revocation":       func(f *fixture) { f.index.Revocations = []Revocation{{ID: "gallery"}}; f.sign() },
	}
	for reason, mutate := range cases {
		t.Run(reason, func(t *testing.T) {
			f := setup(t)
			before := f.refresh()
			f.now = f.now.Add(time.Hour)
			f.header.Version, f.app.Revision, f.app.UpstreamVersion = 2, 2, "1.1"
			f.publish()
			mutate(f)
			after := f.reject(reason)
			if after.Version != 1 || after.Packages[0].Revision != 1 || !after.LastSuccess.Equal(before.LastSuccess) {
				t.Fatalf("previous release lost: version %d, last success %s", after.Version, after.LastSuccess)
			}
		})
	}
}

func TestSourceKeyChangeAndReplay(t *testing.T) {
	f := setup(t)
	before := f.refresh()
	pub, key, err := ed25519.GenerateKey(rand.Reader)
	must(t, err)
	f.source.PreviousKeys, f.source.PublicKey = [][]byte{f.source.PublicKey}, pub
	f.header.Version++
	f.publish()
	f.reject("untrusted release signature") // previous root can only verify the cache
	f.key = key
	f.publish()
	after := f.refresh()
	if after.Version != 2 || after.Packages[0].SHA256 != before.Packages[0].SHA256 {
		t.Fatal("key transition changed the package")
	}
	f.source.PreviousKeys = nil
	f.header.Version--
	f.publish()
	if f.reject("older catalog").Version != 2 {
		t.Fatal("rolled back after a key change")
	}
	other := Source{ID: "friends", Publisher: "Sample", PublicKey: pub, Directory: t.TempDir()}
	if ValidateSources([]Source{f.source, other}) == nil {
		t.Fatal("shared trust root accepted")
	}
	other.Publisher = "RunMyBox"
	if ValidateSources([]Source{other}) == nil {
		t.Fatal("community source claimed review")
	}
}

func TestRevocationsAndRevisionHistoryOutliveIndexEntries(t *testing.T) {
	f := setup(t)
	f.refresh()
	f.header.Version = 2
	delete(f.index.Packages, "gallery")
	f.index.Revocations = []Revocation{{ID: "gallery", Revision: 1, Reason: "Withdrawn"}}
	f.sign()
	if snap := f.refresh(); len(snap.Packages) != 0 || snap.Revoked("gallery", 1) != "Withdrawn" {
		t.Fatal("failed to record withdrawal")
	}
	f.index.Revocations = []Revocation{}
	f.header.Version++
	f.app.Name = "Replacement"
	f.publish()
	f.reject("changed package revision")
	f.app.Name = "Gallery"
	f.publish()
	snap := f.refresh()
	if _, err := snap.Compose("gallery", "linux/arm64"); err == nil || snap.Revoked("gallery", 1) == "" {
		t.Fatal("omitted revocation was forgotten")
	}
	f.app.Revision = 2
	f.header.Version++
	f.publish()
	snap = f.refresh()
	if _, err := snap.Compose("gallery", "linux/arm64"); err != nil || snap.Revoked("gallery", 1) == "" {
		t.Fatal("revocation scope changed")
	}
	f.app.Revision--
	f.header.Version++
	f.publish()
	f.reject("older or changed package revision")
}

func TestDailyChecksOptOutAndExpiry(t *testing.T) {
	f := setup(t)
	check := func(want bool) {
		t.Helper()
		ran, err := f.cache.Refresh(f.source, true)
		must(t, err)
		if ran != want {
			t.Fatalf("expected scheduled check %v at %s", want, f.now)
		}
	}
	check(true)
	f.now = f.now.Add(24*time.Hour - time.Second)
	check(false)
	f.now = f.now.Add(time.Second)
	check(true)
	f.source.DisableScheduled = true
	f.now = f.now.Add(24 * time.Hour)
	check(false)
	snap := f.reject("expired release")
	if !snap.Stale || len(snap.Search("ALLER")) != 1 {
		t.Fatal("stale verified package should remain visible")
	}
	f.header.Expires = f.now.Add(time.Hour)
	f.header.Version++
	f.publish()
	if f.refresh().Stale {
		t.Fatal("manual refresh did not restore freshness")
	}
}

func TestUnfinishedWriteAndCorruptCache(t *testing.T) {
	f := setup(t)
	f.refresh()
	path := filepath.Join(f.cache.Directory, "runmybox.json")
	lock, err := os.OpenFile(filepath.Join(f.cache.Directory, "runmybox.lock"), os.O_RDWR, 0600)
	must(t, err)
	must(t, syscall.Flock(int(lock.Fd()), syscall.LOCK_EX))
	if ran, err := f.cache.Refresh(f.source, false); ran || err == nil {
		t.Fatal("second writer should not run")
	}
	must(t, lock.Close())
	f.header.Version++
	f.publish()
	// Interrupt the real writer after staging, before the final atomic swap.
	func() {
		const stop = "simulated interruption"
		defer func() {
			if recover() != stop {
				t.Fatal("expected to interrupt an in-progress check")
			}
		}()
		writer := f.cache
		writer.Now = func() time.Time {
			if f.inspect().Failure != "" {
				panic(stop)
			}
			return f.now
		}
		writer.Refresh(f.source, false)
	}()
	must(t, os.WriteFile(filepath.Join(f.cache.Directory, ".staged-test"), []byte("{"), 0600))
	if snap := f.inspect(); snap.Version != 1 || !strings.Contains(snap.Failure, "interrupted") {
		t.Fatal("incomplete staging replaced the verified release")
	}
	if snap := f.refresh(); snap.Version != 2 || snap.Failure != "" {
		t.Fatal("retry after interruption failed")
	}
	st, _, err := f.cache.load(f.source)
	must(t, err)
	st.Files["packages/gallery.json"][0] ^= 1
	must(t, save(path, st))
	if _, err := f.cache.Inspect(f.source); err == nil {
		t.Fatal("corrupt cached package shown")
	}
}
