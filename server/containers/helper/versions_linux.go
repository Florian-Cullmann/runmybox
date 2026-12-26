package main

import (
	"encoding/json"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"time"

	"github.com/Florian-Cullmann/runmybox/catalog"
	"github.com/Florian-Cullmann/runmybox/server/containers"
	"github.com/Florian-Cullmann/runmybox/server/store"
	"github.com/Florian-Cullmann/runmybox/server/store/journal"
	"golang.org/x/sys/unix"
)

const journalUID = 61001

type journalRuntime struct{ storeRuntime }

func journalSlot(slot int) string {
	return fmt.Sprintf("/srv/container-data/journal/slot-%d", slot)
}

// Only the helper can replace a directory. Only the active leaf is mounted.
// The service may atomically replace journal.json but cannot redirect reads.
func safeSlot(slot int) bool {
	fd, err := unix.Openat2(unix.AT_FDCWD, journalSlot(slot), &unix.OpenHow{
		Flags: unix.O_DIRECTORY | unix.O_CLOEXEC | unix.O_PATH, Resolve: unix.RESOLVE_NO_SYMLINKS | unix.RESOLVE_NO_XDEV})
	if err != nil {
		return false
	}
	defer unix.Close(fd)
	var st unix.Stat_t
	return unix.Fstat(fd, &st) == nil && st.Uid == uint32(os.Geteuid()) && st.Gid == journalUID && st.Mode == unix.S_IFDIR|0770
}

func (journalRuntime) Read(slot, schema int) (journal.Data, error) {
	dir := journalSlot(slot)
	if !safeSlot(slot) {
		return journal.Data{}, refused
	}
	entries, err := os.ReadDir(dir)
	if err != nil || len(entries) != 1 || entries[0].Name() != journal.Name {
		return journal.Data{}, refused
	}
	fd, err := unix.Openat2(unix.AT_FDCWD, filepath.Join(dir, journal.Name), &unix.OpenHow{
		Flags: unix.O_RDONLY | unix.O_NONBLOCK | unix.O_CLOEXEC, Resolve: unix.RESOLVE_NO_SYMLINKS | unix.RESOLVE_NO_XDEV})
	if err != nil {
		return journal.Data{}, err
	}
	f := os.NewFile(uintptr(fd), journal.Name)
	defer f.Close()
	var st unix.Stat_t
	if unix.Fstat(fd, &st) != nil || st.Mode != unix.S_IFREG|0660 || st.Nlink != 1 || st.Gid != journalUID || (st.Uid != journalUID && st.Uid != uint32(os.Geteuid())) {
		return journal.Data{}, refused
	}
	raw, err := io.ReadAll(io.LimitReader(f, journal.MaxSize+1))
	if err != nil || len(raw) > journal.MaxSize {
		return journal.Data{}, refused
	}
	return journal.Read(raw, schema)
}

func (journalRuntime) Stage(slot int, data journal.Data) error {
	dir := journalSlot(slot)
	if slot < 1 || os.Mkdir(dir, 0700) != nil || os.Chown(dir, -1, journalUID) != nil || os.Chmod(dir, 0770) != nil || !safeSlot(slot) {
		return refused
	}
	f, err := os.OpenFile(filepath.Join(dir, journal.Name), os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0600)
	if err != nil {
		return err
	}
	defer f.Close()
	if f.Chown(-1, journalUID) != nil || f.Chmod(0660) != nil {
		return refused
	}
	if _, err := f.Write(data.Encode(1)); err != nil {
		return err
	}
	return f.Sync()
}

func (d journalRuntime) Launch(i containers.Instance, slot int) error {
	if i.UID != journalUID || i.Mappings != (containers.Mappings{}) || !safeSlot(slot) || !d.Available(i.Definition.Services.App) {
		return refused
	}
	return d.start(i, journalSlot(slot))
}

func (journalRuntime) Probe(i containers.Instance, want string) bool {
	id, err := invoke("inspect", "--type", "container", "--format", "{{.Image}}", prefix+i.ID)
	if err != nil || string(id) != i.Definition.Services.App.Image+"\n" {
		return false
	}
	raw, err := diagnostic(2*time.Second, "exec", prefix+i.ID, "/sample", "probe")
	return err == nil && raw == want
}

func serveVersions() {
	const root = "/run/runmybox/versions"
	var src catalog.Source
	raw, err := os.ReadFile(root + "/source.json")
	if err != nil || json.Unmarshal(raw, &src) != nil || !src.Reviewed() {
		os.Exit(1)
	}
	s, err := store.NewVersions(src, root, journalRuntime{})
	if err != nil {
		os.Exit(1)
	}
	dec, enc := json.NewDecoder(os.Stdin), json.NewEncoder(os.Stdout)
	for {
		var req store.Request
		if dec.Decode(&req) != nil || enc.Encode(s.Handle(req)) != nil {
			return
		}
	}
}
