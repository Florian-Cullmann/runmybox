package main

import (
	"crypto/hmac"
	"crypto/pbkdf2"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"strings"
	"sync"
	"time"

	"github.com/Florian-Cullmann/runmybox/server/terminal"
)

// Local accounts are independent of Linux logins.
type account struct {
	name, salt     string
	verifier       []byte
	desktop, admin bool
	tools          operatorRights
	home           folder
	layout         desktopLayout
	grantEpoch     uint64 // Never revive an open file handle after revocation.
}

func newAccount(name, password string, home folder) *account {
	a := &account{name: name, salt: rand.Text(), desktop: true, home: home}
	a.verifier = derivePassword(a.salt, password)
	return a
}

func derivePassword(salt, password string) []byte {
	// Fixed salt size and key length satisfy the PBKDF2 parameter constraints.
	key, err := pbkdf2.Key(sha256.New, password, []byte(salt), 600_000, 32)
	if err != nil {
		panic(err)
	}
	return key
}

const (
	loginTTL    = 5 * time.Minute
	idleTTL     = 30 * time.Minute
	absoluteTTL = 8 * time.Hour
)

type session struct {
	user, csrf     string
	owner          *account
	idle, deadline time.Time
	pending        *confirmation
	files          fileActions
	terminal       *terminal.Reference
	locked         bool
}

func (s session) expires() time.Time {
	if s.idle.Before(s.deadline) {
		return s.idle
	}
	return s.deadline
}

type sessions struct {
	mu     sync.Mutex
	setup  *firstStart
	key    []byte
	active map[string]session
	now    func() time.Time
	// Bound password verification work across the service
	// even if the caller changes usernames or requests a new login cookie.
	attempts int
	retryAt  time.Time
}

func newSessions() *sessions {
	return &sessions{key: []byte(rand.Text()), active: make(map[string]session), now: time.Now}
}

// Callers hold mu. No sign-out path may leave a running terminal behind.
func (s *sessions) removeLocked(handle string) {
	s.active[handle].terminal.Close()
	delete(s.active, handle)
}

func (s *sessions) signature(id string) string {
	mac := hmac.New(sha256.New, s.key)
	mac.Write([]byte(id))
	return base64.RawURLEncoding.EncodeToString(mac.Sum(nil))
}

// All access to active and the login budget is under mu. A valid signature
// alone never establishes a session after logout, expiry or restart.
func (s *sessions) lookup(handle string) (session, bool) {
	id, tag, ok := strings.Cut(handle, ".")
	if !ok || !hmac.Equal([]byte(s.signature(id)), []byte(tag)) {
		return session{}, false
	}
	entry, ok := s.active[handle]
	if !ok || !s.now().Before(entry.expires()) {
		s.removeLocked(handle)
		return session{}, false
	}
	return entry, true
}

// A lock form and a protected request must still refer to the exact account
// that signed in, even after a replacement with an identical name.
func (s *sessions) lookupOwner(handle string, d *directory) (session, bool) {
	entry, ok := s.lookup(handle)
	if !ok || entry.owner == nil {
		return session{}, false
	}
	if d.users[entry.user] != entry.owner {
		s.removeLocked(handle)
		return session{}, false
	}
	return entry, true
}

func (s *sessions) issue(owner *account) (string, session) {
	now := s.now()
	id := rand.Text()
	handle := id + "." + s.signature(id)
	entry := session{owner: owner, csrf: rand.Text(), idle: now.Add(idleTTL), deadline: now.Add(absoluteTTL)}
	if owner == nil {
		entry.deadline = now.Add(loginTTL)
	} else {
		entry.user = owner.name
	}
	s.active[handle] = entry
	return handle, entry
}

func (s *sessions) loginPage(existing, previous string, d *directory) (string, session, bool) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if entry, ok := s.lookupOwner(previous, d); ok && entry.locked {
		return "", entry, true
	}
	if entry, ok := s.lookup(existing); ok && entry.user == "" {
		return existing, entry, true
	}
	// Avoid unbounded growth from anonymous page loads.
	for id, entry := range s.active {
		if !s.now().Before(entry.expires()) {
			s.removeLocked(id)
		}
	}
	if len(s.active) >= 512 {
		return "", session{}, false
	}
	handle, entry := s.issue(nil)
	return handle, entry, true
}

type credentials struct {
	Username string
	Password string
}

// Callers hold mu. A successful attempt refunds only its own slot.
func (s *sessions) attempt() bool {
	now := s.now()
	if !now.Before(s.retryAt) {
		s.attempts = 0
		s.retryAt = now.Add(time.Minute)
	}
	if s.attempts >= 5 {
		return false
	}
	s.attempts++
	return true
}

func (s *sessions) signIn(handle, token, previous string, input credentials, d *directory) (string, session, string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if d.unavailable() {
		return "", session{}, "ACCESS_UNAVAILABLE"
	}
	// A lock form is bound to the original handle. A stale login form
	// cannot switch accounts while locked, even with a valid login cookie.
	current, _ := s.lookupOwner(previous, d)
	if current.locked {
		if input.Username != "" || !validToken(current, token) {
			return "", session{}, "INVALID_REQUEST_TOKEN"
		}
		input.Username = current.user
	} else if entry, ok := s.lookup(handle); !ok || entry.user != "" || input.Username == "" || !validToken(entry, token) {
		return "", session{}, "INVALID_REQUEST_TOKEN"
	}
	if !s.attempt() {
		return "", session{}, "TOO_MANY_ATTEMPTS"
	}
	a := d.authenticateAccount(input.Username, input.Password)
	if a == nil {
		return "", session{}, "SIGN_IN_FAILED"
	}
	s.attempts-- // A successful login must not reset other users' failures.
	if !current.locked {
		s.removeLocked(handle)
	}
	s.removeLocked(previous)
	fresh, auth := s.issue(a)
	return fresh, auth, ""
}

func validToken(entry session, token string) bool {
	return token != "" && hmac.Equal([]byte(entry.csrf), []byte(token))
}

func (d *directory) authenticateAccount(username, password string) *account {
	a, known := d.users[username]
	if !known {
		// Do the same work even with no accounts or no fixture users.
		a = &account{salt: rand.Text(), verifier: make([]byte, sha256.Size)}
	}
	if !hmac.Equal(derivePassword(a.salt, password), a.verifier) || !known || !a.desktop {
		return nil
	}
	return a
}
