package main

import (
	"bytes"
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"io"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"syscall"

	"golang.org/x/sys/unix"
)

// Only durable policy belongs here. Sessions, setup codes, pending changes and
// open handles die with the process. The service owns this private local path.
const (
	accountFile    = "accounts"
	maxAccountFile = 16 << 20
)

type savedAccount struct {
	Name, Salt    string
	Verifier      []byte
	Active, Admin bool
	Home          string
	Layout        *desktopLayout `json:",omitempty"`
}

type accountState struct {
	Version, Revision int
	Users             []savedAccount
	Groups            []group
}

type accountStore struct {
	root    *os.Root
	lock    *os.File
	last    [sha256.Size]byte
	offline bool
}

var errAccountState = errors.New("account state unavailable")
var generatedID = regexp.MustCompile(`^[A-Z2-7]{26,128}$`)

func privateFile(info os.FileInfo, mode os.FileMode) bool {
	stat, ok := info.Sys().(*syscall.Stat_t)
	return ok && int(stat.Uid) == os.Geteuid() && info.Mode() == mode && (info.IsDir() || stat.Nlink == 1)
}

func (d *directory) close() {
	if d.data != nil {
		d.data.Close()
	}
	if d.store != nil {
		if d.store.lock != nil {
			d.store.lock.Close()
		}
		d.store.root.Close()
	}
}

// Initialization must acquire a new directory exclusively. A normal start
// never creates anything, even when the path or its contents are missing.
func openAccounts(path string, initialize bool) (*directory, error) {
	if initialize {
		if err := os.Mkdir(path, 0700); err != nil {
			return nil, err
		}
		if err := syncPath(filepath.Dir(path)); err != nil {
			return nil, err
		}
	}
	info, err := os.Lstat(path)
	if err != nil || !privateFile(info, os.ModeDir|0700) {
		return nil, errAccountState
	}
	root, err := os.OpenRoot(path)
	if err != nil {
		return nil, err
	}
	store := &accountStore{root: root}
	d := &directory{store: store, users: make(map[string]*account)}
	ok := false
	defer func() {
		if !ok {
			d.close()
		}
	}()
	store.lock, err = root.Open(".")
	if err != nil {
		return nil, err
	}
	opened, err := store.lock.Stat()
	if err != nil || !os.SameFile(info, opened) || unix.Flock(int(store.lock.Fd()), unix.LOCK_EX|unix.LOCK_NB) != nil {
		return nil, errAccountState
	}
	if initialize {
		if err := root.Mkdir("folders", 0700); err != nil {
			return nil, err
		}
	}
	info, err = root.Lstat("folders")
	if err != nil || !privateFile(info, os.ModeDir|0700) {
		return nil, errAccountState
	}
	d.data, err = root.OpenRoot("folders")
	if err != nil {
		return nil, err
	}
	if !initialize {
		if err := d.loadAccounts(); err != nil {
			return nil, err
		}
	}
	ok = true
	return d, nil
}

func syncPath(path string) error {
	f, err := os.Open(path)
	if err != nil {
		return err
	}
	defer f.Close()
	return f.Sync()
}

func (s *accountStore) read() ([]byte, error) {
	fd, err := unix.Openat(int(s.lock.Fd()), accountFile, unix.O_RDONLY|unix.O_NOFOLLOW|unix.O_CLOEXEC|unix.O_NONBLOCK, 0)
	if err != nil {
		return nil, err
	}
	f := os.NewFile(uintptr(fd), accountFile)
	defer f.Close()
	info, err := f.Stat()
	if err != nil || !privateFile(info, 0600) || info.Size() > maxAccountFile {
		return nil, errAccountState
	}
	raw, err := io.ReadAll(io.LimitReader(f, maxAccountFile+1))
	if err != nil || len(raw) > maxAccountFile {
		return nil, errAccountState
	}
	return raw, nil
}

func (d *directory) loadAccounts() error {
	raw, err := d.store.read()
	if err != nil {
		return err
	}
	// The digest detects damage, not malicious changes by the service owner.
	digest, data, ok := bytes.Cut(raw, []byte("\n"))
	sum := sha256.Sum256(data)
	if !ok || string(digest) != hex.EncodeToString(sum[:]) {
		return errAccountState
	}
	var state accountState
	decoder := json.NewDecoder(bytes.NewReader(data))
	decoder.DisallowUnknownFields()
	if decoder.Decode(&state) != nil || decoder.Decode(&struct{}{}) != io.EOF || state.Version != 1 || state.Revision < 1 {
		return errAccountState
	}
	seen := map[string]bool{}
	checkFolder := func(id string) bool {
		if !generatedID.MatchString(id) || seen[id] {
			return false
		}
		seen[id] = true
		fi, err := d.data.Lstat(id)
		return err == nil && privateFile(fi, os.ModeDir|0700)
	}
	admins := 0
	for _, u := range state.Users {
		if !userName.MatchString(u.Name) || d.users[u.Name] != nil || !generatedID.MatchString(u.Salt) ||
			len(u.Verifier) != sha256.Size || !checkFolder(u.Home) || (u.Admin && !u.Active) {
			return errAccountState
		}
		a := &account{name: u.Name, salt: u.Salt, verifier: u.Verifier, desktop: u.Active, admin: u.Admin,
			home: folder{ID: u.Home, Name: u.Name, Private: true}}
		if u.Layout != nil {
			if !u.Layout.valid() || u.Layout.Revision < 1 {
				return errAccountState
			}
			a.layout = *u.Layout
		}
		if a.admin {
			admins++
		}
		d.users[a.name] = a
	}
	if admins != 1 {
		return errAccountState
	}
	for i, g := range state.Groups {
		f := g.Folder
		if f.Private || !groupName.MatchString(f.Name) || strings.TrimSpace(f.Name) != f.Name || !checkFolder(f.ID) ||
			slices.ContainsFunc(state.Groups[:i], func(other group) bool { return strings.EqualFold(f.Name, other.Folder.Name) }) {
			return errAccountState
		}
		for j, name := range g.Members {
			if a := d.users[name]; a == nil || !a.desktop || (j > 0 && g.Members[j-1] >= name) {
				return errAccountState
			}
		}
	}
	d.groups, d.revision = state.Groups, state.Revision
	d.store.last = sha256.Sum256(raw)
	return nil
}

// Callers hold sessions.mu. Stop serving the entire policy on a storage
// failure, including when a rename succeeded but the final sync failed.
func (d *directory) failStorage() string {
	if !d.store.offline {
		d.store.offline = true
		if d.onFailure != nil {
			d.onFailure()
		}
	}
	return "ACCESS_UNAVAILABLE"
}

func (d *directory) persist() string {
	if d.store != nil && (d.store.offline || !d.store.unchanged() || d.saveAccounts() != nil) {
		return d.failStorage()
	}
	return ""
}

func (d *directory) unavailable() bool {
	return d.store != nil && d.store.offline
}

func (s *accountStore) unchanged() bool {
	if s.last == ([sha256.Size]byte{}) {
		_, err := s.root.Lstat(accountFile)
		return errors.Is(err, os.ErrNotExist)
	}
	current, err := s.read()
	return err == nil && sha256.Sum256(current) == s.last
}

func (d *directory) saveAccounts() error {
	s := d.store
	state := accountState{Version: 1, Revision: d.revision, Groups: d.groups}
	for _, a := range d.users {
		u := savedAccount{Name: a.name, Salt: a.salt, Verifier: a.verifier, Active: a.desktop, Admin: a.admin, Home: a.home.ID}
		if a.layout.Version != 0 {
			u.Layout = &a.layout
		}
		state.Users = append(state.Users, u)
	}
	data, err := json.Marshal(state)
	if err != nil || len(data)+sha256.Size*2+1 > maxAccountFile {
		return errAccountState
	}
	sum := sha256.Sum256(data)
	raw := append([]byte(hex.EncodeToString(sum[:])+"\n"), data...)
	temp := ".writing-" + rand.Text()
	f, err := s.root.OpenFile(temp, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0600)
	if err != nil {
		return err
	}
	defer s.root.Remove(temp)
	_, err = f.Write(raw)
	if err == nil {
		err = f.Sync()
	}
	closeErr := f.Close()
	if err != nil || closeErr != nil {
		return errAccountState
	}
	if err = s.root.Rename(temp, accountFile); err != nil {
		return err
	}
	if err = s.lock.Sync(); err != nil {
		return err
	}
	s.last = sha256.Sum256(raw)
	return nil
}
