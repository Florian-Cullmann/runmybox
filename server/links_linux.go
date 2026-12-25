package main

import (
	"crypto/rand"
	"crypto/sha256"
	"encoding/json"
	"io"
	"net/http"
	"slices"
	"strings"
	"time"
)

const linksURL = "/api/v1/links"

// All link, session, policy and backing-tree changes use sessions.mu.
// The zero value denies sharing. Disabling it destroys all published grants.
type linkPolicy struct {
	enabled bool
	version uint64
	active  []*guestLink
}

type linkTarget struct {
	Mode, Share, Folder, ID, Name, Revision string
}

type linkRequest struct {
	Target   linkTarget
	Minutes  int
	Password string
}

type linkSummary struct {
	ID        string    `json:"id,omitempty"` // Revocation handle only.
	Mode      string    `json:"mode"`
	Path      string    `json:"path"`
	ExpiresAt time.Time `json:"expiresAt"`
}

type guestLink struct {
	summary      linkSummary
	target       linkTarget
	actor        string
	epoch, moves uint64
	digest       [sha256.Size]byte
	content      [sha256.Size]byte
	salt         string
	verifier     []byte
	attempts     int
	retryAt      time.Time
}

type linkReview struct {
	linkSummary
	Token             string `json:"token"`
	link              *guestLink
	deadline          time.Time
	directoryRevision int
	version           uint64
	folderRevision    string
}

type linkSettings struct {
	Enabled bool          `json:"enabled"`
	Version uint64        `json:"version"`
	Links   []linkSummary `json:"links"`
}

type setSharing struct {
	Enabled *bool
	Version uint64
}

type revokeLink struct{ ID string }

func (s *shareStore) linkRoutes(mux *http.ServeMux) {
	mux.HandleFunc("GET "+linksURL, s.manageLinks)
	for _, op := range []string{"policy", "review", "cancel", "confirm", "revoke"} {
		mux.HandleFunc("POST "+linksURL+"/"+op, s.manageLinks)
	}
	mux.HandleFunc("GET /guest", func(w http.ResponseWriter, r *http.Request) {
		// Static shell only. The fragment never reaches this handler.
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		io.WriteString(w, s.app.index)
	})
	mux.HandleFunc("POST "+guestURL+"/read", s.guest)
	mux.HandleFunc("POST "+guestURL+"/upload", s.guest)
}

func (s *shareStore) manageLinks(w http.ResponseWriter, r *http.Request) {
	var input any
	switch r.URL.Path {
	case linksURL + "/policy":
		input = &setSharing{}
	case linksURL + "/review":
		input = &linkRequest{}
	case linksURL + "/revoke":
		input = &revokeLink{}
	case linksURL + "/cancel", linksURL + "/confirm":
		input = &decision{}
	}
	if input != nil && !decodeInput(w, r, input) {
		fileProblem(w, 400)
		return
	}
	result, status := s.changeLinks(r, input)
	if status != 200 {
		fileProblem(w, status)
	} else if result == nil {
		w.WriteHeader(204)
	} else {
		w.Header().Set("Content-Type", "application/json")
		json.NewEncoder(w).Encode(result)
	}
}

func (s *shareStore) changeLinks(r *http.Request, input any) (any, int) {
	sessions := s.app.sessions
	sessions.mu.Lock()
	defer sessions.mu.Unlock()
	actor, status := s.caller(r)
	if status != 200 {
		return nil, status
	}
	user := s.app.directory.users[actor]
	if user == nil || !user.admin {
		return nil, 403
	}
	policy := &s.links
	handle := cookie(r, authCookie)
	entry := sessions.active[handle]
	now := sessions.now()
	switch op := input.(type) {
	case *setSharing:
		if op.Enabled == nil || op.Version != policy.version {
			return nil, 409
		}
		policy.enabled = *op.Enabled
		policy.version++
		if !policy.enabled {
			policy.active = nil
		}
	case *revokeLink:
		policy.active = slices.DeleteFunc(policy.active, func(l *guestLink) bool { return l.summary.ID == op.ID })
	case *linkRequest:
		if !policy.enabled {
			return nil, 403
		}
		review, status := s.reviewLink(user, *op, now)
		if status != 200 {
			return nil, status
		}
		entry.files.link = review
		sessions.active[handle] = entry
		return review, 200
	case *decision:
		review := entry.files.link
		if review == nil || review.Token != op.Token {
			return nil, 409
		}
		entry.files.link = nil
		sessions.active[handle] = entry
		if r.URL.Path == linksURL+"/cancel" {
			return nil, 200
		}
		link := review.link
		folder, _ := s.resolveLink(link)
		if folder == nil || link.actor != actor || !now.Before(review.deadline) || policy.version != review.version ||
			review.directoryRevision != s.app.directory.revision || folder.revision != review.folderRevision && link.target.Mode == "upload" {
			return nil, 409
		}
		s.pruneLinks()
		if len(policy.active) >= maxEntries {
			return nil, 507
		}
		secret := rand.Text()
		link.digest = sha256.Sum256([]byte(secret))
		link.summary.ID = rand.Text()
		policy.active = append(policy.active, link)
		return map[string]string{"secret": secret}, 200
	}
	s.pruneLinks()
	result := linkSettings{Enabled: policy.enabled, Version: policy.version, Links: []linkSummary{}}
	for _, link := range policy.active {
		result.Links = append(result.Links, link.summary)
	}
	return result, 200
}

func (s *shareStore) pruneLinks() {
	s.links.active = slices.DeleteFunc(s.links.active, func(link *guestLink) bool {
		folder, _ := s.resolveLink(link)
		return folder == nil
	})
}

func (s *shareStore) reviewLink(user *account, req linkRequest, now time.Time) (*linkReview, int) {
	t := req.Target
	if req.Minutes < 1 || req.Minutes > 7*24*60 || len([]rune(req.Password)) < 15 || len(req.Password) > 512 || strings.TrimSpace(req.Password) == "" ||
		(t.Mode != "read" && t.Mode != "upload") || (t.Mode == "upload" && (t.ID != "" || t.Name != "" || t.Revision != "")) {
		return nil, 400
	}
	folder := s.findDirectory(t.Share, t.Folder)
	if folder == nil {
		return nil, 404
	}
	link := &guestLink{target: t, actor: user.name, epoch: user.grantEpoch, moves: folder.moves,
		summary: linkSummary{Mode: t.Mode, ExpiresAt: now.Add(time.Duration(req.Minutes) * time.Minute)}}
	checked, doc := s.resolveLink(link)
	if checked == nil {
		return nil, 404
	}
	path := ""
	for dir := folder; dir.parent != nil; dir = dir.parent {
		path = " / " + dir.name + path
	}
	link.summary.Path = t.Share + path
	if t.Mode == "read" {
		link.summary.Path += " / " + t.Name
		data, err := s.linkBytes(doc)
		if err != nil {
			return nil, 404
		}
		link.content = sha256.Sum256(data)
	}
	link.salt = rand.Text()
	link.verifier = derivePassword(link.salt, req.Password)
	return &linkReview{linkSummary: link.summary, Token: rand.Text(), link: link,
		deadline: now.Add(2 * time.Minute), version: s.links.version, directoryRevision: s.app.directory.revision,
		folderRevision: folder.revision}, 200
}

// A link delegates only the reviewed operation. Never follow a move, a
// replacement at the old name, an active writer or a later saved version.
func (s *shareStore) resolveLink(link *guestLink) (*share, *document) {
	user := s.app.directory.users[link.actor]
	if !s.links.enabled || !s.app.sessions.now().Before(link.summary.ExpiresAt) ||
		user == nil || !user.admin || user.grantEpoch != link.epoch {
		return nil, nil
	}
	t := link.target
	folder := s.findDirectory(t.Share, t.Folder)
	if !s.allowed(link.actor, folder, t.Mode == "upload") || folder.moves != link.moves {
		return nil, nil
	}
	if t.Mode == "upload" {
		return folder, nil
	}
	doc := folder.files[t.Name]
	if doc == nil || doc.id != t.ID || doc.revision != t.Revision || doc.writer != 0 {
		return nil, nil
	}
	if _, err := s.info(doc); err != nil {
		return nil, nil
	}
	return folder, doc
}
