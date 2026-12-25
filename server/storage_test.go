package main

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"strings"
	"testing"
)

func TestStorageAuthorization(t *testing.T) {
	r := setup(t)
	admin := r.signIn()
	member := r.loginAs("morgan", "morgan-test-only")
	r.check(request("GET", storagePath, admin, ""), 503)
	var received []storageRequest
	r.app.storageCall = func(req storageRequest) storageReply {
		received = append(received, req)
		reply := storageReply{View: &storageView{Phase: "ready"}}
		if req.Action == "review" {
			reply.Token = "single-use"
		}
		return reply
	}
	const data = `{"target":"D-157B30"}`
	r.check(request("GET", storagePath, ticket{}, ""), 401)
	r.check(request("GET", storagePath, member, ""), 403)
	r.check(request("POST", storagePath+"/review", member, data), 403)
	r.check(request("GET", storagePath, ticket{admin.cookie, member.token}, ""), 403)
	origin := request("POST", storagePath+"/review", admin, data)
	origin.Header.Set("Origin", "https://example.invalid")
	r.check(origin, 403)
	for _, pair := range [][2]string{
		{"review", `{"target":"/dev/test"}`},
		{"review", `{"target":"D-157B30","actor":"robin"}`},
		{"confirm", `{"target":"D-157B30","token":"test"}`},
		{"confirm", `{"target":"D-157B30","acknowledge":true}`},
		{"remove", data}, {"status", data}, {"cancel", data},
	} {
		r.check(request("POST", storagePath+"/"+pair[0], admin, pair[1]), 400)
	}
	if len(received) != 0 {
		t.Fatal("unapproved request reached storage")
	}
	r.check(request("GET", storagePath, admin, ""), 200)
	r.check(request("POST", storagePath+"/review", admin, data), 200)
	r.post(admin, "groups", createGroupInput{Name: "Project"}, 200, nil)
	const confirm = `{"target":"D-157B30","token":"single-use","acknowledge":true}`
	r.check(request("POST", storagePath+"/confirm", admin, confirm), 200)
	digest := sha256.Sum256([]byte(admin.cookie.Value))
	last := received[2]
	if len(received) != 3 || last.Session != hex.EncodeToString(digest[:]) || last.Actor != "robin" ||
		last.Expires != r.now.Add(idleTTL).Unix() || last.Session != received[1].Session ||
		last.Policy == received[1].Policy || last.Action != "confirm" || last.Input.Target != "D-157B30" {
		t.Fatal("wrong actor, revision, or session")
	}
	r.check(request("POST", lockPath, admin, ""), 204)
	r.check(request("POST", storagePath+"/confirm", admin, confirm), 401)
	if len(received) != 3 {
		t.Fatal("locked user reached storage")
	}
}

func TestStorageErrorBoundary(t *testing.T) {
	r := setup(t)
	admin := r.signIn()
	for code, status := range map[string]int{"STORAGE_CHANGED": 409, "REVIEW_EXPIRED": 409, "INSUFFICIENT_WORKSPACE": 409, "private detail": 503, "": 503} {
		r.app.storageCall = func(storageRequest) storageReply { return storageReply{Code: code} }
		res := r.check(request("POST", storagePath+"/review", admin, `{"target":"D-157B30"}`), status)
		var message struct{ Code string }
		if json.Unmarshal(res.Body.Bytes(), &message) != nil || message.Code == "" || strings.Contains(res.Body.String(), "private detail") {
			t.Fatal("missing or unsafe error")
		}
	}
}
