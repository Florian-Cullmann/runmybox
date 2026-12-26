package fixture

import (
	"fmt"
	"path/filepath"
	"time"

	"github.com/Florian-Cullmann/runmybox/catalog"
	"github.com/Florian-Cullmann/runmybox/server/store/journal"
)

type Archive struct {
	Config   string
	RepoTags []string
	Layers   []string
}

// Versions keeps each verified release under the same trust root, with the
// last accepted catalog authoritative for revocations. No keys are exported.
func Versions(dir string, binary func(int) ([]byte, error)) (*Fixture, []Archive, error) {
	f, err := newFixture(dir)
	if err != nil {
		return nil, nil, err
	}
	var archives []Archive
	for n, spec := range journal.Revisions {
		rev := n + 1
		b, err := binary(rev)
		if err != nil {
			return nil, nil, err
		}
		if err := f.buildImage(b, spec.Version, "state/"); err != nil {
			return nil, nil, err
		}
		archives = append(archives, Archive{"images/" + f.Image[7:], []string{}, []string{"images/" + f.Layer[7:]}})
		build := catalog.Build{TestedAt: time.Now().UTC(), Changes: spec.Changes, Compatibility: spec.Compatibility, Recovery: spec.Recovery}
		if rev > 1 {
			build.UpgradeFrom = 1
		}
		build.Compose.Services.App = catalog.Service{Image: "registry.example.invalid/review/journal@" + f.Manifest, Platform: "linux/arm64"}
		p := catalog.Package{ID: "journal", Name: "Journal", UpstreamVersion: spec.Version, Revision: uint64(rev), Identity: "61001:61001",
			IndexDigest: f.Index, Access: []catalog.Access{}, Builds: []catalog.Build{build}}
		if rev == 3 {
			p.Access = []catalog.Access{{Folder: "field-notes", Destination: "/data/field-notes", Mode: "read-only", Purpose: "Read the field note"}}
		}
		f.Packages = []catalog.Package{p}
		f.Cache.Directory = filepath.Join(dir, fmt.Sprintf("release-%d", rev))
		if err := f.Publish(uint64(rev), nil); err != nil {
			return nil, nil, err
		}
	}
	return f, archives, nil
}
