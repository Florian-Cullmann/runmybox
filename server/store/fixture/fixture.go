// Package fixture produces a signed release and an offline image for isolated
// tests. No signing key or publisher is linked into the desktop or helper.
package fixture

import (
	"archive/tar"
	"bytes"
	"crypto/ed25519"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"time"

	"github.com/Florian-Cullmann/runmybox/catalog"
)

const Version = "1.4.2"

type Fixture struct {
	Source                        catalog.Source
	Cache                         catalog.Cache
	Images                        string
	Layer, Image, Manifest, Index string
	Packages                      []catalog.Package
	key                           ed25519.PrivateKey
}

func newFixture(dir string) (*Fixture, error) {
	pub, key, err := ed25519.GenerateKey(nil)
	if err != nil {
		return nil, err
	}
	f := &Fixture{Source: catalog.Source{ID: "runmybox", Publisher: "RunMyBox", Directory: filepath.Join(dir, "feed"), PublicKey: pub},
		Cache: catalog.Cache{Directory: filepath.Join(dir, "cache")}, Images: filepath.Join(dir, "images"), key: key}
	for _, path := range []string{f.Images, filepath.Join(f.Source.Directory, "packages")} {
		if err := os.MkdirAll(path, 0700); err != nil {
			return nil, err
		}
	}
	return f, nil
}

func (f *Fixture) buildImage(binary []byte, version string, directories ...string) error {
	var layer bytes.Buffer
	w := tar.NewWriter(&layer)
	for _, name := range append([]string{"data/", "data/field-notes/"}, directories...) {
		if err := w.WriteHeader(&tar.Header{Name: name, Mode: 0555, Typeflag: tar.TypeDir}); err != nil {
			return err
		}
	}
	if err := w.WriteHeader(&tar.Header{Name: "sample", Mode: 0555, Size: int64(len(binary))}); err != nil {
		return err
	}
	if _, err := w.Write(binary); err != nil {
		return err
	}
	if err := w.Close(); err != nil {
		return err
	}
	// The same config and uncompressed layer are loaded into Docker by ID
	// and checked independently against the catalog's OCI references.
	f.Layer = pin(layer.Bytes())
	cfg := []byte(fmt.Sprintf(`{"os":"linux","architecture":"arm64","config":{"Entrypoint":["/sample"],"Labels":{"org.opencontainers.image.version":%q}},"rootfs":{"type":"layers","diff_ids":[%q]}}`, version, f.Layer))
	f.Image = pin(cfg)
	manifest := []byte(fmt.Sprintf(`{"schemaVersion":2,"mediaType":"application/vnd.oci.image.manifest.v1+json","config":{"mediaType":"application/vnd.oci.image.config.v1+json","digest":%q,"size":%d},"layers":[{"mediaType":"application/vnd.oci.image.layer.v1.tar","digest":%q,"size":%d}]}`, f.Image, len(cfg), f.Layer, layer.Len()))
	f.Manifest = pin(manifest)
	index := []byte(fmt.Sprintf(`{"schemaVersion":2,"mediaType":"application/vnd.oci.image.index.v1+json","manifests":[{"mediaType":"application/vnd.oci.image.manifest.v1+json","digest":%q,"size":%d,"platform":{"os":"linux","architecture":"arm64"}}]}`, f.Manifest, len(manifest)))
	f.Index = pin(index)
	for digest, data := range map[string][]byte{f.Layer: layer.Bytes(), f.Image: cfg, f.Manifest: manifest, f.Index: index} {
		if err := os.WriteFile(filepath.Join(f.Images, digest[7:]), data, 0600); err != nil {
			return err
		}
	}
	return nil
}

func New(dir string, binary []byte) (*Fixture, error) {
	f, err := newFixture(dir)
	if err != nil {
		return nil, err
	}
	if err := f.buildImage(binary, Version); err != nil {
		return nil, err
	}
	now := time.Now().UTC()
	pkg := func(id, name string, uid int) catalog.Package {
		svc := catalog.Service{Image: "registry.example.invalid/review/" + id + "@" + f.Manifest, Platform: "linux/arm64"}
		return catalog.Package{ID: id, Name: name, UpstreamVersion: Version, Revision: 3, Identity: fmt.Sprintf("%d:%d", uid, uid), Interval: "1",
			Access: []catalog.Access{}, IndexDigest: f.Index, Builds: []catalog.Build{{
				Compose: catalog.Compose{Services: catalog.Services{App: svc}}, TestedAt: now,
				Changes: "Generated service probe", Compatibility: "unknown", Recovery: "Discard the isolated review"}}}
	}
	clock, reader := pkg("clock", "Clock", 61001), pkg("reader", "Field reader", 61002)
	reader.Interval = "required"
	reader.Access = []catalog.Access{{Folder: "field-notes", Destination: "/data/field-notes", Mode: "read-only", Purpose: "Check the field note"}}
	report := pkg("report", "Report", 61003)
	report.LoopbackPort = 18080
	timer := pkg("timer", "Timer", 61004)
	timer.IndexDigest = ""
	timer.Builds[0].Compose.Services.App.Image = "registry.example.invalid/review/timer@" + pin([]byte("withheld manifest"))
	f.Packages = []catalog.Package{clock, reader, report, timer, pkg("worker", "Worker", 61005)}
	return f, f.Publish(1, nil)
}

func pin(data []byte) string { return "sha256:" + catalog.Describe(data).SHA256 }

func (f *Fixture) Publish(version uint64, revocations []catalog.Revocation) error {
	index := catalog.Index{Packages: map[string]catalog.File{}, Revocations: append([]catalog.Revocation{}, revocations...)}
	write := func(name string, b []byte) error {
		return os.WriteFile(filepath.Join(f.Source.Directory, name), b, 0600)
	}
	for _, p := range f.Packages {
		data, err := json.Marshal(p)
		if err != nil {
			return err
		}
		index.Packages[p.ID] = catalog.Describe(data)
		if err := write("packages/"+p.ID+".json", data); err != nil {
			return err
		}
	}
	data, err := json.Marshal(index)
	if err != nil {
		return err
	}
	header, err := json.Marshal(catalog.Release{Format: 1, Source: f.Source.ID, Version: version, Expires: time.Now().UTC().Add(24 * time.Hour), Index: catalog.Describe(data)})
	if err != nil {
		return err
	}
	for name, b := range map[string][]byte{"index.json": data, "release.json": header, "release.sig": ed25519.Sign(f.key, header)} {
		if err := write(name, b); err != nil {
			return err
		}
	}
	_, err = f.Cache.Refresh(f.Source, false)
	return err
}
