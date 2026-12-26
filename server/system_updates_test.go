package main

import (
	"archive/zip"
	"bytes"
	"crypto/ed25519"
	"encoding/json"
	"fmt"
	"testing"
	"time"

	"github.com/Florian-Cullmann/runmybox/server/update"
)

func TestSystemUpdateRequiresCurrentAdminAndSpecificApproval(t *testing.T) {
	r := setup(t)
	admin := r.signIn()
	member := r.loginAs("morgan", "morgan-test-only")
	r.check(request("GET", updatesPath, admin, ""), 503)
	pub, key, err := ed25519.GenerateKey(nil)
	if err != nil {
		t.Fatal(err)
	}
	media, err := update.Open(t.TempDir(), pub)
	if err != nil {
		t.Fatal(err)
	}
	defer media.Close()
	image := testImages(t, key)
	if err = media.Initialize(image(1)); err != nil {
		t.Fatal(err)
	}
	stop := make(chan struct{})
	r.app.updates = &systemReview{media: media, running: 1, restart: stop, uploading: make(chan struct{}, 1)}
	r.check(request("GET", updatesPath, ticket{}, ""), 401)
	r.check(request("GET", updatesPath, member, ""), 403)
	r.check(request("GET", updatesPath, ticket{admin.cookie, member.token}, ""), 403)
	r.check(request("GET", updatesPath, admin, ""), 200)
	file := image(2)
	preview := func(actor ticket, raw []byte, status int) string {
		req := request("POST", updatesPath+"/review", actor, string(raw))
		req.Header.Set("Content-Type", "application/octet-stream")
		res := r.check(req, status)
		if status != 200 {
			return ""
		}
		var plan proposal
		if err := json.Unmarshal(res.Body.Bytes(), &plan); err != nil || plan.Target != "0.0.2" || plan.Token == "" || plan.Size != len(file) {
			t.Fatal("wrong preview")
		}
		return fmt.Sprintf(`{"token":"%s"}`, plan.Token)
	}
	install := func(actor ticket, token string, status int) {
		r.check(request("POST", updatesPath+"/install", actor, token), status)
	}
	preview(member, file, 403)
	preview(admin, file[:16], 400)
	req := request("POST", updatesPath+"/review", admin, "")
	req.ContentLength = update.MaxSize + 1
	req.Header.Set("Content-Type", "application/octet-stream")
	r.check(req, 400)
	token := preview(admin, file, 200)
	preview(admin, file[:16], 400)
	install(admin, token, 409)
	token = preview(admin, file, 200)
	install(member, token, 403)
	second := r.signIn()
	install(second, token, 409)
	r.check(request("POST", updatesPath+"/cancel", admin, token), 200)
	install(admin, token, 409)
	token = preview(admin, file, 200)
	r.now = r.now.Add(2 * time.Minute)
	install(admin, token, 409)
	token = preview(admin, file, 200)
	r.app.directory.revision++
	install(admin, token, 409)
	token = preview(admin, file, 200)
	latest := preview(admin, file, 200)
	install(admin, token, 409)
	select {
	case <-stop:
		t.Fatal("premature restart")
	default:
	}
	install(admin, latest, 200)
	install(admin, latest, 409)
	select {
	case <-stop:
	default:
		t.Fatal("no restart")
	}
	b, err := media.Start()
	if err != nil || b.Version != 2 || !b.Trial {
		t.Fatal("missing staged release", err)
	}
}

func testImages(t *testing.T, key ed25519.PrivateKey) func(uint32) []byte {
	t.Helper()
	var buf bytes.Buffer
	writer := zip.NewWriter(&buf)
	for _, name := range []string{"index.html", "assets/test.js"} {
		w, err := writer.Create(name)
		if err != nil {
			t.Fatal(err)
		}
		fmt.Fprint(w, "sample")
	}
	if err := writer.Close(); err != nil {
		t.Fatal(err)
	}
	return func(n uint32) []byte {
		b, err := update.Pack(key, update.Platform(), n, 1, []byte("sample"), buf.Bytes())
		if err != nil {
			t.Fatal(err)
		}
		return b
	}
}
