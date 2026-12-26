package vm

import (
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"io"
	"os"
	"regexp"
	"sync"
	"syscall"
)

const DiskBytes = 32 << 20 // Fixed disposable fixture, not a host capacity limit.

var (
	ErrDenied      = errors.New("VM access denied")
	ErrRequest     = errors.New("invalid VM request")
	ErrConflict    = errors.New("VM state changed")
	ErrUnavailable = errors.New("VM storage unavailable")
	identifier     = regexp.MustCompile("^[A-Z2-7]{26,128}$")
)

// The caller supplies the authenticated administrator's persistent account
// ID separately. No wire field can specify an owner, path or launch argument.
type Request struct {
	Action  string `json:"action"`
	ID      string `json:"id,omitempty"`
	Network string `json:"network,omitempty"`
}

type View struct {
	ID       string `json:"id,omitempty"`
	State    string `json:"state"`
	Network  string `json:"network,omitempty"`
	Digest   string `json:"digest,omitempty"`
	Retained bool   `json:"retained,omitempty"`
}

type Record struct {
	Owner, ID, Network string
	Inode              uint64
}

// The only runner lives in the Linux test executable. Run must wait for
// shutdown and reap the child before it returns.
type Runner interface {
	Prepare(*os.File, string) error
	Run(*os.File, Record, func(string, bool) bool, <-chan struct{}) error
}

type guest struct {
	Record
	view View
	stop chan struct{}
}

type Controller struct {
	mu      sync.Mutex
	closed  bool
	workers sync.WaitGroup
	root    *os.Root
	runner  Runner
	guests  map[string]*guest
}

func New(root *os.Root, runner Runner) *Controller {
	return &Controller{root: root, runner: runner, guests: make(map[string]*guest)}
}

func validNetwork(n string) bool { return n == "off" || n == "isolated" }

// Each fixed test profile has one private disk. The server-generated account
// ID survives sign-in and reboot. A reused display name cannot recover a VM.
func (c *Controller) Apply(owner string, op Request) (View, error) {
	c.mu.Lock()
	defer c.mu.Unlock()
	if !identifier.MatchString(owner) {
		return View{}, ErrDenied
	}
	if c.closed || c.runner == nil {
		return View{}, ErrUnavailable
	}
	if op.Action == "create" {
		if op.ID != "" || !validNetwork(op.Network) {
			return View{}, ErrRequest
		}
	} else if op.Network != "" || (op.Action != "inspect" && op.Action != "start" && op.Action != "stop") {
		return View{}, ErrRequest
	}
	g := c.guests[owner]
	if g == nil {
		rec, err := load(c.root, owner)
		if err != nil {
			return View{}, ErrUnavailable
		}
		if rec != nil {
			g = &guest{Record: *rec, view: View{ID: rec.ID, Network: rec.Network, State: "stopped"}}
			c.guests[owner] = g
		}
	}
	if op.Action == "create" {
		if g != nil {
			return View{}, ErrConflict
		}
		rec := Record{Owner: owner, ID: rand.Text(), Network: op.Network}
		g = &guest{Record: rec, view: View{ID: rec.ID, Network: rec.Network, State: "creating"}}
		c.guests[owner] = g
		c.workers.Add(1)
		go c.create(g)
		return g.view, nil
	}
	if op.Action == "inspect" && op.ID == "" {
		if g == nil {
			return View{State: "empty"}, nil
		}
		return g.view, nil
	}
	if g == nil || op.ID != g.ID {
		return View{}, ErrDenied
	}
	switch op.Action {
	case "start":
		if g.view.State != "stopped" {
			return View{}, ErrConflict
		}
		g.view.State = "starting"
		g.view.Digest, g.view.Retained = "", false
		g.stop = make(chan struct{})
		c.workers.Add(1)
		go c.run(g)
	case "stop":
		if g.view.State != "running" {
			return View{}, ErrConflict
		}
		g.view.State = "stopping"
		close(g.stop)
	}
	return g.view, nil
}

func (c *Controller) create(g *guest) {
	defer c.workers.Done()
	rec := g.Record
	err := c.save(&rec)
	c.mu.Lock()
	defer c.mu.Unlock()
	if err != nil {
		g.view.State = "failed"
		return
	}
	g.Record = rec
	g.view.State = "stopped"
}

func (c *Controller) run(g *guest) {
	defer c.workers.Done()
	disk, err := openDisk(c.root, g.Record)
	if err == nil {
		err = c.runner.Run(disk, g.Record, func(digest string, retained bool) bool {
			c.mu.Lock()
			defer c.mu.Unlock()
			if c.closed || g.view.State != "starting" || digest != MarkerDigest(g.ID) {
				return false
			}
			g.view.State, g.view.Digest, g.view.Retained = "running", digest, retained
			return true
		}, g.stop)
		if disk.Sync() != nil {
			err = ErrUnavailable
		}
		disk.Close()
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	if err != nil || g.view.State != "stopping" {
		g.view.State = "failed"
		return
	}
	g.view.State = "stopped"
}

func (c *Controller) Close() {
	c.mu.Lock()
	if !c.closed {
		c.closed = true
		for _, g := range c.guests {
			if g.view.State == "starting" || g.view.State == "running" {
				g.view.State = "stopping"
				close(g.stop)
			}
		}
	}
	c.mu.Unlock()
	c.workers.Wait()
}

func MarkerDigest(id string) string {
	sum := sha256.Sum256([]byte("Debian ARM64 test file\n" + id + "\n"))
	return hex.EncodeToString(sum[:])
}

func privateFile(f *os.File, size int64) (uint64, error) {
	info, err := f.Stat()
	if err != nil || info.Mode() != 0600 || info.Size() != size {
		return 0, ErrUnavailable
	}
	stat, ok := info.Sys().(*syscall.Stat_t)
	if !ok || stat.Nlink != 1 || int(stat.Uid) != os.Geteuid() {
		return 0, ErrUnavailable
	}
	return uint64(stat.Ino), nil
}

func openDisk(root *os.Root, rec Record) (*os.File, error) {
	name := rec.Owner + ".raw"
	info, err := root.Lstat(name)
	if err != nil || !info.Mode().IsRegular() {
		return nil, ErrUnavailable
	}
	f, err := root.OpenFile(name, os.O_RDWR|syscall.O_NOFOLLOW|syscall.O_NONBLOCK, 0)
	if err != nil {
		return nil, ErrUnavailable
	}
	ino, err := privateFile(f, DiskBytes)
	if err != nil || ino != rec.Inode {
		f.Close()
		return nil, ErrUnavailable
	}
	return f, nil
}

// Persist only an exclusively created, prepared disk. A partial create
// blocks subsequent creation rather than replacing unknown bytes.
func (c *Controller) save(rec *Record) error {
	disk, err := c.root.OpenFile(rec.Owner+".raw", os.O_CREATE|os.O_EXCL|os.O_RDWR, 0600)
	if err != nil {
		return err
	}
	defer disk.Close()
	if disk.Truncate(DiskBytes) != nil || c.runner.Prepare(disk, rec.ID) != nil || disk.Sync() != nil {
		return ErrUnavailable
	}
	if rec.Inode, err = privateFile(disk, DiskBytes); err != nil {
		return err
	}
	data, err := json.Marshal(rec)
	if err != nil {
		return err
	}
	sum := sha256.Sum256(data)
	data = append(data, sum[:]...)
	meta, err := c.root.OpenFile(rec.Owner+".json", os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0600)
	if err != nil {
		return err
	}
	defer meta.Close()
	if _, err = meta.Write(data); err != nil || meta.Sync() != nil {
		return ErrUnavailable
	}
	dir, err := c.root.Open(".")
	if err != nil {
		return err
	}
	defer dir.Close()
	return dir.Sync()
}

func load(root *os.Root, owner string) (*Record, error) {
	name := owner + ".json"
	info, err := root.Lstat(name)
	if errors.Is(err, os.ErrNotExist) {
		if _, err = root.Lstat(owner + ".raw"); errors.Is(err, os.ErrNotExist) {
			return nil, nil
		}
		return nil, ErrUnavailable
	}
	if err != nil || !info.Mode().IsRegular() || info.Size() > 1024 || info.Size() <= sha256.Size {
		return nil, ErrUnavailable
	}
	f, err := root.OpenFile(name, os.O_RDONLY|syscall.O_NOFOLLOW|syscall.O_NONBLOCK, 0)
	if err != nil {
		return nil, err
	}
	defer f.Close()
	if _, err = privateFile(f, info.Size()); err != nil {
		return nil, err
	}
	data, err := io.ReadAll(io.LimitReader(f, 1025))
	if err != nil || int64(len(data)) != info.Size() {
		return nil, ErrUnavailable
	}
	body := data[:len(data)-sha256.Size]
	var rec Record
	if sha256.Sum256(body) != [sha256.Size]byte(data[len(body):]) || json.Unmarshal(body, &rec) != nil || rec.Owner != owner || !identifier.MatchString(rec.ID) || !validNetwork(rec.Network) {
		return nil, ErrUnavailable
	}
	disk, err := openDisk(root, rec)
	if err != nil {
		return nil, err
	}
	disk.Close()
	return &rec, nil
}
