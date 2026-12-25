package catalog

import (
	"bytes"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func TestRejectUnsupportedSignedDefinitions(t *testing.T) {
	for _, field := range []string{
		`"privileged":true`, `"volumes":["/host:/data"]`, `"build":"."`, `"env_file":"secret"`,
		`"include":"settings"`, `"Image":"other"`, `"image":"override"`, `"command":"run"`,
	} {
		t.Run(field, func(t *testing.T) {
			f := setup(t)
			raw, err := json.Marshal(f.app)
			must(t, err)
			data := bytes.Replace(raw, []byte(`"app":{`), []byte(`"app":{`+field+","), 1)
			f.write("packages/gallery.json", data)
			f.index.Packages["gallery"] = Describe(data)
			f.sign()
			if f.reject("unsupported fields").Version != 0 {
				t.Fatal("invalid first release should leave the source unavailable")
			}
		})
	}
}

func TestRestrictedPackage(t *testing.T) {
	f := setup(t)
	for _, bad := range []string{"registry.example.invalid/demo/gallery:latest", "registry.example.invalid/demo/${NAME}@sha256:" + strings.Repeat("a", 64),
		"registry.example.invalid/demo/gallery@sha256:a", "gallery@sha256:" + strings.Repeat("f", 64)} {
		f.app.Builds[0].Compose.Services.App.Image = bad
		if f.app.validate(f.now) == nil {
			t.Fatalf("accepted %q", bad)
		}
	}
	f = setup(t)
	p := f.app
	p.Builds = append(p.Builds, p.Builds[0])
	p.IndexDigest = "sha256:" + strings.Repeat("f", 64)
	if p.validate(f.now) == nil {
		t.Fatal("duplicate platform accepted")
	}
	p.Builds[1].Compose.Services.App.Platform = "linux/amd64"
	p.Builds[1].Compose.Services.App.Image = strings.ReplaceAll(p.Builds[1].Compose.Services.App.Image, strings.Repeat("a", 64), strings.Repeat("b", 64))
	must(t, p.validate(f.now))
	p.IndexDigest = ""
	if p.validate(f.now) == nil {
		t.Fatal("multi-platform image without index digest accepted")
	}
	p = f.app
	p.Access = []Access{{Folder: "photos", Destination: "/data/photos", Mode: "read-only", Purpose: "View photos"}}
	must(t, p.validate(f.now))
	p.Access[0].Folder = "../etc"
	if p.validate(f.now) == nil {
		t.Fatal("path traversal accepted")
	}
	p = f.app
	p.Builds[0].TestedAt = f.now.Add(time.Second)
	if p.validate(f.now) == nil {
		t.Fatal("future test evidence accepted")
	}
}

func TestExpiryDuringVerification(t *testing.T) {
	f := setup(t)
	f.refresh()
	f.header.Version++
	f.publish()
	// Advance across expiry after recording the attempt, before the switch.
	f.cache.Now = func() time.Time {
		observer := Cache{Directory: f.cache.Directory, Now: func() time.Time { return f.now }}
		snap, err := observer.Inspect(f.source)
		must(t, err)
		if snap.Failure != "" {
			if snap.Version != 1 {
				t.Fatal("staged release visible before validation")
			}
			return f.header.Expires
		}
		return f.now
	}
	if snap := f.reject("release expired"); snap.Version != 1 || !snap.Stale {
		t.Fatal("release that expired during verification was activated")
	}
}

func TestLocalManifestAvailability(t *testing.T) {
	dir := t.TempDir()
	data := []byte("example")
	hash := Describe(data).SHA256
	pin := "sha256:" + hash
	path := filepath.Join(dir, hash)
	if !strings.Contains(ManifestStatus(dir, pin), "download required") {
		t.Fatal("missing manifest not reported")
	}
	must(t, os.WriteFile(path, []byte("altered"), 0600))
	if !strings.Contains(ManifestStatus(dir, pin), "digest mismatch") {
		t.Fatal("mismatched manifest not reported")
	}
	must(t, os.WriteFile(path, data, 0600))
	if !strings.Contains(ManifestStatus(dir, pin), "layers unchecked") {
		t.Fatal("a manifest alone cannot establish image availability")
	}
}
