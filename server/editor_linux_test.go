package main

import (
	"encoding/json"
	"strings"
	"testing"
	"time"
)

func editorRequest(t *testing.T, r *review, method, path string, auth ticket, input any, code int) editorState {
	t.Helper()
	var body string
	if input != nil {
		data, err := json.Marshal(input)
		if err != nil {
			t.Fatal(err)
		}
		body = string(data)
	}
	res := r.check(request(method, path, auth, body), code)
	var state editorState
	if code == 200 || code == 409 {
		if err := json.Unmarshal(res.Body.Bytes(), &state); err != nil {
			t.Fatal(err)
		}
	} else if strings.Contains(res.Body.String(), "Field test") || strings.Contains(res.Body.String(), "Session draft") {
		t.Fatal("denied response disclosed file or draft information")
	}
	return state
}

func TestEditorTwoSessions(t *testing.T) {
	r, store := setupFiles(t)
	admin := r.signIn()
	a := r.loginAs("morgan", "morgan-test-only")
	b := r.loginAs("morgan", "morgan-test-only")
	if a.cookie.Value == b.cookie.Value {
		t.Fatal("sessions share a handle")
	}
	list := r.check(request("GET", editorURL, a, ""), 200).Body.String()
	if !strings.Contains(list, "inbox / Read me.txt") || strings.Contains(list, "robin /") {
		t.Fatal("wrong editor file list", list)
	}
	data, _ := json.Marshal(createFile{Share: "inbox", Name: "Field test.txt", Content: []byte("Saved 🧭\r\nSecond line\r\n")})
	r.check(request("POST", createURL, a, string(data)), 200)
	doc := store.shares[2].files["Field test.txt"]
	path := editorURL + "/" + doc.id
	contents := sharesURL + "/inbox/entries/Field%20test.txt/content"
	get := func(auth ticket) editorState { return editorRequest(t, r, "GET", path, auth, nil, 200) }
	post := func(auth ticket, update editorUpdate, status int) editorState {
		return editorRequest(t, r, "POST", path, auth, update, status)
	}
	initial := get(a)
	if initial.Saved != "Saved 🧭\nSecond line\n" || len(get(b).Drafts) != 0 {
		t.Fatal("the second session should see the saved file before a checkpoint")
	}
	first := editorDraft{Revision: "00000000-0000-4000-8000-000000000001", FileRevision: initial.FileRevision, Text: "Session draft 🧭\nOther line\n", Cursor: 16}
	firstWrite := editorUpdate{Action: "checkpoint", Draft: &first}
	post(a, firstWrite, 200)
	post(a, firstWrite, 200) // Lost response: repeating the checkpoint is idempotent.
	confirmed := get(b)
	if len(confirmed.Drafts) != 1 || confirmed.Drafts[0] != first || confirmed.Saved != initial.Saved || len(get(admin).Drafts) != 0 {
		t.Fatal("checkpoint did not restore UTF-16 cursor and text only to its owner")
	}
	if got := r.check(request("GET", contents, admin, ""), 200).Body.String(); got != "Saved 🧭\r\nSecond line\r\n" {
		t.Fatal("draft changed the file", got)
	}
	left, right := first, first
	left.Revision, left.Text = "00000000-0000-4000-8000-000000000002", "Session draft from A 🧭\n"
	right.Revision, right.Text = "00000000-0000-4000-8000-000000000003", "Session draft from B 🧭\n"
	post(a, editorUpdate{Action: "checkpoint", Previous: first.Revision, Draft: &left}, 200)
	conflict := post(b, editorUpdate{Action: "checkpoint", Previous: first.Revision, Draft: &right}, 200)
	if len(conflict.Drafts) != 2 || conflict.Drafts[0] != left || conflict.Drafts[1] != right || conflict.Saved != initial.Saved {
		t.Fatal("simultaneous checkpoints did not preserve both versions")
	}
	stale := editorUpdate{Action: "discard", FileRevision: initial.FileRevision, Versions: []string{first.Revision}}
	post(a, stale, 409)
	versions := []string{left.Revision, right.Revision}
	post(a, editorUpdate{Action: "save", FileRevision: initial.FileRevision, Versions: versions}, 409)
	chosen := post(b, editorUpdate{Action: "choose", Previous: right.Revision, FileRevision: initial.FileRevision, Versions: versions}, 200)
	if len(chosen.Drafts) != 1 || chosen.Drafts[0].Text != right.Text || chosen.Saved != initial.Saved {
		t.Fatal("resolution changed the saved file or lost selected draft")
	}
	node, inode := doc.node, doc.inode
	saved := post(b, editorUpdate{Action: "save", FileRevision: chosen.FileRevision, Versions: []string{chosen.Drafts[0].Revision}}, 200)
	if len(saved.Drafts) != 0 || get(a).Saved != right.Text || saved.FileRevision == initial.FileRevision || doc.node != node || doc.inode == inode {
		t.Fatal("save failed to commit the chosen text under the same file identity")
	}
	if got := r.check(request("GET", contents, admin, ""), 200).Body.String(); got != "Session draft from B 🧭\r\n" {
		t.Fatal("save did not preserve line endings", got)
	}

	// A separate account's file save never overwrites an existing draft.
	left.Revision, left.FileRevision = "00000000-0000-4000-8000-000000000004", saved.FileRevision
	post(a, editorUpdate{Action: "checkpoint", Draft: &left}, 200)
	other := editorDraft{Revision: "00000000-0000-4000-8000-000000000005", FileRevision: saved.FileRevision, Text: "Different saved version\n"}
	post(admin, editorUpdate{Action: "checkpoint", Draft: &other}, 200)
	post(admin, editorUpdate{Action: "save", FileRevision: saved.FileRevision, Versions: []string{other.Revision}}, 200)
	post(a, editorUpdate{Action: "save", FileRevision: saved.FileRevision, Versions: []string{left.Revision}}, 409)
	if updated := get(b); len(updated.Drafts) != 1 || updated.Drafts[0] != left || updated.Saved != other.Text {
		t.Fatal("file conflict lost the draft or saved version")
	}

	membership := func(members []string) {
		view := r.view(admin)
		p := r.preview(admin, change{Action: "membership", Revision: view.Revision, Group: view.Groups[0].Folder.ID, Members: members})
		r.post(admin, "confirm", decision{Token: p.Token}, 200, nil)
	}
	membership([]string{"robin"})
	for _, auth := range []ticket{a, b} {
		editorRequest(t, r, "GET", path, auth, nil, 401)
		post(auth, editorUpdate{Action: "checkpoint", Draft: &left}, 401)
	}
	a = r.loginAs("morgan", "morgan-test-only")
	editorRequest(t, r, "GET", path, a, nil, 404)
	post(a, editorUpdate{Action: "discard"}, 404)
	membership([]string{"robin", "morgan"})

	now := r.app.sessions.now().Add(40 * 24 * time.Hour)
	r.app.sessions.now = func() time.Time { return now }
	b = r.loginAs("morgan", "morgan-test-only")
	restored := get(b)
	if len(restored.Drafts) != 1 || restored.Drafts[0] != left || restored.Saved != other.Text {
		t.Fatal("draft did not survive revocation, regrant and time advance")
	}
	discarded := post(b, editorUpdate{Action: "discard", FileRevision: restored.FileRevision, Versions: []string{left.Revision}}, 200)
	if len(discarded.Drafts) != 0 || discarded.Saved != other.Text {
		t.Fatal("discard modified the file")
	}
}
