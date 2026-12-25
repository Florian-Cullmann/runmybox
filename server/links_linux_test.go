package main

import (
	"bytes"
	"crypto/rand"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"
)

func linkFixture(t *testing.T) (*review, *shareStore, ticket, linkRequest, linkRequest) {
	t.Helper()
	r, store := setupFiles(t)
	admin := r.signIn()
	folder := store.shares[0].children["Documents"]
	doc := folder.files["Field log.txt"]
	read := linkTarget{"read", "robin", folder.id, doc.id, doc.name, doc.revision}
	upload := linkTarget{Mode: "upload", Share: "robin", Folder: folder.id}
	return r, store, admin, linkRequest{read, 10, rand.Text()}, linkRequest{upload, 10, rand.Text()}
}

func (r *review) sharing(admin ticket, enabled bool, version uint64) {
	r.Helper()
	r.action(admin, linksURL+"/policy", setSharing{&enabled, version}, 200)
}

func (r *review) reviewLink(admin ticket, input linkRequest) decision {
	r.Helper()
	res := r.action(admin, linksURL+"/review", input, 200)
	var result linkReview
	if json.Unmarshal(res.Body.Bytes(), &result) != nil || result.Token == "" || result.Mode != input.Target.Mode ||
		result.Path == "" || !result.ExpiresAt.Equal(r.now.Add(time.Duration(input.Minutes)*time.Minute)) ||
		strings.Contains(res.Body.String(), input.Password) || strings.Contains(res.Body.String(), "secret") {
		r.Fatal("missing or unsafe link review")
	}
	return decision{result.Token}
}

func (r *review) publishLink(admin ticket, input linkRequest) guestRequest {
	r.Helper()
	approval := r.reviewLink(admin, input)
	res := r.action(admin, linksURL+"/confirm", approval, 200)
	r.action(admin, linksURL+"/confirm", approval, 409)
	var grant guestRequest
	if json.Unmarshal(res.Body.Bytes(), &grant) != nil || grant.Secret == "" || grant.Secret == approval.Token {
		r.Fatal("missing guest credential")
	}
	grant.Password = input.Password
	return grant
}

func TestLinkAuthorityAndConfirmation(t *testing.T) {
	r, store, admin, read, upload := linkFixture(t)
	member := r.loginAs("morgan", "morgan-test-only")
	second := r.loginAs("robin", "review-test-only")
	r.action(admin, linksURL+"/review", read, 403)
	r.action(member, linksURL+"/policy", map[string]bool{"enabled": true}, 403)
	r.check(request("GET", linksURL, member, ""), 403)
	r.check(request("GET", linksURL, ticket{}, ""), 401)
	viewerRequest := request("GET", linksURL, ticket{}, "")
	viewerRequest.Header.Set("Authorization", "Bearer "+store.viewerKey)
	r.check(viewerRequest, 403)
	r.action(ticket{admin.cookie, "incorrect"}, linksURL+"/policy", map[string]bool{"enabled": true}, 403)
	r.sharing(admin, true, 0)
	r.action(admin, linksURL+"/policy", map[string]bool{"enabled": false}, 409)
	shared := upload
	shared.Target = linkTarget{Mode: "upload", Share: "inbox"}
	r.action(member, linksURL+"/review", shared, 403)
	shared.Target.Share = "morgan"
	r.action(admin, linksURL+"/review", shared, 404)
	for _, bad := range []linkRequest{{read.Target, 0, read.Password}, {read.Target, 10081, read.Password},
		{read.Target, 10, "short"}, {read.Target, 10, strings.Repeat(" ", 15)}, {linkTarget{Mode: "upload", Share: "inbox", Name: "x"}, 1, read.Password}} {
		r.action(admin, linksURL+"/review", bad, 400)
	}
	stale := read
	stale.Target.Revision = rand.Text()
	r.action(admin, linksURL+"/review", stale, 404)
	cancel := r.reviewLink(admin, read)
	r.action(second, linksURL+"/confirm", cancel, 409)
	r.action(admin, linksURL+"/confirm", map[string]string{"token": cancel.Token, "mode": "upload"}, 400)
	r.action(admin, linksURL+"/cancel", cancel, 204)
	r.action(admin, linksURL+"/confirm", cancel, 409)
	expired := r.reviewLink(admin, upload)
	r.now = r.now.Add(2 * time.Minute)
	r.action(admin, linksURL+"/confirm", expired, 409)
	pending := r.reviewLink(admin, upload)
	if _, err := store.create(store.shares[0].children["Documents"], "New.txt", nil); err != nil {
		t.Fatal(err)
	}
	r.action(admin, linksURL+"/confirm", pending, 409)
	pending = r.reviewLink(admin, read)
	r.check(request("POST", lockPath, admin, ""), 204)
	r.action(admin, linksURL+"/confirm", pending, 401)
	if len(store.links.active) != 0 || r.app.sessions.active[admin.cookie.Value].files.link != nil {
		t.Fatal("unconfirmed link or retained confirmation")
	}
}

// Use a separate TLS client with no cookie jar. A guest receives neither a
// desktop identity nor a session as a side effect of a successful transfer.
func TestGuestLinksOverTLS(t *testing.T) {
	r, _, admin, read, upload := linkFixture(t)
	ts := httptest.NewTLSServer(r.handler)
	defer ts.Close()
	client := ts.Client()
	send := func(mode string, grant guestRequest, want int) {
		t.Helper()
		body, _ := json.Marshal(grant)
		req, err := http.NewRequest("POST", ts.URL+guestURL+"/"+mode, bytes.NewReader(body))
		if err != nil {
			t.Fatal(err)
		}
		req.Host = strings.TrimPrefix(localOrigin, "https://")
		req.Header = request("POST", guestURL, ticket{token: "guest"}, "").Header
		res, err := client.Do(req)
		if err != nil {
			t.Fatal(err)
		}
		defer res.Body.Close()
		data, err := io.ReadAll(res.Body)
		if err != nil || res.StatusCode != want || len(res.Cookies()) != 0 || res.Header.Get("Cache-Control") != "no-store" {
			t.Fatalf("guest %s got %d, expected %d or unsafe response", mode, res.StatusCode, want)
		}
		if want == 200 {
			if string(data) != "The trail is clear.\n" || res.Header.Get("Content-Disposition") != `attachment; filename="Field log.txt"` ||
				res.Header.Get("Content-Type") != "application/octet-stream" {
				t.Fatal("wrong download")
			}
		} else if bytes.Contains(data, []byte(grant.Password)) || bytes.Contains(data, []byte(grant.Secret)) || bytes.Contains(data, []byte("Field log")) {
			t.Fatal("guest response disclosed protected data")
		}
	}
	r.sharing(admin, true, 0)
	issuePair := func() (guestRequest, guestRequest) {
		file, drop := r.publishLink(admin, read), r.publishLink(admin, upload)
		drop.Name, drop.Content = "Delivery.bin", []byte{0, 255, 1, 2}
		return file, drop
	}
	denyPair := func(file, drop guestRequest) {
		send("read", file, 403)
		drop.Name = "Unexpected.bin"
		send("upload", drop, 403)
	}
	file, drop := issuePair()
	send("read", file, 200)
	send("upload", drop, 204)
	badFile, badDrop := file, drop
	badFile.Password, badDrop.Password = rand.Text(), rand.Text()
	denyPair(badFile, badDrop)
	listing := r.check(request("GET", linksURL, admin, ""), 200)
	var settings linkSettings
	if json.Unmarshal(listing.Body.Bytes(), &settings) != nil || len(settings.Links) != 2 || !settings.Enabled {
		t.Fatal("missing active links")
	}
	for _, secret := range []string{file.Secret, file.Password, drop.Secret, drop.Password} {
		if strings.Contains(listing.Body.String(), secret) {
			t.Fatal("secret in settings")
		}
	}
	for _, link := range settings.Links {
		r.action(admin, linksURL+"/revoke", revokeLink{link.ID}, 200)
	}
	denyPair(file, drop)
	file, drop = issuePair()
	r.now = r.now.Add(10 * time.Minute)
	denyPair(file, drop)
	file, drop = issuePair()
	pending := r.reviewLink(admin, upload)
	r.sharing(admin, false, 1)
	denyPair(file, drop)
	r.action(admin, linksURL+"/review", upload, 403)
	r.sharing(admin, true, 2)
	r.action(admin, linksURL+"/confirm", pending, 409)
	denyPair(file, drop)
	path := sharesURL + "/robin/entries/"
	folder := "?folder=" + upload.Target.Folder
	r.check(request("GET", path+"Unexpected.bin/content"+folder, admin, ""), 404)
	if got := r.check(request("GET", path+"Delivery.bin/content"+folder, admin, ""), 200); !bytes.Equal(got.Body.Bytes(), drop.Content) {
		t.Fatal("guest bytes changed")
	}
}

func TestGuestBoundaries(t *testing.T) {
	r, store, admin, read, upload := linkFixture(t)
	r.sharing(admin, true, 0)
	file, drop := r.publishLink(admin, read), r.publishLink(admin, upload)
	guest := ticket{token: "guest"}
	for _, path := range []string{sharesURL, sharesURL + "/robin/entries", sharesURL + "/inbox/entries", linksURL, editorURL} {
		r.check(request("GET", path, guest, ""), 401)
	}
	r.action(guest, guestURL+"/read", drop, 403)
	r.action(guest, guestURL+"/read", guestRequest{Secret: rand.Text(), Password: file.Password}, 403)
	body, _ := json.Marshal(file)
	foreign := request("POST", guestURL+"/read", guest, string(body))
	foreign.Header.Set("Origin", "https://example.invalid")
	r.check(foreign, 403)
	mixed := request("POST", guestURL+"/read", guest, string(body))
	mixed.Header.Set("Authorization", "Bearer "+store.viewerKey)
	r.check(mixed, 403)
	r.action(ticket{admin.cookie, "guest"}, guestURL+"/read", file, 403)
	r.action(ticket{}, guestURL+"/read", file, 403)
	r.action(guest, guestURL+"/read?folder=inbox", file, 403)
	r.action(guest, guestURL+"/upload", map[string]any{"secret": drop.Secret, "password": drop.Password, "name": "File", "content": "", "share": "inbox"}, 400)
	file.Name, file.Content = "File", []byte("test")
	r.action(guest, guestURL+"/upload", file, 403)
	r.action(guest, guestURL+"/read", file, 400)
	drop.Content = []byte("test")
	for _, name := range []string{"../other", "a/b", "a\\b", "/other", ".hidden", "name."} {
		drop.Name = name
		r.action(guest, guestURL+"/upload", drop, 400)
	}
	for _, name := range []string{"Field log.txt", "FIELD LOG.txt", "Empty"} {
		drop.Name = name
		r.action(guest, guestURL+"/upload", drop, 403)
	}
	drop.Name, drop.Content = "Full.bin", bytes.Repeat([]byte{9}, maxFile+1)
	r.action(guest, guestURL+"/upload", drop, 400)
	drop.Content = drop.Content[:maxFile]
	r.action(guest, guestURL+"/upload", drop, 204)
	folder := store.shares[0].children["Documents"]
	if data, err := r.app.directory.data.ReadFile(folder.dir + "/Full.bin"); err != nil || !bytes.Equal(data, drop.Content) {
		t.Fatal("wrong upload")
	}
	if data, err := r.app.directory.data.ReadFile(folder.dir + "/Field log.txt"); err != nil || string(data) != "The trail is clear.\n" {
		t.Fatal("overwritten sibling")
	}
	if len(folder.files) != 2 || len(folder.children["Empty"].files) != 0 {
		t.Fatal("unrelated file")
	}
}

func TestLinkTargetChangesAndAccessLoss(t *testing.T) {
	r, store, admin, read, upload := linkFixture(t)
	r.sharing(admin, true, 0)
	guest := ticket{token: "guest"}
	file, drop := r.publishLink(admin, read), r.publishLink(admin, upload)
	drop.Name, drop.Content = "New.txt", []byte("sample")
	docs := store.shares[0].children["Documents"]
	doc := docs.files["Field log.txt"]
	doc.writer = 1
	r.action(guest, guestURL+"/read", file, 403)
	doc.writer = 0
	doc.revision = rand.Text()
	r.action(guest, guestURL+"/read", file, 403)
	for _, route := range [][2]string{{"robin", "inbox"}, {"inbox", "robin"}} {
		r.transfer(admin, fileTransfer{Mode: "move", Source: fileLocation{Share: route[0]}, Destination: fileLocation{Share: route[1]},
			Items: []transferItem{{Name: docs.name, Revision: docs.revision}}}, 204)
		r.action(guest, guestURL+"/upload", drop, 403)
	}
	upload.Target = linkTarget{Mode: "upload", Share: "inbox"}
	shared := store.shares[2].files[noteName]
	read.Target = linkTarget{"read", "inbox", "", shared.id, shared.name, shared.revision}
	file, drop = r.publishLink(admin, read), r.publishLink(admin, upload)
	drop.Name, drop.Content = "New.txt", []byte("sample")
	owner := r.app.directory.users["robin"]
	owner.admin = false
	r.action(guest, guestURL+"/upload", drop, 403)
	owner.admin = true
	change := change{Revision: r.app.directory.revision, Action: "membership", Group: store.shares[2].group, Members: []string{"morgan"}}
	approval := r.preview(admin, change)
	r.post(admin, "confirm", decision{approval.Token}, 200, nil)
	r.action(guest, guestURL+"/read", file, 403)
	r.action(guest, guestURL+"/upload", drop, 403)
	change.Revision++
	change.Members = []string{"morgan", "robin"}
	r.app.directory.apply(change)
	r.action(guest, guestURL+"/read", file, 403)
	r.action(guest, guestURL+"/upload", drop, 403)
	if docs.files["New.txt"] != nil || store.shares[2].files["New.txt"] != nil {
		t.Fatal("superseded link uploaded")
	}
}

func TestGuestSavedBytesAndIdentity(t *testing.T) {
	r, store, admin, read, _ := linkFixture(t)
	r.sharing(admin, true, 0)
	file := r.publishLink(admin, read)
	data := r.app.directory.data
	path := store.shares[0].children["Documents"].dir + "/" + read.Target.Name
	if err := data.WriteFile(path, []byte("Unreviewed version"), 0600); err != nil {
		t.Fatal(err)
	}
	guest := ticket{token: "guest"}
	r.action(guest, guestURL+"/read", file, 403)
	if err := data.Rename(path, path+".moved"); err != nil {
		t.Fatal(err)
	}
	if err := data.WriteFile(path, []byte("The trail is clear.\n"), 0600); err != nil {
		t.Fatal(err)
	}
	r.action(guest, guestURL+"/read", file, 403)
}

func TestGuestFailureBudget(t *testing.T) {
	r, _, admin, read, _ := linkFixture(t)
	r.sharing(admin, true, 0)
	guest := ticket{token: "guest"}
	file := r.publishLink(admin, read)
	bad := file
	bad.Password = rand.Text()
	for range 5 {
		r.action(guest, guestURL+"/read", bad, 403)
	}
	r.action(guest, guestURL+"/read", file, 403)
	r.now = r.now.Add(time.Minute)
	r.action(guest, guestURL+"/read", file, 200)
}
