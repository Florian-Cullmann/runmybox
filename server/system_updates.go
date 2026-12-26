package main

import (
	"archive/zip"
	"crypto/rand"
	"crypto/sha256"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"strconv"
	"time"

	"github.com/Florian-Cullmann/runmybox/server/update"
)

const updatesPath = "/api/v1/system/updates"

var reviewBuild string // linked into each unprivileged review executable
var errUpdateRestart = errors.New("system restart approved")

type systemReview struct {
	media     *update.Media
	running   uint32
	restart   chan struct{}
	uploading chan struct{}
	pending   *approval
	installed bool
}

func (s *systemReview) version() string { return update.Version(s.running) }

type proposal struct {
	Target string `json:"target"`
	Digest string `json:"sha256"`
	Size   int    `json:"size"`
	Token  string `json:"token"`
}
type approval struct {
	proposal
	session  [32]byte
	actor    string
	revision int
	expires  time.Time
	raw      []byte
}

// Only the isolated deployment build attaches shares to a signed release.
var systemProjection func(*service) (func(), error)

func runSystem(path string, initialize bool) error {
	build, err := strconv.ParseUint(reviewBuild, 10, 32)
	if err != nil || build == 0 {
		return update.Unavailable
	}
	self, err := os.Executable()
	if err != nil {
		return update.Unavailable
	}
	site, err := zip.OpenReader(filepath.Join(filepath.Dir(self), "desktop.zip"))
	if err != nil {
		return update.Unavailable
	}
	defer site.Close()
	key, err := os.ReadFile("boot.pub")
	if err != nil {
		return update.Unavailable
	}
	m, err := update.Open("media", key)
	if err != nil {
		return err
	}
	defer m.Close()
	system := &systemReview{media: m, running: uint32(build), restart: make(chan struct{}), uploading: make(chan struct{}, 1)}
	return runAccounts(site, path, initialize, true, system)
}

func (app *service) updateRoutes(mux *http.ServeMux) {
	mux.HandleFunc("GET "+updatesPath, app.systemUpdate)
	for _, op := range []string{"review", "install", "cancel"} {
		mux.HandleFunc("POST "+updatesPath+"/"+op, app.systemUpdate)
	}
}

// Caller holds the session lock. Check again after reading the body so
// authorization can change while a file is being uploaded.
func (app *service) updateAdmin(r *http.Request) (session, string) {
	entry, code := app.authenticateLocked(r, cookie(r, authCookie))
	if code != "" {
		return session{}, code
	}
	if !validToken(entry, r.Header.Get(csrfHeader)) || !app.directory.users[entry.user].admin {
		return session{}, "ACCESS_DENIED"
	}
	if app.updates == nil {
		return session{}, "UPDATES_DISABLED"
	}
	if app.updates.installed {
		return session{}, "UPDATE_CHANGED"
	}
	return entry, ""
}

func (app *service) systemUpdate(w http.ResponseWriter, r *http.Request) {
	var raw []byte
	var input struct {
		Token string `json:"token"`
	}
	if r.URL.Path == updatesPath+"/review" {
		app.sessions.mu.Lock()
		_, code := app.updateAdmin(r)
		// Choosing another file also cancels this session's previous approval,
		// even when the new upload is incomplete or invalid.
		if code == "" && app.updates.pending != nil && app.updates.pending.session == sha256.Sum256([]byte(cookie(r, authCookie))) {
			app.updates.pending = nil
		}
		app.sessions.mu.Unlock()
		if code != "" {
			updateError(w, code)
			return
		}
		select {
		case app.updates.uploading <- struct{}{}:
			defer func() { <-app.updates.uploading }()
		default:
			updateError(w, "UPDATE_CHANGED")
			return
		}
		if r.Header.Get("Content-Type") != "application/octet-stream" || r.ContentLength > update.MaxSize {
			updateError(w, "INVALID_PACKAGE")
			return
		}
		data, err := io.ReadAll(http.MaxBytesReader(w, r.Body, update.MaxSize))
		if err != nil || len(data) == 0 {
			updateError(w, "INVALID_PACKAGE")
			return
		}
		raw = data
	} else if r.Method == http.MethodPost && (!decodeInput(w, r, &input) || input.Token == "") {
		updateError(w, "INVALID_REQUEST")
		return
	}
	result, code := app.updateOperation(r, raw, input.Token)
	if code != "" {
		updateError(w, code)
		return
	}
	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(result)
	if r.URL.Path == updatesPath+"/install" {
		// serveAccounts drains the accepted response before yielding to the loader.
		close(app.updates.restart)
	}
}

func updateError(w http.ResponseWriter, code string) {
	status := 400
	switch code {
	case "SIGN_IN_REQUIRED", "SESSION_LOCKED":
		status = 401
	case "INVALID_REQUEST_TOKEN", "ACCESS_DENIED":
		status = 403
	case "UPDATE_CHANGED", "WRONG_VERSION", "INCOMPATIBLE":
		status = 409
	case "NOT_ENOUGH_SPACE":
		status = 507
	case "UPDATES_DISABLED", "ACCESS_UNAVAILABLE", "UPDATE_UNAVAILABLE":
		status = 503
	}
	problem(w, status, code)
}

func (app *service) updateOperation(r *http.Request, raw []byte, token string) (any, string) {
	app.sessions.mu.Lock()
	defer app.sessions.mu.Unlock()
	entry, code := app.updateAdmin(r)
	if code != "" {
		return nil, code
	}
	s := app.updates
	now := app.sessions.now()
	if s.pending != nil && !now.Before(s.pending.expires) {
		s.pending = nil
	}
	if r.URL.Path == updatesPath {
		state, err := s.media.Current(s.running)
		if err != nil {
			return nil, err.Error()
		}
		return state, ""
	}
	sessionID := sha256.Sum256([]byte(cookie(r, authCookie)))
	if r.URL.Path == updatesPath+"/review" {
		rel, err := s.media.Inspect(s.running, raw)
		if err != nil {
			return nil, err.Error()
		}
		s.pending = &approval{
			proposal: proposal{update.Version(rel.Version), rel.Digest, len(raw), rand.Text()},
			session:  sessionID, actor: entry.user, revision: app.directory.revision, expires: now.Add(2 * time.Minute), raw: raw,
		}
		return s.pending.proposal, ""
	}
	a := s.pending
	if a == nil || a.Token != token || a.session != sessionID || a.actor != entry.user || a.revision != app.directory.revision {
		return nil, "UPDATE_CHANGED"
	}
	s.pending = nil
	if r.URL.Path == updatesPath+"/cancel" {
		return struct{}{}, ""
	}
	if app.directory.store != nil && !app.directory.store.unchanged() {
		return nil, app.directory.failStorage()
	}
	if err := s.media.Install(s.running, a.raw, a.Digest); err != nil {
		return nil, err.Error()
	}
	s.installed = true
	return map[string]bool{"restarting": true}, ""
}
