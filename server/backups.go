package main

import (
	"crypto/sha256"
	"encoding/json"
	"net/http"
	"time"

	"github.com/Florian-Cullmann/runmybox/server/backup"
)

const backupsPath = "/api/v1/backups"

type backupReview struct {
	engine   *backup.Review
	lastHour time.Time
}

// Only the disposable launcher supplies a review. All data is generated
// locally and bounded, with no background access to shares or accounts.
func (app *service) backupRoutes(mux *http.ServeMux) {
	mux.HandleFunc("GET "+backupsPath, app.backupRequest)
	mux.HandleFunc("POST "+backupsPath+"/{action}", app.backupRequest)
}

func (app *service) backupRequest(w http.ResponseWriter, r *http.Request) {
	var req backup.Request
	if r.Method == http.MethodPost && !decodeInput(w, r, &req) {
		problem(w, 400, backup.Invalid)
		return
	}
	state, code := app.backupOperation(r, req)
	switch code {
	case "":
		w.Header().Set("Content-Type", "application/json")
		json.NewEncoder(w).Encode(state)
	case backup.Invalid:
		problem(w, 400, code)
	case "SIGN_IN_REQUIRED", "SESSION_LOCKED":
		problem(w, 401, code)
	case "INVALID_REQUEST_TOKEN", "ACCESS_DENIED":
		problem(w, 403, code)
	case backup.Changed:
		problem(w, 409, code)
	case "BACKUPS_DISABLED", backup.RestoreFailed:
		problem(w, 503, code)
	default:
		problem(w, 503, backup.Unavailable)
	}
}

func (app *service) backupOperation(r *http.Request, req backup.Request) (backup.State, string) {
	s := app.sessions
	s.mu.Lock()
	defer s.mu.Unlock()
	handle := cookie(r, authCookie)
	entry, code := app.authenticateLocked(r, handle)
	if code != "" {
		return backup.State{}, code
	}
	if !validToken(entry, r.Header.Get(csrfHeader)) {
		return backup.State{}, "INVALID_REQUEST_TOKEN"
	}
	if !app.directory.users[entry.user].admin {
		return backup.State{}, "ACCESS_DENIED"
	}
	if app.backups == nil {
		return backup.State{}, "BACKUPS_DISABLED"
	}
	if r.Method != http.MethodPost {
		return app.backups.engine.State(), ""
	}
	actor := backup.Actor{User: entry.user, Session: sha256.Sum256([]byte(handle)), Revision: app.directory.revision}
	return app.backups.engine.Apply(r.PathValue("action"), req, actor, s.now())
}

func (app *service) backupTick(now time.Time) {
	app.sessions.mu.Lock()
	defer app.sessions.mu.Unlock()
	b := app.backups
	hour := now.UTC().Truncate(time.Hour)
	if hour.After(b.lastHour) {
		b.engine.Tick(int(hour.Sub(b.lastHour).Hours()))
		b.lastHour = hour
	}
}
