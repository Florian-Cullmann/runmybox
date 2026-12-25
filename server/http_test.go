package main

import (
	"encoding/json"
	"io"
	"io/fs"
	"net/http"
	"net/http/httptest"
	"os"
	"regexp"
	"strings"
	"testing"
	"testing/fstest"
	"time"
)

const api = "/api/v1/session"
const credentialsJSON = `{"username":"robin","password":"review-test-only"}`

type review struct {
	*testing.T
	app     *service
	handler http.Handler
	now     time.Time
}

func testSite() fs.FS {
	var site fs.FS = fstest.MapFS{
		"index.html":    {Data: []byte(`<head><script src="/assets/app.js"></script></head><body></body>`)},
		"assets/app.js": {Data: []byte("/* sample */")},
	}
	if dir := os.Getenv("RUNMYBOX_TEST_SITE"); dir != "" {
		site = os.DirFS(dir)
	}
	return site
}

func setup(t *testing.T) *review {
	t.Helper()
	data, err := os.OpenRoot(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { data.Close() })
	app, err := newService(testSite(), localOrigin, data, "review-test-only", "morgan-test-only")
	if err != nil {
		t.Fatal(err)
	}
	r := &review{t, app, app.handler(), time.Now()}
	app.sessions.now = func() time.Time { return r.now }
	return r
}

type ticket struct {
	cookie *http.Cookie
	token  string
}

func request(method, path string, auth ticket, body string) *http.Request {
	req := httptest.NewRequest(method, localOrigin+path, strings.NewReader(body))
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Origin", localOrigin)
	if auth.token != "" {
		req.Header.Set(csrfHeader, auth.token)
	}
	if auth.cookie != nil {
		req.AddCookie(auth.cookie)
	}
	return req
}

func (r *review) check(req *http.Request, status int) *httptest.ResponseRecorder {
	r.Helper()
	res := httptest.NewRecorder()
	r.handler.ServeHTTP(res, req)
	if res.Code != status || res.Header().Get("Cache-Control") != "no-store" {
		r.Fatalf("%s %s: got %d (want %d) or missing no-store", req.Method, req.URL.Path, res.Code, status)
	}
	return res
}

func readCookie(t *testing.T, res *http.Response, name string) *http.Cookie {
	t.Helper()
	for _, c := range res.Cookies() {
		if c.Name != name {
			continue
		}
		if !c.Secure || !c.HttpOnly || c.SameSite != http.SameSiteStrictMode || c.Path != "/" || c.Domain != "" {
			t.Fatal("unsafe cookie attributes")
		}
		return c
	}
	t.Fatal("missing cookie", name)
	return nil
}

func loginTicket(t *testing.T, res *http.Response, body string) ticket {
	t.Helper()
	match := regexp.MustCompile(`name="runmybox-login" content="([^"]+)"`).FindStringSubmatch(body)
	if len(match) != 2 {
		t.Fatal("missing sign-in token")
	}
	return ticket{readCookie(t, res, loginCookie), match[1]}
}

func (r *review) page() ticket {
	res := r.check(request("GET", "/login", ticket{}, ""), 200)
	return loginTicket(r.T, res.Result(), res.Body.String())
}

func (r *review) signIn() ticket {
	r.Helper()
	page := r.page()
	req := request("POST", api, page, credentialsJSON)
	res := r.check(req, 200)
	var result struct {
		User, CSRF  string
		ExpiresAt   time.Time
		RemainingMs int64
	}
	if json.Unmarshal(res.Body.Bytes(), &result) != nil || result.User != "robin" || result.CSRF == "" || result.CSRF == page.token ||
		!result.ExpiresAt.Equal(r.now.Add(idleTTL)) || result.RemainingMs != idleTTL.Milliseconds() {
		r.Fatal("invalid session details")
	}
	auth := readCookie(r.T, res.Result(), authCookie)
	if auth.Value == page.cookie.Value || readCookie(r.T, res.Result(), loginCookie).MaxAge >= 0 {
		r.Fatal("sign-in failed to rotate cookies")
	}
	r.check(request("POST", api, page, credentialsJSON), 403)
	return ticket{auth, result.CSRF}
}

func TestOfflineDesktopOverTLS(t *testing.T) {
	r := setup(t)
	ts := httptest.NewTLSServer(r.handler)
	defer ts.Close()
	client := ts.Client()
	client.CheckRedirect = func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }
	send := func(method, path string, auth ticket, body string, status int) (*http.Response, string) {
		t.Helper()
		req, err := http.NewRequest(method, ts.URL+path, strings.NewReader(body))
		if err != nil {
			t.Fatal(err)
		}
		req.Host = strings.TrimPrefix(localOrigin, "https://")
		req.Header = request(method, path, auth, body).Header
		res, err := client.Do(req)
		if err != nil {
			t.Fatal(err)
		}
		defer res.Body.Close()
		data, err := io.ReadAll(res.Body)
		if err != nil || res.StatusCode != status {
			t.Fatalf("%s %s: got %d, want %d, read error %v", method, path, res.StatusCode, status, err)
		}
		return res, string(data)
	}
	res, _ := send("GET", "/", ticket{}, "", 303)
	if res.Header.Get("Location") != "/login" {
		t.Fatal("missing login redirect")
	}
	page, html := send("GET", "/login", ticket{}, "", 200)
	signed, details := send("POST", api, loginTicket(t, page, html), credentialsJSON, 200)
	var session struct{ CSRF string }
	if json.Unmarshal([]byte(details), &session) != nil || session.CSRF == "" {
		t.Fatal("missing session token")
	}
	auth := ticket{readCookie(t, signed, authCookie), session.CSRF}
	_, desktop := send("GET", "/", auth, "", 200)
	if desktop != r.app.index || strings.Contains(desktop, "runmybox-login") {
		t.Fatal("unexpected desktop HTML")
	}
	assets := regexp.MustCompile(`(?:src|href)="(/assets/[^"]+)"`).FindAllStringSubmatch(desktop, -1)
	if len(assets) == 0 {
		t.Fatal("missing compiled assets")
	}
	for _, asset := range assets {
		if _, data := send("GET", asset[1], ticket{}, "", 200); data == "" {
			t.Fatal("empty UI asset")
		}
	}
	send("GET", api, auth, "", 200)
	ended, _ := send("DELETE", api, auth, "", 204)
	if readCookie(t, ended, authCookie).MaxAge >= 0 {
		t.Fatal("logout did not expire cookie")
	}
	send("GET", api, auth, "", 401)
	send("GET", "/", auth, "", 303)
}

func TestSessionIntegrityAndGrant(t *testing.T) {
	r := setup(t)
	auth := r.signIn()
	id, tag, _ := strings.Cut(auth.cookie.Value, ".")
	forged := id + "." + "A" + tag[1:]
	if tag[0] == 'A' {
		forged = id + ".B" + tag[1:]
	}
	for _, handle := range []string{"", id, forged, r.page().cookie.Value} {
		invalid := ticket{cookie: &http.Cookie{Name: authCookie, Value: handle}}
		r.check(request("GET", api, invalid, ""), 401)
		r.check(request("GET", "/", invalid, ""), 303)
	}
	duplicate := request("GET", api, auth, "")
	duplicate.AddCookie(auth.cookie)
	r.check(duplicate, 401)
	r.check(request("GET", "/key.pem", auth, ""), 404)
	r.check(request("GET", "/assets/..%2findex.html", auth, ""), 404)
	r.check(request("GET", "/api/v1/shares", auth, ""), 404)
	r.app.directory.users["robin"].desktop = false
	r.check(request("GET", api, auth, ""), 403)
	r.check(request("GET", "/", auth, ""), 403)
	r.check(request("POST", api+"/activity", auth, ""), 403)
	r.check(request("DELETE", api, auth, ""), 204)
	r.app.directory.users["robin"].desktop = true
	r.check(request("GET", api, auth, ""), 401)
	auth = r.signIn()
	r.app.sessions = newSessions()
	r.check(request("GET", api, auth, ""), 401)
}

func TestStateChangesRequireOriginAndBoundToken(t *testing.T) {
	r := setup(t)
	page := r.page()
	auth := r.signIn()
	for _, test := range []struct {
		method, path string
		ticket       ticket
		body         string
	}{
		{"POST", api, page, credentialsJSON}, {"DELETE", api, auth, ""}, {"POST", api + "/activity", auth, ""},
		{"POST", lockPath, auth, ""},
	} {
		for _, change := range []func(*http.Request){
			func(req *http.Request) { req.Header.Del("Origin") },
			func(req *http.Request) { req.Header.Set("Origin", "https://elsewhere.invalid") },
			func(req *http.Request) { req.Header.Add("Origin", localOrigin) },
			func(req *http.Request) { req.Header.Del(csrfHeader) },
			func(req *http.Request) { req.Header.Set(csrfHeader, r.page().token) },
			func(req *http.Request) { req.Header.Add(csrfHeader, test.ticket.token) },
			func(req *http.Request) { req.Host = "elsewhere.invalid" },
			func(req *http.Request) { req.TLS = nil },
		} {
			req := request(test.method, test.path, test.ticket, test.body)
			change(req)
			r.check(req, 403)
		}
	}
	r.check(request("GET", api, auth, ""), 200)
	req := request("POST", api, page, credentialsJSON)
	req.AddCookie(auth.cookie)
	r.check(req, 200)
	r.check(request("GET", api, auth, ""), 401)
}

func TestExpiryAndActivity(t *testing.T) {
	r := setup(t)
	page := r.page()
	r.now = r.now.Add(loginTTL)
	r.check(request("POST", api, page, credentialsJSON), 403)
	auth := r.signIn()
	r.now = r.now.Add(idleTTL - time.Second)
	r.check(request("GET", api, auth, ""), 200)
	r.check(request("GET", "/", auth, ""), 200)
	r.now = r.now.Add(time.Second)
	r.check(request("GET", api, auth, ""), 401)
	if r.check(request("GET", "/", auth, ""), 303).Header().Get("Location") != "/login?expired" {
		t.Fatal("no recovery hint")
	}
	auth = r.signIn()
	end := r.now.Add(absoluteTTL)
	for r.now = r.now.Add(idleTTL / 2); r.now.Before(end); r.now = r.now.Add(idleTTL / 2) {
		r.check(request("POST", api+"/activity", auth, ""), 200)
	}
	r.check(request("POST", api+"/activity", auth, ""), 401)
	r.check(request("GET", api, auth, ""), 401)
}

func TestLoginInputAndThrottle(t *testing.T) {
	r := setup(t)
	page := r.page()
	for _, body := range []string{"{}", credentialsJSON + "{}", strings.Repeat(" ", 4096) + credentialsJSON,
		`{"username":"robin","password":"review-test-only","role":"admin"}`} {
		r.check(request("POST", api, page, body), 400)
	}
	for i := 0; i < 5; i++ {
		name := []string{"robin", "unknown"}[i%2]
		body := `{"username":"` + name + `","password":"wrong"}`
		res := r.check(request("POST", api, page, body), 401)
		var problem map[string]any
		if json.Unmarshal(res.Body.Bytes(), &problem) != nil || len(problem) != 3 || problem["code"] != "SIGN_IN_FAILED" || problem["requestId"] == nil || problem["requestId"] == "" || problem["status"] != float64(401) {
			t.Fatal("unexpected authentication error")
		}
	}
	if r.check(request("POST", api, r.page(), credentialsJSON), 429).Header().Get("Retry-After") == "" {
		t.Fatal("missing retry guidance")
	}
	r.now = r.now.Add(time.Minute)
	r.check(request("POST", api, page, credentialsJSON), 200)
}
