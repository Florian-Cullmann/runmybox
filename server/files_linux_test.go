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
	return setupFilesOnVolume(t, nil)
}

func setupFilesOnVolume(t *testing.T, volume *os.File) (*review, *shareStore) {
	t.Helper()
	r := setup(t)
	store, err := newStore(r.app, volume)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		for _, batch := range store.uploads {
			if batch.scratch != nil {
				batch.close()
			}
		}
		store.root.Close()
	})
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
	r.check(request("POST", lockPath, auth, ""), 204)
	r.check(request("GET", sharesURL, auth, ""), 401)
	r.check(request("GET", sharesURL+"/inbox/entries", auth, ""), 401)
	r.check(request("POST", createURL, auth, `{"share":"inbox","name":"locked.txt"}`), 401)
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

func TestShareDirectories(t *testing.T) {
	r, s := setupFiles(t)
	robin := r.loginAs("robin", "review-test-only")
	morgan := r.loginAs("morgan", "morgan-test-only")
	const home = sharesURL + "/robin/entries"
	list := func(url string) []fileInfo {
		t.Helper()
		var entries []fileInfo
		if err := json.Unmarshal(r.check(request("GET", url, robin, ""), 200).Body.Bytes(), &entries); err != nil || entries == nil {
			t.Fatal("missing listing")
		}
		return entries
	}
	roots := list(home)
	if len(roots) != 2 || !roots[0].Directory || roots[0].Name != "Documents" || roots[0].CanRename || roots[1].CanRename {
		t.Fatal(roots)
	}
	fixed, _ := json.Marshal(renameFile{Share: "robin", Name: roots[1].Name, NewName: "Other.txt", Revision: roots[1].Revision})
	r.check(request("POST", renameURL, robin, string(fixed)), 403)
	folder := "?folder=" + roots[0].ID
	children := list(home + folder)
	if len(children) != 2 || children[0].Name != "Empty" || !children[0].Directory || len(list(home+"?folder="+children[0].ID)) != 0 {
		t.Fatal(children)
	}
	file := children[1]
	if file.ID == "" || file.Modified.IsZero() || !file.CanRename {
		t.Fatal(file)
	}
	r.check(request("GET", home+folder, morgan, ""), 404)
	r.check(request("GET", sharesURL+"/morgan/entries"+folder, morgan, ""), 404)
	r.check(request("GET", sharesURL+"/inbox/entries"+folder, robin, ""), 404)
	r.check(request("GET", home+"?folder=..%2F..", robin, ""), 404)
	// A user's file with the same name as a fixed note must remain editable.
	sameName, _ := json.Marshal(renameFile{Share: "robin", Name: file.Name, NewName: noteName, Revision: file.Revision})
	r.check(request("POST", renameURL+folder, robin, string(sameName)), 200)
	named := list(home + folder)[1]
	if named.Name != noteName || !named.CanRename {
		t.Fatal(named)
	}
	body, _ := json.Marshal(renameFile{Share: "robin", Name: named.Name, NewName: "Renamed.txt", Revision: named.Revision})
	r.check(request("POST", renameURL+folder, morgan, string(body)), 404)
	r.check(request("POST", renameURL+folder, robin, string(body)), 200)
	renamed := list(home + folder)[1]
	if renamed.Name != "Renamed.txt" || renamed.ID != file.ID || renamed.Revision == file.Revision {
		t.Fatal(renamed)
	}
	content := home + "/Renamed.txt/content" + folder + "&revision="
	r.check(request("GET", content+file.Revision, robin, ""), 409)
	if r.check(request("GET", content+renamed.Revision, robin, ""), 200).Body.String() != "The trail is clear.\n" {
		t.Fatal("bytes changed")
	}
	if err := s.app.directory.data.Remove(s.shares[0].dir + "/Documents/Renamed.txt"); err != nil {
		t.Fatal(err)
	}
	if len(list(home+folder)) != 1 {
		t.Fatal("retained stale file")
	}
	r.check(request("GET", content+renamed.Revision, robin, ""), 404)
	body, _ = json.Marshal(renameFile{Share: "robin", Name: renamed.Name, NewName: "Gone.txt", Revision: renamed.Revision})
	r.check(request("POST", renameURL+folder, robin, string(body)), 404)
}
