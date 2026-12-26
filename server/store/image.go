// Package store adapts a verified, local catalog to the private container
// helper. It never pulls, follows a tag or accepts browser-supplied artifacts.
package store

import (
	"bytes"
	"encoding/json"
	"io"
	"os"
	"regexp"
	"strings"
	"syscall"

	"github.com/Florian-Cullmann/runmybox/catalog"
)

const (
	indexType    = "application/vnd.oci.image.index.v1+json"
	manifestType = "application/vnd.oci.image.manifest.v1+json"
	configType   = "application/vnd.oci.image.config.v1+json"
	layerType    = "application/vnd.oci.image.layer.v1.tar"
)

type platform struct {
	OS           string `json:"os"`
	Architecture string `json:"architecture"`
}

type descriptor struct {
	Type     string    `json:"mediaType"`
	Digest   string    `json:"digest"`
	Size     int       `json:"size"`
	Platform *platform `json:"platform,omitempty"`
}

type index struct {
	Schema    int          `json:"schemaVersion"`
	Type      string       `json:"mediaType"`
	Manifests []descriptor `json:"manifests"`
}

type manifest struct {
	Schema int          `json:"schemaVersion"`
	Type   string       `json:"mediaType"`
	Config descriptor   `json:"config"`
	Layers []descriptor `json:"layers"`
}

type config struct {
	platform
	Config struct {
		Entrypoint []string          `json:"Entrypoint"`
		Labels     map[string]string `json:"Labels"`
	} `json:"config"`
	RootFS struct {
		Type    string   `json:"type"`
		DiffIDs []string `json:"diff_ids"`
	} `json:"rootfs"`
}

var digest = regexp.MustCompile(`^sha256:[0-9a-f]{64}$`)

// Require the restricted canonical encoding, including key spelling, to
// reject duplicate, ambiguous and unknown fields in signed descriptors.
func blob(root *os.Root, d descriptor, target any) bool {
	limit := 64 << 10
	if target == nil {
		limit = 32 << 20
	}
	if !digest.MatchString(d.Digest) || d.Size < 0 || d.Size > limit {
		return false
	}
	f, err := root.OpenFile(d.Digest[7:], os.O_RDONLY|syscall.O_NONBLOCK, 0)
	if err != nil {
		return false
	}
	defer f.Close()
	info, err := f.Stat()
	if err != nil || !info.Mode().IsRegular() || info.Size() > int64(limit) || (d.Size != 0 && info.Size() != int64(d.Size)) {
		return false
	}
	data, err := io.ReadAll(io.LimitReader(f, int64(limit)+1))
	if err != nil || len(data) != int(info.Size()) || "sha256:"+catalog.Describe(data).SHA256 != d.Digest {
		return false
	}
	if target == nil {
		return true
	}
	if json.Unmarshal(data, target) != nil {
		return false
	}
	canonical, err := json.Marshal(target)
	return err == nil && bytes.Equal(canonical, data)
}

// The guest supports a single uncompressed layer. Its digest must also be
// the diff ID bound into the Docker image ID. Never pass a manifest ID to
// Docker as if it were the digest of the image configuration.
func resolveImage(dir string, entry catalog.Entry, pinned string) (string, string) {
	root, err := os.OpenRoot(dir)
	if err != nil {
		return "", "IMAGE_UNAVAILABLE"
	}
	defer root.Close()
	_, pin, _ := strings.Cut(pinned, "@")
	selected := descriptor{Digest: pin}
	arm := platform{"linux", "arm64"}
	if entry.IndexDigest != "" {
		var idx index
		if !blob(root, descriptor{Digest: entry.IndexDigest}, &idx) || idx.Schema != 2 || idx.Type != indexType {
			return "", "INDEX_UNAVAILABLE"
		}
		matches := 0
		for _, d := range idx.Manifests {
			if d.Platform != nil && *d.Platform == arm {
				if d.Digest != pin || d.Type != manifestType || d.Size <= 0 {
					return "", "INDEX_UNAVAILABLE"
				}
				selected = d
				matches++
			}
		}
		if matches != 1 {
			return "", "INDEX_UNAVAILABLE"
		}
	}
	var m manifest
	if !blob(root, selected, &m) || m.Schema != 2 || m.Type != manifestType || len(m.Layers) != 1 {
		return "", "MANIFEST_UNAVAILABLE"
	}
	var c config
	if m.Config.Type != configType || m.Config.Size <= 0 || m.Config.Platform != nil || !blob(root, m.Config, &c) ||
		c.platform != arm || len(c.Config.Entrypoint) != 1 || c.Config.Entrypoint[0] != "/sample" ||
		c.Config.Labels["org.opencontainers.image.version"] != entry.UpstreamVersion ||
		c.RootFS.Type != "layers" || len(c.RootFS.DiffIDs) != 1 || c.RootFS.DiffIDs[0] != m.Layers[0].Digest {
		return "", "CONFIG_UNAVAILABLE"
	}
	layer := m.Layers[0]
	if layer.Type != layerType || layer.Size <= 0 || layer.Platform != nil || !blob(root, layer, nil) {
		return "", "LAYER_UNAVAILABLE"
	}
	return m.Config.Digest, ""
}
