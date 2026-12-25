package main

import (
	"bytes"
	"context"
	"encoding/json"
	"strings"
	"testing"
)

func checkSearch(t *testing.T, r *review, auth ticket, input fileSearch, status int, want ...*document) {
	t.Helper()
	body, err := json.Marshal(input)
	if err != nil {
		t.Fatal(err)
	}
	res := r.check(request("POST", searchURL, auth, string(body)), status)
	if status != 200 {
		var failure map[string]any
		if json.Unmarshal(res.Body.Bytes(), &failure) != nil || len(failure) != 3 ||
			failure["status"] != float64(status) || failure["code"] == nil || failure["requestId"] == nil {
			t.Fatal("expected a generic error without search details")
		}
		return
	}
	// Check the complete payload, including the absence of names, contents,
	// draft information, hit counts and metadata about skipped files.
	expected := []fileMatch{}
	for _, doc := range want {
		expected = append(expected, fileMatch{doc.id, doc.revision})
	}
	data, _ := json.Marshal(expected)
	if !bytes.Equal(bytes.TrimSpace(res.Body.Bytes()), data) {
		t.Fatalf("got %s, expected %s", res.Body.Bytes(), data)
	}
}

func TestSearchFormatsAndScope(t *testing.T) {
	r, store := setupFiles(t)
	robin := r.signIn()
	morgan := r.loginAs("morgan", "morgan-test-only")
	create := func(sh *share, name, data string) *document {
		t.Helper()
		doc, err := store.create(sh, name, []byte(data))
		if err != nil {
			t.Fatal(err)
		}
		return doc
	}
	home, inbox := store.shares[0], store.shares[2]
	docs := home.children["Documents"]
	const term = "Bucht. [SÜD]"
	private := create(home, "Personal.txt", term)
	nested := create(docs, "Report.txt", term)
	txt := create(inbox, "A.TXT", "shore\n"+term+"\n")
	csv := create(inbox, "B.cSv", "place,depth\r\n"+term+",4\r\n")
	create(inbox, "C.csv.txt.html", term)
	create(inbox, "D.txt", term+"\x00")
	create(inbox, "E.csv", term+"\xff")
	create(inbox, "F.txt", "BuchtX S")
	busy := create(inbox, "G.txt", term)
	busy.writer = 1
	other := create(store.shares[3], "Other.txt", strings.Repeat("x", maxFile-len(term))+term)
	q := fileSearch{Share: "inbox", Query: "  bucht. [süd] "}
	for _, auth := range []ticket{robin, morgan} {
		checkSearch(t, r, auth, q, 200, txt, csv)
	}
	q.Format = "txt"
	checkSearch(t, r, robin, q, 200, txt)
	q.Format = "csv"
	checkSearch(t, r, morgan, q, 200, csv)
	q.Format, q.Share = "", "transfers"
	checkSearch(t, r, morgan, q, 200, other)
	q.Share = "robin"
	checkSearch(t, r, robin, q, 200, private)
	checkSearch(t, r, morgan, q, 404)
	q.Folder = docs.id
	checkSearch(t, r, robin, q, 200, nested)
	checkSearch(t, r, morgan, q, 404)
	q.Share = "inbox"
	checkSearch(t, r, robin, q, 404)
	q.Folder = "../robin"
	checkSearch(t, r, robin, q, 404)
}

func TestSearchSavedFilesAndRevocation(t *testing.T) {
	r, store := setupFiles(t)
	admin := r.signIn()
	member := r.loginAs("morgan", "morgan-test-only")
	inbox := store.shares[2]
	doc, err := store.create(inbox, "Survey.txt", []byte("Pier 42"))
	if err != nil {
		t.Fatal(err)
	}
	draft := editorDraft{Revision: "00000000-0000-4000-8000-000000000028", FileRevision: doc.revision, Text: "Private tide"}
	editorRequest(t, r, "POST", editorURL+"/"+doc.id, member, editorUpdate{Action: "checkpoint", Draft: &draft}, 200)
	q := fileSearch{Share: "inbox", Query: draft.Text}
	checkSearch(t, r, admin, q, 200)
	checkSearch(t, r, member, q, 200)
	q.Query = "pier 42"
	checkSearch(t, r, member, q, 200, doc)
	if err := store.rename(inbox, doc, "Soundings.csv"); err != nil {
		t.Fatal(err)
	}
	q.Format = "txt"
	checkSearch(t, r, member, q, 200)
	q.Format = "csv"
	checkSearch(t, r, member, q, 200, doc)

	view := r.view(admin)
	p := r.preview(admin, change{Action: "membership", Revision: view.Revision,
		Group: view.Groups[0].Folder.ID, Members: []string{"robin"}})
	r.post(admin, "confirm", decision{p.Token}, 200, nil)
	checkSearch(t, r, member, q, 401)
	member = r.loginAs("morgan", "morgan-test-only")
	checkSearch(t, r, member, q, 404)
	checkSearch(t, r, admin, q, 200, doc)

	root := r.app.directory.data
	name := inbox.dir + "/" + doc.name
	if err := root.Link(name, "elsewhere"); err != nil {
		t.Fatal(err)
	}
	checkSearch(t, r, admin, q, 200)
	if err := root.Remove(name); err != nil {
		t.Fatal(err)
	}
	checkSearch(t, r, admin, q, 200)
	if err := root.WriteFile(name, []byte("Pier 42"), 0600); err != nil {
		t.Fatal(err)
	}
	checkSearch(t, r, admin, q, 200)
}

func TestSearchRequestBoundaries(t *testing.T) {
	r, store := setupFiles(t)
	auth := r.signIn()
	q := fileSearch{Share: "inbox", Query: "shore"}
	checkSearch(t, r, ticket{token: "none"}, q, 401)
	checkSearch(t, r, ticket{auth.cookie, "wrong"}, q, 403)
	for _, term := range []string{"", " ", "\x00", strings.Repeat("a", 257)} {
		checkSearch(t, r, auth, fileSearch{Share: q.Share, Query: term}, 400)
	}
	checkSearch(t, r, auth, fileSearch{Share: q.Share, Query: q.Query, Format: "pdf"}, 400)
	r.check(request("POST", searchURL, auth, `{"share":"inbox","query":"shore","actor":"morgan"}`), 400)
	body, _ := json.Marshal(q)
	bearer := request("POST", searchURL, ticket{token: "none"}, string(body))
	bearer.Header.Set("Authorization", "Bearer "+store.viewerKey)
	r.check(bearer, 403)
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	r.check(request("POST", searchURL, auth, string(body)).WithContext(ctx), 503)
	r.check(request("POST", lockPath, auth, ""), 204)
	checkSearch(t, r, auth, q, 401)
}
