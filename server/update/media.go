package update

import (
	"crypto/ed25519"
	"crypto/rand"
	"encoding/json"
	"errors"
	"io"
	"os"

	"golang.org/x/sys/unix"
)

const reserve = 4 << 20

type Media struct {
	dir      *os.Root
	key      ed25519.PublicKey
	original os.FileInfo
	free     func() (uint64, error)
}

type record struct {
	Active      uint32
	Digest      string
	Pending     string
	Trying      bool
	Failed      uint32
	Interrupted bool
}

type Boot struct {
	Release
	Trial bool
}

type State struct {
	Current     string `json:"current"`
	Previous    string `json:"previous,omitempty"`
	Failed      string `json:"failed,omitempty"`
	Health      string `json:"health"`
	Interrupted bool   `json:"interrupted,omitempty"`
}

func slot(n uint32) string {
	if n%2 == 1 {
		return "A.rmb"
	}
	return "B.rmb"
}

func Open(path string, key ed25519.PublicKey) (*Media, error) {
	info, err := os.Lstat(path)
	if err != nil || !info.IsDir() || len(key) != ed25519.PublicKeySize {
		return nil, Unavailable
	}
	root, err := os.OpenRoot(path)
	if err != nil {
		return nil, Unavailable
	}
	m := &Media{dir: root, key: key, original: info}
	m.free = func() (uint64, error) {
		stat, err := m.stats()
		return uint64(stat.Bavail) * uint64(stat.Bsize), err
	}
	if !m.present() {
		root.Close()
		return nil, Unavailable
	}
	return m, nil
}

func (m *Media) Close() { m.dir.Close() }

func (m *Media) present() bool {
	info, err := os.Lstat(m.dir.Name())
	opened, e := m.dir.Stat(".")
	return err == nil && e == nil && os.SameFile(info, m.original) && os.SameFile(opened, m.original)
}

func (m *Media) stats() (unix.Statfs_t, error) {
	var stat unix.Statfs_t
	if !m.present() {
		return stat, Unavailable
	}
	dir, err := m.dir.Open(".")
	if err != nil {
		return stat, Unavailable
	}
	defer dir.Close()
	err = unix.Fstatfs(int(dir.Fd()), &stat)
	return stat, err
}

// Health reads only the selector and filesystem statistics. Polling should
// not re-read entire release images or expose versions in notifications.
func (m *Media) Health(running uint32) (capacity, available int64, fallback bool, err error) {
	r, err := m.load()
	if err != nil || r.Active != running {
		return 0, 0, false, Unavailable
	}
	stat, err := m.stats()
	return int64(stat.Blocks), int64(stat.Bavail), r.Failed != 0, err
}

func (m *Media) read(name string, limit int64) ([]byte, error) {
	info, err := m.dir.Lstat(name)
	if err != nil || !info.Mode().IsRegular() || info.Size() > limit {
		return nil, Unavailable
	}
	f, err := m.dir.Open(name)
	if err != nil {
		return nil, Unavailable
	}
	defer f.Close()
	raw, err := io.ReadAll(io.LimitReader(f, limit+1))
	if err != nil || int64(len(raw)) != info.Size() {
		return nil, Unavailable
	}
	return raw, nil
}

func (m *Media) publish(name string, raw []byte) error {
	if !m.present() {
		return Unavailable
	}
	tmp := ".stage-" + rand.Text()
	f, err := m.dir.OpenFile(tmp, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0600)
	if err != nil {
		return storeError(err)
	}
	defer m.dir.Remove(tmp)
	if _, err = f.Write(raw); err == nil {
		err = f.Sync()
	}
	if e := f.Close(); err == nil {
		err = e
	}
	if err == nil && m.present() {
		err = m.dir.Rename(tmp, name)
	} else if err == nil {
		return Unavailable
	}
	if err != nil {
		return storeError(err)
	}
	d, err := m.dir.Open(".")
	if err != nil {
		return Unavailable
	}
	defer d.Close()
	return storeError(d.Sync())
}

func storeError(err error) error {
	if err == nil {
		return nil
	}
	if errors.Is(err, unix.ENOSPC) || errors.Is(err, unix.EDQUOT) {
		return Space
	}
	return Unavailable
}

func (m *Media) save(r record) error {
	raw, err := json.Marshal(r)
	if err != nil {
		return Unavailable
	}
	return m.publish("selector", raw)
}

func (m *Media) load() (record, error) {
	var r record
	raw, err := m.read("selector", 2048)
	if err != nil || !m.present() || json.Unmarshal(raw, &r) != nil || r.Active == 0 || len(r.Digest) != 64 ||
		(r.Pending != "" && len(r.Pending) != 64) || (r.Trying && r.Pending == "") {
		return record{}, Unavailable
	}
	return r, nil
}

// Only the offline fixture builder initializes an empty destination.
func (m *Media) Initialize(raw []byte) error {
	for _, file := range []string{"selector", "A.rmb", "B.rmb"} {
		if _, err := m.dir.Lstat(file); !errors.Is(err, os.ErrNotExist) {
			return Unavailable
		}
	}
	// Provisioning can cross-compile for a different target. Boot verifies it.
	if len(raw) < ed25519.SignatureSize || !ed25519.Verify(m.key, raw[:len(raw)-ed25519.SignatureSize], raw[len(raw)-ed25519.SignatureSize:]) {
		return Untrusted
	}
	if err := m.publish(slot(1), raw); err != nil {
		return err
	}
	return m.save(record{Active: 1, Digest: digest(raw)})
}

func (m *Media) image(n uint32, hash string) (Release, error) {
	raw, err := m.read(slot(n), MaxSize)
	if err != nil {
		return Release{}, err
	}
	rel, err := Verify(m.key, raw)
	if err != nil || rel.Version != n || (hash != "" && rel.Digest != hash) {
		return Release{}, Unavailable
	}
	return rel, nil
}

func (m *Media) Current(running uint32) (State, error) {
	r, err := m.load()
	if err != nil || r.Active != running || r.Pending != "" {
		return State{}, Unavailable
	}
	state := State{Current: Version(r.Active), Health: "ready"}
	if r.Failed != 0 {
		state.Failed = Version(r.Failed)
		state.Interrupted = r.Interrupted
	}
	if running > 1 {
		if _, err := m.image(running-1, ""); err == nil {
			state.Previous = Version(running - 1)
		}
	}
	return state, nil
}

func (m *Media) Inspect(running uint32, raw []byte) (Release, error) {
	rel, err := Verify(m.key, raw)
	if err != nil {
		return Release{}, err
	}
	r, err := m.load()
	if err != nil || r.Active != running || r.Pending != "" {
		return Release{}, Changed
	}
	if rel.Version != running+1 {
		return Release{}, Sequence
	}
	// Refuse to stage unless the boot medium still has a verified fallback.
	if _, err := m.image(r.Active, r.Digest); err != nil {
		return Release{}, Unavailable
	}
	free, err := m.free()
	if err != nil {
		return Release{}, Unavailable
	}
	if free < uint64(len(raw)+reserve) {
		return Release{}, Space
	}
	return rel, nil
}

func (m *Media) Install(running uint32, raw []byte, expected string) error {
	rel, err := m.Inspect(running, raw)
	if err != nil {
		return err
	}
	r, err := m.load()
	if err != nil || r.Active != running || r.Pending != "" || expected != rel.Digest {
		return Changed
	}
	// Set aside real blocks on the slot volume for a fallback selector.
	// Replenish them before each approved update, never during inspection.
	if err = m.publish(reserveName, make([]byte, emergencyBytes)); err != nil {
		return err
	}
	if err = m.publish(slot(rel.Version), raw); err != nil {
		return err
	}
	if _, err = m.image(rel.Version, rel.Digest); err != nil {
		return err
	}
	r.Pending = rel.Digest
	return m.save(r)
}

// Record a trial before launching it. An interrupted or unbootable trial
// cannot retry itself. Keep the confirmed slot until the health check passes.
func (m *Media) Start() (Boot, error) {
	r, err := m.load()
	if err != nil {
		return Boot{}, err
	}
	if r.Pending != "" {
		if !r.Trying {
			if rel, e := m.image(r.Active+1, r.Pending); e == nil {
				r.Trying = true
				if err = m.save(r); err != nil {
					if errors.Is(err, Space) {
						return m.returnToActive(r, true)
					}
					return Boot{}, err
				}
				return Boot{rel, true}, nil
			}
		}
		return m.returnToActive(r, false)
	}
	rel, err := m.image(r.Active, r.Digest)
	return Boot{rel, false}, err
}

func (m *Media) Confirm(b Boot) error {
	r, err := m.load()
	if err != nil || !b.Trial || !r.Trying || r.Active+1 != b.Version || r.Pending != b.Digest {
		return Changed
	}
	if _, err := m.image(b.Version, b.Digest); err != nil {
		return err
	}
	return m.save(record{Active: b.Version, Digest: b.Digest})
}
