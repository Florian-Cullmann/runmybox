package main

import (
	"encoding/json"
	"net/http/httptest"
	"slices"
	"strings"
	"testing"
	"time"
)

func (r *review) loginAs(name, password string) ticket {
	r.Helper()
	input, _ := json.Marshal(credentials{name, password})
	res := r.check(request("POST", api, r.page(), string(input)), 200)
	var data struct{ CSRF string }
	if json.Unmarshal(res.Body.Bytes(), &data) != nil || data.CSRF == "" {
		r.Fatal("missing token")
	}
	return ticket{readCookie(r.T, res.Result(), authCookie), data.CSRF}
}

func (r *review) post(auth ticket, op string, body any, status int, out any) {
	r.Helper()
	data, err := json.Marshal(body)
	if err != nil {
		r.Fatal(err)
	}
	res := r.check(request("POST", accessPath+"/"+op, auth, string(data)), status)
	if out != nil && json.Unmarshal(res.Body.Bytes(), out) != nil {
		r.Fatal("invalid reply", op)
	}
}

func (r *review) view(auth ticket) overview {
	r.Helper()
	var result overview
	res := r.check(request("GET", accessPath, auth, ""), 200)
	if json.Unmarshal(res.Body.Bytes(), &result) != nil || strings.Contains(res.Body.String(), "verifier") {
		r.Fatal("invalid overview")
	}
	return result
}

func (r *review) read(auth ticket, f folder, status int) string {
	r.Helper()
	res := r.check(request("GET", accessPath+"/folders/"+f.ID, auth, ""), status)
	if status != 200 {
		if strings.Contains(res.Body.String(), f.Name) {
			r.Fatal("leaked folder name")
		}
		return ""
	}
	var content struct{ Text string }
	if json.Unmarshal(res.Body.Bytes(), &content) != nil || content.Text == "" {
		r.Fatal("missing note")
	}
	return content.Text
}

func (r *review) preview(auth ticket, c change) confirmation {
	r.Helper()
	var result confirmation
	r.post(auth, "review", c, 200, &result)
	if result.Token == "" || result.Action != c.Action {
		r.Fatal("missing confirmation")
	}
	return result
}

func TestFolderAccessAndRevocation(t *testing.T) {
	r := setup(t)
	admin := r.signIn()
	member := r.loginAs("morgan", "morgan-test-only")
	second := r.loginAs("morgan", "morgan-test-only")
	a, b := r.view(admin), r.view(member)
	if len(a.Users) != 2 || len(a.Groups) != 1 || len(b.Users) != 0 || len(b.Groups) != 0 || len(b.Folders) != 2 {
		t.Fatal("wrong management visibility")
	}
	home, other, shared := a.Folders[0], b.Folders[0], a.Groups[0].Folder
	if !home.Private || !other.Private || shared.Private || r.read(admin, home, 200) == r.read(member, other, 200) {
		t.Fatal("homes not distinct")
	}
	r.read(admin, other, 404)
	r.read(member, home, 404)
	for _, f := range []folder{home, other, shared} {
		dir, err := r.app.directory.data.Stat(f.ID)
		if err != nil || !dir.IsDir() || dir.Mode().Perm() != 0700 {
			t.Fatal("missing private backing directory")
		}
	}
	expected := "Revised field note.\n"
	if err := r.app.directory.data.WriteFile(shared.ID+"/"+noteName, []byte(expected), 0600); err != nil {
		t.Fatal(err)
	}
	if r.read(admin, shared, 200) != expected || r.read(member, shared, 200) != expected {
		t.Fatal("not reading the same file")
	}
	remove := change{Revision: a.Revision, Action: "membership", Group: shared.ID, Members: []string{"robin"}}
	review := r.preview(admin, remove)
	if !slices.Equal(review.Lose, []string{"morgan"}) || len(review.Gain) != 0 || !slices.Equal(review.Folders, []folder{shared}) {
		t.Fatal("incorrect impact")
	}
	r.read(member, shared, 200)
	r.post(admin, "cancel", decision{review.Token}, 200, nil)
	r.post(admin, "confirm", decision{review.Token}, 409, nil)
	r.read(admin, shared, 200)
	r.read(member, shared, 200)
	review = r.preview(admin, remove)
	r.post(admin, "confirm", decision{review.Token}, 200, nil)
	r.post(admin, "confirm", decision{review.Token}, 409, nil)
	r.read(admin, shared, 200)
	r.read(member, shared, 401)
	r.read(second, shared, 401)
	member = r.loginAs("morgan", "morgan-test-only")
	r.read(member, shared, 404)
	r.read(member, other, 200)
	if len(r.view(member).Folders) != 1 {
		t.Fatal("revoked folder in listing")
	}
	grant := remove
	grant.Revision = r.view(admin).Revision
	grant.Members = []string{"robin", "morgan"}
	review = r.preview(admin, grant)
	if !slices.Equal(review.Gain, []string{"morgan"}) {
		t.Fatal("missing affected member")
	}
	r.read(member, shared, 404)
	r.post(admin, "confirm", decision{review.Token}, 200, nil)
	if r.read(member, shared, 200) != expected {
		t.Fatal("grant did not restore the original note")
	}
}

func TestAdministrationBoundary(t *testing.T) {
	r := setup(t)
	admin := r.signIn()
	member := r.loginAs("morgan", "morgan-test-only")
	r.check(request("GET", accessPath, ticket{}, ""), 401)
	r.check(request("GET", accessPath, ticket{member.cookie, admin.token}, ""), 403)
	for _, op := range []string{"users", "groups", "review", "confirm", "cancel"} {
		r.post(member, op, struct{}{}, 403, nil)
		r.post(ticket{admin.cookie, member.token}, op, struct{}{}, 403, nil)
		req := request("POST", accessPath+"/"+op, admin, "{}")
		req.Header.Set("Origin", "https://elsewhere.invalid")
		r.check(req, 403)
	}
	r.post(admin, "users", map[string]any{"name": "new", "admin": true}, 400, nil)
	r.post(admin, "groups", createGroupInput{"../test"}, 400, nil)
	r.post(admin, "groups", createGroupInput{"FIELD TEAM"}, 409, nil)
	r.post(admin, "users", createUserInput{"new", "short"}, 400, nil)
	r.post(admin, "review", change{Revision: 1, Action: "disable", User: "robin"}, 400, nil)
	shared := r.view(admin).Groups[0].Folder
	for _, members := range [][]string{nil, {"morgan", "morgan"}, {"missing"}, {"morgan", "robin"}} {
		r.post(admin, "review", change{Revision: 1, Action: "membership", Group: shared.ID, Members: members}, 400, nil)
	}
	if r.view(admin).Revision != 1 {
		t.Fatal("rejected action modified policy")
	}
}

func TestReviewBoundToSessionAndPolicy(t *testing.T) {
	r := setup(t)
	admin, other := r.signIn(), r.signIn()
	c := change{Revision: 1, Action: "disable", User: "morgan"}
	p := r.preview(admin, c)
	r.post(other, "confirm", decision{p.Token}, 409, nil)
	r.post(admin, "confirm", map[string]string{"token": p.Token, "user": "robin"}, 400, nil)
	r.now = r.now.Add(2 * time.Minute)
	r.post(admin, "confirm", decision{p.Token}, 409, nil)
	p = r.preview(admin, c)
	r.app.directory.users["robin"].admin = false
	r.post(admin, "confirm", decision{p.Token}, 403, nil)
	r.app.directory.users["robin"].admin = true
	p = r.preview(admin, c)
	r.post(other, "groups", createGroupInput{"Planning"}, 200, nil)
	r.post(admin, "confirm", decision{p.Token}, 409, nil)
	r.post(admin, "review", c, 409, nil)
	r.loginAs("morgan", "morgan-test-only")
}

func TestNewAccountAndGroup(t *testing.T) {
	r := setup(t)
	admin := r.signIn()
	input := createUserInput{"sam", "temporary-sample-only"}
	r.post(admin, "users", input, 200, nil)
	r.post(admin, "users", input, 409, nil)
	r.post(admin, "groups", createGroupInput{"Planning"}, 200, nil)
	sam := r.loginAs(input.Name, input.Password)
	view := r.view(sam)
	if len(view.Folders) != 1 || len(view.Users) > 0 {
		t.Fatal("new account has excess rights")
	}
	private := view.Folders[0]
	group := r.view(admin).Groups[1].Folder
	r.read(admin, private, 404)
	r.read(admin, group, 404)
	r.read(sam, group, 404)
	p := r.preview(admin, change{Revision: 3, Action: "membership", Group: group.ID, Members: []string{"robin", "sam"}})
	if !slices.Equal(p.Gain, []string{"robin", "sam"}) {
		t.Fatal("incomplete affected users")
	}
	r.post(admin, "confirm", decision{p.Token}, 200, nil)
	r.read(sam, group, 200)
	p = r.preview(admin, change{Revision: 4, Action: "disable", User: "sam"})
	if !slices.Equal(p.Folders, []folder{private, group}) {
		t.Fatal("incomplete affected folders")
	}
	r.post(admin, "confirm", decision{p.Token}, 200, nil)
	r.read(sam, private, 401)
	r.check(request("POST", api, r.page(), `{"username":"sam","password":"temporary-sample-only"}`), 401)
	p = r.preview(admin, change{Revision: 5, Action: "enable", User: "sam"})
	r.post(admin, "confirm", decision{p.Token}, 200, nil)
	sam = r.loginAs(input.Name, input.Password)
	r.read(sam, private, 200)
	r.read(sam, group, 404)
	r.read(admin, group, 200)
}

func TestConcurrentConfirmOnlyCommitsOnce(t *testing.T) {
	r := setup(t)
	admin := r.signIn()
	p := r.preview(admin, change{Revision: 1, Action: "disable", User: "morgan"})
	data, _ := json.Marshal(decision{p.Token})
	statuses := make(chan int, 2)
	for range 2 {
		go func() {
			w := httptest.NewRecorder()
			r.handler.ServeHTTP(w, request("POST", accessPath+"/confirm", admin, string(data)))
			statuses <- w.Code
		}()
	}
	got := []int{<-statuses, <-statuses}
	slices.Sort(got)
	if !slices.Equal(got, []int{200, 409}) || r.view(admin).Revision != 2 {
		t.Fatal("concurrent confirmation", got)
	}
}
