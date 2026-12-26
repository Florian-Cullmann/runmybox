package main

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"net/http"
	"slices"

	"github.com/Florian-Cullmann/runmybox/server/containers"
)

const containersPath = "/api/v1/containers"

func (app *service) containers(w http.ResponseWriter, r *http.Request) {
	cmd := containers.Command{Action: "status"}
	if r.Method == http.MethodPost {
		cmd = containers.Command{}
		if !decodeLimited(w, r, &cmd, 8192) || cmd.Action == "status" {
			problem(w, 400, "INVALID_REQUEST")
			return
		}
	}
	res := app.containerOperation(r, cmd)
	switch res.Code {
	case "":
		w.Header().Set("Content-Type", "application/json")
		json.NewEncoder(w).Encode(res)
	case "SIGN_IN_REQUIRED", "SESSION_LOCKED":
		problem(w, 401, res.Code)
	case "INVALID_REQUEST_TOKEN", "ACCESS_DENIED":
		problem(w, 403, res.Code)
	case "INVALID_DEFINITION", "INVALID_REQUEST", "INVALID_MAPPING":
		problem(w, 400, res.Code)
	case "REVIEW_EXPIRED", "IMAGE_UNAVAILABLE", "GUEST_FULL", "PORT_BUSY", "STORAGE_UNAVAILABLE":
		problem(w, 409, res.Code)
	default:
		problem(w, 503, res.Code)
	}
}

// Like account changes, serialize authorization and execution with logout,
// desktop lock and membership changes. Never send a cookie to the helper.
func (app *service) containerOperation(r *http.Request, c containers.Command) containers.Result {
	s := app.sessions
	s.mu.Lock()
	defer s.mu.Unlock()
	handle := cookie(r, authCookie)
	req, code := app.containerRequestLocked(r, handle)
	if code != "" {
		return containers.Result{Code: code}
	}
	if app.containerCall == nil {
		return containers.Result{Code: "CONTAINERS_DISABLED"}
	}
	req.Command = c
	reply := app.containerCall(req)
	for id, other := range s.active {
		if slices.Contains(reply.SignOut, other.user) {
			delete(s.active, id)
		}
	}
	if _, ok := s.active[handle]; !ok {
		return containers.Result{Code: "SIGN_IN_REQUIRED"}
	}
	return reply.Result
}

// Both private helpers receive the same authenticated identity and current
// membership snapshot. Callers hold the session lock until execution ends.
func (app *service) containerRequestLocked(r *http.Request, handle string) (containers.Request, string) {
	entry, code := app.authenticateLocked(r, handle)
	if code != "" {
		return containers.Request{}, code
	}
	if !validToken(entry, r.Header.Get(csrfHeader)) {
		return containers.Request{}, "INVALID_REQUEST_TOKEN"
	}
	return app.containerPrincipal(entry, handle), ""
}

func (app *service) containerPrincipal(entry session, handle string) containers.Request {
	d := app.directory
	digest := sha256.Sum256([]byte(handle))
	req := containers.Request{Actor: entry.user, Session: hex.EncodeToString(digest[:]), Expires: entry.expires(), Directory: d.revision}
	for name, a := range d.users {
		if a.desktop {
			req.Users = append(req.Users, name)
		}
	}
	slices.Sort(req.Users)
	for _, g := range d.groups {
		req.Groups = append(req.Groups, containers.Group{ID: g.Folder.ID, Name: g.Folder.Name, Members: g.Members})
	}
	return req
}
