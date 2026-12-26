package main

import (
	"encoding/json"
	"github.com/Florian-Cullmann/runmybox/server/vm"
	"os"
	"strings"
	"testing"
	"time"
)

type vmDouble struct{}

func (vmDouble) Prepare(*os.File, string) error { return nil }
func (vmDouble) Run(_ *os.File, r vm.Record, ready func(string, bool) bool, stop <-chan struct{}) error {
	if !ready(vm.MarkerDigest(r.ID), false) {
		return vm.ErrUnavailable
	}
	<-stop
	return nil
}

func TestVMAPIPermissions(t *testing.T) {
	r := setup(t)
	owner := r.signIn()
	r.check(request("GET", vmPath, owner, ""), 404)
	root, err := os.OpenRoot(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	defer root.Close()
	c := vm.New(root, vmDouble{})
	defer c.Close()
	r.app.enableVMReview(c, vm.Capability{Code: "KVM_UNAVAILABLE"})
	r.handler = r.app.handler()
	member := r.loginAs("morgan", "morgan-test-only")
	action := func(auth ticket, op vm.Request, status int) vmView {
		t.Helper()
		body, err := json.Marshal(op)
		if err != nil {
			t.Fatal(err)
		}
		res := r.check(request("POST", vmPath, auth, string(body)), status)
		if strings.Contains(res.Body.String(), root.Name()) || strings.Contains(res.Body.String(), "robin") {
			t.Fatal("leaked owner or path")
		}
		var v vmView
		if err := json.Unmarshal(res.Body.Bytes(), &v); err != nil {
			t.Fatal(err)
		}
		return v
	}
	await := func(state string) {
		t.Helper()
		limit := time.Now().Add(3 * time.Second)
		for time.Now().Before(limit) {
			if action(owner, vm.Request{Action: "inspect"}, 200).State == state {
				return
			}
			time.Sleep(time.Millisecond)
		}
		t.Fatal("missing", state)
	}
	create := vm.Request{Action: "create", Network: "off"}
	r.check(request("GET", vmPath, ticket{}, ""), 401)
	r.check(request("GET", vmPath, member, ""), 403)
	r.check(request("GET", vmPath, ticket{cookie: owner.cookie}, ""), 403)
	action(member, create, 403)
	action(ticket{cookie: owner.cookie, token: "stale"}, create, 403)
	r.check(request("POST", vmPath, owner, "{\"action\":\"create\",\"network\":\"off\",\"path\":\"other\"}"), 400)
	r.check(request("GET", vmPath+"?owner=robin", owner, ""), 400)
	v := action(owner, create, 200)
	if v.KVM != "KVM_UNAVAILABLE" || v.ID == "" {
		t.Fatal("missing review state")
	}
	await("stopped")
	second := r.app.directory.users["morgan"]
	second.admin = true
	if action(member, vm.Request{Action: "inspect"}, 200).State != "empty" {
		t.Fatal("leaked VM")
	}
	for _, op := range []string{"inspect", "start", "stop"} {
		action(member, vm.Request{Action: op, ID: v.ID}, 403)
	}
	action(owner, vm.Request{Action: "start", ID: v.ID}, 200)
	await("running")
	stop := vm.Request{Action: "stop", ID: v.ID}
	action(member, stop, 403)
	r.app.directory.users["robin"].admin = false
	action(owner, stop, 403)
	r.app.directory.users["robin"].admin = true
	r.check(request("POST", lockPath, owner, ""), 204)
	action(owner, stop, 401)
	owner = r.signIn()
	action(owner, stop, 200)
	await("stopped")
	r.check(request("DELETE", api, owner, ""), 204)
	action(owner, create, 401)
}
