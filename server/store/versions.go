package store

import (
	"crypto/rand"
	"fmt"
	"path/filepath"
	"strconv"
	"time"

	"github.com/Florian-Cullmann/runmybox/catalog"
	"github.com/Florian-Cullmann/runmybox/server/containers"
	"github.com/Florian-Cullmann/runmybox/server/store/journal"
)

// VersionRuntime is only implemented by the separate, offline journal helper.
// Storage slots belong to this installation. No path or slot crosses the API.
type VersionRuntime interface {
	Runtime
	Launch(containers.Instance, int) error
	Probe(containers.Instance, string) bool
	Read(int, int) (journal.Data, error)
	Stage(int, journal.Data) error
}

type Choice struct {
	Package
	Key    string `json:"key"`
	Action string `json:"action"`
	Schema int    `json:"schema"`
	Block  string `json:"block,omitempty"`
}

type Point struct {
	At   time.Time       `json:"at"`
	Data journal.Summary `json:"data"`
}

type VersionReview struct {
	Token  string `json:"token"`
	Target Choice `json:"target"`
}

type VersionView struct {
	ID          string          `json:"id"`
	Current     Package         `json:"current"`
	Data        journal.Summary `json:"data"`
	Healthy     bool            `json:"healthy"`
	CanWithdraw bool            `json:"canWithdraw,omitempty"`
	Choices     []Choice        `json:"choices"`
	Point       *Point          `json:"point,omitempty"`
	Review      *VersionReview  `json:"review,omitempty"`
	Outcome     string          `json:"outcome,omitempty"`
}

type deployment struct {
	choice   Choice
	instance containers.Instance
	slot     int
}

type versionApproval struct {
	actor, token, key, action string
	directory, policy         int
	until                     time.Time
	data                      journal.Summary
}

// One helper owns a single preinstalled Journal. The channel serializes
// operations, including the final local trust and permission checks.
type Versions struct {
	store            *Installer
	engine           VersionRuntime
	root             string
	active, previous deployment
	reader           *deployment
	point            *Point
	pending          map[string]versionApproval
	nextSlot         int
	outcome          string
	blocked          bool
}

func (s *Versions) cache(rev int) catalog.Cache {
	return catalog.Cache{Directory: filepath.Join(s.root, fmt.Sprintf("release-%d", rev))}
}

// The isolated launcher seeds the base once, before the first desktop
// request. Never initialize or repair absent data during status or startup.
func NewVersions(src catalog.Source, root string, engine VersionRuntime) (*Versions, error) {
	s := &Versions{engine: engine, root: root, pending: map[string]versionApproval{}}
	s.store = New(src, s.cache(len(journal.Revisions)), filepath.Join(root, "images"), engine)
	var ok bool
	err := s.store.cache.WithSnapshot(src, func(head catalog.Snapshot) {
		base, stale := s.resolve(head, 1, true)
		if stale || base.choice.Block != "" {
			return
		}
		base.instance.ID = rand.Text()
		s.active = base
		d, err := s.engine.Read(0, 1)
		ok = err == nil && s.start(base, d.Summary(1))
	})
	if err != nil || !ok {
		return nil, journal.Invalid
	}
	return s, nil
}

// Reuse the store's complete signed image, platform, access and availability
// checks. Frozen historical releases never override the head's revocations.
func (s *Versions) resolve(head catalog.Snapshot, rev int, admin bool) (deployment, bool) {
	blocked := deployment{choice: Choice{Block: "CATALOG_UNAVAILABLE"}}
	src := s.store.source
	snap, err := s.cache(rev).Inspect(src)
	if err != nil || !src.Reviewed() || head.Version < uint64(len(journal.Revisions)) || len(snap.Packages) != 1 {
		return blocked, false
	}
	e := snap.Packages[0]
	if e.ID != "journal" || e.Revision != uint64(rev) || e.Identity != "61001:61001" || len(e.Builds) != 1 || e.Interval != "" || e.LoopbackPort != 0 {
		return blocked, false
	}
	build, spec := e.Builds[0], journal.Revisions[rev-1]
	if e.UpstreamVersion != spec.Version || build.Changes != spec.Changes || build.Compatibility != spec.Compatibility || build.Recovery != spec.Recovery ||
		(rev > 1 && build.UpgradeFrom != 1) || (rev == 3) != (len(e.Access) > 0) {
		return blocked, false
	}
	o, i := s.store.check(snap, e, admin)
	if head.Revoked(e.ID, e.Revision) != "" {
		o.Block = "REVOKED"
	}
	i.ID = s.active.instance.ID
	i.Owner = "robin"
	i.Revision = i.Definition.Revision()
	choice := Choice{Package: o.Package, Schema: 1, Block: o.Block, Action: "upgrade"}
	if build.Compatibility == "incompatible" {
		choice.Schema = 2
	}
	if len(e.Access) > 0 {
		choice.Action = "grantUpgrade"
	}
	return deployment{choice: choice, instance: i}, snap.Stale
}

func (s *Versions) Handle(req Request) Result {
	r, c := req.Auth, req.Command
	status, policy := s.store.manager.StoreStatus(r)
	if status.Code != "" {
		return fail(status.Code)
	}
	v := status.View
	if !v.Installer || !v.Admin {
		if c == (containers.StoreCommand{Action: "status"}) {
			return Result{View: &View{Offers: []Offer{}, Installed: []Installation{}}}
		}
		return fail("ACCESS_DENIED")
	}
	for session, a := range s.pending {
		if !time.Now().Before(a.until) {
			delete(s.pending, session)
		}
	}
	var approved versionApproval
	switch c.Action {
	case "status":
		if c != (containers.StoreCommand{Action: "status"}) {
			return fail("INVALID_REQUEST")
		}
	case "change":
		if c.Offer == "" || c != (containers.StoreCommand{Action: c.Action, Offer: c.Offer}) {
			return fail("INVALID_REQUEST")
		}
	case "withdraw":
		if s.reader == nil || c != (containers.StoreCommand{Action: "withdraw", Package: s.active.instance.ID}) {
			return fail("ACCESS_DENIED")
		}
		if len(s.pending) >= 512 {
			return fail("ACCESS_UNAVAILABLE")
		}
		i := Installation{Package: s.reader.choice.Package, Instance: s.reader.instance}
		if data, err := s.engine.Read(s.reader.slot, 1); err == nil {
			i.Interval = strconv.Itoa(data.Interval)
		}
		token := s.remember(r, policy, i.Digest, "confirm", journal.Summary{})
		return Result{Review: &Review{Token: token, Withdraw: true, Installation: i}}
	case "upgrade", "grantUpgrade", "rollback", "restore", "cancel", "confirm":
		approved = s.pending[r.Session]
		if c.Token == "" || c.Token != approved.token || c != (containers.StoreCommand{Action: c.Action, Token: c.Token}) {
			return fail("REVIEW_EXPIRED")
		}
		delete(s.pending, r.Session)
		if approved.actor != r.Actor || approved.directory != r.Directory || approved.policy != policy || (c.Action != "cancel" && approved.action != c.Action) {
			return fail("REVIEW_EXPIRED")
		}
	default:
		return fail("INVALID_REQUEST")
	}
	// Withdrawing a grant must remain possible without a catalog, an
	// available rollback image, or a functioning service.
	if c.Action == "confirm" {
		if s.reader == nil || approved.key != s.reader.choice.Digest || !time.Now().Before(approved.until) {
			return fail("REVIEW_EXPIRED")
		}
		clear(s.pending)
		s.blocked, s.outcome = true, "pending"
		if s.engine.Remove(s.reader.instance.ID) == nil {
			s.reader = nil
			s.outcome = "withdrawn"
		}
	}
	if s.blocked {
		if c.Action != "status" && c.Action != "cancel" && c.Action != "confirm" {
			return fail("REVIEW_EXPIRED")
		}
		view, _ := s.inspect(catalog.Snapshot{})
		return Result{View: view}
	}
	var result Result
	err := s.store.cache.WithSnapshot(s.store.source, func(head catalog.Snapshot) {
		result = s.decide(head, req, policy, approved)
	})
	if err != nil {
		if c.Action == "status" || c.Action == "cancel" {
			view, _ := s.inspect(catalog.Snapshot{})
			return Result{View: view}
		}
		return fail("CATALOG_UNAVAILABLE")
	}
	return result
}

func (s *Versions) remember(r containers.Request, policy int, key, action string, data journal.Summary) string {
	token := rand.Text()
	until := time.Now().Add(2 * time.Minute)
	if r.Expires.Before(until) {
		until = r.Expires
	}
	s.pending[r.Session] = versionApproval{r.Actor, token, key, action, r.Directory, policy, until, data}
	return token
}

func (s *Versions) decide(head catalog.Snapshot, req Request, policy int, a versionApproval) Result {
	r, c := req.Auth, req.Command
	view, targets := s.inspect(head)
	state := view.Versions
	if c.Action == "status" || c.Action == "cancel" {
		return Result{View: view}
	}
	for _, target := range targets {
		choice := target.choice
		if c.Action == "change" {
			if c.Offer != choice.Key {
				continue
			}
			if choice.Block != "" {
				return fail(choice.Block)
			}
			if len(s.pending) >= 512 {
				return fail("ACCESS_UNAVAILABLE")
			}
			token := s.remember(r, policy, choice.Key, choice.Action, state.Data)
			state.Review = &VersionReview{token, choice}
			return Result{View: view}
		}
		if choice.Key == a.key && choice.Action == a.action && state.Data == a.data && choice.Block == "" && time.Now().Before(a.until) && time.Now().Before(r.Expires) {
			clear(s.pending)
			s.execute(target, a.data, a.until)
			view, _ = s.inspect(head)
			return Result{View: view}
		}
	}
	return fail("REVIEW_EXPIRED")
}

func (s *Versions) inspect(head catalog.Snapshot) (*View, []deployment) {
	current := s.active
	state := &VersionView{ID: current.instance.ID, Current: current.choice.Package, Point: s.point, Outcome: s.outcome, Choices: []Choice{}}
	state.CanWithdraw = s.reader != nil
	if s.reader == nil {
		state.Current.Access = []catalog.Access{}
	}
	view := &View{Admin: true, Installer: true, Stale: head.Stale, Versions: state, Offers: []Offer{}, Installed: []Installation{}}
	data, err := s.engine.Read(current.slot, current.choice.Schema)
	if err != nil {
		return view, nil
	}
	state.Data = data.Summary(current.choice.Schema)
	state.Healthy = s.healthy(current, state.Data)
	if !state.Healthy || s.blocked {
		return view, nil
	}
	rev, _ := strconv.Atoi(current.choice.Revision)
	verified, stale := s.resolve(head, rev, true)
	if verified.choice.Block != "" || verified.choice.Digest != current.choice.Digest || verified.instance.Revision != current.instance.Revision {
		state.Outcome = "blocked"
		return view, nil
	}
	view.Stale = view.Stale || stale
	var targets []deployment
	add := func(d deployment, expired bool) {
		if d.choice.ID == "" {
			state.Outcome = "blocked"
			return
		}
		view.Stale = view.Stale || expired
		d.choice.Key = fmt.Sprintf("%d-%t-%t-%t-%s-%s", head.Version, head.Stale, stale, expired, current.choice.Digest, d.choice.Digest)
		state.Choices = append(state.Choices, d.choice)
		targets = append(targets, d)
	}
	if rev == 1 {
		for n := 2; n <= len(journal.Revisions); n++ {
			add(s.resolve(head, n, true))
		}
	} else {
		previous, expired := s.resolve(head, 1, true)
		if previous.choice.Digest != s.previous.choice.Digest || previous.instance.Revision != s.previous.instance.Revision {
			state.Outcome = "blocked"
			return view, nil
		}
		previous.slot = s.previous.slot
		previous.choice.Action = "rollback"
		if current.choice.Schema != previous.choice.Schema {
			previous.choice.Action = "restore"
			if !s.validPoint() {
				state.Outcome = "blocked"
				return view, nil
			}
		}
		add(previous, expired)
	}
	return view, targets
}
