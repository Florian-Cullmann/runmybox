package main

import (
	"crypto/rand"
	"fmt"
	"net/http"
	"strings"
	"testing"

	"github.com/Florian-Cullmann/runmybox/server/containers"
	"github.com/Florian-Cullmann/runmybox/server/store"
)

func TestWebAppBoundary(t *testing.T) {
	r := setup(t)
	admin := r.signIn()
	id := rand.Text()
	info, page := webInfoPath+id, webPagePath+id
	navigate := func(dest string) *http.Request {
		req := request("GET", page, ticket{cookie: admin.cookie}, "")
		req.Header.Set("Sec-Fetch-Site", "same-origin")
		req.Header.Set("Sec-Fetch-Mode", "navigate")
		req.Header.Set("Sec-Fetch-Dest", dest)
		return req
	}
	r.check(navigate("document"), 503)
	calls := 0
	doc := &store.WebPage{Name: "Clock", Policy: "default-src 'none'; style-src 'unsafe-inline'", HTML: []byte("<p>Test clock</p>")}
	r.app.storeCall = func(req store.Request) store.Result {
		calls++
		if req.Auth.Actor != "robin" || req.Auth.Session == "" || req.Auth.Session == admin.cookie.Value ||
			req.WebInstance != id || req.Command != (containers.StoreCommand{}) {
			t.Fatal("unexpected request to private helper")
		}
		return store.Result{Page: doc}
	}
	r.check(request("GET", info, ticket{}, ""), 401)
	r.check(request("GET", info, ticket{admin.cookie, "other"}, ""), 403)
	r.check(request("GET", info+"?url=http://example.invalid", admin, ""), 400)
	r.check(request("GET", webInfoPath+"clock", admin, ""), 400)
	r.check(request("GET", page, admin, ""), 403)
	r.check(navigate("image"), 403)
	cross := navigate("document")
	cross.Header.Set("Sec-Fetch-Site", "cross-site")
	r.check(cross, 403)
	r.check(request("POST", storePath, admin, `{"action":"install","webInstance":"other"}`), 400)
	if calls != 0 {
		t.Fatal("invalid request reached the helper")
	}
	meta := r.check(request("GET", info, admin, ""), 200)
	if strings.TrimSpace(meta.Body.String()) != `{"embed":true,"name":"Clock"}` {
		t.Fatal("metadata must not expose the app document")
	}
	frame := r.check(navigate("iframe"), 200)
	csp := frame.Header().Values("Content-Security-Policy")
	if len(csp) != 2 || csp[1] != doc.Policy || !strings.Contains(csp[0], "sandbox;") || !strings.Contains(csp[0], "frame-ancestors 'self'") ||
		frame.Body.String() != string(doc.HTML) || frame.Header().Get("Referrer-Policy") != "no-referrer" {
		t.Fatal("missing isolation or modified document")
	}
	doc.FrameOptions = "DENY"
	for _, dest := range []string{"document", "iframe"} {
		tab := r.check(navigate(dest), 200)
		policies := tab.Header().Values("Content-Security-Policy")
		if tab.Header().Get("X-Frame-Options") != "DENY" || len(policies) != 2 ||
			!strings.Contains(policies[0], "frame-ancestors 'none'") || policies[1] != doc.Policy {
			t.Fatal("relaxed framing policy")
		}
	}
	r.check(request("POST", lockPath, admin, ""), 204)
	r.check(navigate("document"), 401)
	r.check(request("GET", info, admin, ""), 401)
	r.check(request("DELETE", api, admin, ""), 204)
	r.check(navigate("iframe"), 401)
	if calls != 4 {
		t.Fatal("inactive session reached the helper")
	}
}

func TestWebLayout(t *testing.T) {
	r := setup(t)
	first := r.signIn()
	id := rand.Text()
	body := fmt.Sprintf(`{"version":1,"revision":0,"windows":[{"appId":"store","number":2,"layer":1,"mode":"normal",
	 "normal":{"left":10,"top":44,"width":710,"height":420},"context":{"version":1,"data":"%s"}}],"preferences":{"webTabs":["clock"]}}`, id)
	for _, bad := range []string{strings.Replace(body, id, "https://example.invalid", 1),
		strings.Replace(body, `"`+id+`"`, `{"draft":"generated"}`, 1), strings.Replace(body, `"clock"`, `"clock","clock"`, 1),
		strings.Replace(body, "clock", "/worker", 1)} {
		r.check(request("PUT", layoutPath, first, bad), 400)
	}
	r.check(request("PUT", layoutPath, first, body), 204)
	second := r.readLayout(r.signIn())
	if len(second.Windows) != 1 || second.Windows[0].Normal.Width != 710 || string(second.Windows[0].Context.Data) != `"`+id+`"` ||
		second.Preferences.WebTabs[0] != "clock" {
		t.Fatal("lost the web window or tab preference")
	}
	other := r.readLayout(r.loginAs("morgan", "morgan-test-only"))
	if len(other.Windows) != 0 || other.Preferences != nil {
		t.Fatal("shared another user's web preferences")
	}
}
