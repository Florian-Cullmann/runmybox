package main

import (
	"encoding/json"
	"net/http/httptest"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"sync"
	"testing"
	"time"
)

func firstReview(t *testing.T, path string) *review {
	t.Helper()
	app, err := accountService(testSite(), path, true)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(app.directory.close)
	r := &review{t, app, app.handler(), time.Now()}
	app.sessions.now = func() time.Time { return r.now }
	return r
}

func (r *review) setupTicket() ticket {
	r.Helper()
	res := r.check(request("GET", "/login", ticket{}, ""), 200)
	body := res.Body.String()
	match := regexp.MustCompile(`name="runmybox-setup" content="([^"]+)"`).FindStringSubmatch(body)
	if len(match) != 2 || strings.Contains(body, r.app.sessions.setup.code) || strings.Contains(body, "runmybox-login") {
		r.Fatal("setup form missing or includes private information")
	}
	return ticket{readCookie(r.T, res.Result(), loginCookie), match[1]}
}

func (r *review) setupBody() string {
	input, _ := json.Marshal(setupInput{r.app.sessions.setup.code, testAdmin, adminPassword})
	return string(input)
}

func TestFirstStart(t *testing.T) {
	path := filepath.Join(t.TempDir(), "state")
	r := firstReview(t, path)
	page, body := r.setupTicket(), r.setupBody()
	wrongOrigin := request("POST", setupPath, page, body)
	wrongOrigin.Header.Set("Origin", "https://example.invalid")
	r.check(wrongOrigin, 403)
	r.check(request("POST", setupPath, ticket{page.cookie, "invalid"}, body), 403)
	r.check(request("POST", setupPath, page, strings.Replace(body, adminPassword, "short", 1)), 400)
	r.check(request("POST", setupPath, page, strings.Replace(body, r.app.sessions.setup.code, "wrong", 1)), 401)
	r.check(request("POST", api, page, credentialsJSON), 401)
	if _, err := os.Stat(path); !os.IsNotExist(err) {
		t.Fatal("state created before setup")
	}
	res := r.check(request("POST", setupPath, page, body), 200)
	var login struct{ CSRF string }
	if json.Unmarshal(res.Body.Bytes(), &login) != nil || login.CSRF == "" {
		t.Fatal("missing session")
	}
	auth := ticket{readCookie(t, res.Result(), authCookie), login.CSRF}
	view := r.view(auth)
	if len(view.Users) != 1 || !view.Users[0].Admin || view.User != testAdmin || len(view.Groups) != 0 {
		t.Fatal("administrator not created in isolation")
	}
	r.check(request("POST", setupPath, page, body), 409)
	r.app.directory.close()
	if _, err := accountService(testSite(), path, true); err == nil {
		t.Fatal("second initialization")
	}
	r = accountReview(t, path, false)
	r.check(request("POST", setupPath, r.page(), body), 409)
	r.check(request("GET", api, auth, ""), 401)
	r.loginAs(testAdmin, adminPassword)
}

func TestSetupExpiryAndThrottle(t *testing.T) {
	path := filepath.Join(t.TempDir(), "state")
	r := firstReview(t, path)
	page, body := r.setupTicket(), r.setupBody()
	for range 5 {
		r.check(request("POST", setupPath, page, "{}"), 401)
	}
	r.check(request("POST", setupPath, page, body), 429)
	r.now = r.now.Add(11 * time.Minute)
	r.check(request("POST", setupPath, r.setupTicket(), body), 410)
	r = firstReview(t, path)
	r.check(request("POST", setupPath, r.setupTicket(), body), 401)
	if _, err := os.Stat(path); !os.IsNotExist(err) {
		t.Fatal("unexpected state")
	}
}

func TestSetupConcurrentClaim(t *testing.T) {
	path := filepath.Join(t.TempDir(), "state")
	r := firstReview(t, path)
	page, body := r.setupTicket(), r.setupBody()
	var wg sync.WaitGroup
	status := make(chan int, 2)
	for range 2 {
		wg.Go(func() {
			w := httptest.NewRecorder()
			r.handler.ServeHTTP(w, request("POST", setupPath, page, body))
			status <- w.Code
		})
	}
	wg.Wait()
	seen := map[int]bool{<-status: true}
	seen[<-status] = true
	if !seen[200] || !seen[409] {
		t.Fatalf("concurrent setup: %v", seen)
	}
}

func TestSetupExistingPath(t *testing.T) {
	path := filepath.Join(t.TempDir(), "state")
	r := firstReview(t, path)
	page, body := r.setupTicket(), r.setupBody()
	if err := os.Mkdir(path, 0700); err != nil {
		t.Fatal(err)
	}
	r.check(request("POST", setupPath, page, body), 503)
	r.check(request("POST", setupPath, page, body), 409)
	if entries, err := os.ReadDir(path); err != nil || len(entries) > 0 {
		t.Fatal("existing directory changed")
	}
}
