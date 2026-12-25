package main

import (
	"encoding/json"
	"strconv"
	"strings"
	"testing"
)

func sharedRequest(t *testing.T, r *review, id string, auth ticket, update *sharedUpdate, code int) sharedState {
	t.Helper()
	method, body := "GET", ""
	if update != nil {
		data, err := json.Marshal(update)
		if err != nil {
			t.Fatal(err)
		}
		method, body = "POST", string(data)
	}
	res := r.check(request(method, sharedURL+"/"+id, auth, body), code)
	var state sharedState
	if code == 200 || code == 409 {
		if err := json.Unmarshal(res.Body.Bytes(), &state); err != nil {
			t.Fatal(err)
		}
		if strings.Contains(res.Body.String(), "private") || strings.Contains(res.Body.String(), "cursor") {
			t.Fatal("shared response included a private checkpoint")
		}
	} else if strings.Contains(res.Body.String(), "text") || strings.Contains(res.Body.String(), "revision") {
		t.Fatal("failed request disclosed document state")
	}
	return state
}

func (state sharedState) update(action string, text ...string) *sharedUpdate {
	u := &sharedUpdate{Action: action, Revision: state.Revision, FileRevision: state.FileRevision}
	if len(text) > 0 {
		u.Text = &text[0]
	}
	return u
}

func TestSharedEditorTwoAccounts(t *testing.T) {
	r, store := setupFiles(t)
	a := r.signIn()
	b := r.loginAs("morgan", "morgan-test-only")
	doc, err := store.create(store.shares[2], "Plan.txt", []byte("Pier 1\r\n"))
	if err != nil {
		t.Fatal(err)
	}
	path := editorURL + "/" + doc.id
	read := func(who ticket) sharedState { return sharedRequest(t, r, doc.id, who, nil, 200) }
	write := func(who ticket, u *sharedUpdate, code int) sharedState {
		return sharedRequest(t, r, doc.id, who, u, code)
	}
	private := func(who ticket) editorState { return editorRequest(t, r, "GET", path, who, nil, 200) }
	draft := editorDraft{Revision: "00000000-0000-4000-8000-000000000026", FileRevision: doc.revision, Text: "private 🧭", Cursor: 10}
	editorRequest(t, r, "POST", path, b, editorUpdate{Action: "checkpoint", Draft: &draft}, 200)
	start := read(a)
	if start.Text != "Pier 1\n" || start.Unsaved || start != read(b) || !private(a).CanCollaborate {
		t.Fatal("joining did not start both accounts on the saved text")
	}
	one := write(a, start.update("edit", "Pier 2\n"), 200)
	if read(b) != one || !one.Unsaved || one.Revision == start.Revision {
		t.Fatal("Morgan did not receive Robin's edit")
	}
	two := write(b, one.update("edit", "Pier 2 at noon\n"), 200)
	if read(a) != two || private(a).Saved != start.Text || len(private(a).Drafts) != 0 {
		t.Fatal("live edit changed the private or saved version")
	}
	// Morgan goes offline on 'two'. Robin edits the same line twice,
	// including once while Morgan is comparing the conflicting versions.
	local := "Pier 2 at ten\n"
	three := write(a, two.update("edit", "Pier 3 at noon\n"), 200)
	if write(b, two.update("edit", local), 409) != three || read(a) != three {
		t.Fatal("stale edit overwrote Robin's contribution")
	}
	four := write(a, three.update("edit", "Pier 4 at noon\n"), 200)
	if write(b, three.update("resolve", "Pier 3 at ten\n"), 409) != four {
		t.Fatal("a stale resolution overwrote the latest edit")
	}
	write(b, three.update("save"), 409)
	resolution := four.update("resolve", "Pier 4 at ten\n")
	merged := write(b, resolution, 200)
	if write(b, resolution, 409) != merged || read(a) != merged || read(b) != merged || merged.Text != "Pier 4 at ten\n" {
		t.Fatal("lost acknowledgment or divergent resolution")
	}
	if private(b).Saved != start.Text {
		t.Fatal("sharing a resolution saved the file")
	}
	saved := write(b, merged.update("save"), 200)
	if saved.Unsaved || read(a) != saved || saved.FileRevision == start.FileRevision || private(a).Saved != merged.Text {
		t.Fatal("explicit shared save did not converge")
	}
	if got := private(b).Drafts; len(got) != 1 || got[0] != draft {
		t.Fatal("saving from shared mode changed the account's private draft or cursor")
	}
	if got := r.check(request("GET", sharesURL+"/inbox/entries/Plan.txt/content", b, ""), 200).Body.String(); got != "Pier 4 at ten\r\n" {
		t.Fatal("shared save did not preserve CRLF")
	}

	// A save from the private editor invalidates the live base, even after
	// clients have refreshed the file revision in their shared view.
	live := write(b, saved.update("edit", "Pier 5 at ten\n"), 200)
	other := editorDraft{Revision: draft.Revision, FileRevision: saved.FileRevision, Text: "Pier 6\n"}
	editorRequest(t, r, "POST", path, a, editorUpdate{Action: "checkpoint", Draft: &other}, 200)
	editorRequest(t, r, "POST", path, a, editorUpdate{Action: "save", FileRevision: saved.FileRevision, Versions: []string{other.Revision}}, 200)
	changed := write(b, live.update("save"), 409)
	if changed.SavedConflict == nil || *changed.SavedConflict != other.Text || changed.Text != live.Text {
		t.Fatal("missing external save conflict")
	}
	write(b, changed.update("save"), 409)
	write(b, changed.update("edit", "discarded"), 409)
	write(b, live.update("resolve", "stale"), 409)
	resolved := write(b, changed.update("resolve", "Pier 6 at ten\n"), 200)
	if resolved.SavedConflict != nil || read(a) != resolved || private(b).Saved != other.Text {
		t.Fatal("resolution did not protect the newer file")
	}

	req := request("GET", sharedURL+"/"+doc.id, b, "")
	tag := r.check(req, 200).Header().Get("ETag")
	req.Header.Set("If-None-Match", tag)
	r.check(req, 304)
	view := r.view(a)
	p := r.preview(a, change{Action: "membership", Revision: view.Revision, Group: view.Groups[0].Folder.ID, Members: []string{"robin"}})
	r.post(a, "confirm", decision{Token: p.Token}, 200, nil)
	for _, code := range []int{401, 404} {
		req := request("GET", sharedURL+"/"+doc.id, b, "")
		req.Header.Set("If-None-Match", tag)
		r.check(req, code)
		write(b, resolved.update("edit", "forbidden"), code)
		write(b, resolved.update("resolve", "forbidden"), code)
		write(b, resolved.update("save"), code)
		if code == 401 {
			b = r.loginAs("morgan", "morgan-test-only")
		}
	}
	if read(a) != resolved || private(a).Saved != other.Text {
		t.Fatal("revoked client modified shared or saved content")
	}
}

func TestSharedEditorBoundaries(t *testing.T) {
	r, store := setupFiles(t)
	a := r.signIn()
	b := r.loginAs("morgan", "morgan-test-only")
	personal := store.shares[0].files[noteName]
	sharedRequest(t, r, personal.id, a, nil, 404)
	sharedRequest(t, r, personal.id, b, nil, 404)
	for name, contents := range map[string]string{
		"other.csv": "text", "large.txt": strings.Repeat("x", maxEditorBytes+1),
		"invalid.txt": "\xff", "mixed.txt": "one\r\ntwo\n", "binary.txt": "a\x00b",
	} {
		d, err := store.create(store.shares[2], name, []byte(contents))
		if err != nil {
			t.Fatal(err)
		}
		sharedRequest(t, r, d.id, a, nil, 422)
	}
	d, err := store.create(store.shares[2], "Test.TXT", []byte("text\r\n"))
	if err != nil {
		t.Fatal(err)
	}
	r.action(a, renameURL, renameFile{"inbox", d.name, d.revision, "Review.txt"}, 200)
	undo := r.undoToken(a, "rename")
	path := sharedURL + "/" + d.id
	req := request("GET", path, ticket{}, "")
	req.Header.Set("Authorization", "Bearer "+store.viewerKey)
	r.check(req, 403)
	r.check(request("POST", path, ticket{a.cookie, "wrong"}, "{}"), 403)
	r.check(request("POST", path, a, `{"draft":{}}`), 400)
	base := sharedRequest(t, r, d.id, a, nil, 200)
	for _, contents := range []string{"\r", "x\x00", strings.Repeat("é", maxEditorBytes/2) + "x", strings.Repeat("\n", maxEditorBytes/2+1)} {
		sharedRequest(t, r, d.id, a, base.update("edit", contents), 422)
	}
	for i := range maxDrafts {
		store.shared[strconv.Itoa(i)] = sharedDraft{}
	}
	sharedRequest(t, r, d.id, b, base.update("edit", "no space"), 507)
	delete(store.shared, "0")
	target := deleteTarget{Share: "inbox", ID: d.id, Name: d.name, Revision: d.revision}
	var review deleteReview
	if err := json.Unmarshal(r.action(a, deleteURL+"/review", target, 200).Body.Bytes(), &review); err != nil {
		t.Fatal(err)
	}
	live := sharedRequest(t, r, d.id, b, base.update("edit", strings.Repeat("é", maxEditorBytes/2)), 200)
	r.undoToken(a, "")
	r.action(a, undoURL, undo, 409)
	r.action(a, deleteURL+"/confirm", decision{review.Token}, 409)
	r.action(a, deleteURL+"/review", target, 409)
	d.writer = 1
	sharedRequest(t, r, d.id, a, nil, 503)
	sharedRequest(t, r, d.id, a, live.update("save"), 503)
	d.writer = 0
	if sharedRequest(t, r, d.id, a, nil, 200) != live {
		t.Fatal("pending shared work was lost")
	}
}
