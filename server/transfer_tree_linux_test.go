package main

import (
	"os"
	"testing"
)

func TestFolderTransferPreservesContentsAndMoveIdentity(t *testing.T) {
	r, store := setupFiles(t)
	robin := r.loginAs("robin", "review-test-only")
	morgan := r.loginAs("morgan", "morgan-test-only")
	home := store.findDirectory("robin", "")
	inbox := store.findDirectory("inbox", "")
	documents := home.children["Documents"]
	original := documents.files["Field log.txt"]
	input := fileTransfer{
		Mode: "copy", Source: fileLocation{Share: "robin"}, Destination: fileLocation{Share: "inbox"},
		Items: []transferItem{{Name: documents.name, Revision: documents.revision}},
	}
	cycle := input
	cycle.Destination = fileLocation{"robin", documents.children["Empty"].id}
	r.transfer(robin, cycle, 400)
	r.transfer(morgan, input, 404)

	r.transfer(robin, input, 204)
	copy := inbox.children["Documents"]
	if copy == nil || copy == documents || copy.node == documents.node || copy.children["Empty"] == nil {
		t.Fatal("copy did not reproduce the directory tree with fresh identities")
	}
	copiedFile := copy.files[original.name]
	if copiedFile == nil || copiedFile.id == original.id || store.documents[copiedFile.id] != copiedFile {
		t.Fatal("copy did not register a new document")
	}

	input.Mode = "move"
	r.transfer(robin, input, 409)
	input.Items[0].KeepBoth = true
	oldRevision := original.revision
	r.transfer(robin, input, 204)
	if moved := inbox.children["Documents - 2"]; moved != documents || moved.files[original.name] != original || original.revision == oldRevision {
		t.Fatal("move did not preserve the folder and file identities or refresh the revision")
	}
	if home.children["Documents"] != nil {
		t.Fatal("move left its source in the registry")
	}
	data := r.app.directory.data
	if _, err := data.Stat(home.dir + "/Documents"); !os.IsNotExist(err) {
		t.Fatal("move left its old disk path")
	}
	for _, folder := range []*share{copy, documents} {
		file := folder.files[original.name]
		if got, err := data.ReadFile(folder.dir + "/" + file.name); err != nil || string(got) != "The trail is clear.\n" {
			t.Fatalf("file bytes changed: %q, %v", got, err)
		}
		r.check(request("GET", editorURL+"/"+file.id, morgan, ""), 200)
	}
}

func TestFolderTransferRejectsChangedAndUnregisteredDescendants(t *testing.T) {
	r, store := setupFiles(t)
	robin := r.loginAs("robin", "review-test-only")
	inbox := store.findDirectory("inbox", "")
	docs := store.findDirectory("robin", "").children["Documents"]
	input := fileTransfer{
		Mode: "move", Source: fileLocation{Share: "robin"}, Destination: fileLocation{Share: "inbox"},
		Items: []transferItem{{Name: docs.name, Revision: docs.revision}},
	}
	file := docs.files["Field log.txt"]
	if err := store.rename(docs, file, "Changed.txt"); err != nil {
		t.Fatal(err)
	}
	r.transfer(robin, input, 409)
	input.Items[0].Revision = docs.revision
	file.writer = 1
	r.transfer(robin, input, 409)
	file.writer = 0
	if err := r.app.directory.data.WriteFile(docs.children["Empty"].dir+"/Unexpected.txt", []byte("fixture"), 0600); err != nil {
		t.Fatal(err)
	}
	r.transfer(robin, input, 409)
	if len(inbox.children) != 0 || docs.parent.id != "robin" {
		t.Fatal("a rejected move changed the directories")
	}
}
