package vm

import (
	"errors"
	"os"
	"path/filepath"
	"testing"

	"golang.org/x/sys/unix"
)

func TestRejectSubstituteNodes(t *testing.T) {
	root := t.TempDir()
	file := filepath.Join(root, "regular")
	if err := os.WriteFile(file, []byte("fixture"), 0600); err != nil {
		t.Fatal(err)
	}
	link := filepath.Join(root, "link")
	if err := os.Symlink(file, link); err != nil {
		t.Fatal(err)
	}
	fifo := filepath.Join(root, "fifo")
	if err := unix.Mkfifo(fifo, 0600); err != nil {
		t.Fatal(err)
	}
	for path, want := range map[string]error{
		file: errWrongDevice, root: errWrongDevice, fifo: errWrongDevice,
		link: unix.ELOOP, filepath.Join(root, "absent"): unix.ENOENT,
	} {
		if dev, err := openKVM(path); dev != nil || !errors.Is(err, want) {
			t.Errorf("%s returned %v, %v, want %v", filepath.Base(path), dev, err, want)
		}
	}
}
