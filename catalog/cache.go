package catalog

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"syscall"
	"time"
)

// Cache is private operator storage, separate from all mirrors and services.
type Cache struct {
	Directory string
	Now       func() time.Time // optional clock for repeatable checks
}

func (c Cache) now() time.Time {
	if c.Now != nil {
		return c.Now().UTC()
	}
	return time.Now().UTC()
}

type Status struct {
	LastAttempt time.Time
	LastSuccess time.Time
	Failure     string
}

type pin struct {
	Revision uint64
	SHA256   string
}

// Persist the release, rollback protection and revocations in one transaction.
type state struct {
	Status
	Publisher string
	Files     files
	History   map[string]pin
	Revoked   map[string]string
}

type Snapshot struct {
	Status
	Release
	Stale    bool
	Packages []Entry
	revoked  map[string]string
}

func (s Snapshot) Revoked(id string, revision uint64) string {
	return s.revoked[fmt.Sprintf("%s@%d", id, revision)]
}

// Inspect does not open the mirror, create files or require a current release.
func (c Cache) Inspect(src Source) (Snapshot, error) {
	_, snap, err := c.load(src)
	return snap, err
}

func (c Cache) load(src Source) (state, Snapshot, error) {
	var snap Snapshot
	st := state{Publisher: src.Publisher, History: map[string]pin{}, Revoked: map[string]string{}}
	if err := ValidateSources([]Source{src}); err != nil {
		return st, snap, err
	}
	b, err := os.ReadFile(filepath.Join(c.Directory, src.ID+".json"))
	if errors.Is(err, os.ErrNotExist) {
		return st, snap, nil
	}
	if err != nil || decode(b, &st) != nil || st.Publisher != src.Publisher || st.History == nil || st.Revoked == nil {
		return st, snap, errors.New("invalid cache or changed publisher")
	}
	snap.Status = st.Status
	snap.revoked = st.Revoked
	if st.Files == nil && st.LastSuccess.IsZero() {
		return st, snap, nil
	}
	v, err := verify(src, nil, st.Files, st.LastSuccess)
	if err != nil {
		return st, snap, fmt.Errorf("cannot verify cache: %w", err)
	}
	for _, entry := range v.Packages {
		if st.History[entry.ID] != (pin{entry.Revision, entry.SHA256}) {
			return st, snap, errors.New("missing package history")
		}
	}
	for _, r := range v.Revocations {
		if snap.Revoked(r.ID, r.Revision) == "" {
			return st, snap, errors.New("missing revocation history")
		}
	}
	snap.Release, snap.Packages = v.Release, v.Packages
	now := c.now()
	snap.Stale = now.Before(st.LastSuccess) || !now.Before(v.Expires)
	return st, snap, nil
}

// Refresh checks one source. A manual check ignores both the daily interval
// and the scheduled-check preference. The bool reports whether a check ran.
func (c Cache) Refresh(src Source, scheduled bool) (bool, error) {
	if scheduled && src.DisableScheduled {
		return false, nil
	}
	if err := ValidateSources([]Source{src}); err != nil {
		return false, err
	}
	if err := os.MkdirAll(c.Directory, 0700); err != nil {
		return false, err
	}
	lock, err := os.OpenFile(filepath.Join(c.Directory, src.ID+".lock"), os.O_CREATE|os.O_RDWR, 0600)
	if err != nil {
		return false, err
	}
	defer lock.Close()
	if err := syscall.Flock(int(lock.Fd()), syscall.LOCK_EX|syscall.LOCK_NB); err != nil {
		return false, errors.New("source check already running or lock unavailable")
	}
	st, old, err := c.load(src)
	if err != nil {
		return false, err
	}
	now := c.now()
	if scheduled && !now.Before(st.LastAttempt) && now.Before(st.LastAttempt.Add(24*time.Hour)) {
		return false, nil
	}

	// A stopped process leaves a readable previous release and a visible reason.
	st.LastAttempt, st.Failure = now, "check interrupted or still in progress"
	path := filepath.Join(c.Directory, src.ID+".json")
	if err := save(path, st); err != nil {
		return false, err
	}
	next := files{}
	v, err := stage(src, next, old, st)
	checked := c.now()
	if err == nil && (checked.Before(st.LastSuccess) || checked.Before(st.LastAttempt) || !checked.Before(v.Expires)) {
		err = errors.New("release expired or local clock moved backwards")
	}
	if err != nil {
		st.Failure = err.Error()
		return true, errors.Join(err, save(path, st))
	}
	for _, entry := range v.Packages {
		st.History[entry.ID] = pin{entry.Revision, entry.SHA256}
	}
	for _, r := range v.Revocations {
		st.Revoked[fmt.Sprintf("%s@%d", r.ID, r.Revision)] = r.Reason
	}
	st.Files, st.LastSuccess, st.Failure = next, checked, ""
	return true, save(path, st)
}

func stage(src Source, next files, old Snapshot, st state) (verified, error) {
	var v verified
	root, err := os.OpenRoot(src.Directory)
	if err != nil {
		return v, errors.New("source unavailable")
	}
	defer root.Close()
	v, err = verify(src, root, next, st.LastAttempt)
	if err != nil {
		return v, err
	}
	if v.Version < old.Version {
		return v, errors.New("older catalog version")
	}
	if v.Version == old.Version && !bytes.Equal(next["release.json"], st.Files["release.json"]) {
		return v, errors.New("changed contents at the same catalog version")
	}
	for _, entry := range v.Packages {
		p := st.History[entry.ID]
		if entry.Revision < p.Revision || (entry.Revision == p.Revision && entry.SHA256 != p.SHA256) {
			return v, fmt.Errorf("%s: older or changed package revision", entry.ID)
		}
	}
	return v, nil
}

func save(path string, st state) error {
	data, err := json.Marshal(st)
	if err != nil {
		return err
	}
	dir := filepath.Dir(path)
	tmp, err := os.CreateTemp(dir, ".staged-*")
	if err != nil {
		return err
	}
	defer os.Remove(tmp.Name())
	if _, err := tmp.Write(data); err != nil {
		tmp.Close()
		return err
	}
	if err := tmp.Sync(); err != nil {
		tmp.Close()
		return err
	}
	if err := tmp.Close(); err != nil {
		return err
	}
	if err := os.Rename(tmp.Name(), path); err != nil {
		return err
	}
	parent, err := os.Open(dir)
	if err != nil {
		return err
	}
	defer parent.Close()
	return parent.Sync()
}
