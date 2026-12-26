package main

import (
	"bytes"
	"crypto/sha256"
	"errors"
	"io"
	"maps"
	"net/url"
	"os"
	"testing"
	"time"

	"golang.org/x/sys/unix"
)

// The launcher supplies two small ext4 mounts and bounds the filler outside
// the registered target. This test never fills an arbitrary filesystem.
func TestFaultFullMove(t *testing.T) {
	if os.Getenv("RUNMYBOX_FAULT_TEST") != "full" {
		t.Skip("requires the disposable fault review")
	}
	r, store := mountedTransferFixture(t, "RUNMYBOX_TEST_TRANSFER_VOLUME")
	robin := r.loginAs("robin", "review-test-only")
	source := store.findDirectory("inbox", "")
	target := store.findDirectory("transfers", "")
	open := func(sh *share) *os.File {
		t.Helper()
		dir, err := store.openDirectory(sh)
		if err != nil {
			t.Fatal(err)
		}
		t.Cleanup(func() { dir.Close() })
		return dir
	}
	from, to := open(source), open(target)
	if cross, err := crossesMount(from, to); err != nil || !cross {
		t.Fatal("expected separate mounts", err)
	}

	for i, name := range []string{"Taken.bin", "Other.bin"} {
		if _, err := store.create(target, name, bytes.Repeat([]byte{byte(i + 1)}, maxFile/2)); err != nil {
			t.Fatal(err)
		}
	}
	input := fileTransfer{Mode: "move", Source: fileLocation{Share: "inbox"}, Destination: fileLocation{Share: "transfers"}}
	var plans []plannedTransfer
	for i, name := range []string{"Taken.bin", "Second.bin"} {
		doc, err := store.create(source, name, bytes.Repeat([]byte{byte(i + 3)}, maxFile))
		if err != nil {
			t.Fatal(err)
		}
		input.Items = append(input.Items, transferItem{Name: name, Revision: doc.revision, KeepBoth: i == 0})
		plans = append(plans, plannedTransfer{entry: transferEntry{file: doc}, target: name})
	}
	plans[0].target = "Taken - 2.bin"

	type fingerprint struct {
		id, revision   string
		hash           [32]byte
		inode          uint64
		uid, gid, mode uint32
	}
	snapshot := func(sh *share) map[string]fingerprint {
		t.Helper()
		names, err := open(sh).Readdirnames(-1)
		if err != nil || len(names) != len(sh.files) || len(sh.children) != 0 {
			t.Fatalf("unexpected entries in %s: %v, %v", sh.id, names, err)
		}
		files := make(map[string]fingerprint)
		for _, name := range names {
			doc := sh.files[name]
			if doc == nil || doc.parent != sh || store.documents[doc.id] != doc {
				t.Fatalf("unexpected registration: %s", name)
			}
			file, stat, err := store.open(doc, unix.O_RDONLY)
			if err != nil {
				t.Fatal(err)
			}
			if stat.Uid != uint32(os.Geteuid()) || stat.Gid != uint32(os.Getegid()) || stat.Mode&0777 != 0600 {
				t.Fatalf("unexpected owner or mode for %s", name)
			}
			data, err := io.ReadAll(file)
			file.Close()
			if err != nil {
				t.Fatal(err)
			}
			path := sharesURL + "/" + sh.id + "/entries/" + url.PathEscape(name) + "/content"
			if !bytes.Equal(data, r.check(request("GET", path, robin, ""), 200).Body.Bytes()) {
				t.Fatalf("API disagrees with disk for %s", name)
			}
			files[name] = fingerprint{doc.id, doc.revision, sha256.Sum256(data), stat.Ino, stat.Uid, stat.Gid, stat.Mode}
		}
		return files
	}
	originals, occupied := snapshot(source), snapshot(target)
	for _, name := range []string{"Taken.bin", "Second.bin"} {
		t.Logf("source %s sha256=%x", name, originals[name].hash)
	}
	for _, name := range []string{"Taken.bin", "Other.bin"} {
		t.Logf("target %s sha256=%x", name, occupied[name].hash)
	}
	check := func() {
		t.Helper()
		if !maps.Equal(originals, snapshot(source)) || !maps.Equal(occupied, snapshot(target)) {
			t.Fatal("source or occupied target changed, or data was incorrectly published")
		}
	}
	var fs unix.Statfs_t
	if err := unix.Fstatfs(int(to.Fd()), &fs); err != nil {
		t.Fatal(err)
	}
	free := int64(fs.Bavail) * fs.Bsize
	if free <= maxFile || free >= 2*maxFile {
		t.Fatalf("expected room for only the first file, got %d bytes", free)
	}

	// Inspect the actual copy failure below the application's capacity limits.
	start := time.Now()
	err := store.commitTransfer(t.Context(), from, to, target, plans, true)
	elapsed := time.Since(start)
	if !errors.Is(err, unix.ENOSPC) || plans[0].entry.inode == 0 || plans[1].entry.inode != 0 {
		t.Fatalf("expected ENOSPC during the second staged copy, got %v", err)
	}
	check()
	start = time.Now()
	r.transfer(robin, input, 507)
	api := time.Since(start)
	check()
	t.Logf("%d bytes free, staged 1/2, ENOSPC in %s, HTTP 507 in %s, %d source and %d target files unchanged",
		free, elapsed, api, len(originals), len(occupied))
}
