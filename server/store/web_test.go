package store

import (
	"fmt"
	"strings"
	"testing"
	"time"

	"github.com/Florian-Cullmann/runmybox/catalog"
	"github.com/Florian-Cullmann/runmybox/server/containers"
)

type webEngine struct {
	*runtime
	reads int
}

func (e *webEngine) WebResponse(i containers.Instance) (string, error) {
	e.reads++
	extra := ""
	if i.UID == 61002 {
		extra = "; frame-ancestors 'none'\r\nX-Frame-Options: DENY"
	}
	return webResponseFixture(pagePolicy + extra), nil
}

func webResponseFixture(policy string) string {
	return fmt.Sprintf("HTTP/1.1 200 OK\r\nContent-Type: text/html; charset=utf-8\r\nContent-Security-Policy: %s\r\n\r\n<p>Review</p>", policy)
}

func TestWebHeaders(t *testing.T) {
	for _, extra := range []string{"", "; frame-ancestors 'none'", "\r\nX-Frame-Options: DENY", "\r\nX-Frame-Options: SAMEORIGIN"} {
		p := readPage(webResponseFixture(pagePolicy + extra))
		if p == nil || p.Embeddable() != (extra == "") || string(p.HTML) != "<p>Review</p>" {
			t.Fatalf("unexpected page for %q", extra)
		}
	}
	ok := webResponseFixture(pagePolicy)
	for _, raw := range []string{
		"", ok + strings.Repeat("x", 16384), webResponseFixture(""), webResponseFixture(pagePolicy + "; report-uri /unexpected"),
		webResponseFixture(pagePolicy + "\r\nContent-Security-Policy: frame-ancestors 'none'"),
		webResponseFixture(pagePolicy + "\r\nX-Frame-Options: DENY\r\nX-Frame-Options: SAMEORIGIN"),
		webResponseFixture(pagePolicy + "\r\nContent-Encoding: gzip"), webResponseFixture(pagePolicy + "\r\nContent-Length: 1024"),
		strings.Replace(ok, "200 OK", "302 Found", 1), strings.Replace(ok, "text/html", "text/plain", 1),
	} {
		if readPage(raw) != nil {
			t.Fatal("accepted an unverified document")
		}
	}
}

func TestWebChecksLiveStoreAccess(t *testing.T) {
	c := setup(t)
	engine := &webEngine{runtime: c.engine}
	c.Installer.runtime = engine
	c.call(c.offer("clock", ""), "")
	c.call(c.approve(), "")
	v := c.call(c.offer("worker", ""), "").View
	clock, reader, worker := v.Installed[0], v.Installed[1], v.Installed[2]
	if !clock.Web || !reader.Web || worker.Web {
		t.Fatal("wrong web actions")
	}
	get := func(i Installation, code string) *WebPage {
		t.Helper()
		res := c.Handle(Request{Auth: c.auth, WebInstance: i.Instance.ID})
		if res.Code != code || (code == "") != (res.Page != nil) || res.View != nil || res.Review != nil {
			t.Fatalf("web read for %s returned %q", i.Name, res.Code)
		}
		return res.Page
	}
	if !get(clock, "").Embeddable() || get(reader, "").Embeddable() {
		t.Fatal("ignored service response")
	}
	get(worker, "ACCESS_DENIED")
	c.auth.Actor = "morgan"
	get(clock, "ACCESS_DENIED")
	c.auth.Actor = "robin"
	c.auth.Expires = time.Now().Add(-time.Minute)
	get(clock, "ACCESS_DENIED")
	c.auth.Expires = time.Now().Add(time.Hour)
	c.engine.running[clock.Instance.ID] = "exited"
	get(clock, "ACCESS_DENIED")
	c.engine.running[clock.Instance.ID] = "running"
	if err := c.Publish(2, []catalog.Revocation{{ID: "clock", Revision: 3, Reason: "withdrawn"}}); err != nil {
		t.Fatal(err)
	}
	get(clock, "ACCESS_DENIED")
	withdraw := c.call(containers.StoreCommand{Action: "withdraw", Package: reader.Instance.ID}, "").Review
	v = c.call(containers.StoreCommand{Action: "confirm", Token: withdraw.Token}, "").View
	get(reader, "ACCESS_DENIED")
	if v.Installed[0].Web || v.Installed[1].Web || engine.reads != 2 || engine.starts != 3 || len(engine.running) != 2 {
		t.Fatal("unexpected service access or change")
	}
}
