package main

import (
	"crypto/rand"
	"fmt"
	"os"
	"os/user"
	"slices"
	"strconv"
	"syscall"

	"github.com/hanwen/go-fuse/v2/fuse"
	"golang.org/x/sys/unix"
)

// Samba authenticates each client and uses its guest UID. The mount only
// projects registered directories and files. No host paths, links, device
// nodes or arbitrary file operations are passed through.
type exportView struct {
	fuse.RawFileSystem
	*shareStore
	actors  map[uint32]string
	handles map[uint64]fileHandle
	next    uint64
}

type fileHandle struct {
	actor string
	epoch uint64
	node  uint64
}

func serveShares(app *service, smb bool, volume *os.File) error {
	s, err := newStore(app, volume)
	if err != nil {
		return err
	}
	app.fileRoutes = s.routes
	if !smb {
		return nil
	}
	if err := serveProjection(s, map[string]string{"robin": "robin", "morgan": "morgan", "inboxviewer": viewer}); err != nil {
		return err
	}
	fmt.Println("Viewer token:", s.viewerKey)
	return nil
}

func serveProjection(s *shareStore, actors map[string]string) error {
	return serveProjectionFD(s, actors, "/dev/fd/3")
}

func serveProjectionFD(s *shareStore, actors map[string]string, fd string) error {
	v := &exportView{RawFileSystem: fuse.NewDefaultRawFileSystem(), shareStore: s,
		actors: map[uint32]string{}, handles: map[uint64]fileHandle{}}
	for name, actor := range actors {
		u, err := user.Lookup(name)
		if err != nil {
			return err
		}
		uid, err := strconv.ParseUint(u.Uid, 10, 32)
		if err != nil || uid == 0 || v.actors[uint32(uid)] != "" {
			return fmt.Errorf("invalid identity mapping")
		}
		v.actors[uint32(uid)] = actor
	}
	server, err := fuse.NewServer(v, fd, &fuse.MountOptions{
		DisableReadDirPlus: true, DisableXAttrs: true, DisableSplice: true,
	})
	if err != nil {
		return err
	}
	go server.Serve()
	if err := server.WaitMount(); err != nil {
		return err
	}
	return nil
}

// Virtual file IDs survive renames and atomic replacement of the backing inode.
func (v *exportView) node(id uint64) (*share, *document) {
	for _, sh := range v.dirs {
		if id == sh.node {
			return sh, nil
		}
	}
	for _, d := range v.documents {
		if id == d.node {
			return d.parent, d
		}
	}
	return nil, nil
}

func (v *exportView) actor(h *fuse.InHeader) string { return v.actors[h.Uid] }

func (v *exportView) attr(h *fuse.InHeader, id uint64, out *fuse.Attr) fuse.Status {
	*out = fuse.Attr{Ino: id, Mode: syscall.S_IFDIR | 0777, Nlink: 2, Blksize: 4096}
	if id == 1 {
		out.Mode = syscall.S_IFDIR | 0711
		return fuse.OK
	}
	sh, d := v.node(id)
	if sh == nil {
		return fuse.ENOENT
	}
	// smbd resolves the configured share root before impersonating the caller.
	if d == nil && h.Uid == 0 {
		return fuse.OK
	}
	if !v.allowed(v.actor(h), sh, false) {
		return fuse.EACCES
	}
	if d != nil {
		f, st, err := v.open(d, unix.O_RDONLY)
		if err != nil {
			return fuse.ENOENT
		}
		f.Close()
		out.Mode = syscall.S_IFREG | 0666
		out.Nlink = 1
		out.Size = uint64(st.Size)
		out.Blocks = uint64(st.Blocks)
		out.Atime = uint64(st.Atim.Sec)
		out.Mtime = uint64(st.Mtim.Sec)
		out.Ctime = uint64(st.Ctim.Sec)
	}
	return fuse.OK
}

func (v *exportView) Lookup(_ <-chan struct{}, h *fuse.InHeader, name string, out *fuse.EntryOut) fuse.Status {
	v.app.sessions.mu.Lock()
	defer v.app.sessions.mu.Unlock()
	if h.NodeId == 1 {
		for _, sh := range v.shares {
			if sh.id == name {
				out.NodeId = sh.node
				break
			}
		}
	} else if sh, d := v.node(h.NodeId); sh != nil && d == nil && v.allowed(v.actor(h), sh, false) {
		if dir := sh.children[name]; dir != nil {
			out.NodeId = dir.node
		} else if child := sh.files[name]; child != nil {
			out.NodeId = child.node
		}
	}
	if out.NodeId == 0 {
		return fuse.ENOENT
	}
	return v.attr(h, out.NodeId, &out.Attr)
}

func (v *exportView) GetAttr(_ <-chan struct{}, in *fuse.GetAttrIn, out *fuse.AttrOut) fuse.Status {
	v.app.sessions.mu.Lock()
	defer v.app.sessions.mu.Unlock()
	return v.attr(&in.InHeader, in.NodeId, &out.Attr)
}

func (v *exportView) epoch(actor string) uint64 {
	if actor == viewer {
		return 0
	}
	return v.app.directory.users[actor].grantEpoch
}

func (v *exportView) remember(actor string, id uint64, out *fuse.OpenOut) {
	v.next++
	out.Fh = v.next
	v.handles[v.next] = fileHandle{actor, v.epoch(actor), id}
}

func (v *exportView) check(h *fuse.InHeader, fh uint64, write bool) (*share, *document, bool) {
	handle, ok := v.handles[fh]
	sh, d := v.node(h.NodeId)
	actor := v.actor(h)
	return sh, d, ok && handle.node == h.NodeId && actor == handle.actor && v.allowed(actor, sh, write) && handle.epoch == v.epoch(actor)
}

func (v *exportView) OpenDir(_ <-chan struct{}, in *fuse.OpenIn, out *fuse.OpenOut) fuse.Status {
	v.app.sessions.mu.Lock()
	defer v.app.sessions.mu.Unlock()
	sh, d := v.node(in.NodeId)
	actor := v.actor(&in.InHeader)
	if d != nil || !v.allowed(actor, sh, false) {
		return fuse.EACCES
	}
	v.remember(actor, in.NodeId, out)
	return fuse.OK
}

func (v *exportView) ReadDir(_ <-chan struct{}, in *fuse.ReadIn, out *fuse.DirEntryList) fuse.Status {
	v.app.sessions.mu.Lock()
	defer v.app.sessions.mu.Unlock()
	sh, d, ok := v.check(&in.InHeader, in.Fh, false)
	if !ok || d != nil {
		return fuse.EACCES
	}
	names := []string{".", ".."}
	for name, child := range sh.children {
		if _, err := v.directoryInfo(child); err == nil {
			names = append(names, name)
		}
	}
	for name, file := range sh.files {
		if _, err := v.info(file); err == nil {
			names = append(names, name)
		}
	}
	slices.Sort(names[2:])
	for i, name := range names {
		if uint64(i) < in.Offset {
			continue
		}
		entry := fuse.DirEntry{Name: name, Mode: syscall.S_IFDIR, Ino: in.NodeId}
		if dir := sh.children[name]; dir != nil {
			entry.Ino = dir.node
		} else if file := sh.files[name]; file != nil {
			entry.Mode = syscall.S_IFREG
			entry.Ino = file.node
		}
		if !out.AddDirEntry(entry) {
			break
		}
	}
	return fuse.OK
}

func (v *exportView) Create(_ <-chan struct{}, in *fuse.CreateIn, name string, out *fuse.CreateOut) fuse.Status {
	v.app.sessions.mu.Lock()
	defer v.app.sessions.mu.Unlock()
	sh, d := v.node(in.NodeId)
	actor := v.actor(&in.InHeader)
	if d != nil || !v.allowed(actor, sh, true) {
		return fuse.EACCES
	}
	file, err := v.create(sh, name, nil)
	if err != nil {
		return fuse.ToStatus(err)
	}
	out.NodeId = file.node
	if status := v.attr(&in.InHeader, out.NodeId, &out.Attr); status != fuse.OK {
		return status
	}
	v.remember(actor, out.NodeId, &out.OpenOut)
	file.writer = out.Fh
	out.OpenFlags = fuse.FOPEN_DIRECT_IO
	return fuse.OK
}

func (v *exportView) Open(_ <-chan struct{}, in *fuse.OpenIn, out *fuse.OpenOut) fuse.Status {
	v.app.sessions.mu.Lock()
	defer v.app.sessions.mu.Unlock()
	sh, d := v.node(in.NodeId)
	actor := v.actor(&in.InHeader)
	if d == nil || !v.allowed(actor, sh, false) || in.Flags&(unix.O_ACCMODE|unix.O_TRUNC) != 0 {
		return fuse.EACCES
	}
	if d.writer != 0 {
		return fuse.Status(syscall.EBUSY)
	}
	v.remember(actor, in.NodeId, out)
	out.OpenFlags = fuse.FOPEN_DIRECT_IO
	return fuse.OK
}

func (v *exportView) Read(_ <-chan struct{}, in *fuse.ReadIn, buf []byte) (fuse.ReadResult, fuse.Status) {
	v.app.sessions.mu.Lock()
	defer v.app.sessions.mu.Unlock()
	_, d, ok := v.check(&in.InHeader, in.Fh, false)
	if !ok || d == nil {
		return nil, fuse.EACCES
	}
	n, err := v.read(d, buf, int64(in.Offset))
	if err != nil {
		return nil, fuse.EIO
	}
	return fuse.ReadResultData(buf[:n]), fuse.OK
}

func (v *exportView) Write(_ <-chan struct{}, in *fuse.WriteIn, data []byte) (uint32, fuse.Status) {
	v.app.sessions.mu.Lock()
	defer v.app.sessions.mu.Unlock()
	_, d, ok := v.check(&in.InHeader, in.Fh, true)
	if !ok || d == nil || d.writer != in.Fh {
		return 0, fuse.EACCES
	}
	limit := uint64(v.fileLimit())
	if in.Offset > limit || uint64(len(data)) > limit-in.Offset {
		return 0, fuse.Status(syscall.EFBIG)
	}
	f, _, err := v.open(d, unix.O_WRONLY)
	if err != nil {
		return 0, fuse.EACCES
	}
	defer f.Close()
	n, err := f.WriteAt(data, int64(in.Offset))
	if err == nil && v.lan != nil {
		err = f.Sync()
	}
	return uint32(n), fuse.ToStatus(err)
}

func (v *exportView) Release(_ <-chan struct{}, in *fuse.ReleaseIn) {
	v.app.sessions.mu.Lock()
	defer v.app.sessions.mu.Unlock()
	_, d := v.node(in.NodeId)
	if d != nil && d.writer == in.Fh {
		d.writer = 0
		d.revision = rand.Text()
		d.parent.changed()
	}
	delete(v.handles, in.Fh)
}

func (v *exportView) ReleaseDir(in *fuse.ReleaseIn) { v.Release(nil, in) }

func (v *exportView) Rename(_ <-chan struct{}, in *fuse.RenameIn, oldName, newName string) fuse.Status {
	v.app.sessions.mu.Lock()
	defer v.app.sessions.mu.Unlock()
	sh, d := v.node(in.NodeId)
	if d != nil || in.Newdir != in.NodeId || in.Flags & ^uint32(unix.RENAME_NOREPLACE) != 0 || !v.allowed(v.actor(&in.InHeader), sh, true) {
		return fuse.EACCES
	}
	source := sh.files[oldName]
	if source == nil {
		return fuse.ENOENT
	}
	return fuse.ToStatus(v.rename(sh, source, newName))
}

func (v *exportView) StatFs(_ <-chan struct{}, in *fuse.InHeader, out *fuse.StatfsOut) fuse.Status {
	v.app.sessions.mu.Lock()
	defer v.app.sessions.mu.Unlock()
	sh, _ := v.node(in.NodeId)
	var st syscall.Statfs_t
	if syscall.Fstatfs(int(v.volumeFor(sh).Fd()), &st) != nil {
		return fuse.EIO
	}
	out.FromStatfsT(&st)
	return fuse.OK
}
