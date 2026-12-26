//go:build deployment_review

package main

import (
	"errors"
	"syscall"
	"testing"
)

func TestDeploymentRejectsUnexpectedAccountsBeforeMounts(t *testing.T) {
	if systemProjection == nil {
		t.Fatal("deployment build did not install its file view")
	}
	for name, modify := range map[string]func(*directory){
		"wrong group":      func(d *directory) { d.groups[0].Folder.Name = "Other" },
		"missing group":    func(d *directory) { d.groups = nil },
		"extra account":    func(d *directory) { d.users["extra"] = &account{} },
		"no member":        func(d *directory) { delete(d.users, "member") },
		"no admin":         func(d *directory) { d.users["reviewer"].admin = false },
		"unexpected admin": func(d *directory) { d.users["member"].admin = true },
	} {
		t.Run(name, func(t *testing.T) {
			app := &service{directory: &directory{
				groups: []group{{Folder: folder{Name: "Studio"}}},
				users:  map[string]*account{"reviewer": {admin: true}, "member": {}},
			}}
			modify(app.directory)
			release, err := systemProjection(app)
			if !errors.Is(err, syscall.EACCES) || release != nil || app.fileRoutes != nil || app.health.sample != nil {
				t.Fatal("unexpected identities reached the file view")
			}
		})
	}
}
