package catalog

import (
	"errors"
	"os"
	"strings"
)

// Search returns matches in package ID order. An empty query lists everything.
func (s Snapshot) Search(query string) []Entry {
	var matches []Entry
	query = strings.ToLower(query)
	for _, e := range s.Packages {
		if strings.Contains(e.ID, query) || strings.Contains(strings.ToLower(e.Name), query) {
			matches = append(matches, e)
		}
	}
	return matches
}

// Compose exports only the restricted service definition for inspection.
// It deliberately carries no local rights, publisher identity or review status.
func (s Snapshot) Compose(id, platform string) (Compose, error) {
	for _, e := range s.Packages {
		if e.ID != id {
			continue
		}
		if s.Revoked(id, e.Revision) != "" {
			return Compose{}, errors.New("revoked package revision")
		}
		for _, b := range e.Builds {
			if b.Compose.Services.App.Platform == platform {
				return b.Compose, nil
			}
		}
		return Compose{}, errors.New("no tested build for that platform")
	}
	return Compose{}, errors.New("package unavailable")
}

// ManifestStatus checks a local content-addressed file. The installer will
// still have to verify platform selection, image configuration and layers.
func ManifestStatus(dir, pin string) string {
	if !digest.MatchString(pin) {
		return "invalid digest"
	}
	root, err := os.OpenRoot(dir)
	if err != nil {
		return "download required (no local manifest)"
	}
	defer root.Close()
	hash := strings.TrimPrefix(pin, "sha256:")
	data, err := readFile(root, hash, 4<<20)
	if err != nil {
		return "download required (manifest unavailable)"
	}
	if Describe(data).SHA256 != hash {
		return "download required (manifest digest mismatch)"
	}
	return "local manifest digest matches (layers unchecked)"
}
