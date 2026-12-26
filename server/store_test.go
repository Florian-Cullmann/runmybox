package main

import (
	"testing"

	"github.com/Florian-Cullmann/runmybox/server/store"
)

func TestStorePrivateCommands(t *testing.T) {
	r := setup(t)
	admin := r.signIn()
	r.check(request("GET", storePath, admin, ""), 503)
	calls := 0
	r.app.storeCall = func(req store.Request) store.Result {
		calls++
		if req.Auth.Actor != "robin" || req.Auth.Session == "" || req.Auth.Session == admin.cookie.Value ||
			len(req.Auth.Users) < 2 || len(req.Auth.Groups) == 0 || req.Auth.Expires.IsZero() || req.Auth.Command.Action != "" {
			t.Fatal("missing or unsafe principal")
		}
		switch req.Command.Action {
		case "status":
			return store.Result{View: &store.View{}}
		case "install":
			return store.Result{Code: "PORT_BUSY"}
		default:
			t.Fatal("unexpected action")
		}
		return store.Result{}
	}
	r.check(request("GET", storePath, ticket{}, ""), 401)
	r.check(request("GET", storePath, ticket{admin.cookie, "other"}, ""), 403)
	r.check(request("GET", storePath, admin, ""), 200)
	for _, body := range []string{`{"action":"status"}`, `{"action":"install","actor":"robin"}`, `{"action":"install","image":"tag"}`,
		`{"action":"install","action":"review"}`, `{"action":"install","Token":"t"}`, `{"action":"install","interval":null}`, `{"action":"install","privileged":true}`} {
		r.check(request("POST", storePath, admin, body), 400)
	}
	body := `{"action":"install","package":"report","offer":"key"}`
	badOrigin := request("POST", storePath, admin, body)
	badOrigin.Header.Set("Origin", "https://other.invalid")
	r.check(badOrigin, 403)
	r.check(request("POST", storePath, ticket{admin.cookie, "other"}, body), 403)
	r.check(request("POST", storePath, admin, body), 409)
	r.check(request("POST", lockPath, admin, ""), 204)
	r.check(request("POST", storePath, admin, body), 401)
	r.check(request("DELETE", api, admin, ""), 204)
	r.check(request("POST", storePath, admin, body), 401)
	if calls != 2 {
		t.Fatal("untrusted request reached helper")
	}
}
