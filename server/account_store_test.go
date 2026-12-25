package main

import (
	"bytes"
	"os"
	"path/filepath"
	"reflect"
	"testing"
	"time"
)

const (
	testAdmin     = "operator"
	adminPassword = "generated-admin-only"
)

func accountReview(t *testing.T, path string, first bool) *review {
	t.Helper()
	var d *directory
	var err error
	if first {
		d, err = initializeAdmin(path, testAdmin, adminPassword)
	} else {
		d, err = openAccounts(path, false)
	}
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(d.close)
	app, err := desktopService(testSite(), localOrigin, d)
	if err != nil {
		t.Fatal(err)
	}
	r := &review{t, app, app.handler(), time.Now()}
	app.sessions.now = func() time.Time { return r.now }
	return r
}

func TestAccountsSurviveRestart(t *testing.T) {
	path := filepath.Join(t.TempDir(), "state")
	r := accountReview(t, path, true)
	for _, init := range []bool{false, true} {
		if other, err := openAccounts(path, init); err == nil {
			other.close()
			t.Fatal("second writer opened an active store")
		}
	}
	r.check(request("POST", api, r.page(), credentialsJSON), 401)
	admin := r.loginAs(testAdmin, adminPassword)
	user := createUserInput{"member", "generated-member-only"}
	r.post(admin, "users", user, 200, nil)
	r.post(admin, "groups", createGroupInput{"Documents"}, 200, nil)
	view := r.view(admin)
	group := view.Groups[0].Folder
	grant := r.preview(admin, change{Revision: view.Revision, Action: "membership", Group: group.ID, Members: []string{user.Name, testAdmin}})
	r.post(admin, "confirm", decision{grant.Token}, 200, nil)
	member := r.loginAs(user.Name, user.Password)
	before := r.read(member, group, 200)
	r.check(request("PUT", layoutPath, member, `{"version":1,"revision":0,"windows":[],"preferences":{"theme":"dark","pins":[]}}`), 204)
	layout := r.readLayout(member)
	view = r.view(admin)
	r.app.directory.close()

	r = accountReview(t, path, false)
	r.check(request("GET", api, member, ""), 401)
	r.check(request("GET", accessPath, admin, ""), 401)
	admin = r.loginAs(testAdmin, adminPassword)
	member = r.loginAs(user.Name, user.Password)
	if !reflect.DeepEqual(view, r.view(admin)) || !reflect.DeepEqual(layout, r.readLayout(member)) || r.read(member, group, 200) != before {
		t.Fatal("account state or contents changed")
	}
	revoke := r.preview(admin, change{Revision: view.Revision, Action: "membership", Group: group.ID, Members: []string{}})
	r.post(admin, "confirm", decision{revoke.Token}, 200, nil)
	r.check(request("GET", accessPath, member, ""), 401)
	r.app.directory.close()

	r = accountReview(t, path, false)
	member = r.loginAs(user.Name, user.Password)
	admin = r.loginAs(testAdmin, adminPassword)
	r.read(member, group, 404)
	r.read(admin, group, 404)
	disable := r.preview(admin, change{Revision: r.view(admin).Revision, Action: "disable", User: user.Name})
	r.post(admin, "confirm", decision{disable.Token}, 200, nil)
	r.app.directory.close()
	r = accountReview(t, path, false)
	r.check(request("POST", api, r.page(), `{"username":"member","password":"generated-member-only"}`), 401)
	r.loginAs(testAdmin, adminPassword)
	data, err := os.ReadFile(filepath.Join(path, accountFile))
	if err != nil || bytes.Contains(data, []byte(adminPassword)) || bytes.Contains(data, []byte(user.Password)) ||
		bytes.Contains(data, []byte(admin.token)) || bytes.Contains(data, []byte(member.cookie.Value)) {
		t.Fatal("unexpected credential or session persistence")
	}
}

func TestAccountRecovery(t *testing.T) {
	path := filepath.Join(t.TempDir(), "state")
	r := accountReview(t, path, true)
	auth := r.loginAs(testAdmin, adminPassword)
	home := r.view(auth).Folders[0]
	note := r.read(auth, home, 200)
	file := filepath.Join(path, accountFile)
	// Simulate a missing state file, then make the original available again.
	if err := os.Rename(file, file+".offline"); err != nil {
		t.Fatal(err)
	}
	r.check(request("PUT", layoutPath, auth, sampleLayout), 503)
	r.check(request("GET", accessPath, auth, ""), 503)
	r.check(request("POST", api, r.page(), credentialsJSON), 503)
	r.app.directory.close()
	refuse := func() {
		t.Helper()
		for _, init := range []bool{false, true} {
			if other, err := openAccounts(path, init); err == nil {
				other.close()
				t.Fatal("unsafe store opened or initialized")
			}
		}
	}
	refuse()
	if err := os.Symlink(accountFile+".offline", file); err != nil {
		t.Fatal(err)
	}
	refuse()
	if err := os.Remove(file); err != nil {
		t.Fatal(err)
	}
	if err := os.Rename(file+".offline", file); err != nil {
		t.Fatal(err)
	}
	if err := os.Chmod(file, 0644); err != nil {
		t.Fatal(err)
	}
	refuse()
	if err := os.Chmod(file, 0600); err != nil {
		t.Fatal(err)
	}
	r = accountReview(t, path, false)
	auth = r.loginAs(testAdmin, adminPassword)
	if r.read(auth, home, 200) != note || r.readLayout(auth).Revision != 0 {
		t.Fatal("data changed during recovery")
	}
	r.app.directory.close()
	damaged := []byte("truncated")
	if err := os.WriteFile(file, damaged, 0600); err != nil {
		t.Fatal(err)
	}
	refuse()
	if data, err := os.ReadFile(file); err != nil || !bytes.Equal(data, damaged) {
		t.Fatal("damaged state overwritten")
	}
	if data, err := os.ReadFile(filepath.Join(path, "folders", home.ID, noteName)); err != nil || string(data) != note {
		t.Fatal("home changed")
	}
}

func TestAccountDamageStopsService(t *testing.T) {
	path := filepath.Join(t.TempDir(), "state")
	r := accountReview(t, path, true)
	admin := r.loginAs(testAdmin, adminPassword)
	failed := 0
	r.app.directory.onFailure = func() { failed++ }
	r.app.checkAccounts()
	if failed != 0 {
		t.Fatal("healthy state rejected")
	}
	file := filepath.Join(path, accountFile)
	raw, err := os.ReadFile(file)
	if err != nil {
		t.Fatal(err)
	}
	damaged := bytes.Replace(raw, []byte(`"Admin":true`), []byte(`"Admin":false`), 1)
	if bytes.Equal(raw, damaged) {
		t.Fatal("fixture did not change")
	}
	if err := os.WriteFile(file, damaged, 0600); err != nil {
		t.Fatal(err)
	}
	r.app.checkAccounts()
	r.app.checkAccounts()
	if failed != 1 {
		t.Fatal("missing or repeated shutdown signal")
	}
	r.check(request("GET", api, admin, ""), 503)
	r.check(request("PUT", layoutPath, admin, sampleLayout), 503)
	r.app.directory.close()
	if d, err := openAccounts(path, false); err == nil {
		d.close()
		t.Fatal("damaged state loaded")
	}
	if current, err := os.ReadFile(file); err != nil || !bytes.Equal(current, damaged) {
		t.Fatal("evidence overwritten")
	}
}
