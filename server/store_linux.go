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

	"golang.org/x/sys/unix"
)

// The private backing tree has exactly one writer. Both front ends hold
// sessions.mu from the grant check through the disk operation. No client
// receives a backing path or a file descriptor.
const (
	viewer     = "@inbox-viewer"
	maxFile    = 1 << 20
	maxEntries = 128
)

type shareStore struct {
	app       *service
	root      *os.File
	viewerKey string
	shares    []*share
}

type share struct {
	id, dir, owner string
	group          string
	files          map[string]*document
}

type document struct {
	parent         *share
	name, revision string
	inode          uint64
	writer         uint64
}

type fileInfo struct {
	Name     string `json:"name"`
	Revision string `json:"revision"`
	Size     int64  `json:"size"`
}

func newStore(app *service) (*shareStore, error) {
	d := app.directory
	group := d.groups[0].Folder.ID
	transfers := rand.Text()
	if err := d.data.Mkdir(transfers, 0700); err != nil {
		return nil, err
	}
	root, err := d.data.Open(".")
	if err != nil {
		return nil, err
	}
	s := &shareStore{app: app, root: root, viewerKey: rand.Text(), shares: []*share{
		{id: "robin", dir: d.users["robin"].home.ID, owner: "robin"},
		{id: "morgan", dir: d.users["morgan"].home.ID, owner: "morgan"},
		{id: "inbox", dir: group, group: group},
		{id: "transfers", dir: transfers, group: group},
	}}
	for _, sh := range s.shares {
		sh.files = make(map[string]*document)
		if sh.dir != transfers {
			doc := &document{parent: sh, name: noteName, revision: rand.Text()}
			f, stat, err := s.open(doc, unix.O_RDONLY)
			if err != nil {
				root.Close()
				return nil, err
			}
			f.Close()
			doc.inode = stat.Ino
			sh.files[noteName] = doc
		}
	}
	d.readSharedNote = s.readNote
	return s, nil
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
	if sh == nil {
		return false
	}
	if actor == viewer {
		return !write && sh.id == "inbox"
	}
	d := s.app.directory
	u := d.users[actor]
	if u == nil || !u.desktop || (actor != "robin" && actor != "morgan") {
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

// Only single, portable components are accepted by this flat review. No
// client-controlled lookup ever discovers unregistered objects on disk.
var component = regexp.MustCompile(`^[a-zA-Z0-9_][a-zA-Z0-9_. -]{0,119}$`)

func validName(name string) bool {
	return component.MatchString(name) && !strings.HasSuffix(name, ".") && !strings.HasSuffix(name, " ")
}

const resolve = unix.RESOLVE_BENEATH | unix.RESOLVE_NO_SYMLINKS | unix.RESOLVE_NO_XDEV

func (s *shareStore) open(d *document, flags int) (*os.File, *unix.Stat_t, error) {
	how := unix.OpenHow{Flags: uint64(flags | unix.O_CLOEXEC | unix.O_NONBLOCK | unix.O_NOFOLLOW), Resolve: resolve}
	if flags&unix.O_CREAT != 0 {
		how.Mode = 0600
	}
	fd, err := unix.Openat2(int(s.root.Fd()), d.parent.dir+"/"+d.name, &how)
	if err != nil {
		return nil, nil, err
	}
	var st unix.Stat_t
	if err = unix.Fstat(fd, &st); err != nil || st.Mode&unix.S_IFMT != unix.S_IFREG || st.Nlink != 1 || (d.inode != 0 && d.inode != st.Ino) || st.Size > maxFile {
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
	return fileInfo{d.name, d.revision, st.Size}, nil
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
	if !validName(name) || len(data) > maxFile {
		return nil, syscall.EINVAL
	}
	if existing := sh.files[name]; existing != nil {
		if _, err := s.info(existing); err != nil {
			return nil, syscall.ENOENT
		}
		return nil, syscall.EEXIST
	}
	if len(sh.files) >= maxEntries {
		return nil, syscall.ENOSPC
	}
	d := &document{parent: sh, name: name, revision: rand.Text()}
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
	sh.files[name] = d
	return d, nil
}

func (s *shareStore) rename(sh *share, d *document, name string) error {
	if !validName(name) {
		return syscall.EINVAL
	}
	if d.name == noteName {
		return syscall.EACCES
	}
	if d.writer != 0 {
		return syscall.EBUSY
	}
	if _, err := s.info(d); err != nil {
		return err
	}
	fd, err := unix.Openat2(int(s.root.Fd()), sh.dir, &unix.OpenHow{
		Flags: unix.O_DIRECTORY | unix.O_RDONLY | unix.O_CLOEXEC, Resolve: resolve})
	if err != nil {
		return err
	}
	defer unix.Close(fd)
	if err = unix.Renameat2(fd, d.name, fd, name, unix.RENAME_NOREPLACE); err != nil {
		return err
	}
	delete(sh.files, d.name)
	d.name = name
	d.revision = rand.Text()
	sh.files[name] = d
	return nil
}
