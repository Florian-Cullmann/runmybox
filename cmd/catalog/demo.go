package main

import (
	"crypto/ed25519"
	"crypto/rand"
	"encoding/json"
	"os"
	"path/filepath"
	"time"

	"github.com/Florian-Cullmann/runmybox/catalog"
)

// demo creates a new, isolated review directory. Signing keys live only while
// generating the fixtures. All test evidence and images are fictional.
func demo(home string) error {
	if err := os.Mkdir(home, 0700); err != nil {
		return err
	}
	now := time.Now().UTC().Truncate(time.Second)
	sources := []catalog.Source{
		{ID: "runmybox", Publisher: "RunMyBox", Directory: "feeds/runmybox"},
		{ID: "friends", Publisher: "Example Lab", Directory: "feeds/friends"},
	}
	manifest := []byte(`{"sample":"gallery 1.0 linux/arm64"}`)
	hash := catalog.Describe(manifest).SHA256
	if err := writeFile(home, "images/"+hash, manifest); err != nil {
		return err
	}
	gallery := catalog.Package{
		ID: "gallery", Name: "Gallery", UpstreamVersion: "1.0", Revision: 1, Identity: "1000:1000",
		Access: []catalog.Access{{Folder: "photos", Destination: "/data/photos", Mode: "read-only", Purpose: "View photos"}},
		Builds: []catalog.Build{exampleBuild(now, "demo/gallery", "linux/arm64", hash)},
	}
	i := installation{
		Instance: "gallery-local", Source: "runmybox", ID: gallery.ID,
		UpstreamVersion: gallery.UpstreamVersion, Revision: gallery.Revision,
		Service: gallery.Builds[0].Compose.Services.App, Identity: gallery.Identity, Access: gallery.Access,
	}
	if err := writeFile(home, "installed.json", encode([]installation{i})); err != nil {
		return err
	}
	timer := catalog.Package{
		ID: "timer", Name: "Timer", UpstreamVersion: "2.0", Revision: 1, Identity: "1001:1001",
		Access: []catalog.Access{}, IndexDigest: "sha256:" + catalog.Describe([]byte("timer index")).SHA256,
		Builds: []catalog.Build{
			exampleBuild(now, "demo/timer", "linux/arm64", catalog.Describe([]byte("timer arm")).SHA256),
			exampleBuild(now, "demo/timer", "linux/amd64", catalog.Describe([]byte("timer amd")).SHA256),
		},
	}
	for n := range sources {
		src := &sources[n]
		pub, key, err := ed25519.GenerateKey(rand.Reader)
		if err != nil {
			return err
		}
		src.PublicKey = pub
		s := signer{source: src.ID, key: key, expires: now.Add(7 * 24 * time.Hour)}
		if !src.Reviewed() {
			community := gallery
			community.Builds = []catalog.Build{exampleBuild(now, "friends/gallery", "linux/arm64", catalog.Describe([]byte("friends gallery")).SHA256)}
			if err := s.write(filepath.Join(home, src.Directory), 1, []catalog.Package{community}, nil); err != nil {
				return err
			}
			continue
		}
		if err := s.write(filepath.Join(home, src.Directory), 1, []catalog.Package{gallery, timer}, nil); err != nil {
			return err
		}
		update := gallery
		update.UpstreamVersion, update.Revision = "1.1", 2
		update.Access = []catalog.Access{{Folder: "photos", Destination: "/data/photos", Mode: "read-write", Purpose: "Edit photos"}}
		build := exampleBuild(now, "demo/gallery", "linux/arm64", catalog.Describe([]byte("gallery 1.1")).SHA256)
		build.UpgradeFrom, build.Changes, build.Compatibility = 1, "Adds photo editing", "compatible"
		update.Builds = []catalog.Build{build}
		packages := []catalog.Package{update, timer}
		if err := s.write(filepath.Join(home, "v2"), 2, packages, nil); err != nil {
			return err
		}
		revoked := []catalog.Revocation{{ID: "gallery", Revision: 1, Reason: "Example withdrawal"}, {ID: "gallery", Revision: 2, Reason: "Example withdrawal"}}
		if err := s.write(filepath.Join(home, "v3"), 3, packages, revoked); err != nil {
			return err
		}
	}
	config, err := json.MarshalIndent(sources, "", "  ")
	if err != nil {
		return err
	}
	return writeFile(home, "sources.json", config)
}

func exampleBuild(now time.Time, repo, platform, hash string) catalog.Build {
	app := catalog.Service{Image: "registry.example.invalid/" + repo + "@sha256:" + hash, Platform: platform}
	return catalog.Build{
		Compose: catalog.Compose{Services: catalog.Services{App: app}}, TestedAt: now,
		Changes: "Initial example", Compatibility: "unknown", Recovery: "Recreate the disposable example",
	}
}

type signer struct {
	source  string
	key     ed25519.PrivateKey
	expires time.Time
}

func (s signer) write(dir string, version uint64, packages []catalog.Package, revoked []catalog.Revocation) error {
	index := catalog.Index{Packages: map[string]catalog.File{}, Revocations: append([]catalog.Revocation{}, revoked...)}
	for _, p := range packages {
		data := encode(p)
		index.Packages[p.ID] = catalog.Describe(data)
		if err := writeFile(dir, "packages/"+p.ID+".json", data); err != nil {
			return err
		}
	}
	data := encode(index)
	release := encode(catalog.Release{Format: 1, Source: s.source, Version: version, Expires: s.expires, Index: catalog.Describe(data)})
	for name, content := range map[string][]byte{
		"index.json": data, "release.json": release, "release.sig": ed25519.Sign(s.key, release),
	} {
		if err := writeFile(dir, name, content); err != nil {
			return err
		}
	}
	return nil
}

func encode(value any) []byte {
	data, err := json.Marshal(value)
	if err != nil {
		panic(err) // only fixed fixture types
	}
	return data
}

func writeFile(dir, name string, data []byte) error {
	path := filepath.Join(dir, name)
	if err := os.MkdirAll(filepath.Dir(path), 0700); err != nil {
		return err
	}
	return os.WriteFile(path, data, 0600)
}
