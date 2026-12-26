package containers

import (
	"encoding/json"
	"strings"
	"time"
)

// StoreCommand deliberately has no fields for an image, folder, permissions,
// principal or definition. These are resolved inside the private helper.
type StoreCommand struct {
	Action   string `json:"action"`
	Package  string `json:"package,omitempty"`
	Offer    string `json:"offer,omitempty"`
	Interval string `json:"interval,omitempty"`
	Token    string `json:"token,omitempty"`
}

func (c *StoreCommand) UnmarshalJSON(data []byte) error {
	return object(data, map[string]any{"action": &c.Action, "package": &c.Package, "offer": &c.Offer, "interval": &c.Interval, "token": &c.Token})
}

// The store helper has an exclusive Manager. Only the trusted adapter can
// submit a resolved definition. The custom installer cannot invoke this path.
func (m *Manager) StoreStatus(r Request) (Result, int) {
	r.Command = Command{Action: "status"}
	return m.Handle(r).Result, m.revision
}

// DeployReviewed starts a new service without replacing any existing record.
// Store identities come from a signed package, within the same guest UID pool.
func (m *Manager) DeployReviewed(r Request, i Instance, revision int, until time.Time) string {
	status, current := m.StoreStatus(r)
	if status.Code != "" {
		return status.Code
	}
	v := *status.View
	if !v.Installer || (i.Folder != "" && (!v.Admin || i.Folder != ManagedFolder)) {
		return denied
	}
	if current != revision || i.ID == "" || i.Owner != r.Actor || i.UID < 61001 || i.UID > 61008 ||
		!strings.HasPrefix(i.Definition.Services.App.Image, "sha256:") || i.Revision != i.Definition.Revision() {
		return stale
	}
	for _, existing := range m.instances {
		if existing.ID == i.ID || existing.UID == i.UID {
			return "IDENTITY_BUSY"
		}
	}
	raw, _ := json.Marshal(i.Definition)
	if _, code := m.review(Command{Action: "install", Definition: string(raw)}, r, v); code != "" {
		return code
	}
	if !m.now().Before(r.Expires) || !m.now().Before(until) {
		return stale
	}
	if m.engine.Start(i) != nil {
		// If even absence cannot be verified, reserve the identity and
		// expose pending cleanup. Never retry or forget a possible reader.
		if m.engine.Remove(i.ID) == nil {
			return "START_FAILED"
		}
		i.State = "revoking"
		i.Folder = ""
		m.instances = append(m.instances, i)
		m.revision++
		return "REVOCATION_PENDING"
	}
	i.State = "running"
	m.instances = append(m.instances, i)
	m.revision++
	return ""
}
