package store

import (
	"crypto/rand"
	"fmt"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/Florian-Cullmann/runmybox/catalog"
	"github.com/Florian-Cullmann/runmybox/server/containers"
)

type Runtime interface {
	containers.Engine
	FolderAvailable() bool
	PortFree(uint16) bool
}

type Request struct {
	// A document read on the private channel is separate from StoreCommand.
	WebInstance string

	Auth    containers.Request
	Command containers.StoreCommand
}

type Package struct {
	ID       string           `json:"id"`
	Name     string           `json:"name"`
	Version  string           `json:"version"`
	Revision string           `json:"revision"`
	Digest   string           `json:"digest"`
	Identity string           `json:"identity"`
	Image    string           `json:"image"`
	Interval string           `json:"interval"`
	Access   []catalog.Access `json:"access"`
	Port     uint16           `json:"port,omitempty"`
}

type Offer struct {
	Package
	Key           string `json:"key"`
	Block         string `json:"block,omitempty"`
	AccessChanged bool   `json:"accessChanged,omitempty"`
}

type Installation struct {
	Package
	Instance containers.Instance `json:"instance"`
	Revoked  bool                `json:"revoked,omitempty"`
	Web      bool                `json:"web,omitempty"`
}

type Review struct {
	Token        string       `json:"token"`
	Withdraw     bool         `json:"withdraw"`
	Installation Installation `json:"installation"`
}

type View struct {
	Versions    *VersionView   `json:"versions,omitempty"`
	Admin       bool           `json:"admin"`
	Installer   bool           `json:"installer"`
	Stale       bool           `json:"stale"`
	Unavailable bool           `json:"unavailable"`
	Offers      []Offer        `json:"offers"`
	Installed   []Installation `json:"installed"`
}

type Result struct {
	// Only the web routes request a document. Store commands return inventory or reviews.
	Page *WebPage `json:"page,omitempty"`

	Code   string  `json:"code,omitempty"`
	View   *View   `json:"view,omitempty"`
	Review *Review `json:"review,omitempty"`
}

type approval struct {
	review            Review
	command           containers.StoreCommand
	actor             string
	directory, policy int
	until             time.Time
}

// One helper serves one serialized private channel. Installation records are
// independent of catalog refreshes and desktop sessions.
type Installer struct {
	source  catalog.Source
	cache   catalog.Cache
	images  string
	runtime Runtime
	manager *containers.Manager
	records map[string]Package
	pending map[string]approval
}

func New(src catalog.Source, cache catalog.Cache, images string, runtime Runtime) *Installer {
	return &Installer{source: src, cache: cache, images: images, runtime: runtime,
		manager: containers.NewManager(runtime, ""), records: make(map[string]Package), pending: make(map[string]approval)}
}

func fail(code string) Result { return Result{Code: code} }

func (s *Installer) installed(v *containers.View, snap catalog.Snapshot) []Installation {
	out := []Installation{}
	for _, i := range v.Instances {
		if p, ok := s.records[i.ID]; ok {
			rev, _ := strconv.ParseUint(p.Revision, 10, 64)
			item := Installation{Package: p, Instance: i, Revoked: snap.Revoked(p.ID, rev) != ""}
			item.Web = snap.Version != 0 && s.supportsWeb(item)
			out = append(out, item)
		}
	}
	return out
}

func (s *Installer) list(v *containers.View) Result {
	view := &View{Admin: v.Admin, Installer: v.Installer, Offers: []Offer{}}
	snap, err := s.cache.Inspect(s.source)
	view.Installed = s.installed(v, snap)
	if err != nil || snap.Version == 0 || !s.source.Reviewed() {
		view.Unavailable = true
		return Result{View: view}
	}
	view.Stale = snap.Stale
	if v.Installer {
		for _, e := range snap.Packages {
			offer, _ := s.check(snap, e, v.Admin)
			view.Offers = append(view.Offers, offer)
		}
	}
	return Result{View: view}
}

// Check local evidence both when presenting an offer and at execution. The
// opaque key binds the signed bytes, release and whether a warning was shown.
func (s *Installer) check(snap catalog.Snapshot, e catalog.Entry, admin bool) (Offer, containers.Instance) {
	p := Package{ID: e.ID, Name: e.Name, Version: e.UpstreamVersion, Revision: strconv.FormatUint(e.Revision, 10),
		Digest: "sha256:" + e.SHA256, Identity: e.Identity, Access: e.Access, Interval: e.Interval, Port: e.LoopbackPort}
	o := Offer{Package: p, Key: fmt.Sprintf("%d-%t-%s", snap.Version, snap.Stale, e.SHA256)}
	var i containers.Instance
	block := func(code string) (Offer, containers.Instance) { o.Block = code; return o, i }
	if snap.Revoked(e.ID, e.Revision) != "" {
		return block("REVOKED")
	}
	comp, err := snap.Compose(e.ID, "linux/arm64")
	if err != nil {
		return block("PLATFORM_UNSUPPORTED")
	}
	app := comp.Services.App
	o.Image = app.Image
	user, group, _ := strings.Cut(e.Identity, ":")
	i.UID, _ = strconv.Atoi(user)
	if group != user || i.UID < 61001 || i.UID > 61008 {
		return block("IDENTITY_UNSUPPORTED")
	}
	for _, existing := range s.records {
		if existing.ID == e.ID {
			if existing.Digest != p.Digest {
				o.AccessChanged = !slices.Equal(existing.Access, e.Access) || existing.Port != e.LoopbackPort || existing.Identity != e.Identity
				return block("OTHER_REVISION")
			}
			return block("ALREADY_INSTALLED")
		}
		if existing.Identity == e.Identity {
			return block("IDENTITY_BUSY")
		}
	}
	if e.LoopbackPort != 0 {
		// A conflict is actionable even though this profile cannot grant
		// publication. A free port never implies permission to expose it.
		if !s.runtime.PortFree(e.LoopbackPort) {
			return block("PORT_BUSY")
		}
		return block("PORT_UNAPPROVED")
	}
	if len(e.Access) > 0 {
		a := e.Access[0]
		if len(e.Access) != 1 || a.Folder != containers.ManagedFolder || a.Destination != "/data/field-notes" || a.Mode != "read-only" {
			return block("ACCESS_UNSUPPORTED")
		}
		if !admin {
			return block("ADMIN_REQUIRED")
		}
		if !s.runtime.FolderAvailable() {
			return block("FOLDER_UNAVAILABLE")
		}
		i.Folder = a.Folder
	}
	image, code := resolveImage(s.images, e, app.Image)
	if code != "" {
		return block(code)
	}
	svc := containers.Service{Image: image, Platform: app.Platform}
	if !s.runtime.Available(svc) {
		return block("IMAGE_UNAVAILABLE")
	}
	i.Definition.Services.App = svc
	return o, i
}

func (s *Installer) Handle(req Request) Result {
	r, c := req.Auth, req.Command
	status, policy := s.manager.StoreStatus(r)
	if status.Code != "" {
		return fail(status.Code)
	}
	v := status.View
	if req.WebInstance != "" {
		return s.webPage(req, v)
	}
	for key, a := range s.pending {
		if !time.Now().Before(a.until) {
			delete(s.pending, key)
		}
	}
	var a approval
	switch c.Action {
	case "status":
		if c != (containers.StoreCommand{Action: "status"}) {
			return fail("INVALID_REQUEST")
		}
		return s.list(v)
	case "withdraw":
		if !v.Admin || c.Package == "" || c != (containers.StoreCommand{Action: "withdraw", Package: c.Package}) {
			return fail("ACCESS_DENIED")
		}
		for _, inst := range s.installed(v, catalog.Snapshot{}) {
			if inst.Instance.ID == c.Package {
				r.Command = containers.Command{Action: "revoke", Target: c.Package, Folder: containers.ManagedFolder}
				res := s.manager.Handle(r).Result
				if res.Code != "" {
					return fail(res.Code)
				}
				a.review = Review{Token: res.Review.Token, Withdraw: true, Installation: inst}
				return s.remember(r, policy, c, a.review)
			}
		}
		return fail("ACCESS_DENIED")
	case "cancel", "confirm":
		a = s.pending[r.Session]
		if c.Token == "" || c != (containers.StoreCommand{Action: c.Action, Token: c.Token}) || c.Token != a.review.Token {
			return fail("REVIEW_EXPIRED")
		}
		delete(s.pending, r.Session)
		if a.actor != r.Actor || a.directory != r.Directory || a.policy != policy || !v.Admin {
			return fail("REVIEW_EXPIRED")
		}
		if a.review.Withdraw {
			r.Command = containers.Command{Action: c.Action, Token: c.Token}
			res := s.manager.Handle(r).Result
			if res.Code != "" {
				return fail(res.Code)
			}
			return s.list(res.View)
		}
		if c.Action == "cancel" {
			return s.list(v)
		}
		c = a.command
	case "review", "install":
		if c.Token != "" || c.Package == "" || c.Offer == "" {
			return fail("INVALID_REQUEST")
		}
	default:
		return fail("INVALID_REQUEST")
	}
	if !v.Installer || !s.source.Reviewed() {
		return fail("ACCESS_DENIED")
	}
	result := fail("REVIEW_EXPIRED")
	err := s.cache.WithSnapshot(s.source, func(snap catalog.Snapshot) {
		for _, e := range snap.Packages {
			if e.ID == c.Package {
				o, i := s.check(snap, e, v.Admin)
				result = s.apply(r, policy, c, o, i, a)
				return
			}
		}
	})
	if err != nil {
		return fail("CATALOG_UNAVAILABLE")
	}
	if result.Code != "" || result.Review != nil {
		return result
	}
	status, _ = s.manager.StoreStatus(r)
	if status.Code != "" {
		return fail(status.Code)
	}
	return s.list(status.View)
}

func (s *Installer) remember(r containers.Request, policy int, c containers.StoreCommand, review Review) Result {
	if len(s.pending) >= 512 {
		return fail("ACCESS_UNAVAILABLE")
	}
	s.pending[r.Session] = approval{review, c, r.Actor, r.Directory, policy, time.Now().Add(2 * time.Minute)}
	return Result{Review: &review}
}

func (s *Installer) apply(r containers.Request, policy int, c containers.StoreCommand, o Offer, i containers.Instance, a approval) Result {
	if c.Offer != o.Key {
		return fail("REVIEW_EXPIRED")
	}
	if o.Block != "" {
		return fail(o.Block)
	}
	if o.Interval == "required" {
		if c.Interval != "1" && c.Interval != "5" && c.Interval != "10" {
			return fail("SETTING_REQUIRED")
		}
		o.Interval = c.Interval
	} else if c.Interval != "" {
		return fail("INVALID_REQUEST")
	}
	if o.Interval != "" {
		i.Definition.Services.App.Environment = &containers.Environment{Interval: o.Interval}
	}
	i.Owner = r.Actor
	i.Revision = i.Definition.Revision()
	i.ID = rand.Text()
	i.State = "stopped"
	until := r.Expires
	if i.Folder != "" {
		if c.Action != "review" {
			return fail("APPROVAL_REQUIRED")
		}
		if a.review.Token == "" {
			return s.remember(r, policy, c, Review{Token: rand.Text(), Installation: Installation{Package: o.Package, Instance: i}})
		}
		bound := a.review.Installation.Instance
		if i.Revision != bound.Revision || i.Folder != bound.Folder || i.UID != bound.UID {
			return fail("REVIEW_EXPIRED")
		}
		i.ID, until = bound.ID, a.until
	} else if c.Action != "install" {
		return fail("INVALID_REQUEST")
	}
	code := s.manager.DeployReviewed(r, i, policy, until)
	if code == "" || code == "REVOCATION_PENDING" {
		s.records[i.ID] = o.Package
	}
	return Result{Code: code}
}
