package main

import (
	"crypto/rand"
	"errors"
	"io"
	"os"
	"regexp"
	"slices"
	"strings"
	"syscall"
	"time"

	"golang.org/x/sys/unix"
)

// The private backing tree has exactly one writer. Both front ends hold
// sessions.mu from the grant check through the disk operation. No client
// receives a backing path or a file descriptor.
const (
	viewer         = "@inbox-viewer"
	maxFile        = 1 << 20
	maxEntries     = 128
	maxDirectories = 512
)

type shareStore struct {
	app       *service
	lan       *lanRegistration
	root      *os.File
	viewerKey string
	shares    []*share
	dirs      []*share
	documents map[string]*document
	nextFile  uint64
	drafts    map[editorKey][]editorDraft
	shared    map[string]sharedDraft
	uploads   map[string]*uploadBatch
	links     linkPolicy
}

// A subdirectory inherits its root share's policy. Only the server creates
// directories in this review. Their opaque IDs never become disk paths.
type share struct {
	node           uint64
	parent         *share
	children       map[string]*share
	name           string
	inode          uint64
	id, dir, owner string
	revision       string
	moves          uint64 // Also changes on undo, even if the original path returns.
	group          string
	volume         *os.File // Set on a share root with its own backing mount.
	files          map[string]*document
}

type document struct {
	parent             *share
	id, name, revision string
	inode, node        uint64
	writer             uint64
	protected          bool // Only the original notes are fixed, regardless of other files’ names.
}

type fileInfo struct {
	ID        string    `json:"id"`
	Directory bool      `json:"directory,omitempty"`
	CanRename bool      `json:"canRename"`
	Modified  time.Time `json:"modified"`
	Name      string    `json:"name"`
	Revision  string    `json:"revision"`
	Size      int64     `json:"size"`
}

func newStore(app *service, transferVolume *os.File) (*shareStore, error) {
	d := app.directory
	group := d.groups[0].Folder.ID
	transfers := rand.Text()
	root, err := d.data.Open(".")
	if err != nil {
		return nil, err
	}
	volume := root
	if transferVolume != nil {
		separate, err := crossesMount(root, transferVolume)
		if err != nil {
			root.Close()
			return nil, err
		}
		if !separate {
			root.Close()
			return nil, syscall.EINVAL
		}
		volume = transferVolume
	}
	if err := unix.Mkdirat(int(volume.Fd()), transfers, 0700); err != nil {
		root.Close()
		return nil, err
	}
	s := &shareStore{app: app, root: root, viewerKey: rand.Text(), documents: make(map[string]*document),
		drafts: make(map[editorKey][]editorDraft), shared: make(map[string]sharedDraft),
		uploads: make(map[string]*uploadBatch), shares: []*share{
			{id: "robin", dir: d.users["robin"].home.ID, owner: "robin"},
			{id: "morgan", dir: d.users["morgan"].home.ID, owner: "morgan"},
			{id: "inbox", dir: group, group: group},
			{id: "transfers", dir: transfers, group: group, volume: transferVolume},
		}}
	for _, sh := range s.shares {
		if err := s.register(sh); err != nil {
			root.Close()
			return nil, err
		}
		if sh.dir != transfers {
			doc := &document{parent: sh, id: rand.Text(), name: noteName, revision: rand.Text(), protected: true}
			f, stat, err := s.open(doc, unix.O_RDONLY)
			if err != nil {
				root.Close()
				return nil, err
			}
			f.Close()
			doc.inode = stat.Ino
			s.registerDocument(doc)
		}
	}
	for _, sh := range s.shares {
		if sh.owner == "" {
			continue
		}
		docs, err := s.subdir(sh, "Documents")
		if err == nil {
			_, err = s.subdir(docs, "Empty")
		}
		if err == nil {
			_, err = s.create(docs, "Field log.txt", []byte("The trail is clear.\n"))
		}
		if err != nil {
			root.Close()
			return nil, err
		}
	}
	d.readSharedNote = s.readNote
	return s, nil
}

func (s *shareStore) register(sh *share) error {
	stat, err := s.directoryStat(sh)
	if err != nil {
		return err
	}
	s.registerDirectory(sh, stat.Ino)
	return nil
}

func (s *shareStore) registerDirectory(sh *share, inode uint64) {
	sh.inode = inode
	sh.node = uint64(len(s.dirs) + 2)
	sh.revision = rand.Text()
	sh.files = make(map[string]*document)
	sh.children = make(map[string]*share)
	s.dirs = append(s.dirs, sh)
	if sh.parent != nil {
		sh.parent.children[sh.name] = sh
		sh.parent.changed()
	}
}

func (sh *share) changed() {
	for ; sh != nil; sh = sh.parent {
		sh.revision = rand.Text()
	}
}

func (s *shareStore) subdir(parent *share, name string) (*share, error) {
	sh := &share{parent: parent, name: name, dir: parent.dir + "/" + name, id: rand.Text()}
	dir, err := s.openDirectory(parent)
	if err != nil {
		return nil, err
	}
	defer dir.Close()
	if err := unix.Mkdirat(int(dir.Fd()), name, 0700); err != nil {
		return nil, err
	}
	if err := s.register(sh); err != nil {
		return nil, err
	}
	return sh, nil
}

func (s *shareStore) findDirectory(shareID, folderID string) *share {
	if folderID == "" {
		for _, sh := range s.shares {
			if sh.id == shareID {
				return sh
			}
		}
		return nil
	}
	for _, dir := range s.dirs {
		if dir.id != folderID || dir.parent == nil {
			continue
		}
		root := dir.parent
		for root.parent != nil {
			root = root.parent
		}
		if root.id == shareID {
			return dir
		}
		break
	}
	return nil
}

func (s *shareStore) volumeFor(sh *share) *os.File {
	for sh != nil && sh.parent != nil {
		sh = sh.parent
	}
	if sh != nil && sh.volume != nil {
		return sh.volume
	}
	return s.root
}

func (s *shareStore) openDirectory(sh *share) (*os.File, error) {
	fd, err := unix.Openat2(int(s.volumeFor(sh).Fd()), sh.dir, &unix.OpenHow{
		Flags: unix.O_DIRECTORY | unix.O_RDONLY | unix.O_CLOEXEC, Resolve: resolve})
	if err != nil {
		return nil, err
	}
	var stat unix.Stat_t
	if err := unix.Fstat(fd, &stat); err != nil || sh.inode != stat.Ino {
		unix.Close(fd)
		return nil, syscall.ENOENT
	}
	return os.NewFile(uintptr(fd), "share directory"), nil
}

func (s *shareStore) directoryStat(sh *share) (unix.Stat_t, error) {
	var stat unix.Stat_t
	fd, err := unix.Openat2(int(s.volumeFor(sh).Fd()), sh.dir, &unix.OpenHow{
		Flags: unix.O_DIRECTORY | unix.O_PATH | unix.O_CLOEXEC, Resolve: resolve})
	if err != nil {
		return stat, err
	}
	defer unix.Close(fd)
	if err = unix.Fstat(fd, &stat); err != nil || sh.inode != 0 && sh.inode != stat.Ino {
		return stat, syscall.ENOENT
	}
	return stat, nil
}

func modified(st unix.Stat_t) time.Time { return time.Unix(st.Mtim.Sec, st.Mtim.Nsec).UTC() }

func (s *shareStore) directoryInfo(sh *share) (fileInfo, error) {
	stat, err := s.directoryStat(sh)
	if err != nil {
		return fileInfo{}, err
	}
	return fileInfo{ID: sh.id, Name: sh.name, Directory: true, Revision: sh.revision, Modified: modified(stat)}, nil
}

// Settings also reads the shared notes. Keep the same link, mount and
// identity checks even when the caller uses that original endpoint.
func (s *shareStore) readNote(dir string) (string, error) {
	doc := &document{parent: &share{dir: dir}, name: noteName}
	for _, sh := range s.shares {
		if sh.dir == dir && sh.files[noteName] != nil {
			doc = sh.files[noteName]
			break
		}
	}
	f, _, err := s.open(doc, unix.O_RDONLY)
	if err != nil {
		return "", errHidden
	}
	defer f.Close()
	data, err := io.ReadAll(io.LimitReader(f, maxFile))
	return string(data), err
}

func (s *shareStore) allowed(actor string, sh *share, write bool) bool {
	if sh == nil || s.app.directory.unavailable() || (s.lan != nil && !s.lan.mounted()) {
		return false
	}
	for {
		if _, err := s.directoryStat(sh); err != nil {
			return false
		}
		if sh.parent == nil {
			break
		}
		sh = sh.parent
	}
	if actor == viewer {
		return s.lan == nil && !write && sh.id == "inbox"
	}
	d := s.app.directory
	u := d.users[actor]
	if u == nil || !u.desktop || !s.registeredUser(actor) {
		return false
	}
	if sh.owner != "" {
		return sh.owner == actor
	}
	for _, g := range d.groups {
		if g.Folder.ID == sh.group {
			return slices.Contains(g.Members, actor)
		}
	}
	return false
}

// Only single, portable components are accepted within a directory. No
// client-controlled lookup ever discovers unregistered objects on disk.
var component = regexp.MustCompile(`^[a-zA-Z0-9_][a-zA-Z0-9_. -]{0,119}$`)

func validName(name string) bool {
	return component.MatchString(name) && !strings.HasSuffix(name, ".") && !strings.HasSuffix(name, " ")
}

const resolve = unix.RESOLVE_BENEATH | unix.RESOLVE_NO_SYMLINKS | unix.RESOLVE_NO_XDEV

// Kernel mount IDs distinguish bind mounts even when they share a device.
func directoryMount(dir *os.File) (uint64, error) {
	return directoryMountAt(int(dir.Fd()), "", unix.AT_EMPTY_PATH)
}

func directoryMountAt(fd int, path string, flags int) (uint64, error) {
	const fields = unix.STATX_TYPE | unix.STATX_MNT_ID
	var stat unix.Statx_t
	if err := unix.Statx(fd, path, flags, fields, &stat); err != nil {
		return 0, err
	}
	if stat.Mask&fields != fields {
		return 0, syscall.EOPNOTSUPP
	}
	if stat.Mode&unix.S_IFMT != unix.S_IFDIR {
		return 0, syscall.ENOTDIR
	}
	return stat.Mnt_id, nil
}

func crossesMount(source, target *os.File) (bool, error) {
	from, err := directoryMount(source)
	if err != nil {
		return false, err
	}
	to, err := directoryMount(target)
	return from != to, err
}

func (s *shareStore) open(d *document, flags int) (*os.File, *unix.Stat_t, error) {
	how := unix.OpenHow{Flags: uint64(flags | unix.O_CLOEXEC | unix.O_NONBLOCK | unix.O_NOFOLLOW), Resolve: resolve}
	if flags&unix.O_CREAT != 0 {
		how.Mode = 0600
	}
	fd, err := unix.Openat2(int(s.volumeFor(d.parent).Fd()), d.parent.dir+"/"+d.name, &how)
	if err != nil {
		return nil, nil, err
	}
	var st unix.Stat_t
	if err = unix.Fstat(fd, &st); err != nil || st.Mode&unix.S_IFMT != unix.S_IFREG || st.Nlink != 1 || (d.inode != 0 && d.inode != st.Ino) || st.Size > s.fileLimit() {
		unix.Close(fd)
		return nil, nil, syscall.EACCES
	}
	return os.NewFile(uintptr(fd), "document"), &st, nil
}

func (s *shareStore) info(d *document) (fileInfo, error) {
	f, st, err := s.open(d, unix.O_RDONLY)
	if err != nil {
		return fileInfo{}, err
	}
	f.Close()
	return fileInfo{ID: d.id, Name: d.name, Revision: d.revision, Size: st.Size, Modified: modified(*st), CanRename: !d.protected}, nil
}

func (s *shareStore) read(d *document, buf []byte, off int64) (int, error) {
	f, _, err := s.open(d, unix.O_RDONLY)
	if err != nil {
		return 0, err
	}
	defer f.Close()
	n, err := f.ReadAt(buf, off)
	if errors.Is(err, io.EOF) {
		err = nil
	}
	return n, err
}

func (s *shareStore) create(sh *share, name string, data []byte) (*document, error) {
	if !validName(name) || int64(len(data)) > s.fileLimit() {
		return nil, syscall.EINVAL
	}
	if existing := sh.files[name]; existing != nil {
		if _, err := s.info(existing); err != nil {
			return nil, syscall.ENOENT
		}
		return nil, syscall.EEXIST
	}
	if len(sh.files)+len(sh.children) >= maxEntries {
		return nil, syscall.ENOSPC
	}
	// Persist the directory entry even for an empty SMB create. The writer
	// gets its handle only after the name and initial inode have been synced.
	if s.lan != nil {
		return s.createLANFile(sh, name, data)
	}
	d := &document{parent: sh, id: rand.Text(), name: name, revision: rand.Text()}
	f, stat, err := s.open(d, unix.O_RDWR|unix.O_CREAT|unix.O_EXCL)
	if err != nil {
		return nil, err
	}
	_, err = f.Write(data)
	closeErr := f.Close()
	if err != nil {
		return nil, err
	}
	if closeErr != nil {
		return nil, closeErr
	}
	d.inode = stat.Ino
	s.registerDocument(d)
	return d, nil
}

func (s *shareStore) registerDocument(d *document) {
	// Keep document IDs in a separate range from the growing directory tree.
	// A deleted file may still have an SMB handle. Never recycle its node.
	d.node = 1<<32 + s.nextFile
	s.nextFile++
	d.parent.files[d.name] = d
	s.documents[d.id] = d
	d.parent.changed()
}

func (s *shareStore) rename(sh *share, d *document, name string) error {
	if !validName(name) {
		return syscall.EINVAL
	}
	if d.protected {
		return syscall.EACCES
	}
	if d.writer != 0 {
		return syscall.EBUSY
	}
	if _, err := s.info(d); err != nil {
		return err
	}
	dir, err := s.openDirectory(sh)
	if err != nil {
		return err
	}
	defer dir.Close()
	fd := int(dir.Fd())
	if err = unix.Renameat2(fd, d.name, fd, name, unix.RENAME_NOREPLACE); err != nil {
		return err
	}
	delete(sh.files, d.name)
	d.name = name
	d.revision = rand.Text()
	sh.files[name] = d
	sh.changed()
	return s.syncPublishedDirs(dir)
}
