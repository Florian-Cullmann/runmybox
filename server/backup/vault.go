package backup

import (
	"crypto/cipher"
	"crypto/rand"
	"os"
	"slices"
	"time"

	"github.com/Florian-Cullmann/runmybox/server/backup/internal/vault"
)

const (
	appStore = "vault"
	appScope = "Reports"
)

type AppInfo struct {
	Name        string `json:"name"`
	Revision    string `json:"revision"`
	Scope       string `json:"scope"`
	Granted     bool   `json:"granted"`
	Uploading   bool   `json:"uploading"`
	PruneFailed bool   `json:"pruneFailed,omitempty"`
}

type AccessReview struct {
	Token   string `json:"token"`
	Grant   bool   `json:"grant"`
	actor   Actor
	expires time.Time
}

type destination struct {
	binary, revision, dir    string
	original                 os.FileInfo
	box                      cipher.AEAD
	granted                  bool
	review                   *AccessReview
	worker                   *process
	ids                      []string
	pending                  *transfer
	incomplete               int
	interrupted, pruneFailed bool
}

type transfer struct {
	id        string
	remaining []byte
}

func (r *Review) appAction(action string, req Request, actor Actor, now time.Time) (State, string) {
	d := r.app
	if d == nil || req.Store != appStore {
		return State{}, Invalid
	}
	base := Request{Store: appStore}
	if action == "confirm-access" || action == "cancel-access" {
		p := d.review
		base.Token, base.Acknowledge = req.Token, action == "confirm-access"
		if p == nil || p.actor != actor || p.Token != req.Token || !now.Before(p.expires) ||
			req != base || p.Grant == d.granted {
			return State{}, Changed
		}
		d.review = nil
		if action == "cancel-access" {
			return r.State(), ""
		}
		if p.Grant {
			if d.start() != nil {
				return State{}, Unavailable
			}
			d.granted = true
		} else {
			d.granted = false
			r.stopApp()
			r.plans[appStore] = Plan{Keep: r.plans[appStore].Keep}
			delete(r.next, appStore)
		}
		return r.State(), ""
	}
	if req != base {
		return State{}, Invalid
	}
	if action == "review-grant" || action == "review-revoke" {
		grant := action == "review-grant"
		if grant == d.granted {
			return State{}, Changed
		}
		s := r.State()
		d.review = &AccessReview{rand.Text(), grant, actor, now.Add(2 * time.Minute)}
		s.Access = d.review
		return s, ""
	}
	if !d.granted {
		return State{}, Unavailable
	}
	switch action {
	case "start":
		if d.start() != nil {
			return State{}, Unavailable
		}
	case "stop":
		r.stopApp()
	case "pause-upload", "finish-upload":
		var err error
		if action == "pause-upload" {
			err = r.beginUpload()
		} else {
			err = r.finishUpload()
		}
		if err != nil {
			r.failed[appStore] = true
			return State{}, Unavailable
		}
		if action == "finish-upload" {
			r.failed[appStore] = false
		}
	default:
		return State{}, Invalid
	}
	return r.State(), ""
}

func (r *Review) stopApp() {
	r.app.stop()
	if r.pending != nil && r.pending.request.Store == appStore {
		r.pending = nil
	}
}

func (r *Review) beginUpload() error {
	d := r.app
	if d == nil || !d.granted || d.pending != nil || d.worker == nil || len(d.ids)+d.incomplete >= 160 {
		return errInvalid
	}
	raw, err := r.snapshot(appStore)
	if err != nil {
		return err
	}
	sealed := d.box.Seal(nil, nil, raw, nil)
	id, half := digest(sealed), len(sealed)/2
	d.pending = &transfer{id, sealed[half:]}
	if _, err := d.call(vault.Request{Op: vault.Begin, ID: id, Data: sealed[:half]}); err != nil {
		d.stop()
		return err
	}
	return nil
}

func (r *Review) finishUpload() error {
	d := r.app
	if d == nil || !d.granted || d.pending == nil {
		return errInvalid
	}
	p := d.pending
	_, err := d.call(vault.Request{Op: vault.Finish, ID: p.id, Data: p.remaining})
	var raw []byte
	if err == nil {
		raw, err = d.fetch(p.id)
	}
	if err == nil {
		_, err = r.decode(appStore, raw)
	}
	if err != nil {
		d.stop()
		return err
	}
	// Authoritative publication is local. Even a complete blob is untrusted
	// until the acknowledgement AND authenticated readback have succeeded.
	d.pending = nil
	d.interrupted = false
	d.ids = append([]string{p.id}, d.ids...)
	// A retention error must not turn a verified upload into a failed one.
	keep := r.plans[appStore].Keep
	d.pruneFailed = false
	for len(d.ids) > keep {
		last := len(d.ids) - 1
		if _, err := d.call(vault.Request{Op: vault.Remove, ID: d.ids[last]}); err != nil {
			d.pruneFailed = true
			break
		}
		d.ids = d.ids[:last]
	}
	return nil
}

func (d *destination) fetch(id string) ([]byte, error) {
	data, err := d.call(vault.Request{Op: vault.Get, ID: id})
	if err != nil || digest(data) != id || len(data) < d.box.Overhead() {
		return nil, errInvalid
	}
	return d.box.Open(nil, nil, data, nil)
}

func (r *Review) appHistory() (history, error) {
	d := r.app
	if !d.granted || d.ping() != nil {
		return history{Points: []Point{}, Incomplete: d.incomplete}, errInvalid
	}
	h := history{Points: []Point{}, Incomplete: d.incomplete}
	for _, id := range d.ids {
		a, err := r.read(appStore, id)
		if d.worker == nil {
			return history{Points: []Point{}, Incomplete: d.incomplete}, errInvalid
		}
		if err != nil {
			h.Corrupt++
			continue
		}
		h.Points = append(h.Points, Point{id, a.Created, covered(appStore), a.Order})
	}
	return h, nil
}

func (d *destination) read(id string) ([]byte, error) {
	if d == nil || !d.granted || !slices.Contains(d.ids, id) {
		return nil, errInvalid
	}
	return d.fetch(id)
}
