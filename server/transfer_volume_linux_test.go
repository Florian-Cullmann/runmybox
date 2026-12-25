package main

import (
	"bytes"
	"context"
	"errors"
	"os"
	"syscall"
	"testing"

	"golang.org/x/sys/unix"
)

func mountedTransferFixture(t *testing.T, variable string) (*review, *shareStore) {
	t.Helper()
	path := os.Getenv(variable)
	if path == "" {
		t.Skip("requires a disposable secondary mount")
	}
	fixture, err := os.MkdirTemp(path, "transfer-test-")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { os.RemoveAll(fixture) })
	volume, err := os.Open(fixture)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { volume.Close() })
	return setupFilesOnVolume(t, volume)
}

func TestMountedFolderCopyAndMove(t *testing.T) {
	r, store := mountedTransferFixture(t, "RUNMYBOX_TEST_TRANSFER_VOLUME")
	robin := r.loginAs("robin", "review-test-only")
	home := store.findDirectory("robin", "")
	target := store.findDirectory("transfers", "")
	folder := home.children["Documents"]
	file := folder.files["Field log.txt"]
	input := fileTransfer{
		Mode: "copy", Source: fileLocation{Share: "robin"}, Destination: fileLocation{Share: "transfers"},
		Items: []transferItem{{Name: folder.name, Revision: folder.revision}},
	}
	listing := r.check(request("GET", sharesURL+"/transfers/entries", robin, ""), 200)
	if listing.Header().Get("X-RunMyBox-Drive") != "transfers" {
		t.Fatal("the empty destination did not advertise its drive")
	}
	r.transfer(robin, input, 204)
	copy := target.children[folder.name]
	if copy == nil || copy.id == folder.id || copy.files[file.name] == nil || copy.children["Empty"] == nil {
		t.Fatal("missing or incorrect cross-filesystem copy")
	}
	input.Mode = "move"
	r.transfer(robin, input, 409)
	input.Items[0].KeepBoth = true
	oldPath := folder.dir
	r.transfer(robin, input, 204)
	if target.children["Documents - 2"] != folder || store.documents[file.id] != file || home.children["Documents"] != nil {
		t.Fatal("move lost the identity or left the old location registered")
	}
	if _, err := r.app.directory.data.Stat(oldPath); !os.IsNotExist(err) {
		t.Fatal("original folder survived after a completed move")
	}
	for _, entry := range []*document{file, copy.files[file.name]} {
		data := r.check(request("GET", sharesURL+"/transfers/entries/Field%20log.txt/content?folder="+entry.parent.id, robin, ""), 200)
		if data.Body.String() != "The trail is clear.\n" {
			t.Fatal("bytes changed after cross-filesystem transfer")
		}
		r.check(request("GET", editorURL+"/"+entry.id, robin, ""), 200)
	}
}

func TestMountedTransferFullFilesystemRollsBack(t *testing.T) {
	r, store := mountedTransferFixture(t, "RUNMYBOX_TEST_TRANSFER_VOLUME")
	robin := r.loginAs("robin", "review-test-only")
	source := store.findDirectory("inbox", "")
	target := store.findDirectory("transfers", "")
	primary := bytes.Repeat([]byte{0xe1}, maxFile)
	secondary := bytes.Repeat([]byte{0x2a}, maxFile)
	before, err := store.create(target, "Occupied.bin", secondary)
	if err != nil {
		t.Fatal(err)
	}
	input := fileTransfer{Mode: "move", Source: fileLocation{Share: "inbox"}, Destination: fileLocation{Share: "transfers"}}
	for _, name := range []string{"First.bin", "Second.bin"} {
		doc, err := store.create(source, name, primary)
		if err != nil {
			t.Fatal(err)
		}
		input.Items = append(input.Items, transferItem{Name: doc.name, Revision: doc.revision})
	}
	r.transfer(robin, input, 507)
	for _, item := range input.Items {
		f := r.check(request("GET", sharesURL+"/inbox/entries/"+item.Name+"/content", robin, ""), 200)
		if !bytes.Equal(f.Body.Bytes(), primary) {
			t.Fatal("filesystem capacity failure changed source bytes")
		}
	}
	f := r.check(request("GET", sharesURL+"/transfers/entries/"+before.name+"/content", robin, ""), 200)
	if !bytes.Equal(f.Body.Bytes(), secondary) {
		t.Fatal("filesystem capacity failure changed occupied destination bytes")
	}
	dir, err := store.openDirectory(target)
	if err != nil {
		t.Fatal(err)
	}
	defer dir.Close()
	if names, err := dir.Readdirnames(-1); err != nil || len(names) != 1 || names[0] != before.name {
		t.Fatalf("remaining destination files: %v, %v", names, err)
	}
}

func TestMountedMoveRestoresOriginalsAfterPublishConflict(t *testing.T) {
	r, store := mountedTransferFixture(t, "RUNMYBOX_TEST_TRANSFER_VOLUME")
	source := store.findDirectory("inbox", "")
	target := store.findDirectory("transfers", "")
	var plans []plannedTransfer
	for _, name := range []string{"First.txt", "Occupied.txt"} {
		doc, err := store.create(source, name, []byte("source"))
		if err != nil {
			t.Fatal(err)
		}
		plans = append(plans, plannedTransfer{entry: transferEntry{file: doc}, target: name})
	}
	if _, err := store.create(target, "Occupied.txt", []byte("destination")); err != nil {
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
	if err := store.commitTransfer(context.Background(), from, to, target, plans, true); !errors.Is(err, syscall.EEXIST) {
		t.Fatalf("expected publish conflict, got %v", err)
	}
	for _, plan := range plans {
		data, err := r.app.directory.data.ReadFile(source.dir + "/" + plan.target)
		if err != nil || string(data) != "source" {
			t.Fatalf("original at %s was lost: %q, %v", plan.target, data, err)
		}
	}
	var data [11]byte
	if _, err := store.read(target.files["Occupied.txt"], data[:], 0); err != nil || string(data[:]) != "destination" {
		t.Fatal("occupied destination changed")
	}
	if names, err := to.Readdirnames(-1); err != nil || len(names) != 1 || names[0] != "Occupied.txt" {
		t.Fatalf("remaining destination files: %v, %v", names, err)
	}
}

func TestBindMountIsADistinctDrive(t *testing.T) {
	r, store := mountedTransferFixture(t, "RUNMYBOX_TEST_BIND_VOLUME")
	robin := r.loginAs("robin", "review-test-only")
	source := store.findDirectory("inbox", "")
	target := store.findDirectory("transfers", "")
	from, err := store.directoryStat(source)
	if err != nil {
		t.Fatal(err)
	}
	to, err := store.directoryStat(target)
	if err != nil {
		t.Fatal(err)
	}
	if from.Dev != to.Dev {
		t.Fatal("bind fixture must share the source device ID")
	}
	if err := unix.Renameat2(int(store.root.Fd()), source.dir, int(store.volumeFor(target).Fd()), "Unexpected", unix.RENAME_NOREPLACE); !errors.Is(err, syscall.EXDEV) {
		t.Fatalf("expected the kernel to reject a direct rename across mounts, got %v", err)
	}
	listing := r.check(request("GET", sharesURL+"/transfers/entries", robin, ""), 200)
	if listing.Header().Get("X-RunMyBox-Drive") != "transfers" {
		t.Fatal("bind mount did not advertise a distinct drive")
	}
	file, err := store.create(source, "Bound.txt", []byte("across one device"))
	if err != nil {
		t.Fatal(err)
	}
	r.transfer(robin, fileTransfer{
		Mode: "move", Source: fileLocation{Share: "inbox"}, Destination: fileLocation{Share: "transfers"},
		Items: []transferItem{{Name: file.name, Revision: file.revision}},
	}, 204)
	r.check(request("GET", sharesURL+"/inbox/entries/Bound.txt/content", robin, ""), 404)
	result := r.check(request("GET", sharesURL+"/transfers/entries/Bound.txt/content", robin, ""), 200)
	if result.Body.String() != "across one device" || target.files[file.name] != file {
		t.Fatal("mount-boundary move changed the bytes or identity")
	}
}
