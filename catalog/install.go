package catalog

import (
	"errors"
	"os"
	"path/filepath"
	"syscall"
)

// WithSnapshot excludes a simultaneous refresh while the installer rechecks
// a signed offer and commits it. The guest mounts the accepted cache read-only.
func (c Cache) WithSnapshot(src Source, use func(Snapshot)) error {
	if err := ValidateSources([]Source{src}); err != nil {
		return err
	}
	lock, err := os.Open(filepath.Join(c.Directory, src.ID+".lock"))
	if err != nil {
		return err
	}
	defer lock.Close()
	if err := syscall.Flock(int(lock.Fd()), syscall.LOCK_SH|syscall.LOCK_NB); err != nil {
		return err
	}
	defer syscall.Flock(int(lock.Fd()), syscall.LOCK_UN)
	snap, err := c.Inspect(src)
	if err != nil || snap.Version == 0 {
		return errors.New("no verified release")
	}
	use(snap)
	return nil
}
