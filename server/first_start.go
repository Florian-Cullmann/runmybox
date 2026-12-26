package main

import (
	"crypto/hmac"
	"crypto/rand"
	"errors"
	"io/fs"
	"net/http"
	"os"
	"time"
)

const setupPath = sessionPath + "/setup"

type firstStart struct {
	path, code string
	expires    time.Time
}

type setupInput struct {
	Code, Username, Password string
}

// Only an explicit local initialization may issue a code. Do not create any
// state until the operator claims the server, so a restart can rotate an
// unused code without ever interpreting missing account data as first boot.
func accountService(site fs.FS, path string, initialize bool) (*service, error) {
	d := &directory{}
	if initialize {
		if _, err := os.Lstat(path); !errors.Is(err, os.ErrNotExist) {
			return nil, errAccountState
		}
	} else {
		var err error
		d, err = openAccounts(path, false)
		if err != nil {
			return nil, err
		}
	}
	app, err := desktopService(site, localOrigin, d)
	if err != nil {
		d.close()
		return nil, err
	}
	if initialize {
		app.sessions.setup = &firstStart{path: path, code: rand.Text(), expires: app.sessions.now().Add(10 * time.Minute)}
	}
	return app, nil
}

func (s *sessions) setupPending() bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.setup != nil
}

func (app *service) setupAdministrator(w http.ResponseWriter, r *http.Request) {
	var input setupInput
	if !decodeInput(w, r, &input) {
		problem(w, 400, "INVALID_REQUEST")
		return
	}
	handle, entry, code := app.claim(cookie(r, loginCookie), r.Header.Get(csrfHeader), input)
	app.loginResponse(w, handle, entry, code)
}

func (app *service) claim(handle, token string, input setupInput) (string, session, string) {
	s := app.sessions
	s.mu.Lock()
	defer s.mu.Unlock()
	first := s.setup
	if first == nil {
		return "", session{}, "SETUP_CLOSED"
	}
	if !s.now().Before(first.expires) {
		return "", session{}, "SETUP_EXPIRED"
	}
	entry, ok := s.lookup(handle)
	if !ok || entry.user != "" || !validToken(entry, token) {
		return "", session{}, "INVALID_REQUEST_TOKEN"
	}
	if !s.attempt() {
		return "", session{}, "TOO_MANY_ATTEMPTS"
	}
	if !hmac.Equal([]byte(input.Code), []byte(first.code)) {
		return "", session{}, "SIGN_IN_FAILED"
	}
	s.attempts--
	if !validCredentials(input.Username, input.Password) {
		return "", session{}, "INVALID_REQUEST"
	}

	// Consume before touching disk. A failure requires local intervention.
	// Mkdir is the second, cross-process exclusion boundary.
	s.setup = nil
	d, err := initializeAdmin(first.path, input.Username, input.Password)
	if err != nil {
		if app.directory.onFailure != nil {
			app.directory.onFailure()
		}
		return "", session{}, "ACCESS_UNAVAILABLE"
	}
	d.onFailure = app.directory.onFailure
	*app.directory = *d
	clear(s.active)
	fresh, auth := s.issue(d.users[input.Username])
	return fresh, auth, ""
}

func initializeAdmin(path, name, password string) (*directory, error) {
	d, err := openAccounts(path, true)
	if err != nil {
		return nil, err
	}
	if d.createUser(name, password) != "" {
		d.close()
		return nil, errAccountState
	}
	d.users[name].admin = true
	if d.persist() != "" {
		d.close()
		return nil, errAccountState
	}
	return d, nil
}
