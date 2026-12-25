package catalog

import (
	"crypto/ed25519"
	"errors"
	"fmt"
	"io"
	"os"
	"slices"
	"strings"
	"syscall"
	"time"
)

const (
	maxRelease = 4 << 10
	maxIndex   = 1 << 20
	maxPackage = 256 << 10
	maxTotal   = 8 << 20
)

type files map[string][]byte

type Entry struct {
	Package
	SHA256 string
}

type verified struct {
	Release
	Packages    []Entry
	Revocations []Revocation
}

// A nil mirror means recheck the accepted bytes offline. Previous keys are
// authorized only for this path. An incoming release always uses the active key.
func verify(src Source, mirror *os.Root, data files, at time.Time) (verified, error) {
	var v verified
	read := func(name string, limit int) ([]byte, error) {
		if mirror != nil {
			b, err := readFile(mirror, name, limit)
			if err != nil {
				return nil, fmt.Errorf("%s unavailable or too large", name)
			}
			data[name] = b
		}
		if len(data[name]) == 0 || len(data[name]) > limit {
			return nil, fmt.Errorf("missing or oversized %s", name)
		}
		return data[name], nil
	}
	raw, err := read("release.json", maxRelease)
	if err != nil {
		return v, err
	}
	sig, err := read("release.sig", ed25519.SignatureSize)
	if err != nil {
		return v, err
	}
	trusted := func(key []byte) bool {
		return len(key) == ed25519.PublicKeySize && ed25519.Verify(key, raw, sig)
	}
	if !trusted(src.PublicKey) && (mirror != nil || !slices.ContainsFunc(src.PreviousKeys, trusted)) {
		return v, errors.New("untrusted release signature")
	}
	if err := decode(raw, &v.Release); err != nil {
		return v, err
	}
	if v.Format != 1 || v.Source != src.ID || v.Version == 0 {
		return v, errors.New("wrong source, format or release version")
	}
	// For a cache read, at is the last successful verification time.
	if !at.Before(v.Expires) {
		return v, errors.New("expired release")
	}

	remaining := maxTotal
	checked := func(name string, ref File, limit int, dst any) error {
		if ref.Length <= 0 || ref.Length > limit || ref.Length > remaining {
			return fmt.Errorf("invalid length for %s", name)
		}
		remaining -= ref.Length
		b, err := read(name, ref.Length)
		if err != nil {
			return err
		}
		if Describe(b) != ref {
			return fmt.Errorf("length or digest mismatch for %s", name)
		}
		return decode(b, dst)
	}
	var idx Index
	if err := checked("index.json", v.Index, maxIndex, &idx); err != nil {
		return v, err
	}
	if idx.Packages == nil || idx.Revocations == nil {
		return v, errors.New("incomplete index")
	}
	for _, r := range idx.Revocations {
		if !id.MatchString(r.ID) || r.Revision == 0 || !label(r.Reason) {
			return v, errors.New("invalid revocation")
		}
	}
	v.Revocations = idx.Revocations
	for name, ref := range idx.Packages {
		if !id.MatchString(name) {
			return v, errors.New("invalid package ID")
		}
		var p Package
		if err := checked("packages/"+name+".json", ref, maxPackage, &p); err != nil {
			return v, err
		}
		if p.ID != name {
			return v, errors.New("package ID does not match index")
		}
		if err := p.validate(at); err != nil {
			return v, fmt.Errorf("%s: %w", name, err)
		}
		v.Packages = append(v.Packages, Entry{Package: p, SHA256: ref.SHA256})
	}
	slices.SortFunc(v.Packages, func(a, b Entry) int { return strings.Compare(a.ID, b.ID) })
	return v, nil
}

func readFile(root *os.Root, name string, limit int) ([]byte, error) {
	f, err := root.OpenFile(name, os.O_RDONLY|syscall.O_NONBLOCK, 0)
	if err != nil {
		return nil, err
	}
	defer f.Close()
	info, err := f.Stat()
	if err != nil || !info.Mode().IsRegular() || info.Size() > int64(limit) {
		return nil, errors.New("expected a bounded regular file")
	}
	return io.ReadAll(io.LimitReader(f, int64(limit)+1))
}
