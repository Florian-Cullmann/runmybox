package backup

import (
	"io"
	"os"
	"slices"
	"time"
)

type Policy struct {
	Every int `json:"every"`
	Hours int `json:"hours"`
	Days  int `json:"days"`
}

type Plan struct {
	Every int `json:"every"` // Zero disables automated backups.
	Keep  int `json:"keep"`
}

type Store struct {
	ID     string     `json:"id"`
	Online bool       `json:"online"`
	Failed bool       `json:"failed"`
	Next   *time.Time `json:"next,omitempty"`
	Policy *Policy    `json:"policy,omitempty"`
	Plan   *Plan      `json:"plan,omitempty"`
	App    *AppInfo   `json:"app,omitempty"`
	history
}

type State struct {
	Hour         time.Time     `json:"hour"`
	Source       bool          `json:"source"`
	Revision     int           `json:"revision"`
	Stores       []Store       `json:"stores"`
	Confirmation *Confirmation `json:"confirmation,omitempty"`
	Access       *AccessReview `json:"access,omitempty"`
	Restored     *Result       `json:"restored,omitempty"`
}

type Request struct {
	Store       string  `json:"store,omitempty"`
	Policy      *Policy `json:"policy,omitempty"`
	Plan        *Plan   `json:"plan,omitempty"`
	Point       string  `json:"point,omitempty"`
	Item        string  `json:"item,omitempty"`
	Destination string  `json:"destination,omitempty"`
	Token       string  `json:"token,omitempty"`
	Acknowledge bool    `json:"acknowledge,omitempty"`
}

type Actor struct {
	User     string
	Session  [32]byte
	Revision int
}

// The desktop serializes calls, including the hourly scheduler.
type Review struct {
	root             *os.Root
	hour             time.Time
	revision, serial int
	local            map[string]Policy
	plans            map[string]Plan
	next             map[string]time.Time
	failed           map[string]bool
	pending          *approval
	app              *destination
}

// New requires a fresh, private review directory. Never adopt existing paths.
func New(root *os.Root, now time.Time) (*Review, error) {
	dir, err := root.Open(".")
	if err != nil {
		return nil, err
	}
	_, err = dir.ReadDir(1)
	dir.Close()
	if err != io.EOF {
		return nil, errInvalid
	}
	for _, name := range []string{"source", "A", "B", "recovered", "source/Reports", "source/Surveys",
		"source/versions-Reports", "source/versions-Surveys"} {
		if err := root.Mkdir(name, 0700); err != nil {
			return nil, err
		}
	}
	r := &Review{root: root, hour: now.UTC().Truncate(time.Hour), local: map[string]Policy{}, plans: map[string]Plan{},
		next: map[string]time.Time{}, failed: map[string]bool{}}
	if err := r.writeSamples(); err != nil {
		return nil, err
	}
	for _, store := range folders {
		r.local[store] = Policy{Every: 1, Hours: 48, Days: 30}
		r.schedule(store, 1)
		if err := r.save(store); err != nil {
			return nil, err
		}
	}
	for _, store := range targets {
		r.plans[store] = Plan{Keep: 5}
	}
	return r, nil
}

func (r *Review) schedule(store string, every int) {
	if every == 0 {
		delete(r.next, store)
		return
	}
	r.next[store] = r.hour.Add(time.Duration(every) * time.Hour)
}

// Tick once per elapsed wall-clock hour, or advance the same clock from
// Settings. A sleeping host skips missed captures instead of backdating them.
func (r *Review) Tick(hours int) {
	if hours < 1 {
		return
	}
	r.hour = r.hour.Add(time.Duration(hours) * time.Hour)
	for store, next := range r.next {
		if !r.hour.Before(next) {
			r.failed[store] = r.save(store) != nil
			if policy, ok := r.local[store]; ok {
				r.schedule(store, policy.Every)
			} else {
				r.schedule(store, r.plans[store].Every)
			}
		}
	}
}

func (r *Review) State() State {
	s := State{Hour: r.hour, Source: directory(r.root, "source"), Revision: r.revision}
	stores := slices.Concat(folders, targets)
	if r.app != nil {
		stores = append(stores, appStore)
	}
	for _, id := range stores {
		h, err := r.inspect(id)
		store := Store{ID: id, Online: err == nil, Failed: r.failed[id], history: h}
		if id == appStore {
			store.Failed = store.Failed || r.app.interrupted
			store.App = &AppInfo{Name: "Sample Vault", Revision: r.app.revision, Scope: appScope,
				Granted: r.app.granted, Uploading: r.app.pending != nil, PruneFailed: r.app.pruneFailed}
		}
		if next, ok := r.next[id]; ok {
			store.Next = &next
		}
		if policy, ok := r.local[id]; ok {
			store.Policy = &policy
		} else {
			plan := r.plans[id]
			store.Plan = &plan
		}
		s.Stores = append(s.Stores, store)
	}
	return s
}

const (
	Invalid       = "INVALID_REQUEST"
	Changed       = "REVIEW_EXPIRED"
	Unavailable   = "BACKUP_UNAVAILABLE"
	RestoreFailed = "RESTORE_FAILED"
)

func (r *Review) Apply(action string, req Request, actor Actor, now time.Time) (State, string) {
	store := req.Store
	builtIn := slices.Contains(targets, store)
	target := builtIn || store == appStore && r.app != nil && r.app.granted
	switch action {
	case "review-grant", "review-revoke", "confirm-access", "cancel-access", "start", "stop", "pause-upload", "finish-upload":
		return r.appAction(action, req, actor, now)
	case "policy":
		p := req.Policy
		if req != (Request{Store: store, Policy: p}) || !slices.Contains(folders, store) || p == nil ||
			p.Every < 1 || p.Every > 24 || p.Hours < p.Every || p.Hours > 72 || p.Days < 1 || p.Days > 60 {
			return State{}, Invalid
		}
		r.local[store] = *p
		r.schedule(store, p.Every)
	case "plan":
		p := req.Plan
		if req != (Request{Store: store, Plan: p}) || !target || p == nil || p.Every < 0 || p.Every > 168 || p.Keep < 1 || p.Keep > 20 {
			return State{}, Invalid
		}
		r.plans[store] = *p
		r.schedule(store, p.Every)
	case "backup":
		if !target || req != (Request{Store: store}) {
			return State{}, Invalid
		}
		r.failed[store] = r.save(store) != nil
		if r.failed[store] {
			return State{}, Unavailable
		}
	case "detach", "attach":
		if !(builtIn || store == "source") || req != (Request{Store: store}) {
			return State{}, Invalid
		}
		from, to := store, "offline-"+store
		if action == "attach" {
			from, to = to, from
		}
		if _, err := r.root.Lstat(to); !os.IsNotExist(err) || !directory(r.root, from) || r.root.Rename(from, to) != nil {
			return State{}, Unavailable
		}
		r.pending = nil
	case "edit", "advance":
		if req != (Request{}) {
			return State{}, Invalid
		}
		if action == "advance" {
			r.Tick(1)
		} else if !directory(r.root, "source") || !directory(r.root, "source/Reports") ||
			!directory(r.root, "source/Surveys") || r.revision >= 9999 || r.writeSamples() != nil {
			return State{}, Unavailable
		}
	case "restore", "confirm", "cancel":
		return r.restore(action, req, actor, now)
	default:
		return State{}, Invalid
	}
	return r.State(), ""
}
