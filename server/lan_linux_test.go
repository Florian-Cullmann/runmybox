package main

import (
	"bytes"
	"errors"
	"os"
	"path/filepath"
	"syscall"
	"testing"
)

func lanFixture(t *testing.T) (*review, *lanRegistration, *os.File, *os.File) {
	t.Helper()
	r := setup(t)
	d := r.app.directory
	reg := &lanRegistration{Group: d.groups[0].Folder.ID, Users: []string{"robin", "morgan"}}
	main, err := d.data.Open(".")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { main.Close() })
	path := t.TempDir()
	if err := os.Mkdir(filepath.Join(path, "transfers"), 0700); err != nil {
		t.Fatal(err)
	}
	other, err := os.Open(path)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { other.Close() })
	return r, reg, main, other
}

func TestLANReindex(t *testing.T) {
	r, reg, primary, other := lanFixture(t)
	first, err := persistentShares(r.app, reg, primary, other)
	if err != nil {
		t.Fatal(err)
	}
	if first.viewerKey != "" || first.registeredUser("alex") || first.allowed("robin", first.shares[0], true) {
		t.Fatal("unregistered drive or identity allowed")
	}
	note := first.shares[2].files[noteName]
	if !note.protected {
		t.Fatal("original note lost protection")
	}
	folder, err := first.subdir(first.shares[3], "Project")
	if err != nil {
		t.Fatal(err)
	}
	content := bytes.Repeat([]byte{92}, maxFile+17)
	doc, err := first.create(folder, "Larger.bin", content)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := first.create(folder, "Larger.bin", nil); !errors.Is(err, syscall.EEXIST) {
		t.Fatal("duplicate accepted")
	}
	if _, err := first.create(folder, "Too large.bin", make([]byte, lanMaxFile+1)); !errors.Is(err, syscall.EINVAL) {
		t.Fatal("oversize accepted")
	}
	second, err := persistentShares(r.app, reg, primary, other)
	if err != nil {
		t.Fatal(err)
	}
	restored := second.shares[3].children["Project"].files[doc.name]
	data := make([]byte, len(content))
	n, err := second.read(restored, data, 0)
	if n != len(content) || err != nil || !bytes.Equal(data, content) || restored.id == doc.id || restored.revision == doc.revision || !second.shares[2].files[noteName].protected {
		t.Fatal("file identity or data incorrect after restart")
	}
	r.handler = r.app.handler()
	auth := r.signIn()
	r.check(request("GET", sharesURL+"/transfers/entries", auth, ""), 404)
	viewerRequest := request("GET", sharesURL, ticket{}, "")
	viewerRequest.Header.Set("Authorization", "Bearer ")
	r.check(viewerRequest, 401)
}

func TestLANSyncAfterEmptyCreateAndRename(t *testing.T) {
	r, reg, primary, other := lanFixture(t)
	store, err := persistentShares(r.app, reg, primary, other)
	if err != nil {
		t.Fatal(err)
	}
	sh := store.shares[3]
	doc, err := store.create(sh, "Empty.bin", nil)
	if err != nil {
		t.Fatal(err)
	}
	if err := store.rename(sh, doc, "Renamed.bin"); err != nil {
		t.Fatal(err)
	}
	// A failing sync of the second directory after publication must not
	// acknowledge the request, attempt to undo it or allow more operations.
	failed, err := store.openDirectory(sh)
	if err != nil {
		t.Fatal(err)
	}
	failed.Close()
	d := r.app.directory
	d.store = &accountStore{}
	defer func() { d.store = nil }()
	stops := 0
	d.onFailure = func() { stops++ }
	for i := 0; i < 2; i++ {
		if !errors.Is(store.syncPublishedDirs(other, failed), syscall.EIO) || !d.unavailable() || stops != 1 {
			t.Fatal("an indeterminate directory sync did not stop the persistent service")
		}
	}
	if fi, err := store.info(doc); err != nil || fi.Size != 0 || doc.name != "Renamed.bin" {
		t.Fatal("uncertain publication removed the renamed file")
	}
}

func TestLANExactCreatesAndBatchConflicts(t *testing.T) {
	r, reg, primary, other := lanFixture(t)
	store, err := persistentShares(r.app, reg, primary, other)
	if err != nil {
		t.Fatal(err)
	}
	sh := store.shares[3]
	first, err := store.create(sh, "Log.txt", []byte("first"))
	if err != nil {
		t.Fatal(err)
	}
	if err = store.rename(sh, first, "log.txt"); err != nil {
		t.Fatal(err)
	}
	second, err := store.create(sh, "Log.txt", nil)
	if err != nil || second.inode == first.inode {
		t.Fatalf("case-sensitive SMB create failed: %v", err)
	}
	if _, err := store.create(sh, "Log.txt", []byte("replace")); !errors.Is(err, syscall.EEXIST) {
		t.Fatal("duplicate exact name allowed")
	}
	scratch, err := openTransferScratch(other)
	if err != nil {
		t.Fatal(err)
	}
	defer scratch.close()
	if err := store.publishNewFile(sh, scratch, "stage", "LOG.txt", 0); !errors.Is(err, destinationChanged) {
		t.Fatal("batch upload missed a case-insensitive conflict")
	}
	buf := make([]byte, 5)
	if n, err := store.read(first, buf, 0); err != nil || n != len(buf) || string(buf) != "first" {
		t.Fatal("original content changed")
	}
}

func TestLANShutdownKeepsPublishedAndUnrelatedData(t *testing.T) {
	r, reg, primary, other := lanFixture(t)
	store, err := persistentShares(r.app, reg, primary, other)
	if err != nil {
		t.Fatal(err)
	}
	stale, err := openTransferScratch(other)
	if err != nil {
		t.Fatal(err)
	}
	defer stale.close()
	batch, err := store.beginUpload(store.shares[3], "robin", uploadStart{
		ID:    "00000000-0000-4000-8000-000000000001",
		Files: []uploadMetadata{descriptor("Done.txt", "first"), descriptor("Partial.txt", "abcdef")},
	})
	if err != nil {
		t.Fatal(err)
	}
	for _, chunk := range []uploadChunk{{0, 0, []byte("first")}, {1, 0, []byte("abc")}} {
		if err := store.appendUpload(batch, chunk); err != nil {
			t.Fatal(err)
		}
	}
	stage := filepath.Join(other.Name(), batch.scratch.name)
	store.closePendingUploads()
	store.closePendingUploads()
	if _, err := os.Stat(stage); !os.IsNotExist(err) || batch.scratch != nil {
		t.Fatal("incomplete upload left on disk")
	}
	if _, err := os.Stat(filepath.Join(other.Name(), stale.name)); err != nil {
		t.Fatal("unrelated directory removed")
	}
	if data, err := os.ReadFile(filepath.Join(other.Name(), "transfers", "Done.txt")); err != nil || string(data) != "first" {
		t.Fatal("published upload lost on shutdown")
	}
}

func TestLANRejectChangedRoots(t *testing.T) {
	for _, kind := range []string{"unknown user", "missing group", "duplicate user", "missing note", "link", "hard link", "hidden", "oversized"} {
		t.Run(kind, func(t *testing.T) {
			r, reg, primary, other := lanFixture(t)
			path := filepath.Join(other.Name(), "transfers", "Test")
			var err error
			switch kind {
			case "unknown user":
				reg.Users[0] = "alex"
			case "missing group":
				reg.Group = "different"
			case "duplicate user":
				reg.Users[0] = reg.Users[1]
			case "missing note":
				err = r.app.directory.data.Remove(reg.Group + "/" + noteName)
			case "link":
				err = os.Symlink(other.Name(), path)
			case "hard link":
				if err = os.WriteFile(path, []byte("sample"), 0600); err == nil {
					err = os.Link(path, path+"2")
				}
			case "hidden":
				err = os.WriteFile(filepath.Join(other.Name(), "transfers", ".hidden"), nil, 0600)
			case "oversized":
				err = os.WriteFile(path, make([]byte, lanMaxFile+1), 0600)
			}
			if err != nil {
				t.Fatal(err)
			}
			if _, err := persistentShares(r.app, reg, primary, other); err == nil {
				t.Fatal("unexpected object or mapping accepted")
			}
		})
	}
}
