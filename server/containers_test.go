package main

import (
	"encoding/json"
	"strings"
	"testing"

	"github.com/Florian-Cullmann/runmybox/server/containers"
)

type containerTestEngine struct{}

func (containerTestEngine) Available(containers.Service) bool  { return true }
func (containerTestEngine) States() (map[string]string, error) { return nil, nil }
func (containerTestEngine) Start(containers.Instance) error    { panic("unexpected start") }
func (containerTestEngine) Remove(string) error                { panic("unexpected stop") }

func TestContainersAuthenticatedDirectoryAndSession(t *testing.T) {
	r := setup(t)
	admin := r.signIn()
	member := r.loginAs("morgan", "morgan-test-only")
	r.check(request("GET", containersPath, member, ""), 503)
	m := containers.NewManager(containerTestEngine{}, "sample")
	r.app.containerCall = m.Handle
	r.check(request("GET", containersPath, ticket{}, ""), 401)
	r.check(request("GET", containersPath, ticket{admin.cookie, "other"}, ""), 403)
	r.check(request("POST", containersPath, ticket{admin.cookie, "other"}, `{"action":"allowUser","target":"morgan"}`), 403)
	for _, body := range []string{`{"action":"status"}`, `{"action":"install","actor":"robin"}`, `{"action":"install","action":"allowUser"}`, `{"action":"install","Definition":"{}"}`, `{"action":"install","target":null}`} {
		r.check(request("POST", containersPath, member, body), 400)
	}
	do := func(auth ticket, c containers.Command, status int) containers.Result {
		t.Helper()
		data, _ := json.Marshal(c)
		req := request("POST", containersPath, auth, string(data))
		if c.Action == "" {
			req = request("GET", containersPath, auth, "")
		}
		res := r.check(req, status)
		var out containers.Result
		if err := json.Unmarshal(res.Body.Bytes(), &out); err != nil {
			t.Fatal(err)
		}
		return out
	}
	view := do(member, containers.Command{}, 200).View
	if view.Admin || view.Installer || len(view.Principals) > 0 || view.Sample != "" {
		t.Fatal("leaked admin state")
	}
	group := r.view(admin).Groups[0]
	op := containers.Command{Action: "allowGroup", Target: group.Folder.ID}
	do(member, op, 403)
	do(member, containers.Command{Action: "install"}, 403)
	confirm := containers.Command{Action: "confirm", Token: do(admin, op, 200).Review.Token}
	do(member, confirm, 409)
	do(admin, confirm, 200)
	do(admin, confirm, 409)
	image := "sha256:" + strings.Repeat("a", 64)
	install := containers.Command{Action: "install", Definition: `{"services":{"app":{"image":"` + image + `","platform":"linux/arm64"}}}`}
	other := r.loginAs("morgan", "morgan-test-only")
	token := do(member, install, 200).Review.Token
	r.check(request("DELETE", api, member, ""), 204)
	do(member, containers.Command{Action: "confirm", Token: token}, 401)
	do(other, containers.Command{Action: "confirm", Token: token}, 409)
	token = do(other, install, 200).Review.Token
	r.check(request("POST", lockPath, other, ""), 204)
	do(other, containers.Command{Action: "confirm", Token: token}, 401)
	user := r.loginAs("morgan", "morgan-test-only")
	token = do(user, install, 200).Review.Token
	change := r.preview(admin, change{Revision: r.view(admin).Revision, Action: "membership", Group: group.Folder.ID, Members: []string{"robin"}})
	r.post(admin, "confirm", decision{Token: change.Token}, 200, nil)
	do(user, containers.Command{Action: "confirm", Token: token}, 401)
	do(r.loginAs("morgan", "morgan-test-only"), install, 403)
	if len(do(admin, containers.Command{}, 200).View.Instances) != 0 {
		t.Fatal("unconfirmed installation")
	}
}
