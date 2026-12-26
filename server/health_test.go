package main

import (
	"encoding/json"
	"fmt"
	"math"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func healthyFixture() healthReading {
	return healthReading{source: "simulation", capacity: 10000, available: 3200,
		drive: "ok", service: "ok", backup: "ok"}
}

func TestPoolAndInterruptedUpdateRemainSeparate(t *testing.T) {
	var monitor healthMonitor
	input := healthReading{source: "pool", capacity: 100, available: 2,
		drive: "critical", service: "ok", update: "warning"}
	view := monitor.observe(input, time.Unix(1, 0))
	if len(view.Checks) != 5 || view.Checks[0].Level != "critical" ||
		view.Checks[1].Level != "critical" || view.Checks[3].Level != "unmonitored" ||
		view.Checks[4].Resource != "update" || view.Checks[4].Level != "warning" ||
		view.Checks[1].ID == view.Checks[4].ID {
		t.Fatalf("unexpected combined checks: %+v", view)
	}
	input.drive, input.available = "ok", 50
	next := monitor.observe(input, time.Unix(2, 0))
	if next.Checks[0].Level != "recovered" || next.Checks[1].Level != "recovered" ||
		next.Checks[4] != view.Checks[4] {
		t.Fatalf("rebuilding the pool changed the update incident: %+v", next)
	}
}

func (r *review) healthView(auth ticket, acknowledge uint64) healthView {
	r.Helper()
	method, body := "GET", ""
	if acknowledge != 0 {
		method, body = "POST", fmt.Sprintf(`{"acknowledge":%d}`, acknowledge)
	}
	res := r.check(request(method, healthPath, auth, body), 200)
	var view healthView
	if json.Unmarshal(res.Body.Bytes(), &view) != nil || len(view.Checks) != 4 ||
		strings.Contains(res.Body.String(), auth.token) {
		r.Fatal("invalid health response")
	}
	return view
}

func TestHealthThresholdsAndAcknowledgement(t *testing.T) {
	r := setup(t)
	admin := r.signIn()
	sample := healthyFixture()
	r.app.health.sample = func() healthReading { return sample }
	check := func(free int64, level string, used int, ack bool) uint64 {
		t.Helper()
		sample.available = free
		view := r.healthView(admin, 0)
		space := view.Checks[0]
		if view.Used == nil || *view.Used != used || space.Level != level ||
			space.Acknowledged != ack || space.Resource != "space" {
			t.Fatalf("unexpected state with %d free: %+v", free, space)
		}
		return space.ID
	}
	check(1001, "ok", 89, false)
	first := check(1000, "warning", 90, false)
	r.healthView(admin, first)
	if check(201, "warning", 97, true) != first {
		t.Fatal("duplicate warning")
	}
	critical := check(200, "critical", 98, false)
	r.check(request("POST", healthPath, admin, fmt.Sprintf(`{"acknowledge":%d}`, first)), 409)
	if critical == first || check(0, "critical", 100, false) != critical {
		t.Fatal("wrong escalation")
	}
	r.healthView(admin, critical)
	check(0, "critical", 100, true)
	check(201, "warning", 97, false)
	recovered := check(1001, "recovered", 89, false)
	if check(10000, "recovered", 0, false) != recovered || check(0, "critical", 100, false) == critical {
		t.Fatal("duplicate recovery or reused incident")
	}
	sample.capacity = math.MaxInt64
	check(0, "critical", 100, false)
}

func TestHealthSimultaneousFailures(t *testing.T) {
	r := setup(t)
	admin := r.signIn()
	sample := healthyFixture()
	r.app.health.sample = func() healthReading { return sample }
	sample.available, sample.drive, sample.service, sample.backup = 0, "critical", "critical", "critical"
	failed := r.healthView(admin, 0)
	for i, resource := range []string{"space", "drive", "service", "backup"} {
		c := failed.Checks[i]
		if c.Resource != resource || c.Level != "critical" || c.Changed != r.now.UnixMilli() || c.ID == 0 {
			t.Fatalf("missing failure for %s", resource)
		}
		r.healthView(admin, c.ID)
	}
	other := r.loginAs("morgan", "morgan-test-only")
	r.app.directory.users["morgan"].admin = true
	for _, c := range r.healthView(other, 0).Checks {
		if c.Acknowledged {
			t.Fatal("acknowledgement leaked to a different operator")
		}
	}
	r.now = r.now.Add(time.Minute)
	next := r.signIn()
	for _, c := range r.healthView(next, 0).Checks {
		if !c.Acknowledged || c.Level != "critical" {
			t.Fatal("acknowledging a warning hid the problem or did not survive re-login")
		}
	}
	sample = healthyFixture()
	for _, c := range r.healthView(next, 0).Checks {
		if c.Level != "recovered" || c.Acknowledged || c.Changed != r.now.UnixMilli() {
			t.Fatal("did not report recovery")
		}
		r.check(request("POST", healthPath, next, fmt.Sprintf(`{"acknowledge":%d}`, c.ID)), 409)
	}
}

func TestHealthStorageSignalsAndPrivacy(t *testing.T) {
	r := setup(t)
	admin := r.signIn()
	reply := storageReply{View: &storageView{Health: "reduced", Capacity: 1000, Available: 0,
		Drives: []storageDrive{{ID: "private-name"}}}}
	r.app.storageCall = func(req storageRequest) storageReply {
		if req.Action != "status" || req.Input != (storageInput{}) || req.Actor != "robin" ||
			req.Session == "" || req.Session == admin.cookie.Value {
			t.Fatal("expected scoped status request")
		}
		return reply
	}
	view := r.healthView(admin, 0)
	if view.Source != "pool" || view.Checks[1].Level != "critical" || view.Checks[3].Level != "unmonitored" {
		t.Fatal("incorrect pool coverage")
	}
	id := view.Checks[0].ID
	r.healthView(admin, id)
	reply.Code = "private-name /tmp/private"
	view = r.healthView(admin, 0)
	if view.Used != nil || !view.Checks[0].Stale || !view.Checks[0].Acknowledged ||
		!view.Checks[1].Stale || view.Checks[2].Level != "critical" {
		t.Fatal("lost active warnings during a service failure")
	}
	r.check(request("POST", healthPath, admin, fmt.Sprintf(`{"acknowledge":%d}`, id)), 409)
	reply.Code, reply.View.Available, reply.View.Health = "", 2000, "busy"
	view = r.healthView(admin, 0)
	if view.Used != nil || !view.Checks[0].Stale || !view.Checks[1].Stale || view.Checks[2].Level != "recovered" {
		t.Fatal("incomplete sample cleared a warning")
	}
	reply.View.Available, reply.View.Health = 200, "healthy"
	for _, c := range r.healthView(admin, 0).Checks[:3] {
		if c.Level != "recovered" || c.Stale {
			t.Fatal("missing verified recovery")
		}
	}
	for _, code := range []string{"", "private-name /tmp/private"} {
		reply.Code = code
		body := r.check(request("GET", healthPath, admin, ""), 200).Body.String()
		if strings.Contains(body, "private") || strings.Contains(body, "robin") || strings.Contains(body, admin.cookie.Value) {
			t.Fatal("leaked helper or session data")
		}
	}
}

func TestHealthAuthorization(t *testing.T) {
	r := setup(t)
	admin := r.signIn()
	member := r.loginAs("morgan", "morgan-test-only")
	calls := 0
	r.app.health.sample = func() healthReading { calls++; return healthyFixture() }
	for _, auth := range []ticket{admin, member} {
		var layout layoutReply
		if json.Unmarshal(r.check(request("GET", layoutPath, auth, ""), 200).Body.Bytes(), &layout) != nil ||
			layout.CanMonitor != (auth == admin) {
			t.Fatal("wrong operator capability")
		}
	}
	for _, method := range []string{"GET", "POST"} {
		const body = `{"acknowledge":1}`
		r.check(request(method, healthPath, member, body), 403)
		r.check(request(method, healthPath, ticket{admin.cookie, member.token}, body), 403)
		r.check(request(method, healthPath, ticket{nil, member.token}, body), 401)
	}
	for _, body := range []string{`{"acknowledge":0}`, `{"drive":"missing"}`, `{"acknowledge":1,"actor":"robin"}`} {
		r.check(request("POST", healthPath, admin, body), 400)
	}
	foreign := request("POST", healthPath, admin, `{"acknowledge":1}`)
	foreign.Header.Set("Origin", "https://example.invalid")
	r.check(foreign, 403)
	r.check(request("POST", lockPath, admin, ""), 204)
	r.check(request("GET", healthPath, admin, ""), 401)
	if calls != 0 {
		t.Fatal("unauthorized request reached the probe")
	}
	admin = r.signIn()
	r.now = r.now.Add(idleTTL - time.Second)
	r.healthView(admin, 0)
	r.now = r.now.Add(2 * time.Second)
	r.check(request("GET", healthPath, admin, ""), 401)
}

func TestHealthDeliveryPreference(t *testing.T) {
	path := filepath.Join(t.TempDir(), "state")
	r := accountReview(t, path, true)
	admin := r.loginAs(testAdmin, adminPassword)
	r.check(request("PUT", layoutPath, admin, `{"version":1,"revision":0,"windows":[],"preferences":{"muteHealth":true}}`), 204)
	r.app.directory.close()
	r = accountReview(t, path, false)
	defer r.app.directory.close()
	admin = r.loginAs(testAdmin, adminPassword)
	if p := r.readLayout(admin).Preferences; p == nil || !p.MuteHealth {
		t.Fatal("lost local delivery choice on restart")
	}
}

func TestHealthUnavailableFolderCheck(t *testing.T) {
	r := setup(t)
	admin := r.signIn()
	// Close only the generated directory handle. Never detach a mount.
	if err := r.app.directory.data.Close(); err != nil {
		t.Fatal(err)
	}
	view := r.healthView(admin, 0)
	if view.Source != "folders" || view.Used != nil || view.Checks[0].Level != "unknown" ||
		view.Checks[1].Level != "unmonitored" || view.Checks[2].Level != "critical" ||
		view.Checks[3].Level != "unmonitored" {
		t.Fatal("an unavailable volume was reported as monitored or healthy")
	}
}
