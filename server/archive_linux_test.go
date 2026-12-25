package main

import (
	"archive/zip"
	"bytes"
	"crypto/rand"
	"encoding/json"
	"fmt"
	"io"
	"net/http/httptest"
	"os"
	"strings"
	"testing"
)

func (r *review) action(auth ticket, path string, body any, status int) *httptest.ResponseRecorder {
	r.Helper()
	data, err := json.Marshal(body)
	if err != nil {
		r.Fatal(err)
	}
	return r.check(request("POST", path, auth, string(data)), status)
}

func TestZIPRoundTrip(t *testing.T) {
	r, store := setupFiles(t)
	auth := r.loginAs("robin", "review-test-only")
	home := store.shares[0]
	docs := home.children["Documents"]
	empty := docs.children["Empty"]
	payload := bytes.Repeat([]byte{0, 0xfd, 0xff, 13}, maxFile/4)
	file, err := store.create(empty, "Sample.bin", payload)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := store.subdir(docs, "Blank"); err != nil {
		t.Fatal(err)
	}
	input := archiveRequest{Mode: "create", Name: "Trip.zip", Location: fileLocation{Share: home.id},
		Items: []archiveItem{{docs.name, docs.revision}, {noteName, home.files[noteName].revision}}}
	r.action(auth, archiveURL, input, 204)
	archive := home.files[input.Name]
	raw, err := r.app.directory.data.ReadFile(home.dir + "/" + archive.name)
	if err != nil {
		t.Fatal(err)
	}
	reader, err := zip.NewReader(bytes.NewReader(raw), int64(len(raw)))
	if err != nil {
		t.Fatal(err)
	}
	f, err := reader.Open("Documents/Empty/Sample.bin")
	if err != nil {
		t.Fatal(err)
	}
	got, err := io.ReadAll(f)
	f.Close()
	if err != nil || !bytes.Equal(got, payload) {
		t.Fatal("ZIP member differs from the original")
	}
	input.Name = "trip.ZIP"
	r.action(auth, archiveURL, input, 409)
	input.Mode, input.Name, input.Items = "extract", "Copy", []archiveItem{{archive.name, archive.revision}}
	r.action(auth, archiveURL, input, 204)
	copy := home.children["Copy"]
	copyDocs := copy.children["Documents"]
	recovered := copyDocs.children["Empty"].files[file.name]
	if recovered.id == file.id || store.documents[recovered.id] != recovered || copyDocs.children["Blank"] == nil || copy.files[noteName].protected {
		t.Fatal("incorrect identities, protection or missing empty folder")
	}
	input.Name = "COPY"
	before := home.revision
	r.action(auth, archiveURL, input, 409)
	if home.revision != before || len(home.children) != 2 {
		t.Fatal("conflicting extraction changed the folder")
	}
	for _, doc := range []*document{file, recovered} {
		got, err := r.app.directory.data.ReadFile(doc.parent.dir + "/" + doc.name)
		if err != nil || !bytes.Equal(got, payload) {
			t.Fatal("original or extracted bytes differ")
		}
	}
}

type zipMember struct {
	name string
	mode os.FileMode
	data []byte
}

func makeZIP(t *testing.T, parts ...zipMember) []byte {
	t.Helper()
	var data bytes.Buffer
	w := zip.NewWriter(&data)
	for _, part := range parts {
		h := &zip.FileHeader{Name: part.name, Method: zip.Deflate}
		h.SetMode(part.mode)
		f, err := w.CreateHeader(h)
		if err != nil {
			t.Fatal(err)
		}
		if _, err := f.Write(part.data); err != nil {
			t.Fatal(err)
		}
	}
	if err := w.Close(); err != nil {
		t.Fatal(err)
	}
	return data.Bytes()
}

func TestZIPRejectsUnsafeEntriesAndPartialPublication(t *testing.T) {
	r, store := setupFiles(t)
	auth := r.loginAs("robin", "review-test-only")
	target := store.shares[2]
	check := func(data []byte, status int) {
		t.Helper()
		doc, err := store.create(target, fmt.Sprintf("test-%d.zip", len(target.files)), data)
		if err != nil {
			t.Fatal(err)
		}
		before := target.revision
		input := archiveRequest{Mode: "extract", Name: "Result", Location: fileLocation{Share: target.id}, Items: []archiveItem{{doc.name, doc.revision}}}
		r.action(auth, archiveURL, input, status)
		if status == 204 {
			return
		}
		entries, err := os.ReadDir(r.app.directory.data.Name() + "/" + target.dir)
		if err != nil || before != target.revision || len(target.children) != 0 || len(entries) != len(target.files) {
			t.Fatal("leftover output or staging directory")
		}
	}
	check([]byte("not a zip"), 400)
	first := zipMember{"Good.txt", 0600, []byte("valid prefix")}
	for _, invalid := range []zipMember{
		{"../escape", 0, nil}, {"a/../../escape", 0, nil}, {"/absolute", 0, nil}, {"a//b", 0, nil}, {"a/./b", 0, nil},
		{"a\\b", 0, nil}, {"file.", 0, nil}, {"C:/root", 0, nil}, {"link", os.ModeSymlink, []byte("Good.txt")},
		{"pipe", os.ModeNamedPipe, nil}, {"Good.txt", 0, nil}, {"good.txt", 0, nil}, {"Good.txt/more", 0, nil},
		{strings.Repeat("a/", maxArchiveDepth) + "b", 0, nil}, {"big", 0, make([]byte, maxFile+1)},
	} {
		check(makeZIP(t, first, invalid), 400)
	}
	check(makeZIP(t, zipMember{"sub/a", 0, nil}, zipMember{"Sub/b", 0, nil}), 400)
	// Corrupt the second checksum after the first member has already been staged.
	bad := makeZIP(t, first, zipMember{"last.txt", 0, []byte("last bytes")})
	bad[bytes.LastIndex(bad, []byte("PK\x01\x02"))+16] ^= 0xff
	check(bad, 400)
	var parts []zipMember
	for i := range maxEntries {
		parts = append(parts, zipMember{fmt.Sprintf("implicit/%d", i), 0, nil})
	}
	check(makeZIP(t, parts...), 400)
	for i := 0; i < maxArchiveBytes/maxFile+1; i++ {
		parts[i].data = make([]byte, maxFile)
	}
	check(makeZIP(t, parts[:maxArchiveBytes/maxFile+1]...), 400)
	check(makeZIP(t, zipMember{"a/b/c.bin", 0, []byte("nested")}, zipMember{"a/", os.ModeDir, nil}), 204)
	if target.children["Result"].children["a"].children["b"].files["c.bin"] == nil {
		t.Fatal("implicit directory lost")
	}
}

func TestZIPChecksSourcesAndOutputLimit(t *testing.T) {
	r, store := setupFiles(t)
	robin := r.loginAs("robin", "review-test-only")
	morgan := r.loginAs("morgan", "morgan-test-only")
	home := store.shares[0]
	docs := home.children["Documents"]
	input := archiveRequest{Mode: "create", Name: "A.zip", Location: fileLocation{Share: home.id}, Items: []archiveItem{{docs.name, docs.revision}}}
	r.action(morgan, archiveURL, input, 404)
	r.action(ticket{robin.cookie, "wrong"}, archiveURL, input, 403)
	file := docs.files["Field log.txt"]
	file.writer = 1
	r.action(robin, archiveURL, input, 409)
	file.writer = 0
	if err := r.app.directory.data.Symlink("../"+noteName, docs.dir+"/Link"); err != nil {
		t.Fatal(err)
	}
	r.action(robin, archiveURL, input, 409)
	if err := r.app.directory.data.Remove(docs.dir + "/Link"); err != nil {
		t.Fatal(err)
	}
	random := make([]byte, maxFile)
	rand.Read(random)
	if _, err := store.create(docs, "Full.bin", random); err != nil {
		t.Fatal(err)
	}
	r.action(robin, archiveURL, input, 409)
	input.Items[0].Revision = docs.revision
	r.action(robin, archiveURL, input, 400)
	if len(home.files) != 1 || home.files[input.Name] != nil {
		t.Fatal("published oversized archive")
	}
}

func TestZIPFullMountRemovesStaging(t *testing.T) {
	r, s := mountedTransferFixture(t, "RUNMYBOX_TEST_TRANSFER_VOLUME")
	auth := r.loginAs("robin", "review-test-only")
	target := s.shares[3]
	// Two uncompressed files plus their source exceed the test-only 2 MiB mount.
	content := makeZIP(t, zipMember{"sub/a", 0600, make([]byte, maxFile)}, zipMember{"sub/b", 0600, make([]byte, maxFile)})
	doc, err := s.create(target, "Volume.zip", content)
	if err != nil {
		t.Fatal(err)
	}
	before := target.revision
	input := archiveRequest{Mode: "extract", Location: fileLocation{Share: target.id}, Name: "Output", Items: []archiveItem{{doc.name, doc.revision}}}
	r.action(auth, archiveURL, input, 507)
	dir, err := s.openDirectory(target)
	if err != nil {
		t.Fatal(err)
	}
	defer dir.Close()
	names, err := dir.Readdirnames(-1)
	if err != nil || len(names) != 1 || names[0] != doc.name || target.revision != before || len(target.children) != 0 {
		t.Fatal("partial output after storage exhaustion")
	}
	response := r.check(request("GET", sharesURL+"/transfers/entries/Volume.zip/content", auth, ""), 200)
	if !bytes.Equal(response.Body.Bytes(), content) {
		t.Fatal("source ZIP changed")
	}
}
