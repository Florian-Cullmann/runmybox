package main

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http/httptest"
	"os"
	"strings"
	"syscall"
	"testing"
)

func (r *review) transfer(auth ticket, input fileTransfer, status int) *httptest.ResponseRecorder {
	r.Helper()
	body, err := json.Marshal(input)
	if err != nil {
		r.Fatal(err)
	}
	return r.check(request("POST", transferURL, auth, string(body)), status)
}

func TestFileTransferConflictsAndIdentity(t *testing.T) {
	r, store := setupFiles(t)
	robin := r.loginAs("robin", "review-test-only")
	source := store.findDirectory("robin", store.shares[0].children["Documents"].id)
	target := source.children["Empty"]
	first := source.files["Field log.txt"]
	second, err := store.create(source, "Binary.txt", []byte{0, 0xff, 7})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := store.create(target, "field log.txt", []byte("destination")); err != nil {
		t.Fatal(err)
	}
	input := fileTransfer{
		Mode: "copy", Source: fileLocation{"robin", source.id}, Destination: fileLocation{"robin", target.id},
		Items: []transferItem{{Name: first.name, Revision: first.revision}, {Name: second.name, Revision: second.revision}},
	}
	res := r.transfer(robin, input, 409)
	var conflict struct{ Conflicts []string }
	if err := json.Unmarshal(res.Body.Bytes(), &conflict); err != nil || len(conflict.Conflicts) != 1 || conflict.Conflicts[0] != first.name {
		t.Fatal(res.Body.String())
	}
	if len(target.files) != 1 || len(source.files) != 2 {
		t.Fatal("an unresolved conflict changed the selection")
	}
	input.Items[0].KeepBoth = true
	r.transfer(robin, input, 204)
	copy := target.files["Field log - 2.txt"]
	if copy == nil || copy.id == first.id || copy.revision == first.revision || !validName(copy.name) {
		t.Fatal("copy must have a usable unique name, ID and revision")
	}
	data := r.app.directory.data
	for _, want := range []struct{ file, bytes string }{
		{source.dir + "/Field log.txt", "The trail is clear.\n"},
		{target.dir + "/Field log - 2.txt", "The trail is clear.\n"},
		{target.dir + "/field log.txt", "destination"},
		{target.dir + "/Binary.txt", "\x00\xff\x07"},
	} {
		if got, err := data.ReadFile(want.file); err != nil || string(got) != want.bytes {
			t.Fatalf("unexpected bytes for %s: %q, %v", want.file, got, err)
		}
	}
	input.Mode, input.Items = "move", input.Items[1:]
	r.transfer(robin, input, 409)
	input.Items[0].KeepBoth = true
	oldRevision, oldInode := second.revision, second.inode
	r.transfer(robin, input, 204)
	if _, err := data.Stat(source.dir + "/Binary.txt"); !os.IsNotExist(err) || source.files["Binary.txt"] != nil {
		t.Fatal("move left its source")
	}
	if moved := target.files["Binary - 2.txt"]; moved != second || moved.inode != oldInode || moved.revision == oldRevision {
		t.Fatal("move did not preserve identity and advance the revision")
	}
	if got, err := data.ReadFile(target.dir + "/Binary - 2.txt"); err != nil || string(got) != "\x00\xff\x07" {
		t.Fatal("move changed the bytes")
	}
	r.transfer(robin, input, 409)
}

func TestFileTransferRechecksAccessAndRevision(t *testing.T) {
	r, store := setupFiles(t)
	robin := r.loginAs("robin", "review-test-only")
	morgan := r.loginAs("morgan", "morgan-test-only")
	source := store.shares[0].children["Documents"]
	target := source.children["Empty"]
	doc := source.files["Field log.txt"]
	input := fileTransfer{
		Mode: "move", Source: fileLocation{"robin", source.id}, Destination: fileLocation{"robin", target.id},
		Items: []transferItem{{Name: doc.name, Revision: doc.revision}},
	}
	r.transfer(morgan, input, 404)
	r.transfer(ticket{robin.cookie, "wrong"}, input, 403)
	input.Destination = fileLocation{Share: "morgan"}
	r.transfer(robin, input, 404)
	input.Destination = fileLocation{"inbox", target.id}
	r.transfer(robin, input, 404)
	input.Destination = fileLocation{"robin", target.id}
	doc.writer = 1
	r.transfer(robin, input, 409)
	doc.writer = 0
	if err := store.rename(source, doc, "Changed.txt"); err != nil {
		t.Fatal(err)
	}
	if err := store.rename(source, doc, input.Items[0].Name); err != nil {
		t.Fatal(err)
	}
	r.transfer(robin, input, 409)
	readOnly := store.shares[0].files[noteName]
	input.Source = fileLocation{Share: "robin"}
	input.Items[0] = transferItem{Name: readOnly.name, Revision: readOnly.revision}
	r.transfer(robin, input, 403)
	if len(target.files) != 0 || len(source.files) != 1 {
		t.Fatal("a rejected transfer changed a listing")
	}
}

func TestFileTransferRollsBackOnPublishFailure(t *testing.T) {
	for _, mode := range []string{"copy", "move"} {
		t.Run(mode, func(t *testing.T) {
			r, store := setupFiles(t)
			source := store.shares[0].children["Documents"]
			target := source.children["Empty"]
			first := source.files["Field log.txt"]
			second, err := store.create(source, "Occupied.txt", []byte("source"))
			if err != nil {
				t.Fatal(err)
			}
			if _, err := store.create(target, second.name, []byte("target")); err != nil {
				t.Fatal(err)
			}
			from, err := store.openDirectory(source)
			if err != nil {
				t.Fatal(err)
			}
			defer from.Close()
			to, err := store.openDirectory(target)
			if err != nil {
				t.Fatal(err)
			}
			defer to.Close()
			plans := []plannedTransfer{{entry: transferEntry{file: first}, target: first.name}, {entry: transferEntry{file: second}, target: second.name}}
			// Simulate a destination that became occupied after planning.
			err = store.commitTransfer(context.Background(), from, to, target, plans, mode == "move")
			if !errors.Is(err, syscall.EEXIST) {
				t.Fatalf("expected a publishing conflict, got %v", err)
			}
			if len(target.files) != 1 || len(source.files) != 2 {
				t.Fatal("registry changed after rollback")
			}
			data := r.app.directory.data
			if got, err := data.ReadFile(source.dir + "/" + first.name); err != nil || string(got) != "The trail is clear.\n" {
				t.Fatal("source bytes lost")
			}
			if got, err := data.ReadFile(target.dir + "/" + second.name); err != nil || string(got) != "target" {
				t.Fatal("destination bytes changed")
			}
			if _, err := to.Seek(0, 0); err != nil {
				t.Fatal(err)
			}
			if names, err := to.Readdirnames(-1); err != nil || strings.Join(names, " ") != second.name {
				t.Fatalf("unexpected destination files after rollback: %v, %v", names, err)
			}
		})
	}
}

func TestFileTransferFullDestinationPreservesSource(t *testing.T) {
	r, store := setupFiles(t)
	robin := r.loginAs("robin", "review-test-only")
	source := store.shares[0].children["Documents"]
	target := source.children["Empty"]
	for i := range maxEntries {
		if _, err := store.create(target, fmt.Sprintf("Occupied-%d.txt", i), nil); err != nil {
			t.Fatal(err)
		}
	}
	doc := source.files["Field log.txt"]
	input := fileTransfer{
		Mode: "move", Source: fileLocation{"robin", source.id}, Destination: fileLocation{"robin", target.id},
		Items: []transferItem{{Name: doc.name, Revision: doc.revision}},
	}
	r.transfer(robin, input, 507)
	if got, err := r.app.directory.data.ReadFile(source.dir + "/" + doc.name); err != nil || string(got) != "The trail is clear.\n" {
		t.Fatal("full destination changed the source")
	}
	if len(target.files) != maxEntries || source.files[doc.name] != doc {
		t.Fatal("full destination changed a listing")
	}
}
