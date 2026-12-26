package main

import (
	"bytes"
	"strings"
	"testing"

	"github.com/Florian-Cullmann/runmybox/server/backup/internal/vault"
)

func TestObjectBoundary(t *testing.T) {
	t.Chdir(t.TempDir())
	var store objects
	id := strings.Repeat("a", 64)
	data := []byte("part")
	if _, err := store.apply(vault.Request{Op: vault.Begin, ID: id, Data: data}); err != nil {
		t.Fatal(err)
	}
	for _, req := range []vault.Request{
		{Op: "list"}, {Op: "open", ID: id}, {Op: vault.Get, ID: "../private/credential"},
		{Op: vault.Get, ID: id}, {Op: vault.Begin, ID: id, Data: data},
		{Op: vault.Finish, ID: strings.Repeat("b", 64), Data: data},
		{Op: vault.Finish, ID: id, Data: make([]byte, vault.MaxObject)},
	} {
		if _, err := store.apply(req); err == nil {
			t.Fatalf("unexpected success for %s", req.Op)
		}
	}
	if _, err := store.apply(vault.Request{Op: vault.Finish, ID: id, Data: data}); err != nil {
		t.Fatal(err)
	}
	if got, err := store.apply(vault.Request{Op: vault.Get, ID: id}); err != nil || !bytes.Equal(got, []byte("partpart")) {
		t.Fatal("wrong stored data")
	}
	for _, body := range []string{"{}", "{}" + strings.Repeat(" ", 100<<10) + "\n", "bad\n"} {
		if vault.Receive(vault.Reader(strings.NewReader(body)), &vault.Reply{}) == nil {
			t.Fatal("accepted invalid, truncated or oversized frame")
		}
	}
}
