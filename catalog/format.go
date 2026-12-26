// Package catalog verifies static app catalogs. Its inputs describe requests,
// never effective grants or operations on a container runtime.
package catalog

import (
	"bytes"
	"crypto/ed25519"
	"crypto/sha256"
	"encoding/json"
	"errors"
	"fmt"
	"regexp"
	"strings"
	"time"
	"unicode"
)

// Source is provisioned locally. A release cannot supply its own trust level or keys.
type Source struct {
	ID               string   `json:"id"`
	Publisher        string   `json:"publisher"`
	PublicKey        []byte   `json:"publicKey"`
	PreviousKeys     [][]byte `json:"previousKeys,omitempty"`
	Directory        string   `json:"directory"`
	DisableScheduled bool     `json:"disableScheduled,omitempty"`
}

func (s Source) Reviewed() bool { return s.ID == "runmybox" }

func ValidateSources(sources []Source) error {
	ids, keys := map[string]bool{}, map[string]bool{}
	for _, s := range sources {
		if !id.MatchString(s.ID) || ids[s.ID] || !label(s.Publisher) || s.Directory == "" ||
			s.Reviewed() != strings.EqualFold(s.Publisher, "RunMyBox") {
			return errors.New("invalid or duplicate catalog source")
		}
		ids[s.ID] = true
		for _, k := range append([][]byte{s.PublicKey}, s.PreviousKeys...) {
			if len(k) != ed25519.PublicKeySize || keys[string(k)] {
				return errors.New("every source needs a distinct, independently trusted public key")
			}
			keys[string(k)] = true
		}
	}
	return nil
}

// The signed release pins the exact index bytes. Each entry in turn pins
// <id>.json. All filenames are derived locally.
type Release struct {
	Format  int       `json:"format"`
	Source  string    `json:"source"`
	Version uint64    `json:"version"`
	Expires time.Time `json:"expires"`
	Index   File      `json:"index"`
}

type File struct {
	Length int    `json:"length"`
	SHA256 string `json:"sha256"`
}

func Describe(data []byte) File {
	return File{Length: len(data), SHA256: fmt.Sprintf("%x", sha256.Sum256(data))}
}

type Index struct {
	Packages    map[string]File `json:"packages"`
	Revocations []Revocation    `json:"revocations"`
}

type Revocation struct {
	ID       string `json:"id"`
	Revision uint64 `json:"revision"`
	Reason   string `json:"reason"`
}

type Package struct {
	ID              string   `json:"id"`
	Name            string   `json:"name"`
	UpstreamVersion string   `json:"upstreamVersion"`
	Revision        uint64   `json:"revision"`
	Identity        string   `json:"identity"`
	Access          []Access `json:"access"`
	// Optional, signed requirements of the isolated store profile. Neither
	// field is a runtime grant or an extension of the Compose allowlist.
	Interval     string  `json:"intervalSeconds,omitempty"`
	LoopbackPort uint16  `json:"loopbackPort,omitempty"`
	IndexDigest  string  `json:"indexDigest,omitempty"`
	Builds       []Build `json:"builds"`
}

type Access struct {
	Folder      string `json:"folder"`
	Destination string `json:"destination"`
	Mode        string `json:"mode"`
	Purpose     string `json:"purpose"`
}

type Build struct {
	Compose       Compose   `json:"compose"`
	TestedAt      time.Time `json:"testedAt"`
	UpgradeFrom   uint64    `json:"upgradeFrom"`
	Changes       string    `json:"changes"`
	Compatibility string    `json:"compatibility"`
	Recovery      string    `json:"recovery"`
}

type Compose struct {
	Services Services `json:"services"`
}

type Services struct {
	App Service `json:"app"`
}

type Service struct {
	Image    string `json:"image"`
	Platform string `json:"platform"`
}

var (
	id       = regexp.MustCompile(`^[a-z][a-z0-9-]{0,62}$`)
	identity = regexp.MustCompile(`^[1-9][0-9]{0,8}:[1-9][0-9]{0,8}$`)
	digest   = regexp.MustCompile(`^sha256:[0-9a-f]{64}$`)
	image    = regexp.MustCompile(`^([a-z0-9]+(-[a-z0-9]+)*\.)+[a-z]+(/[a-z0-9]+([._-][a-z0-9]+)*)+@sha256:[0-9a-f]{64}$`)
)

func label(value string) bool {
	return value != "" && strings.TrimSpace(value) == value && len(value) <= 256 &&
		strings.IndexFunc(value, func(r rune) bool { return !unicode.IsPrint(r) }) < 0
}

func (p Package) validate(now time.Time) error {
	switch p.Interval {
	case "", "required", "1", "5", "10":
	default:
		return errors.New("unsupported sample interval")
	}
	if p.LoopbackPort != 0 && p.LoopbackPort != 18080 {
		return errors.New("unsupported sample loopback port")
	}
	if !id.MatchString(p.ID) || !label(p.Name) || !label(p.UpstreamVersion) ||
		p.Revision == 0 || !identity.MatchString(p.Identity) || p.Access == nil || len(p.Builds) == 0 {
		return errors.New("invalid package identity, access or version")
	}
	destinations := map[string]bool{}
	for _, a := range p.Access {
		if !id.MatchString(a.Folder) || a.Destination != "/data/"+a.Folder || destinations[a.Destination] ||
			(a.Mode != "read-only" && a.Mode != "read-write") || !label(a.Purpose) {
			return errors.New("invalid folder access request")
		}
		destinations[a.Destination] = true
	}
	if (len(p.Builds) > 1 || p.IndexDigest != "") && !digest.MatchString(p.IndexDigest) {
		return errors.New("missing or invalid image index digest")
	}
	platforms := map[string]bool{}
	var repository string
	for _, b := range p.Builds {
		app := b.Compose.Services.App
		repo, _, _ := strings.Cut(app.Image, "@")
		if !image.MatchString(app.Image) || len(repo) > 255 || (repository != "" && repository != repo) ||
			(app.Platform != "linux/arm64" && app.Platform != "linux/amd64") || platforms[app.Platform] {
			return errors.New("expected a pinned image and distinct supported platforms")
		}
		repository = repo
		platforms[app.Platform] = true
		if b.TestedAt.IsZero() || b.TestedAt.After(now) || b.UpgradeFrom >= p.Revision ||
			(b.UpgradeFrom == 0 && b.Compatibility != "unknown") ||
			!label(b.Changes) || !label(b.Recovery) ||
			(b.Compatibility != "unknown" && b.Compatibility != "compatible" && b.Compatibility != "incompatible") {
			return errors.New("invalid platform test record")
		}
	}
	return nil
}

// Wire format 1 requires the exact compact Go JSON encoding. The round trip
// also rejects duplicate keys, case aliases, null defaults and unknown fields,
// including Compose extensions. Never pass the input to a Compose loader.
func decode(data []byte, value any) error {
	if err := json.Unmarshal(data, value); err != nil {
		return errors.New("invalid catalog JSON")
	}
	canonical, err := json.Marshal(value)
	if err != nil || !bytes.Equal(canonical, data) {
		return errors.New("unsupported fields or noncanonical catalog JSON")
	}
	return nil
}
