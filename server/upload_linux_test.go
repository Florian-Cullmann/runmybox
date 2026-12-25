package main

import (
	"crypto/sha256"
	"encoding/json"
	"fmt"
	"os"
	"testing"
)

const testUploads = "/api/v1/files/uploads/inbox"

func descriptor(name, content string) uploadMetadata {
	return uploadMetadata{Name: name, Size: int64(len(content)), SHA256: fmt.Sprintf("%x", sha256.Sum256([]byte(content)))}
}

func uploadPost(t *testing.T, r *review, auth ticket, path string, body any, status int) uploadView {
	t.Helper()
	data, err := json.Marshal(body)
	if err != nil {
		t.Fatal(err)
	}
	res := r.check(request("POST", path, auth, string(data)), status)
	var view uploadView
	if status == 200 && json.Unmarshal(res.Body.Bytes(), &view) != nil {
		t.Fatal("invalid upload reply")
	}
	return view
}

func pendingUploads(t *testing.T, r *review, auth ticket) []uploadView {
	t.Helper()
	res := r.check(request("GET", testUploads, auth, ""), 200)
	var batches []uploadView
	if json.Unmarshal(res.Body.Bytes(), &batches) != nil {
		t.Fatal("invalid pending upload reply")
	}
	return batches
}

func TestUploadInterruptedBatchAndReplays(t *testing.T) {
	r, store := setupFiles(t)
	robin := r.loginAs("robin", "review-test-only")
	morgan := r.loginAs("morgan", "morgan-test-only")
	const id = "00000000-0000-4000-8000-000000000001"
	start := uploadStart{ID: id, Files: []uploadMetadata{descriptor("Done.txt", "first"), descriptor("Pending.txt", "abcdef"), descriptor("Empty.bin", "")}}
	chunks := testUploads + "/" + id + "/chunks"
	initial := uploadPost(t, r, robin, testUploads, start, 200)
	if len(initial.Files) != len(start.Files) || initial.ID != id {
		t.Fatal("incomplete batch")
	}
	uploadPost(t, r, robin, chunks, uploadChunk{0, 0, []byte("first")}, 200)
	first := uploadChunk{1, 0, []byte("abc")}
	uploadPost(t, r, robin, chunks, first, 200)
	stillPartial := uploadPost(t, r, robin, chunks, first, 200)
	if stillPartial.Files[1].Received != 3 || stillPartial.Files[1].Done {
		t.Fatal("replay changed the partial offset")
	}
	r.check(request("GET", sharesURL+"/inbox/entries/Pending.txt/content", robin, ""), 404)
	if batches := pendingUploads(t, r, morgan); len(batches) != 0 {
		t.Fatal("another account saw the unfinished filenames")
	}
	uploadPost(t, r, morgan, chunks, uploadChunk{1, 3, []byte("def")}, 404)
	secondSession := r.loginAs("robin", "review-test-only")
	batches := pendingUploads(t, r, secondSession)
	if len(batches) != 1 || batches[0].ID != id || batches[0].Files[1].Received != 3 || !batches[0].Files[0].Done {
		t.Fatal("reopening lost the server-confirmed offset or completion")
	}
	retried := uploadPost(t, r, secondSession, testUploads, start, 200)
	if retried.Files[1].Received != 3 {
		t.Fatal("repeating start reset the partial file")
	}
	uploadPost(t, r, secondSession, chunks, uploadChunk{1, 0, []byte("bad")}, 422)
	uploadPost(t, r, secondSession, chunks, uploadChunk{1, 4, []byte("ef")}, 422)
	last := uploadChunk{1, 3, []byte("def")}
	uploadPost(t, r, secondSession, chunks, last, 200)
	uploadPost(t, r, secondSession, chunks, uploadChunk{2, 0, []byte{}}, 200)
	if len(pendingUploads(t, r, secondSession)) != 0 {
		t.Fatal("completed batch still has partial data")
	}
	for _, want := range []struct{ name, content string }{{"Done.txt", "first"}, {"Pending.txt", "abcdef"}, {"Empty.bin", ""}} {
		res := r.check(request("GET", sharesURL+"/inbox/entries/"+want.name+"/content", secondSession, ""), 200)
		if res.Body.String() != want.content {
			t.Fatal("wrong published bytes", want.name)
		}
	}
	inbox := store.findDirectory("inbox", "")
	original := inbox.files["Pending.txt"]
	if err := store.rename(inbox, original, "Moved.txt"); err != nil {
		t.Fatal(err)
	}
	completed := uploadPost(t, r, secondSession, chunks, last, 200)
	if !completed.Files[1].Done || inbox.files["Pending.txt"] != nil || inbox.files["Moved.txt"] != original {
		t.Fatal("replaying a completed upload published a duplicate")
	}
}

func TestUploadDeclineAndDestinationRevision(t *testing.T) {
	r, store := setupFiles(t)
	robin := r.loginAs("robin", "review-test-only")
	const id = "00000000-0000-4000-8000-000000000002"
	start := uploadStart{ID: id, Files: []uploadMetadata{descriptor("Complete.txt", "first"), descriptor("Changed.txt", "abcdef")}}
	chunks := testUploads + "/" + id + "/chunks"
	uploadPost(t, r, robin, testUploads, start, 200)
	uploadPost(t, r, robin, chunks, uploadChunk{0, 0, []byte("first")}, 200)
	uploadPost(t, r, robin, chunks, uploadChunk{1, 0, []byte("abc")}, 200)
	inbox := store.findDirectory("inbox", "")
	external, err := store.create(inbox, "changed.txt", []byte("external bytes"))
	if err != nil {
		t.Fatal(err)
	}
	batches := pendingUploads(t, r, robin)
	if len(batches) != 1 || !batches[0].Changed {
		t.Fatal("changed destination was not reported")
	}
	uploadPost(t, r, robin, chunks, uploadChunk{1, 3, []byte("def")}, 412)
	scratchName := store.uploads[id].scratch.name
	uploadPost(t, r, robin, testUploads+"/"+id+"/discard", struct{}{}, 200)
	if _, err := r.app.directory.data.Stat(scratchName); !os.IsNotExist(err) {
		t.Fatal("discard left staged bytes")
	}
	uploadPost(t, r, robin, chunks, uploadChunk{1, 3, []byte("def")}, 404)
	if len(pendingUploads(t, r, robin)) != 0 || inbox.files["Changed.txt"] != nil || inbox.files["changed.txt"] != external {
		t.Fatal("discard left partial data or replaced the occupied file")
	}
	res := r.check(request("GET", sharesURL+"/inbox/entries/Complete.txt/content", robin, ""), 200)
	if res.Body.String() != "first" {
		t.Fatal("discard changed the completed file")
	}
	res = r.check(request("GET", sharesURL+"/inbox/entries/changed.txt/content", robin, ""), 200)
	if res.Body.String() != "external bytes" {
		t.Fatal("discard changed the external file")
	}
}

func TestUploadRechecksAccessAndVerifiesFinalBytes(t *testing.T) {
	r, store := setupFiles(t)
	robin := r.loginAs("robin", "review-test-only")
	morgan := r.loginAs("morgan", "morgan-test-only")
	const id = "00000000-0000-4000-8000-000000000003"
	start := uploadStart{ID: id, Files: []uploadMetadata{descriptor("Checked.txt", "good")}}
	chunks := testUploads + "/" + id + "/chunks"
	uploadPost(t, r, ticket{morgan.cookie, "wrong"}, testUploads, start, 403)
	uploadPost(t, r, morgan, testUploads, start, 200)
	uploadPost(t, r, morgan, chunks, uploadChunk{0, 0, []byte("bad!")}, 422)
	r.check(request("GET", sharesURL+"/inbox/entries/Checked.txt/content", morgan, ""), 404)
	policy := r.view(robin)
	review := r.preview(robin, change{Action: "membership", Revision: policy.Revision, Group: policy.Groups[0].Folder.ID, Members: []string{"robin"}})
	r.post(robin, "confirm", decision{review.Token}, 200, nil)
	uploadPost(t, r, morgan, chunks, uploadChunk{0, 0, []byte("good")}, 401)
	morgan = r.loginAs("morgan", "morgan-test-only")
	uploadPost(t, r, morgan, chunks, uploadChunk{0, 0, []byte("good")}, 404)
	r.check(request("GET", testUploads, morgan, ""), 404)
	if store.uploads[id].files[0].Done {
		t.Fatal("unauthorized or mismatched bytes committed")
	}
}
