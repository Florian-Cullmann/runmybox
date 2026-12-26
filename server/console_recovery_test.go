package main

import (
	"bytes"
	"crypto/ed25519"
	"crypto/rand"
	"crypto/sha256"
	"encoding/json"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/Florian-Cullmann/runmybox/server/update"
)

func TestConsoleRecovery(t *testing.T) {
	root := t.TempDir()
	path, slots, trust := filepath.Join(root, "accounts"), t.TempDir(), filepath.Join(root, "boot.pub")
	// Match the private volume root provisioned by boot/init.
	if err := os.Chmod(slots, 0700); err != nil {
		t.Fatal(err)
	}
	pub, key, err := ed25519.GenerateKey(nil)
	if err != nil || os.WriteFile(trust, pub, 0444) != nil {
		t.Fatal("key")
	}
	image := testImages(t, key)
	media, err := update.Open(slots, pub)
	if err != nil {
		t.Fatal(err)
	}
	defer media.Close()
	candidate := image(2)
	if media.Initialize(image(1)) != nil || media.Install(1, candidate, fmt.Sprintf("%x", sha256.Sum256(candidate))) != nil {
		t.Fatal("test installation")
	}

	var out bytes.Buffer
	run := func(input ...string) error {
		out.Reset()
		return recoverAtConsole(path, slots, trust, func() (string, error) {
			if len(input) == 0 {
				return "", io.EOF
			}
			value := input[0]
			input = input[1:]
			return value, nil
		}, &out)
	}
	if run() != errRecover || out.Len() != 0 {
		t.Fatal("prompted with no accounts")
	}
	secret, member := rand.Text(), rand.Text()
	d, err := initializeAdmin(path, "reviewer", secret)
	if err != nil {
		t.Fatal(err)
	}
	if d.createUser("member", member) != "" || d.persist() != "" {
		t.Fatal("new member")
	}
	if run() != errRecover {
		t.Fatal("live directory accepted")
	}
	d.close()
	if run("reviewer", secret, "cancel") == nil || !strings.Contains(out.String(), "Type RECOVER") {
		t.Fatal("missing explicit confirmation")
	}
	if run("member", member, "reviewer", member, "missing", secret) == nil || strings.Count(out.String(), "sign-in failed") != 3 {
		t.Fatal("invalid administrator accepted")
	}
	if strings.Contains(out.String(), member) || strings.Contains(out.String(), secret) {
		t.Fatal("credential leaked")
	}
	if _, err := media.Current(1); err == nil {
		t.Fatal("denial changed the pending release")
	}
	if err := run("reviewer", secret, "RECOVER"); err != nil {
		t.Fatal("authorized recovery refused", err)
	}
	state, err := media.Current(1)
	if err != nil || !state.Interrupted || state.Failed != "0.0.2" {
		t.Fatal(state, err)
	}
	r := setup(t)
	r.app.updates = &systemReview{media: media, running: 1}
	admin := r.signIn()
	memberLogin := r.loginAs("morgan", "morgan-test-only")
	r.check(request("GET", healthPath, memberLogin, ""), 403)
	get := func(ack uint64) healthView {
		method, body := "GET", ""
		if ack != 0 {
			method, body = "POST", fmt.Sprintf(`{"acknowledge":%d}`, ack)
		}
		raw := r.check(request(method, healthPath, admin, body), 200).Body.Bytes()
		var view healthView
		if json.Unmarshal(raw, &view) != nil || len(view.Checks) != 3 || view.Source != "boot" ||
			view.Checks[0].Resource != "space" || view.Checks[1].Level != "ok" ||
			view.Checks[2].Resource != "update" || view.Checks[2].Level != "warning" ||
			bytes.Contains(raw, []byte("0.0.2")) || bytes.Contains(raw, []byte(slots)) {
			t.Fatal("invalid boot status")
		}
		return view
	}
	warning := get(0).Checks[2]
	if warning.Acknowledged || warning.ID == 0 || !get(warning.ID).Checks[2].Acknowledged {
		t.Fatal("warning acknowledgement failed")
	}
	// A successful password check must not authorize recovery if the store
	// becomes unreadable while the administrator is confirming the action.
	if err := media.Install(1, candidate, fmt.Sprintf("%x", sha256.Sum256(candidate))); err != nil {
		t.Fatal(err)
	}
	atConfirmation := func(change func()) error {
		answers := []string{"reviewer", secret}
		return recoverAtConsole(path, slots, trust, func() (string, error) {
			if len(answers) > 0 {
				value := answers[0]
				answers = answers[1:]
				return value, nil
			}
			change()
			return "RECOVER", nil
		}, io.Discard)
	}
	detached := filepath.Join(root, "detached")
	err = atConfirmation(func() {
		if os.Rename(path, detached) != nil || os.Mkdir(path, 0700) != nil {
			t.Fatal("simulate a replaced state directory")
		}
	})
	if err != errRecover || os.Remove(path) != nil || os.Rename(detached, path) != nil {
		t.Fatal("detached accounts were accepted or could not be reattached")
	}
	err = atConfirmation(func() {
		if err := os.WriteFile(filepath.Join(path, accountFile), []byte("damaged"), 0600); err != nil {
			t.Fatal(err)
		}
	})
	if err != errRecover {
		t.Fatal("account damage during confirmation did not stop recovery")
	}
	if _, err := media.Current(1); err == nil {
		t.Fatal("changed the pending release without intact accounts")
	}
	if run("reviewer", secret, "RECOVER") != errRecover || out.Len() != 0 {
		t.Fatal("corrupt store reached sign-in")
	}
}
