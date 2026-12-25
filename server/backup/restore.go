package backup

import (
	"crypto/rand"
	"os"
	"path"
	"slices"
	"time"
)

type Confirmation struct {
	Token       string    `json:"token"`
	Item        string    `json:"item"`
	Destination string    `json:"destination"`
	Store       string    `json:"store"`
	Created     time.Time `json:"created"`
	Count       int       `json:"count"`
}

type approval struct {
	token   string
	actor   Actor
	request Request
	expires time.Time
	current []entry
}

type Comparison struct {
	Name     string `json:"name"`
	Mode     uint32 `json:"mode"`
	Modified int64  `json:"modified"`
	Bytes    int    `json:"bytes"`
	SHA256   string `json:"sha256,omitempty"`
}

type Result struct {
	Destination string       `json:"destination"`
	Store       string       `json:"store"`
	AgeHours    int          `json:"ageHours"`
	ElapsedUS   int64        `json:"elapsedUs"`
	Verified    []Comparison `json:"verified"`
}

func (r *Review) restore(action string, req Request, actor Actor, now time.Time) (State, string) {
	started := time.Now()
	var approved []entry
	if action != "restore" {
		p := r.pending
		if p == nil || p.actor != actor || p.token != req.Token || !now.Before(p.expires) ||
			req != (Request{Token: p.token, Acknowledge: action == "confirm"}) {
			return State{}, Changed
		}
		r.pending = nil
		if action == "cancel" {
			return r.State(), ""
		}
		req, approved = p.request, p.current
	}
	if req != (Request{Store: req.Store, Point: req.Point, Item: req.Item, Destination: req.Destination}) ||
		(req.Destination != "source" && req.Destination != "recovered") || !slices.Contains(covered(req.Store), req.Item) {
		return State{}, Invalid
	}
	a, err := r.read(req.Store, req.Point)
	if err != nil {
		return State{}, RestoreFailed
	}
	current, err := r.existing(req.Destination, req.Item)
	if err != nil {
		return State{}, RestoreFailed
	}
	if action == "confirm" {
		if !equal(approved, current) {
			return State{}, Changed
		}
	} else if len(current) > 0 {
		token := rand.Text()
		r.pending = &approval{token, actor, req, now.Add(2 * time.Minute), current}
		s := r.State()
		s.Confirmation = &Confirmation{token, req.Item, req.Destination, req.Store, a.Created, len(current)}
		return s, ""
	}
	var selected []entry
	for _, e := range a.Entries {
		if slices.Contains(covered(req.Item), e.Name) {
			selected = append(selected, e)
		}
	}
	verified, err := r.publish(req.Destination, req.Item, selected, current)
	if err != nil {
		return State{}, RestoreFailed
	}
	result := &Result{Destination: req.Destination, Store: req.Store, AgeHours: int(r.hour.Sub(a.Created).Hours()),
		ElapsedUS: time.Since(started).Microseconds()}
	for _, e := range verified {
		c := Comparison{Name: e.Name, Mode: uint32(e.Mode), Modified: e.Modified, Bytes: len(e.Data)}
		if e.Data != nil {
			c.SHA256 = digest(e.Data)
		}
		result.Verified = append(result.Verified, c)
	}
	s := r.State()
	s.Restored = result
	return s, ""
}

func (r *Review) existing(base, item string) ([]entry, error) {
	if !directory(r.root, base) {
		return nil, errInvalid
	}
	parent := path.Dir(base + "/" + item)
	if _, err := r.root.Lstat(parent); os.IsNotExist(err) {
		return nil, nil
	}
	if !directory(r.root, parent) {
		return nil, errInvalid
	}
	if _, err := r.root.Lstat(base + "/" + item); os.IsNotExist(err) {
		return nil, nil
	}
	names := []string{item}
	for _, child := range covered(item)[1:] {
		if _, err := r.root.Lstat(base + "/" + child); !os.IsNotExist(err) {
			names = append(names, child)
		}
	}
	return capture(r.root, base, names)
}

// Verify the complete selection before exposing any of it. Directory
// replacements use a single exchange, even when the old folder is nonempty.
func (r *Review) publish(base, item string, entries, current []entry) ([]entry, error) {
	root := r.root
	if len(entries) == 0 || root.Mkdir("stage", 0700) != nil {
		return nil, errInvalid
	}
	cleanup := true
	defer func() {
		if cleanup {
			root.RemoveAll("stage")
		}
	}()
	if parent := path.Dir(item); parent != "." {
		if root.Mkdir("stage/"+parent, 0700) != nil {
			return nil, errInvalid
		}
	}
	for _, e := range entries {
		file := "stage/" + e.Name
		if e.Data == nil {
			if err := root.Mkdir(file, 0700); err != nil {
				return nil, err
			}
		} else if err := writeNew(root, file, e); err != nil {
			return nil, err
		}
	}
	if entries[0].Data == nil && setMetadata(root, "stage/"+item, entries[0]) != nil {
		return nil, errInvalid
	}
	staged, err := capture(root, "stage", covered(item))
	if err != nil || !equal(staged, entries) {
		return nil, errInvalid
	}
	before, err := r.existing(base, item)
	if err != nil || !equal(before, current) {
		return nil, errInvalid
	}
	parent := path.Dir(base + "/" + item)
	if parent != base && !directory(root, parent) && root.Mkdir(parent, 0700) != nil {
		return nil, errInvalid
	}
	from, err := root.Open(path.Dir("stage/" + item))
	if err != nil {
		return nil, err
	}
	defer from.Close()
	to, err := root.Open(parent)
	if err != nil {
		return nil, err
	}
	defer to.Close()
	if err := exchange(int(from.Fd()), int(to.Fd()), path.Base(item), len(current) > 0); err != nil {
		return nil, err
	}
	after, err := capture(root, base, covered(item))
	if err != nil || !equal(after, entries) {
		// If verification fails, put the incumbent back. If even the
		// reversal fails, preserve the stage and block further publication.
		cleanup = exchange(int(to.Fd()), int(from.Fd()), path.Base(item), len(current) > 0) == nil
		return nil, errInvalid
	}
	return after, nil
}
