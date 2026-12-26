package main

import (
	"encoding/json"
	"fmt"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/Florian-Cullmann/runmybox/server/backup"
)

func TestBackupAuthorizationAndRecovery(t *testing.T) {
	r := setup(t)
	admin := r.signIn()
	member := r.loginAs("morgan", "morgan-test-only")
	r.check(request("GET", backupsPath, admin, ""), 503)
	root, err := os.OpenRoot(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	defer root.Close()
	engine, err := backup.New(root, r.now)
	if err != nil {
		t.Fatal(err)
	}
	r.app.backups = &backupReview{engine, r.now.UTC().Truncate(time.Hour)}
	r.check(request("GET", backupsPath, ticket{}, ""), 401)
	r.check(request("GET", backupsPath, member, ""), 403)
	r.check(request("GET", backupsPath, ticket{admin.cookie, member.token}, ""), 403)
	r.check(request("POST", backupsPath+"/backup", member, `{"store":"A"}`), 403)
	for _, action := range []string{"review-grant", "confirm-access", "review-revoke", "start", "pause-upload", "finish-upload", "stop"} {
		r.check(request("POST", backupsPath+"/"+action, member, `{"store":"vault"}`), 403)
	}
	r.check(request("POST", backupsPath+"/review-grant", ticket{admin.cookie, member.token}, `{"store":"vault"}`), 403)
	origin := request("POST", backupsPath+"/backup", admin, `{"store":"A"}`)
	origin.Header.Set("Origin", "https://example.invalid")
	r.check(origin, 403)
	for _, pair := range [][2]string{
		{"backup", `{"store":"../source"}`}, {"backup", `{"store":"B","path":"/tmp"}`},
		{"review-grant", `{"store":"B"}`}, {"review-grant", `{"store":"vault","app":"other"}`},
		{"review-grant", `{"store":"vault","credential":"untrusted"}`}, {"start", `{"store":"vault"}`},
		{"detach", `{"store":"recovered"}`}, {"unknown", "{}"}, {"policy", `{"store":"A"}`},
		{"policy", `{"store":"Reports","policy":{"every":0,"hours":48,"days":30}}`},
		{"plan", `{"store":"B","plan":{"every":1,"keep":0}}`},
		{"restore", `{"store":"A","item":"../settings.json","destination":"recovered"}`},
		{"restore", `{"store":"A","item":"Reports","destination":"/other"}`},
	} {
		r.check(request("POST", backupsPath+"/"+pair[0], admin, pair[1]), 400)
	}
	call := func(action, body string) backup.State {
		t.Helper()
		method := "POST"
		if action == "" {
			method = "GET"
		}
		res := r.check(request(method, backupsPath+action, admin, body), 200)
		var state backup.State
		if json.Unmarshal(res.Body.Bytes(), &state) != nil || len(state.Stores) != 4 ||
			strings.Contains(res.Body.String(), root.Name()) || strings.Contains(res.Body.String(), "Entries") {
			t.Fatal("invalid review or exposed payload")
		}
		return state
	}
	initial := call("", "")
	if len(initial.Stores[2].Points) != 0 {
		t.Fatal("unauthorized capture")
	}
	call("/plan", `{"store":"B","plan":{"every":2,"keep":2}}`)
	call("/backup", `{"store":"A"}`)
	call("/detach", `{"store":"A"}`)
	call("/edit", "{}")
	r.app.backupTick(r.now.Add(2 * time.Hour))
	next := call("", "")
	if next.Stores[2].Online || len(next.Stores[3].Points) != 1 {
		t.Fatal("wrong schedule")
	}
	body := fmt.Sprintf(`{"store":"Reports","point":%q,"item":"Reports/brief.txt","destination":"source"}`, initial.Stores[0].Points[0].ID)
	pending := call("/restore", body).Confirmation
	if pending == nil || call("", "").Confirmation != nil {
		t.Fatal("missing or leaked token")
	}
	confirm := fmt.Sprintf(`{"token":%q,"acknowledge":true}`, pending.Token)
	r.check(request("POST", backupsPath+"/confirm", member, confirm), 403)
	if call("/confirm", confirm).Restored == nil {
		t.Fatal("no confirmed restore")
	}
	r.check(request("POST", backupsPath+"/confirm", admin, confirm), 409)
	call("/detach", `{"store":"source"}`)
	body = fmt.Sprintf(`{"store":"B","point":%q,"item":"ledger.json","destination":"recovered"}`, next.Stores[3].Points[0].ID)
	if call("/restore", body).Restored == nil {
		t.Fatal("no clean restore")
	}
	r.check(request("POST", backupsPath+"/restore", admin, strings.Replace(body, `"B"`, `"A"`, 1)), 503)
	r.check(request("POST", lockPath, admin, ""), 204)
	r.check(request("POST", backupsPath+"/confirm", admin, confirm), 401)
}
