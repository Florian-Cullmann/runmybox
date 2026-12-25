package main

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"net"
	"net/http"
	"os"
	"regexp"
	"time"
)

const storagePath = "/api/v1/storage"

// No device paths, command arguments, identities or size estimates from the client.
type storageInput struct {
	Target      string `json:"target"`
	Token       string `json:"token,omitempty"`
	Acknowledge bool   `json:"acknowledge,omitempty"`
}

type storageRequest struct {
	Action  string       `json:"action"`
	Input   storageInput `json:"input"`
	Actor   string       `json:"actor"`
	Session string       `json:"session"`
	Policy  int          `json:"policy"`
	Expires int64        `json:"expires"`
}

type storageDrive struct {
	ID    string `json:"id"`
	Bytes int64  `json:"bytes"`
	Role  string `json:"role"`
}

type storageView struct {
	Phase      string         `json:"phase"`
	Health     string         `json:"health"`
	Drives     []storageDrive `json:"drives"`
	Capacity   int64          `json:"capacity"`
	Available  int64          `json:"available"`
	Projected  int64          `json:"projected"`
	Component  int64          `json:"component"`
	Offset     int64          `json:"offset"`
	Payload    int64          `json:"payload"`
	Progress   *int           `json:"progress,omitempty"`
	DurationMS int64          `json:"durationMs,omitempty"`
	Verified   int            `json:"verified,omitempty"`
}

type storageReply struct {
	View  *storageView `json:"view,omitempty"`
	Token string       `json:"token,omitempty"`
	Code  string       `json:"code,omitempty"`
}

var driveID = regexp.MustCompile(`^[A-Z]-[0-9A-F]{6}$`)

func (app *service) storageRoutes(mux *http.ServeMux) {
	mux.HandleFunc("GET "+storagePath, app.storage)
	mux.HandleFunc("POST "+storagePath+"/{action}", app.storage)
}

func (app *service) storage(w http.ResponseWriter, r *http.Request) {
	action := "status"
	var input storageInput
	if r.Method == http.MethodPost {
		action = r.PathValue("action")
		if !decodeInput(w, r, &input) || !driveID.MatchString(input.Target) ||
			(action != "review" && action != "cancel" && action != "confirm") ||
			(input.Token == "") != (action == "review") || len(input.Token) > 128 ||
			input.Acknowledge != (action == "confirm") {
			problem(w, 400, "INVALID_REQUEST")
			return
		}
	}
	reply := app.storageOperation(r, action, input)
	switch reply.Code {
	case "":
		if reply.View == nil || (reply.Token != "") != (action == "review") {
			problem(w, 503, "STORAGE_UNAVAILABLE")
			return
		}
		w.Header().Set("Content-Type", "application/json")
		json.NewEncoder(w).Encode(reply)
	case "SIGN_IN_REQUIRED", "SESSION_LOCKED":
		problem(w, 401, reply.Code)
	case "INVALID_REQUEST_TOKEN", "ACCESS_DENIED":
		problem(w, 403, reply.Code)
	case "REVIEW_EXPIRED", "STORAGE_CHANGED", "INSUFFICIENT_WORKSPACE":
		problem(w, 409, reply.Code)
	case "STORAGE_DISABLED":
		problem(w, 503, reply.Code)
	default:
		problem(w, 503, "STORAGE_UNAVAILABLE")
	}
}

func (app *service) storageOperation(r *http.Request, action string, input storageInput) storageReply {
	s := app.sessions
	s.mu.Lock()
	defer s.mu.Unlock()
	handle := cookie(r, authCookie)
	entry, code := app.authenticateLocked(r, handle)
	if code != "" {
		return storageReply{Code: code}
	}
	if !validToken(entry, r.Header.Get(csrfHeader)) {
		return storageReply{Code: "INVALID_REQUEST_TOKEN"}
	}
	if !app.directory.users[entry.user].admin {
		return storageReply{Code: "ACCESS_DENIED"}
	}
	if app.storageCall == nil {
		return storageReply{Code: "STORAGE_DISABLED"}
	}
	return app.callStorageLocked(handle, entry, action, input)
}

// The health check shares the authorized, read-only status call and channel lock.
func (app *service) callStorageLocked(handle string, entry session, action string, input storageInput) storageReply {
	digest := sha256.Sum256([]byte(handle))
	return app.storageCall(storageRequest{Action: action, Input: input, Actor: entry.user,
		Session: hex.EncodeToString(digest[:]), Policy: app.directory.revision, Expires: entry.expires().Unix()})
}

// One private socket pair in the isolated review. Only short authorization and
// status exchanges run under the session lock. The helper owns the long job.
func storageChannel(fd uintptr) (func(storageRequest) storageReply, error) {
	file := os.NewFile(fd, "storage-helper")
	defer file.Close()
	conn, err := net.FileConn(file)
	if err != nil {
		return nil, err
	}
	enc, dec := json.NewEncoder(conn), json.NewDecoder(conn)
	return func(req storageRequest) storageReply {
		var reply storageReply
		if conn.SetDeadline(time.Now().Add(3*time.Second)) != nil || enc.Encode(req) != nil || dec.Decode(&reply) != nil {
			conn.Close()
			return storageReply{Code: "STORAGE_UNAVAILABLE"}
		}
		return reply
	}, nil
}
