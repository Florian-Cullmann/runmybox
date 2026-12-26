package store

import (
	"encoding/json"
	"os"
	"syscall"
	"testing"
	"time"

	"github.com/Florian-Cullmann/runmybox/server/containers"
)

func TestPrivateSocketAndLostReply(t *testing.T) {
	c := setup(t)
	sockets, err := syscall.Socketpair(syscall.AF_UNIX, syscall.SOCK_STREAM, 0)
	if err != nil {
		t.Fatal(err)
	}
	peer := os.NewFile(uintptr(sockets[0]), "test-helper")
	defer peer.Close()
	call, err := Connect(uintptr(sockets[1]))
	if err != nil {
		t.Fatal(err)
	}
	done := make(chan error, 1)
	go func() {
		defer peer.Close()
		dec, enc := json.NewDecoder(peer), json.NewEncoder(peer)
		for n := 0; n < 2; n++ {
			var req Request
			if err := dec.Decode(&req); err != nil {
				done <- err
				return
			}
			res := c.Handle(req)
			if n == 0 {
				if err := enc.Encode(res); err != nil {
					done <- err
					return
				}
			}
		}
		done <- nil
	}()
	status := call(Request{Auth: c.auth, Command: containers.StoreCommand{Action: "status"}})
	if status.View == nil || len(status.View.Offers) != len(c.Packages) || !status.View.Installer {
		t.Fatal("broken private channel")
	}
	cmd := Request{Auth: c.auth, Command: containers.StoreCommand{Action: "install", Package: "clock", Offer: status.View.Offers[0].Key}}
	if call(cmd).Code != "ACCESS_UNAVAILABLE" || call(cmd).Code != "ACCESS_UNAVAILABLE" {
		t.Fatal("lost reply treated as success")
	}
	select {
	case err := <-done:
		if err != nil {
			t.Fatal(err)
		}
	case <-time.After(time.Second):
		t.Fatal("helper blocked")
	}
	if c.engine.starts != 1 {
		t.Fatal("retried uncertain write")
	}
}
