package main

import (
	"encoding/json"
	"errors"
	"os"
	"strings"
	"testing"
	"time"
)

func (r *review) undoToken(auth ticket, kind string) decision {
	r.Helper()
	header := r.check(request("GET", sharesURL, auth, ""), 200).Header().Get("X-RunMyBox-Undo")
	if kind == "" {
		if header != "" {
			r.Fatal("unexpected undo offer")
		}
		return decision{}
	}
	action, token, ok := strings.Cut(header, " ")
	if !ok || action != kind || token == "" {
		r.Fatal("missing undo offer", kind)
	}
	return decision{token}
}

func TestUndoRenameIsBoundToOneSessionAndAction(t *testing.T) {
	r, s := setupFiles(t)
	robin := r.loginAs("robin", "review-test-only")
	other := r.loginAs("robin", "review-test-only")
	docs := s.shares[0].children["Documents"]
	doc := docs.files["Field log.txt"]
	rename := func(name string) decision {
		r.action(robin, renameURL+"?folder="+docs.id, renameFile{"robin", doc.name, doc.revision, name}, 200)
		return r.undoToken(robin, "rename")
	}
	r.undoToken(robin, "")
	first := rename("First.txt")
	last := rename("FIRST.txt")
	r.undoToken(other, "")
	r.action(other, undoURL, last, 409)
	r.action(robin, undoURL, first, 409)
	before := doc.revision
	r.action(robin, undoURL, last, 204)
	if doc.name != "First.txt" || doc.revision == before || s.documents[doc.id] != doc {
		t.Fatal("rename undo lost identity or kept a stale revision")
	}
	r.action(robin, undoURL, last, 409)
	r.undoToken(robin, "")
	edited := rename("Changed.txt")
	if err := s.saveText(doc, "Later edit"); err != nil {
		t.Fatal(err)
	}
	r.undoToken(robin, "")
	r.action(robin, undoURL, edited, 409)
	if data, err := r.app.directory.data.ReadFile(docs.dir + "/Changed.txt"); err != nil || string(data) != "Later edit" {
		t.Fatal("undo changed later edit")
	}
}

func TestUndoMoveChecksWholeSelection(t *testing.T) {
	r, s := setupFiles(t)
	auth := r.loginAs("robin", "review-test-only")
	home, target := s.shares[0], s.shares[2]
	docs := home.children["Documents"]
	note := docs.files["Field log.txt"]
	file, err := s.create(home, "File.txt", []byte("original"))
	if err != nil {
		t.Fatal(err)
	}
	existing, err := s.create(target, file.name, []byte("existing"))
	if err != nil {
		t.Fatal(err)
	}
	move := func() decision {
		r.transfer(auth, fileTransfer{Mode: "move", Source: fileLocation{Share: home.id}, Destination: fileLocation{Share: target.id}, Items: []transferItem{
			{Name: file.name, Revision: file.revision, KeepBoth: true}, {Name: docs.name, Revision: docs.revision},
		}}, 204)
		return r.undoToken(auth, "move")
	}
	undo := move()
	if target.files["File - 2.txt"] != file {
		t.Fatal("missing Keep both output")
	}
	r.action(auth, undoURL, undo, 204)
	if target.files[existing.name] != existing || home.files["File.txt"] != file || home.children["Documents"] != docs || docs.files[note.name] != note {
		t.Fatal("undo changed selection identities or occupied target")
	}
	undo = move()
	if err := s.rename(docs, note, "Changed.txt"); err != nil {
		t.Fatal(err)
	}
	if err := s.rename(docs, note, "Field log.txt"); err != nil {
		t.Fatal(err)
	}
	r.undoToken(auth, "")
	r.action(auth, undoURL, undo, 409)
	if target.files[file.name] != file || target.children[docs.name] != docs {
		t.Fatal("partial undo after descendant change")
	}
}

func TestUndoRejectsOccupiedNameAndRevocation(t *testing.T) {
	r, s := setupFiles(t)
	auth := r.loginAs("morgan", "morgan-test-only")
	home, target := s.shares[1], s.shares[2]
	docs := home.children["Documents"]
	r.transfer(auth, fileTransfer{Mode: "move", Source: fileLocation{Share: home.id}, Destination: fileLocation{Share: target.id},
		Items: []transferItem{{Name: docs.name, Revision: docs.revision}}}, 204)
	undo := r.undoToken(auth, "move")
	// An unregistered disk entry has no revision. Check the directory itself.
	if err := r.app.directory.data.WriteFile(home.dir+"/DOCUMENTS", []byte("occupied"), 0600); err != nil {
		t.Fatal(err)
	}
	r.undoToken(auth, "")
	r.action(auth, undoURL, undo, 409)
	if got, err := r.app.directory.data.ReadFile(home.dir + "/DOCUMENTS"); err != nil || string(got) != "occupied" || target.children[docs.name] != docs {
		t.Fatal("occupied destination replaced")
	}
	r.transfer(auth, fileTransfer{Mode: "move", Source: fileLocation{Share: target.id}, Destination: fileLocation{Share: "transfers"},
		Items: []transferItem{{Name: docs.name, Revision: docs.revision}}}, 204)
	undo = r.undoToken(auth, "move")
	s.app.directory.groups[0].Members = []string{"robin"}
	r.undoToken(auth, "")
	r.action(auth, undoURL, undo, 404)
	if s.shares[3].children[docs.name] != docs {
		t.Fatal("moved after revocation")
	}
}

func TestUndoMountedMove(t *testing.T) {
	r, s := mountedTransferFixture(t, "RUNMYBOX_TEST_TRANSFER_VOLUME")
	auth := r.loginAs("robin", "review-test-only")
	home, target := s.shares[0], s.shares[3]
	docs := home.children["Documents"]
	file := docs.files["Field log.txt"]
	r.transfer(auth, fileTransfer{Mode: "move", Source: fileLocation{Share: home.id}, Destination: fileLocation{Share: target.id},
		Items: []transferItem{{Name: docs.name, Revision: docs.revision}}}, 204)
	r.action(auth, undoURL, r.undoToken(auth, "move"), 204)
	data, err := r.app.directory.data.ReadFile(docs.dir + "/" + file.name)
	if err != nil || string(data) != "The trail is clear.\n" || home.children[docs.name] != docs || len(target.children) != 0 || s.documents[file.id] != file {
		t.Fatal("cross-mount undo lost bytes or identity")
	}
}

func TestPermanentDeletionConfirmation(t *testing.T) {
	r, s := setupFiles(t)
	auth := r.loginAs("robin", "review-test-only")
	other := r.loginAs("robin", "review-test-only")
	morgan := r.loginAs("morgan", "morgan-test-only")
	group := s.shares[2]
	doc, err := s.create(group, "Survey.txt", []byte("unchanged"))
	if err != nil {
		t.Fatal(err)
	}
	target := deleteTarget{Share: group.id, ID: doc.id, Name: doc.name, Revision: doc.revision}
	review := func() decision {
		res := r.action(auth, deleteURL+"/review", target, 200)
		var proposal deleteReview
		if err := json.Unmarshal(res.Body.Bytes(), &proposal); err != nil || !proposal.Shared || proposal.Path != "inbox / Survey.txt" || proposal.Token == "" {
			t.Fatal("missing exact scope")
		}
		return decision{proposal.Token}
	}
	confirm := deleteURL + "/confirm"
	r.action(auth, confirm, decision{}, 409)
	pending := review()
	r.action(other, confirm, pending, 409)
	r.action(morgan, confirm, pending, 409)
	r.action(auth, deleteURL+"/cancel", pending, 204)
	r.action(auth, confirm, pending, 409)
	stale := review()
	pending = review()
	r.action(auth, confirm, stale, 409)
	r.now = r.now.Add(2 * time.Minute)
	r.action(auth, confirm, pending, 409)
	pending = review()
	s.app.directory.revision++
	r.action(auth, confirm, pending, 409)
	pending = review()
	doc.writer = 1
	r.action(auth, confirm, pending, 409)
	doc.writer = 0
	pending = review()
	key := editorKey{"morgan", doc.id}
	s.drafts[key] = []editorDraft{{Text: "other user's unsaved draft"}}
	r.action(auth, confirm, pending, 409)
	r.action(auth, deleteURL+"/review", target, 409)
	if len(s.drafts[key]) != 1 {
		t.Fatal("lost draft")
	}
	delete(s.drafts, key)
	r.action(auth, confirm, pending, 409)
	if data, err := r.app.directory.data.ReadFile(group.dir + "/" + doc.name); err != nil || string(data) != "unchanged" || doc.revision != target.Revision {
		t.Fatal("review, cancellation or refusal mutated the file")
	}
	pending = review()
	r.action(auth, confirm, pending, 204)
	r.action(auth, confirm, pending, 409)
	r.check(request("GET", editorURL+"/"+doc.id, auth, ""), 404)
	if _, err := r.app.directory.data.Stat(group.dir + "/" + doc.name); !errors.Is(err, os.ErrNotExist) || group.files[doc.name] != nil || s.documents[doc.id] != nil {
		t.Fatal("confirmed deletion left file or registration")
	}
	replacement, err := s.create(group, doc.name, []byte("replacement"))
	if err != nil || replacement.node == doc.node {
		t.Fatal("deleted SMB identity reused")
	}
	r.action(auth, deleteURL+"/review", target, 404)
	r.action(auth, confirm, pending, 409)
}

func TestDeletionRejectsChangedOrProtectedTargets(t *testing.T) {
	r, s := setupFiles(t)
	auth := r.loginAs("morgan", "morgan-test-only")
	group := s.shares[2]
	fixed := group.files[noteName]
	r.action(auth, deleteURL+"/review", deleteTarget{Share: group.id, ID: fixed.id, Name: fixed.name, Revision: fixed.revision}, 403)
	home := s.shares[1]
	docs := home.children["Documents"]
	r.action(auth, deleteURL+"/review", deleteTarget{Share: home.id, ID: docs.id, Name: docs.name, Revision: docs.revision}, 404)
	doc, err := s.create(group, "New.txt", nil)
	if err != nil {
		t.Fatal(err)
	}
	review := func() decision {
		target := deleteTarget{Share: group.id, ID: doc.id, Name: doc.name, Revision: doc.revision}
		var pending decision
		if err := json.Unmarshal(r.action(auth, deleteURL+"/review", target, 200).Body.Bytes(), &pending); err != nil {
			t.Fatal(err)
		}
		return pending
	}
	pending := review()
	if err := s.rename(group, doc, "Moved.txt"); err != nil {
		t.Fatal(err)
	}
	if err := s.rename(group, doc, "New.txt"); err != nil {
		t.Fatal(err)
	}
	r.action(auth, deleteURL+"/confirm", pending, 409)
	pending = review()
	s.app.directory.groups[0].Members = []string{"robin"}
	r.action(auth, deleteURL+"/confirm", pending, 404)
	if group.files[doc.name] != doc {
		t.Fatal("deleted after access loss")
	}
}
