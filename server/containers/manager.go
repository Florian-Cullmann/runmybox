package containers

import (
	"crypto/rand"
	"slices"
	"time"
)

const (
	ManagedFolder = "field-notes"
	denied        = "ACCESS_DENIED"
	unavailable   = "ACCESS_UNAVAILABLE"
	stale         = "REVIEW_EXPIRED"
	bad           = "INVALID_REQUEST"
	missing       = "IMAGE_UNAVAILABLE"
)

// Engine lives exclusively in the private helper process.
type Engine interface {
	Available(Service) bool
	States() (map[string]string, error)
	Start(Instance) error
	Remove(id string) error
}

type pending struct {
	review              Review
	actor               string
	directory, revision int
	expires             time.Time
}

// A single helper owns the guest's installation records and grant policy.
// The desktop is the authority for authenticated sessions and the directory.
type Manager struct {
	engine    Engine
	sample    string
	revision  int
	instances []Instance
	granted   map[string]bool
	pending   map[string]pending
	now       func() time.Time
}

func NewManager(engine Engine, sample string) *Manager {
	return &Manager{engine: engine, sample: sample, granted: map[string]bool{"user:robin": true}, pending: map[string]pending{}, now: time.Now}
}

func (p Principal) key() string {
	if p.Group {
		return "group:" + p.ID
	}
	return "user:" + p.ID
}

func (m *Manager) installers(r Request, toggle string) []string {
	// A review projects one changed grant without touching live policy.
	granted := func(key string) bool {
		if key == toggle {
			return !m.granted[key]
		}
		return m.granted[key]
	}
	var names []string
	for _, name := range r.Users {
		allowed := granted("user:" + name)
		for _, g := range r.Groups {
			if granted("group:"+g.ID) && slices.Contains(g.Members, name) {
				allowed = true
			}
		}
		if allowed {
			names = append(names, name)
		}
	}
	return names
}

func (m *Manager) view(r Request) View {
	installers := m.installers(r, "")
	v := View{Admin: r.Actor == "robin", Installer: slices.Contains(installers, r.Actor), Instances: []Instance{}}
	if v.Admin || v.Installer {
		v.Sample = m.sample
	}
	if v.Admin {
		v.Installers = installers
		for _, u := range r.Users {
			v.Principals = append(v.Principals, Principal{u, u, false, []string{u}, m.granted["user:"+u]})
		}
		for _, g := range r.Groups {
			v.Principals = append(v.Principals, Principal{g.ID, g.Name, true, g.Members, m.granted["group:"+g.ID]})
		}
	}
	for _, i := range m.instances {
		if v.Admin || i.Owner == r.Actor {
			v.Instances = append(v.Instances, i)
		}
	}
	return v
}

// Reconcile unexpected exits and any unknown result before disclosing or
// changing state. An uncertain revocation can only be retried, never reused.
func (m *Manager) refresh() bool {
	if len(m.instances) == 0 {
		return true
	}
	states, err := m.engine.States()
	if err != nil {
		return false
	}
	for n, i := range m.instances {
		if i.State == "revoking" {
			continue
		}
		state := states[i.ID]
		if state == "" {
			state = "stopped"
		} else if state != "running" {
			state = "failed"
		}
		if i.State != state {
			m.instances[n].State = state
			m.revision++
		}
	}
	return true
}

func fail(code string) Reply { return Reply{Result: Result{Code: code}} }

func (m *Manager) Handle(r Request) Reply {
	now := m.now()
	if r.Actor == "" || r.Session == "" || !now.Before(r.Expires) || !slices.Contains(r.Users, r.Actor) {
		return fail(denied)
	}
	for id, p := range m.pending {
		if !now.Before(p.expires) {
			delete(m.pending, id)
		}
	}
	c := r.Command
	var approval pending
	decision := c.Action == "confirm" || c.Action == "cancel"
	if decision {
		approval = m.pending[r.Session]
		if c.Token == "" || c != (Command{Action: c.Action, Token: c.Token}) || approval.review.Token != c.Token {
			return fail(stale)
		}
		delete(m.pending, r.Session)
	}
	v := m.view(r)
	// Parsing definitions and checking installation rights never depend on
	// the state of other containers. Do not query Docker on those paths.
	if len(v.Instances) > 0 && c.Action != "validate" && c.Action != "install" {
		if !m.refresh() {
			return fail(unavailable)
		}
		v = m.view(r)
	}
	switch c.Action {
	case "inspect", "console":
		return m.diagnose(r, v)
	case "status", "cancel":
		if !decision && c != (Command{Action: "status"}) {
			return fail(bad)
		}
		return Reply{Result: Result{View: &v}}
	case "validate":
		if !v.Installer {
			return fail(denied)
		}
		def, err := ParseDefinition(c.Definition)
		if err != nil || c != (Command{Action: "validate", Definition: c.Definition}) {
			return fail("INVALID_DEFINITION")
		}
		return Reply{Result: Result{Definition: &def}}
	case "confirm":
		if approval.actor != r.Actor || approval.directory != r.Directory || approval.revision != m.revision || !m.now().Before(approval.expires) {
			return fail(stale)
		}
		return m.apply(r, v, approval)
	}
	review, code := m.review(c, r, v)
	if code != "" {
		return fail(code)
	}
	if len(m.pending) >= 512 {
		return fail(unavailable)
	}
	review.Token = rand.Text()
	m.pending[r.Session] = pending{review, r.Actor, r.Directory, m.revision, now.Add(2 * time.Minute)}
	return Reply{Result: Result{Review: &review}}
}

func (m *Manager) review(c Command, r Request, v View) (Review, string) {
	out := Review{Action: c.Action}
	switch c.Action {
	case "install":
		if !v.Installer {
			return out, denied
		}
		def, err := ParseDefinition(c.Definition)
		if err != nil || c != (Command{Action: "install", Definition: c.Definition}) {
			return out, "INVALID_DEFINITION"
		}
		if len(m.instances) >= 8 {
			return out, "GUEST_FULL"
		}
		if !m.engine.Available(def.Services.App) {
			return out, missing
		}
		out.Instance = &Instance{ID: rand.Text(), Owner: r.Actor, UID: 61001 + len(m.instances), Definition: def, Revision: def.Revision(), State: "stopped"}
	case "allowUser", "allowGroup", "removeUser", "removeGroup":
		if !v.Admin {
			return out, denied
		}
		group := c.Action == "allowGroup" || c.Action == "removeGroup"
		allow := c.Action == "allowGroup" || c.Action == "allowUser"
		if c != (Command{Action: c.Action, Target: c.Target}) {
			return out, bad
		}
		for _, p := range v.Principals {
			if p.ID == c.Target && p.Group == group && p.Granted != allow {
				out.Principal = &p
				out.Before = v.Installers
				out.After = m.installers(r, p.key())
				return out, ""
			}
		}
		return out, stale
	case "configure":
		return m.reviewMappings(c, v)
	case "grant", "revoke", "start", "stop":
		data := c.Action == "grant" || c.Action == "revoke"
		if data && !v.Admin {
			return out, denied
		}
		folder := ""
		if data {
			folder = ManagedFolder
		}
		if c != (Command{Action: c.Action, Target: c.Target, Folder: folder}) {
			return out, bad
		}
		for _, i := range v.Instances {
			if i.ID != c.Target {
				continue
			}
			switch c.Action {
			case "grant":
				if i.State != "stopped" || i.Folder != "" {
					return out, stale
				}
			case "revoke":
				if i.Folder != ManagedFolder && i.State != "revoking" {
					return out, stale
				}
			case "start":
				if !v.Installer {
					return out, denied
				}
				if i.State != "stopped" {
					return out, stale
				}
			case "stop":
				if i.State == "stopped" || i.State == "revoking" {
					return out, stale
				}
			}
			out.Instance = &i
			return out, ""
		}
		return out, denied
	default:
		return out, bad
	}
	return out, ""
}

func (m *Manager) apply(r Request, v View, p pending) Reply {
	change := p.review
	var reply Reply
	if !m.now().Before(r.Expires) {
		return fail(stale)
	}
	if principal := change.Principal; principal != nil {
		if !v.Admin || !slices.Equal(change.After, m.installers(r, principal.key())) {
			return fail(denied)
		}
		m.granted[principal.key()] = !principal.Granted
		for _, name := range change.Before {
			if !slices.Contains(change.After, name) {
				reply.SignOut = append(reply.SignOut, name)
			}
		}
	} else {
		i := *change.Instance
		if change.Action == "install" || change.Action == "start" {
			if !v.Installer {
				return fail(denied)
			}
			if !m.engine.Available(i.Definition.Services.App) {
				return fail(missing)
			}
			if !m.now().Before(p.expires) || !m.now().Before(r.Expires) {
				return fail(stale)
			}
		}
		if change.Action == "install" {
			m.instances = append(m.instances, i)
		} else {
			if !slices.Contains(v.Instances, i) {
				return fail(denied)
			}
			n := slices.Index(m.instances, i)
			current := &m.instances[n]
			switch change.Action {
			case "configure":
				if code := m.checkMappings(v, i, *change.Mappings); code != "" {
					return fail(code)
				}
				if !m.now().Before(p.expires) || !m.now().Before(r.Expires) {
					return fail(stale)
				}
				current.Mappings = *change.Mappings
			case "grant":
				if !v.Admin {
					return fail(denied)
				}
				current.Folder = ManagedFolder
			case "revoke":
				if !v.Admin {
					return fail(denied)
				}
				current.Folder = ""
				current.State = "revoking"
				m.revision++
				if m.engine.Remove(i.ID) != nil {
					return fail("REVOCATION_PENDING")
				}
				current.State = "stopped"
			case "start":
				if err := m.engine.Start(i); err != nil {
					m.revision++
					return fail(mappingError(err))
				}
				current.State = "running"
			case "stop":
				if m.engine.Remove(i.ID) != nil {
					return fail(unavailable)
				}
				current.State = "stopped"
			}
		}
	}
	m.revision++
	next := m.view(r)
	reply.Result.View = &next
	return reply
}
