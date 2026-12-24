package main

import (
	"encoding/json"
	"fmt"
	"net/http/httptest"
	"os"
	"strings"
	"testing"
)

func setupFiles(t *testing.T) (*review, *shareStore) {
	t.Helper()
	r := setup(t)
	store, err := newStore(r.app)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { store.root.Close() })
	r.app.fileRoutes = store.routes
	r.handler = r.app.handler()
	return r, store
}

func TestShareCredentials(t *testing.T) {
	r, s := setupFiles(t)
	auth := r.loginAs("robin", "review-test-only")
	r.check(request("GET", sharesURL, ticket{}, ""), 401)
	r.check(request("POST", createURL, ticket{auth.cookie, "wrong"}, `{"share":"inbox","name":"wrong.txt"}`), 403)
	r.check(request("POST", createURL, auth, `{"share":"inbox","name":"wrong.txt","user":"morgan"}`), 400)
	r.check(request("GET", sharesURL+"/morgan/entries", auth, ""), 404)
	mixed := request("GET", sharesURL, auth, "")
	mixed.Header.Set("Authorization", "Bearer "+s.viewerKey)
	r.check(mixed, 401)
	viewerRequest := request("GET", sharesURL, ticket{}, "")
	viewerRequest.Header.Set("Authorization", "Bearer "+s.viewerKey)
	if got := r.check(viewerRequest, 200).Body.String(); strings.TrimSpace(got) != `["inbox"]` {
		t.Fatal(got)
	}
	viewerRequest.Header.Set("Authorization", "Bearer invalid")
	r.check(viewerRequest, 401)
	for _, name := range []string{"../robin", "a/b", "a\\b", ".", "..", "name.", "space ", ".hidden", "control\n", "a:b", strings.Repeat("x", 121)} {
		body, _ := json.Marshal(createFile{Share: "inbox", Name: name})
		r.check(request("POST", createURL, auth, string(body)), 400)
	}
	if len(s.shares[2].files) != 1 {
		t.Fatal("invalid request created a file")
	}
}

func TestSharedFileIsolation(t *testing.T) {
	r, s := setupFiles(t)
	auth := r.loginAs("morgan", "morgan-test-only")
	api := sharesURL + "/inbox/entries/"
	res := r.check(request("POST", createURL, auth, `{"share":"inbox","name":"Sample.txt","content":"YWJj"}`), 200)
	var info fileInfo
	if err := json.Unmarshal(res.Body.Bytes(), &info); err != nil || info.Size != 3 || info.Revision == "" {
		t.Fatal("missing file or revision")
	}
	if got := r.check(request("GET", api+"Sample.txt/content", auth, ""), 200); got.Body.String() != "abc" || got.Header().Get("Content-Disposition") != "attachment" {
		t.Fatal("unsafe or changed response")
	}
	group := s.shares[2]
	data := r.app.directory.data
	path := group.dir + "/Sample.txt"
	if err := data.Link(path, group.dir+"/another"); err != nil {
		t.Fatal(err)
	}
	r.check(request("GET", api+"Sample.txt/content", auth, ""), 404)
	if err := data.Remove(path); err != nil {
		t.Fatal(err)
	}
	if err := data.Symlink("../"+s.shares[0].dir+"/"+noteName, path); err != nil {
		t.Fatal(err)
	}
	r.check(request("GET", api+"Sample.txt/content", auth, ""), 404)
	if err := data.Remove(path); err != nil {
		t.Fatal(err)
	}
	if err := data.WriteFile(path, []byte("different inode"), 0600); err != nil {
		t.Fatal(err)
	}
	r.check(request("GET", api+"Sample.txt", auth, ""), 404)
	if got := r.check(request("GET", sharesURL+"/inbox/entries", auth, ""), 200); strings.Contains(got.Body.String(), "Sample") {
		t.Fatal("listed replaced entry")
	}
}

func TestConcurrentFileRename(t *testing.T) {
	r, s := setupFiles(t)
	auth := r.loginAs("robin", "review-test-only")
	data := r.check(request("POST", createURL, auth, `{"share":"inbox","name":"old.txt","content":"YWJj"}`), 200)
	var info fileInfo
	if err := json.Unmarshal(data.Body.Bytes(), &info); err != nil {
		t.Fatal(err)
	}
	type outcome struct {
		status int
		name   string
	}
	results := make(chan outcome, 2)
	start := make(chan struct{})
	for _, name := range []string{"left.txt", "right.txt"} {
		go func() {
			req := request("POST", renameURL, auth, fmt.Sprintf(`{"share":"inbox","name":"old.txt","revision":%q,"newName":%q}`, info.Revision, name))
			w := httptest.NewRecorder()
			<-start
			r.handler.ServeHTTP(w, req)
			results <- outcome{w.Code, name}
		}()
	}
	close(start)
	a, b := <-results, <-results
	if b.status == 200 {
		a, b = b, a
	}
	if a.status != 200 || b.status != 404 {
		t.Fatalf("expected one rename, got %v and %v", a, b)
	}
	root := r.app.directory.data
	dir := s.shares[2].dir + "/"
	if data, err := root.ReadFile(dir + a.name); err != nil || string(data) != "abc" {
		t.Fatal("changed bytes")
	}
	for _, name := range []string{"old.txt", b.name} {
		if _, err := root.Stat(dir + name); !os.IsNotExist(err) {
			t.Fatal("unexpected file", name)
		}
	}
}
