package main

import (
	"encoding/json"
	"errors"
	"net/http"
	"slices"
)

const accessPath = "/api/v1/access"

type createUserInput struct {
	Name     string
	Password string
}
type createGroupInput struct{ Name string }
type decision struct{ Token string }

func (app *service) accessRoutes(mux *http.ServeMux) {
	mux.HandleFunc("GET "+accessPath, app.access)
	mux.HandleFunc("GET "+accessPath+"/folders/{id}", app.access)
	for _, op := range []string{"users", "groups", "review", "confirm", "cancel"} {
		mux.HandleFunc("POST "+accessPath+"/"+op, app.access)
	}
}

func (app *service) access(w http.ResponseWriter, r *http.Request) {
	var input any
	if r.Method == http.MethodPost {
		switch r.URL.Path {
		case accessPath + "/users":
			input = &createUserInput{}
		case accessPath + "/groups":
			input = &createGroupInput{}
		case accessPath + "/review":
			input = &change{}
		case accessPath + "/confirm", accessPath + "/cancel":
			input = &decision{}
		}
		if input == nil || !decodeInput(w, r, input) {
			problem(w, 400, "INVALID_REQUEST")
			return
		}
	}
	result, code := app.accessOperation(r, input)
	if code != "" {
		status := 400
		switch code {
		case "SIGN_IN_REQUIRED", "SESSION_LOCKED":
			status = 401
		case "INVALID_REQUEST_TOKEN", "ACCESS_DENIED":
			status = 403
		case "NOT_FOUND":
			status = 404
		case "REVIEW_EXPIRED", "NAME_TAKEN":
			status = 409
		case "ACCESS_UNAVAILABLE":
			status = 503
		}
		problem(w, status, code)
		return
	}
	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(result)
}

// Recheck the actor under the same lock used for policy commits and session
// invalidation. Do not hold it while reading a request or writing a response.
func (app *service) accessOperation(r *http.Request, input any) (any, string) {
	s, d := app.sessions, app.directory
	handle := cookie(r, authCookie)
	s.mu.Lock()
	defer s.mu.Unlock()
	entry, code := app.authenticateLocked(r, handle)
	if code != "" {
		return nil, code
	}
	actor := d.users[entry.user]
	if input == nil {
		// A tab may still be showing the previous account after another tab signs in.
		if token := r.Header.Get(csrfHeader); token != "" && !validToken(entry, token) {
			return nil, "INVALID_REQUEST_TOKEN"
		}
		if id := r.PathValue("id"); id != "" {
			note, err := d.read(actor, id)
			if errors.Is(err, errHidden) {
				return nil, "NOT_FOUND"
			}
			if err != nil {
				return nil, "ACCESS_UNAVAILABLE"
			}
			return map[string]string{"text": note}, ""
		}
		return d.overview(actor), ""
	}
	if !actor.admin {
		return nil, "ACCESS_DENIED"
	}
	switch op := input.(type) {
	case *createUserInput:
		code = d.createUser(op.Name, op.Password)
	case *createGroupInput:
		code = d.createGroup(op.Name)
	case *change:
		pending, errCode := d.review(*op, s.now())
		if errCode != "" {
			return nil, errCode
		}
		// Keep one live review per session. A newer preview supersedes the old one.
		entry.pending = pending
		s.active[handle] = entry
		return pending, ""
	case *decision:
		pending := entry.pending
		if pending == nil || pending.Token != op.Token {
			return nil, "REVIEW_EXPIRED"
		}
		entry.pending = nil
		s.active[handle] = entry
		if r.URL.Path == accessPath+"/cancel" {
			return d.overview(actor), ""
		}
		if !s.now().Before(pending.expires) || d.revision != pending.change.Revision {
			return nil, "REVIEW_EXPIRED"
		}
		d.apply(pending.change)
		for _, name := range pending.Lose {
			a := d.users[name]
			a.grantEpoch++
			if !a.desktop {
				s.revokeToolsLocked(a, a.tools)
			}
		}
		for id, other := range s.active {
			if slices.Contains(pending.Lose, other.user) {
				delete(s.active, id)
			}
		}
	default:
		return nil, "INVALID_REQUEST"
	}
	if code != "" {
		return nil, code
	}
	if code := d.persist(); code != "" {
		return nil, code
	}
	if _, ok := s.active[handle]; !ok {
		return map[string]bool{"signedOut": true}, ""
	}
	return d.overview(actor), ""
}
