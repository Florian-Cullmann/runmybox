package main

import (
	"encoding/json"
	"net"
	"os"

	"github.com/Florian-Cullmann/runmybox/catalog"
	"github.com/Florian-Cullmann/runmybox/server/store"
)

const storeRoot = "/run/runmybox/store/"

func mountDestination() string {
	if len(os.Args) == 2 && (os.Args[1] == "store" || os.Args[1] == "versions") {
		return "/data/field-notes"
	}
	return "/data"
}

type storeRuntime struct{ docker }

func (storeRuntime) FolderAvailable() bool { return safeFolder() }

func (storeRuntime) PortFree(port uint16) bool {
	if port != 18080 {
		return false
	}
	listener, err := net.Listen("tcp4", "127.0.0.1:18080")
	if err != nil {
		return false
	}
	return listener.Close() == nil
}

func serveStore() {
	var src catalog.Source
	// Only the launcher supplies this root, outside the signed release.
	raw, err := os.ReadFile(storeRoot + "source.json")
	if err != nil || json.Unmarshal(raw, &src) != nil || catalog.ValidateSources([]catalog.Source{src}) != nil || !src.Reviewed() {
		os.Exit(1)
	}
	installer := store.New(src, catalog.Cache{Directory: storeRoot + "cache"}, storeRoot+"images", storeRuntime{})
	dec, enc := json.NewDecoder(os.Stdin), json.NewEncoder(os.Stdout)
	for {
		var req store.Request
		if dec.Decode(&req) != nil || enc.Encode(installer.Handle(req)) != nil {
			return
		}
	}
}
