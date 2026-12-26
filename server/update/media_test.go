package update

import (
	"archive/zip"
	"bytes"
	"crypto/ed25519"
	"os"
	"path/filepath"
	"testing"
)

func testSite(t *testing.T, entry string) []byte {
	t.Helper()
	var buf bytes.Buffer
	z := zip.NewWriter(&buf)
	if _, err := z.Create("assets/"); err != nil {
		t.Fatal(err)
	}
	for _, name := range []string{"index.html", entry} {
		w, err := z.Create(name)
		if err != nil {
			t.Fatal(err)
		}
		if _, err = w.Write([]byte("generated")); err != nil {
			t.Fatal(err)
		}
	}
	if err := z.Close(); err != nil {
		t.Fatal(err)
	}
	return buf.Bytes()
}

func fixture(t *testing.T) (*Media, func(uint32) []byte, ed25519.PrivateKey) {
	t.Helper()
	pub, key, err := ed25519.GenerateKey(nil)
	if err != nil {
		t.Fatal(err)
	}
	m, err := Open(t.TempDir(), pub)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(m.Close)
	site := testSite(t, "assets/main.js")
	build := func(n uint32) []byte {
		b, err := Pack(key, Platform(), n, Schema, []byte{byte(n)}, site)
		if err != nil {
			t.Fatal(err)
		}
		return b
	}
	if err = m.Initialize(build(1)); err != nil {
		t.Fatal(err)
	}
	return m, build, key
}

func TestTwoSuccessiveUpdates(t *testing.T) {
	m, build, _ := fixture(t)
	for n := uint32(2); n <= 3; n++ {
		raw := build(n)
		rel, err := m.Inspect(n-1, raw)
		if err != nil {
			t.Fatal(err)
		}
		if err = m.Install(n-1, raw, rel.Digest); err != nil {
			t.Fatal(err)
		}
		if _, err = m.Current(n); err == nil {
			t.Fatal("unconfirmed release reported healthy")
		}
		if err = m.Install(n-1, raw, rel.Digest); err != Changed {
			t.Fatal("pending update replaced", err)
		}
		b, err := m.Start()
		if err != nil || !b.Trial || b.Version != n || b.Program[0] != byte(n) {
			t.Fatal("wrong program", err)
		}
		if err = m.Confirm(b); err != nil {
			t.Fatal(err)
		}
		if err = m.Confirm(b); err != Changed {
			t.Fatal("confirmation replayed")
		}
		s, err := m.Current(n)
		if err != nil || s.Current != Version(n) || s.Previous != Version(n-1) || s.Health != "ready" || s.Failed != "" {
			t.Fatal(s, err)
		}
	}
}

func TestBootFallback(t *testing.T) {
	for _, fault := range []string{"unconfirmed", "damaged before launch", "damaged during trial"} {
		t.Run(fault, func(t *testing.T) {
			m, build, _ := fixture(t)
			raw := build(2)
			if err := m.Install(1, raw, digest(raw)); err != nil {
				t.Fatal(err)
			}
			damage := func() {
				if err := m.dir.WriteFile("B.rmb", []byte("broken"), 0600); err != nil {
					t.Fatal(err)
				}
			}
			if fault == "damaged before launch" {
				damage()
			} else {
				b, err := m.Start()
				if err != nil || !b.Trial {
					t.Fatal(err)
				}
				if fault == "damaged during trial" {
					damage()
					if m.Confirm(b) == nil {
						t.Fatal("damaged release accepted")
					}
				}
			}
			for range 2 {
				b, err := m.Start()
				if err != nil || b.Trial || b.Version != 1 {
					t.Fatal("fallback failed", err)
				}
			}
			s, err := m.Current(1)
			if err != nil || s.Failed != Version(2) {
				t.Fatal(s, err)
			}
		})
	}
}

func TestPreflightPreservesRunningImage(t *testing.T) {
	m, build, key := fixture(t)
	site := testSite(t, "assets/main.js")
	_, foreign, _ := ed25519.GenerateKey(nil)
	damaged := build(2)
	damaged[75] ^= 1
	cases := []struct {
		name string
		data []byte
		want error
	}{
		{"short", []byte{1}, Invalid}, {"tampered", damaged, Untrusted}, {"repeat", build(1), Sequence}, {"skip", build(3), Sequence},
	}
	for _, args := range []struct {
		name, platform string
		schema         uint32
		signer         ed25519.PrivateKey
		ui             []byte
		want           error
	}{
		{"wrong key", Platform(), 1, foreign, site, Untrusted},
		{"wrong target", "other/arch", 1, key, site, Incompatible},
		{"migration", Platform(), 2, key, site, Incompatible},
		{"bad UI", Platform(), 1, key, testSite(t, "../index.js"), Invalid},
	} {
		raw, err := Pack(args.signer, args.platform, 2, args.schema, []byte("test"), args.ui)
		if err != nil {
			t.Fatal(err)
		}
		cases = append(cases, struct {
			name string
			data []byte
			want error
		}{args.name, raw, args.want})
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			if err := m.Install(1, c.data, digest(c.data)); err != c.want {
				t.Fatal(err)
			}
		})
	}
	raw := build(2)
	if err := m.Install(1, raw, "different"); err != Changed {
		t.Fatal(err)
	}
	m.free = func() (uint64, error) { return uint64(len(raw) + reserve - 1), nil }
	if err := m.Install(1, raw, digest(raw)); err != Space {
		t.Fatal(err)
	}
	if _, err := m.dir.Stat("B.rmb"); !os.IsNotExist(err) {
		t.Fatal("unexpected candidate")
	}
	if b, err := m.Start(); err != nil || b.Version != 1 || b.Trial {
		t.Fatal(err)
	}
	if err := os.Rename(m.dir.Name(), filepath.Join(t.TempDir(), "removed")); err != nil {
		t.Fatal(err)
	}
	if err := os.Mkdir(m.dir.Name(), 0700); err != nil {
		t.Fatal(err)
	}
	if _, err := m.Inspect(1, raw); err == nil {
		t.Fatal("substituted media accepted")
	}
}

func TestConsoleOnlySelectsLastVerifiedSlot(t *testing.T) {
	for _, stage := range []string{"pending", "trying", "damaged stable", "no update"} {
		t.Run(stage, func(t *testing.T) {
			m, build, _ := fixture(t)
			install := func(n uint32) {
				raw := build(n)
				if err := m.Install(n-1, raw, digest(raw)); err != nil {
					t.Fatal(err)
				}
			}
			install(2)
			b, err := m.Start()
			if err != nil || m.Confirm(b) != nil {
				t.Fatal("cannot confirm second release")
			}
			if stage != "no update" {
				install(3)
			}
			if stage == "trying" {
				if b, err = m.Start(); err != nil || !b.Trial || b.Version != 3 {
					t.Fatal("missing trial")
				}
			}
			if stage == "damaged stable" {
				before, _ := m.read("selector", 2048)
				if m.dir.WriteFile("B.rmb", []byte("damaged"), 0600) != nil {
					t.Fatal("fixture")
				}
				if _, err := m.Recover(); err == nil {
					t.Fatal("damaged slot selected")
				}
				after, err := m.read("selector", 2048)
				if err != nil || !bytes.Equal(before, after) {
					t.Fatal("changed selector without a fallback")
				}
				return
			}
			if b, err = m.Recover(); err != nil || b.Version != 2 || b.Trial {
				t.Fatal("recovery", err)
			}
			if b, err = m.Start(); err != nil || b.Version != 2 || b.Trial {
				t.Fatal("unexpected restart", err)
			}
			s, err := m.Current(2)
			if err != nil || s.Interrupted != (stage != "no update") {
				t.Fatal("wrong warning", err)
			}
			if stage != "no update" {
				if s.Failed != Version(3) {
					t.Fatal("missing interrupted version")
				}
				install(3)
				b, err = m.Start()
				if err != nil || m.Confirm(b) != nil {
					t.Fatal("retry failed")
				}
				if s, err = m.Current(3); err != nil || s.Interrupted || s.Failed != "" {
					t.Fatal("stale warning")
				}
			}
		})
	}
}
