package main

import (
	"context"
	"crypto/rand"
	"crypto/tls"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"net"
	"net/http"
	"os"
	"slices"
	"syscall"
	"time"

	"golang.org/x/sys/unix"
)

// These are the only endpoints of the isolated, opt-in Debian trial. Neither
// mount locations nor account mappings are selected by a network client.
const (
	primaryPath   = "/srv/rmb-a"
	secondaryPath = "/srv/rmb-b"
	lanAddress    = "192.0.2.1:8443"
	lanMaxFile    = 8 << 20
)

type lanRegistration struct {
	Primary, Secondary, Group string
	Users                     []string
	mounts                    [2]uint64
}

func (s *shareStore) fileLimit() int64 {
	if s.lan != nil {
		return lanMaxFile
	}
	return maxFile
}

func (s *shareStore) registeredUser(actor string) bool {
	if s.lan != nil {
		return slices.Contains(s.lan.Users, actor)
	}
	return actor == "robin" || actor == "morgan"
}

func mountAt(path string) (uint64, error) {
	return directoryMountAt(unix.AT_FDCWD, path, unix.AT_SYMLINK_NOFOLLOW)
}

func (r *lanRegistration) mounted() bool {
	for i, path := range []string{primaryPath, secondaryPath} {
		if id, err := mountAt(path); err != nil || id != r.mounts[i] {
			return false
		}
	}
	return true
}

// The launcher verifies filesystem UUIDs and the loop bindings first. Pin
// both kernel mount IDs as well. A directory left under a missing mount,
// swapped disk or remount must never receive a new folder or scratch file.
func (r *lanRegistration) pin() error {
	parent, err := mountAt("/srv")
	if err != nil {
		return err
	}
	if r.Primary == "" || r.Secondary == "" || r.Primary == r.Secondary {
		return syscall.EINVAL
	}
	for i, path := range []string{primaryPath, secondaryPath} {
		id, err := mountAt(path)
		if err != nil || id == parent {
			return syscall.ENODEV
		}
		raw, err := os.ReadFile(path + "/volume.id")
		if err != nil || string(raw) != [2]string{r.Primary, r.Secondary}[i] {
			return syscall.ENODEV
		}
		r.mounts[i] = id
	}
	if r.mounts[0] == r.mounts[1] {
		return syscall.ENODEV
	}
	return nil
}

// A file sync does not cover its new name. After rename the file may already
// be visible. Never delete or replay it on a directory sync error. Fail the
// request and stop serving the persistent store until it can be re-indexed.
func (s *shareStore) syncPublishedDirs(dirs ...*os.File) error {
	if s.lan == nil {
		return nil
	}
	for _, dir := range dirs {
		if err := dir.Sync(); err != nil {
			if d := s.app.directory; d.store != nil {
				d.failStorage()
			}
			return syscall.EIO
		}
	}
	return nil
}

func (s *shareStore) createLANFile(sh *share, name string, data []byte) (*document, error) {
	scratch, err := openTransferScratch(s.volumeFor(sh))
	if err != nil {
		return nil, err
	}
	defer scratch.close()
	fd, err := unix.Openat(int(scratch.dir.Fd()), "file", unix.O_RDWR|unix.O_CREAT|unix.O_EXCL|unix.O_CLOEXEC, 0600)
	if err != nil {
		return nil, err
	}
	out := os.NewFile(uintptr(fd), "staged file")
	defer out.Close()
	if _, err = out.Write(data); err != nil {
		return nil, err
	}
	if err = out.Sync(); err != nil {
		return nil, err
	}
	var stat unix.Stat_t
	if err = unix.Fstat(fd, &stat); err != nil {
		return nil, err
	}
	// A direct SMB or File Manager create uses the exact requested name.
	// Batch uploads separately check for case-insensitive conflicts.
	dir, err := s.openDirectory(sh)
	if err != nil {
		return nil, err
	}
	defer dir.Close()
	if err = s.commitNewFile(sh, dir, scratch, "file", name, stat.Ino); err != nil {
		return nil, err
	}
	return sh.files[name], nil
}

// Re-index only the registered roots on the private, service-owned volumes.
// Never reuse handles, undo receipts, drafts or revisions across boots.
func (s *shareStore) indexLAN(sh *share, depth int) error {
	if depth > maxTreeDepth || len(s.dirs) >= maxDirectories {
		return syscall.EFBIG
	}
	if err := s.register(sh); err != nil {
		return err
	}
	dir, err := s.openDirectory(sh)
	if err != nil {
		return err
	}
	defer dir.Close()
	entries, err := dir.ReadDir(maxEntries + 1)
	if (err != nil && !errors.Is(err, io.EOF)) || len(entries) > maxEntries {
		return syscall.EIO
	}
	for _, entry := range entries {
		name := entry.Name()
		if !validName(name) {
			return syscall.EINVAL
		}
		if entry.IsDir() {
			child := &share{parent: sh, name: name, dir: sh.dir + "/" + name, id: rand.Text()}
			if err := s.indexLAN(child, depth+1); err != nil {
				return err
			}
			continue
		}
		if !entry.Type().IsRegular() {
			return syscall.EINVAL
		}
		doc := &document{parent: sh, id: rand.Text(), name: name, revision: rand.Text(),
			protected: depth == 0 && sh.volume == nil && name == noteName}
		file, st, err := s.open(doc, unix.O_RDONLY)
		if err != nil {
			return err
		}
		file.Close()
		doc.inode = st.Ino
		s.registerDocument(doc)
	}
	if depth == 0 && sh.volume == nil && sh.files[noteName] == nil {
		return syscall.ENOENT
	}
	return nil
}

func persistentShares(app *service, r *lanRegistration, root, secondary *os.File) (*shareStore, error) {
	d := app.directory
	if len(r.Users) != 2 || r.Users[0] == r.Users[1] || !slices.ContainsFunc(d.groups, func(g group) bool {
		return g.Folder.ID == r.Group
	}) {
		return nil, syscall.EINVAL
	}
	s := &shareStore{app: app, root: root, lan: r, documents: make(map[string]*document),
		drafts: make(map[editorKey][]editorDraft), shared: make(map[string]sharedDraft), uploads: make(map[string]*uploadBatch)}
	for _, name := range r.Users {
		u := d.users[name]
		if u == nil || name == "inbox" || name == "transfers" {
			return nil, syscall.EINVAL
		}
		s.shares = append(s.shares, &share{id: name, dir: u.home.ID, owner: name})
	}
	s.shares = append(s.shares, &share{id: "inbox", dir: r.Group, group: r.Group},
		&share{id: "transfers", dir: "transfers", group: r.Group, volume: secondary})
	for _, sh := range s.shares {
		if err := s.indexLAN(sh, 0); err != nil {
			return nil, err
		}
	}
	d.readSharedNote = s.readNote
	app.fileRoutes = s.routes
	return s, nil
}

func runLAN(site fs.FS) error {
	host, err := os.Hostname()
	if err != nil || host != "lima-review" {
		return syscall.EACCES
	}
	interfaces, err := net.Interfaces()
	if err != nil {
		return err
	}
	for _, dev := range interfaces {
		if dev.Flags&net.FlagUp != 0 && dev.Name != "lo" && dev.Name != "rmb0" {
			return syscall.EACCES
		}
	}
	var r lanRegistration
	data, err := os.ReadFile("/etc/runmybox-lan.json")
	if err != nil || json.Unmarshal(data, &r) != nil || r.pin() != nil {
		fmt.Println("Registered drives unavailable. No shares opened.")
		return syscall.ENODEV
	}
	app, err := accountService(site, primaryPath+"/private/accounts", false)
	if err != nil {
		return err
	}
	defer app.directory.close()
	root, err := app.directory.data.Open(".")
	if err != nil {
		return err
	}
	defer root.Close()
	extra, err := os.Open(secondaryPath + "/private")
	if err != nil {
		return err
	}
	defer extra.Close()
	for i, dir := range []*os.File{root, extra} {
		if id, err := directoryMount(dir); err != nil || id != r.mounts[i] {
			return syscall.ENODEV
		}
	}
	store, err := persistentShares(app, &r, root, extra)
	if err != nil {
		return err
	}
	failed := make(chan struct{}, 1)
	app.directory.onFailure = func() { failed <- struct{}{} }
	actors := map[string]string{}
	for _, name := range r.Users {
		actors[name] = name
	}
	if err := serveProjection(store, actors); err != nil {
		return err
	}
	return serveLAN(app, store, failed)
}

// Bind the private test interface and the VM-local Safari tunnel separately.
// Each listener requires its own Host and Origin, sharing one policy lock.
func serveLAN(app *service, store *shareStore, failed <-chan struct{}) error {
	cert, err := tls.LoadX509KeyPair("cert.pem", "key.pem")
	if err != nil || cert.Leaf == nil || cert.Leaf.VerifyHostname("127.0.0.1") != nil ||
		cert.Leaf.VerifyHostname("192.0.2.1") != nil {
		return syscall.EINVAL
	}
	local := httpServer(app)
	peer := *app
	peer.origin = "https://" + lanAddress
	remote := httpServer(&peer)
	remote.Addr = lanAddress
	defer store.closePendingUploads()
	stopped := make(chan error, 3)
	for _, srv := range []*http.Server{local, remote} {
		listener, err := net.Listen("tcp4", srv.Addr)
		if err != nil {
			return err
		}
		srv.TLSConfig = &tls.Config{Certificates: []tls.Certificate{cert}, MinVersion: tls.VersionTLS12}
		defer srv.Shutdown(context.Background())
		go func() { stopped <- srv.ServeTLS(listener, "", "") }()
	}
	fmt.Println("LAN review ready")
	go func() { var line string; fmt.Scanln(&line); stopped <- nil }()
	ticker := time.NewTicker(time.Second)
	defer ticker.Stop()
	for {
		select {
		case <-ticker.C:
			if !store.lan.mounted() {
				return syscall.ENODEV
			}
			app.checkAccounts()
		case <-failed:
			return errRecover
		case err := <-stopped:
			return err
		}
	}
}

// After all HTTP listeners have drained, remove only staging directories
// owned by this process. A crash must never trigger a wildcard deletion.
func (s *shareStore) closePendingUploads() {
	s.app.sessions.mu.Lock()
	defer s.app.sessions.mu.Unlock()
	for _, batch := range s.uploads {
		if batch.scratch != nil {
			batch.close()
		}
	}
}
