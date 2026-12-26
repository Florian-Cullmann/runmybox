// Package update implements the isolated two-slot system review. The signing
// key never enters the guest. The verifier takes its trust root from boot.
package update

import (
	"archive/zip"
	"bytes"
	"crypto/ed25519"
	"crypto/sha256"
	"encoding/binary"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"runtime"
	"strings"
)

const (
	MaxSize    = 24 << 20
	headerSize = 64
	magic      = "RMB-SYSTEM-1"
	Schema     = 1
)

var (
	Invalid      = errors.New("INVALID_PACKAGE")
	Untrusted    = errors.New("INVALID_SIGNATURE")
	Incompatible = errors.New("INCOMPATIBLE")
	Sequence     = errors.New("WRONG_VERSION")
	Space        = errors.New("NOT_ENOUGH_SPACE")
	Changed      = errors.New("UPDATE_CHANGED")
	Unavailable  = errors.New("UPDATE_UNAVAILABLE")
)

type Release struct {
	Version       uint32
	Program, Site []byte
	Digest        string
}

func Platform() string        { return runtime.GOOS + "/" + runtime.GOARCH }
func Version(n uint32) string { return fmt.Sprintf("0.0.%d", n) }

// Fixed-length fields have one encoding. Authenticate the full header and
// both payloads, including lengths, state schema and OS/architecture.
func Pack(key ed25519.PrivateKey, platform string, version, schema uint32, program, site []byte) ([]byte, error) {
	if len(key) != ed25519.PrivateKeySize || len(platform) > 24 || version == 0 || len(program) == 0 || len(site) == 0 || len(program)+len(site)+headerSize+ed25519.SignatureSize > MaxSize {
		return nil, Invalid
	}
	data := make([]byte, headerSize, headerSize+len(program)+len(site)+ed25519.SignatureSize)
	copy(data, magic)
	copy(data[16:40], platform)
	binary.BigEndian.PutUint32(data[40:], version)
	binary.BigEndian.PutUint32(data[44:], schema)
	binary.BigEndian.PutUint32(data[48:], uint32(len(program)))
	data = append(data, program...)
	data = append(data, site...)
	return append(data, ed25519.Sign(key, data)...), nil
}

func Verify(key ed25519.PublicKey, raw []byte) (Release, error) {
	if len(raw) <= headerSize+ed25519.SignatureSize || len(raw) > MaxSize {
		return Release{}, Invalid
	}
	content := raw[:len(raw)-ed25519.SignatureSize]
	if len(key) != ed25519.PublicKeySize || !ed25519.Verify(key, content, raw[len(content):]) {
		return Release{}, Untrusted
	}
	if string(content[:len(magic)]) != magic || !zero(content[len(magic):16]) || !zero(content[52:headerSize]) {
		return Release{}, Invalid
	}
	platform := [24]byte{}
	copy(platform[:], Platform())
	if !bytes.Equal(content[16:40], platform[:]) || binary.BigEndian.Uint32(content[44:]) != Schema {
		return Release{}, Incompatible
	}
	n := binary.BigEndian.Uint32(content[40:])
	split := headerSize + int(binary.BigEndian.Uint32(content[48:]))
	if n == 0 || split <= headerSize || split >= len(content) || !validSite(content[split:]) {
		return Release{}, Invalid
	}
	return Release{n, content[headerSize:split], content[split:], digest(raw)}, nil
}

func digest(raw []byte) string { sum := sha256.Sum256(raw); return hex.EncodeToString(sum[:]) }

func zero(raw []byte) bool {
	for _, b := range raw {
		if b != 0 {
			return false
		}
	}
	return true
}

// Read the signed UI directly as a filesystem. Never extract archive paths.
func validSite(data []byte) bool {
	site, err := zip.NewReader(bytes.NewReader(data), int64(len(data)))
	if err != nil || len(site.File) > 512 {
		return false
	}
	seen := map[string]bool{}
	remaining := uint64(16 << 20)
	script := false
	for _, f := range site.File {
		if f.Name == "assets/" && f.FileInfo().IsDir() && f.UncompressedSize64 == 0 && !seen[f.Name] {
			seen[f.Name] = true
			continue
		}
		if !fs.ValidPath(f.Name) || strings.Contains(f.Name, "\\") || seen[f.Name] || !f.Mode().IsRegular() || f.UncompressedSize64 == 0 || f.UncompressedSize64 > remaining ||
			(f.Name != "index.html" && (!strings.HasPrefix(f.Name, "assets/") || strings.Count(f.Name, "/") != 1)) {
			return false
		}
		remaining -= f.UncompressedSize64
		seen[f.Name] = true
		script = script || strings.HasSuffix(f.Name, ".js")
		part, err := f.Open()
		if err != nil {
			return false
		}
		n, err := io.Copy(io.Discard, io.LimitReader(part, int64(f.UncompressedSize64)+1))
		part.Close()
		if err != nil || n != int64(f.UncompressedSize64) {
			return false
		}
	}
	return seen["index.html"] && script
}
