package main

import (
	"encoding/json"
	"strings"
	"testing"
	"time"
)

const unlockJSON = `{"password":"review-test-only"}`

func TestLockIsolatesSessionAndRestoresAccount(t *testing.T) {
	r := setup(t)
	auth, independent := r.signIn(), r.signIn()
	stale := r.page()
	r.check(request("PUT", layoutPath, auth, sampleLayout), 204)
	review := r.preview(auth, change{Revision: 1, Action: "disable", User: "morgan"})
	r.check(request("POST", unlockPath, auth, unlockJSON), 403)
	r.check(request("POST", lockPath, auth, ""), 204)

	// A second tab, a reload and direct API calls all carry the same handle.
	if r.check(request("GET", "/", auth, ""), 303).Header().Get("Location") != "/login" {
		t.Fatal("no lock page redirect")
	}
	page := r.check(request("GET", "/login", auth, ""), 200)
	if !strings.Contains(page.Body.String(), `name="runmybox-unlock" content="`+auth.token+`"`) ||
		strings.Contains(page.Body.String(), "robin") || len(page.Result().Cookies()) != 0 {
		t.Fatal("lock page must bind to the session without exposing account details")
	}
	for _, path := range []string{api, layoutPath, accessPath, accessPath + "/folders/" + r.app.directory.users["robin"].home.ID} {
		res := r.check(request("GET", path, auth, ""), 401)
		if strings.Contains(res.Body.String(), "robin") || strings.Contains(res.Body.String(), auth.token) {
			t.Fatal("private details in locked response")
		}
	}
	r.check(request("POST", api+"/activity", auth, ""), 401)
	r.check(request("PUT", layoutPath, auth, sampleLayout), 401)
	r.post(auth, "confirm", decision{review.Token}, 401, nil)
	r.check(request("GET", api, independent, ""), 200)
	if len(r.readLayout(independent).Windows) != 2 {
		t.Fatal("independent session lost layout")
	}

	login := request("POST", api, stale, `{"username":"morgan","password":"morgan-test-only"}`)
	login.AddCookie(auth.cookie)
	r.check(login, 403)
	r.check(request("POST", unlockPath, auth, credentialsJSON), 400)
	r.check(request("POST", unlockPath, ticket{auth.cookie, independent.token}, unlockJSON), 403)
	foreign := request("POST", unlockPath, auth, unlockJSON)
	foreign.Header.Set("Origin", "https://elsewhere.invalid")
	r.check(foreign, 403)
	r.check(request("POST", unlockPath, auth, `{"password":"morgan-test-only"}`), 401)
	r.check(request("GET", api, auth, ""), 401)

	res := r.check(request("POST", unlockPath, auth, unlockJSON), 200)
	var details struct{ User, CSRF string }
	if json.Unmarshal(res.Body.Bytes(), &details) != nil || details.User != "robin" || details.CSRF == "" || details.CSRF == auth.token {
		t.Fatal("unlock must authenticate the same account with a new token")
	}
	resumed := ticket{readCookie(t, res.Result(), authCookie), details.CSRF}
	r.check(request("GET", api, auth, ""), 401)
	r.check(request("POST", unlockPath, auth, unlockJSON), 403)
	r.post(resumed, "confirm", decision{review.Token}, 409, nil)
	if layout := r.readLayout(resumed); layout.Revision != 1 || len(layout.Windows) != 2 || layout.Windows[1].Layer != 0 {
		t.Fatal("unlock lost saved window state")
	}
}

func TestLockExpiryRevocationAndSignOut(t *testing.T) {
	r := setup(t)
	auth := r.signIn()
	r.now = r.now.Add(idleTTL - time.Second)
	r.check(request("POST", lockPath, auth, ""), 204)
	r.check(request("GET", "/login", auth, ""), 200)
	r.now = r.now.Add(time.Second)
	r.check(request("POST", unlockPath, auth, unlockJSON), 403)
	r.check(request("GET", api, auth, ""), 401)
	auth = r.signIn()
	r.check(request("POST", lockPath, auth, ""), 204)
	r.app.directory.users["robin"].desktop = false
	r.check(request("POST", unlockPath, auth, unlockJSON), 401)
	r.check(request("DELETE", api, ticket{auth.cookie, "wrong"}, ""), 403)
	ended := r.check(request("DELETE", api, auth, ""), 204)
	anonymous := ticket{cookie: readCookie(t, ended.Result(), loginCookie)}
	first := r.check(request("GET", "/login", anonymous, ""), 200)
	second := r.check(request("GET", "/login", anonymous, ""), 200)
	form := loginTicket(t, first.Result(), first.Body.String())
	other := loginTicket(t, second.Result(), second.Body.String())
	if form.token != other.token || form.cookie.Value != other.cookie.Value {
		t.Fatal("tabs raced to replace the sign-in form after logout")
	}
	r.check(request("POST", api, ticket{other.cookie, form.token}, `{"username":"morgan","password":"morgan-test-only"}`), 200)
	r.app.directory.users["robin"].desktop = true
	r.check(request("POST", unlockPath, auth, unlockJSON), 403)

	admin := r.signIn()
	member := r.loginAs("morgan", "morgan-test-only")
	r.check(request("POST", lockPath, member, ""), 204)
	p := r.preview(admin, change{Revision: 1, Action: "disable", User: "morgan"})
	r.post(admin, "confirm", decision{p.Token}, 200, nil)
	r.check(request("POST", unlockPath, member, `{"password":"morgan-test-only"}`), 403)
	r.check(request("GET", layoutPath, member, ""), 401)
}

func TestUnlockUsesSignInAttemptLimit(t *testing.T) {
	r := setup(t)
	auth := r.signIn()
	r.check(request("POST", lockPath, auth, ""), 204)
	for range 5 {
		r.check(request("POST", unlockPath, auth, `{"password":"wrong"}`), 401)
	}
	r.check(request("POST", unlockPath, auth, unlockJSON), 429)
	r.check(request("POST", api, r.page(), credentialsJSON), 429)
	r.now = r.now.Add(time.Minute)
	r.check(request("POST", unlockPath, auth, unlockJSON), 200)
}
