//go:build !console_review

// The offline desktop serves the existing disposable review or a local account store.
package main

import (
	"crypto/rand"
	"flag"
	"fmt"
	"log"
	"net/http"
	"os"

	"github.com/Florian-Cullmann/runmybox/server/containers"
	"github.com/Florian-Cullmann/runmybox/server/store"
)

func main() {
	review := flag.Bool("review", false, "use the interactive disposable guest launcher")
	state := flag.String("state", "", "private local account directory")
	initialize := flag.Bool("initialize", false, "offer first setup for a new account directory")
	shares := flag.Bool("shares", false, "serve the guest's pre-mounted SMB view")
	mountedTransfers := flag.Bool("mounted-transfers", false, "use the guest's dedicated transfer filesystem")
	helperFD := flag.Uint("containers-fd", 0, "private channel to the disposable container helper")
	storeFD := flag.Uint("store-fd", 0, "private channel to the disposable store helper")
	storageFD := flag.Uint("storage-fd", 0, "private channel to the disposable storage helper")
	lan := flag.Bool("lan-review", false, "use the isolated persistent LAN review")
	system := flag.Bool("system-review", false, "use the disposable signed system review")
	flag.Parse()
	if *storeFD != 0 && (*storeFD < 3 || !*review || *state != "" || *shares || *helperFD != 0 || *storageFD != 0 || *lan || *system) {
		log.Fatal("Use the disposable store launcher.")
	}
	if os.Geteuid() == 0 || flag.NArg() != 0 || (*state == "" && (!*review || *initialize)) ||
		(*state != "" && (*shares || *mountedTransfers || *helperFD != 0)) ||
		(*storageFD != 0 && (*state != "" || *shares || *mountedTransfers || *helperFD != 0 || *storageFD < 3)) {
		log.Fatal("Use an unprivileged account and select one desktop mode.")
	}
	if *system {
		if !*review || *lan || *state != "state/local/accounts" {
			log.Fatal("Use the disposable system launcher.")
		}
		if err := runSystem(*state, *initialize); err == errUpdateRestart {
			os.Exit(42)
		} else if err != nil {
			log.Fatal(err)
		}
		return
	}
	root, err := os.OpenRoot("ui/dist")
	if err != nil {
		log.Fatal("Build the desktop before starting the service.")
	}
	defer root.Close()
	if *lan {
		if !*review || *state != "" || *shares || *mountedTransfers || *helperFD != 0 || *storageFD != 0 {
			log.Fatal("Use the isolated LAN launcher.")
		}
		if err := runLAN(root.FS()); err != nil {
			log.Fatal("LAN review stopped. Check the original registered drives, accounts and isolated network locally.")
		}
		return
	}
	if *state != "" {
		if err := runAccounts(root.FS(), *state, *initialize, *review, nil); err != nil {
			log.Fatal(err)
		}
		return
	}
	// Never attach fresh policy to an existing set of directories.
	if err := os.Mkdir("folders", 0700); err != nil {
		log.Fatal("Start a fresh disposable guest for the account review.")
	}
	data, err := os.OpenRoot("folders")
	if err != nil {
		log.Fatal("The review folders are unavailable.")
	}
	defer data.Close()
	robin, morgan := rand.Text(), rand.Text()
	app, err := newService(root.FS(), localOrigin, data, robin, morgan)
	if err != nil {
		log.Fatal("The desktop build is unavailable.")
	}
	if *helperFD != 0 {
		app.containerCall, err = containers.Connect(uintptr(*helperFD))
		if err != nil {
			log.Fatal("The container helper is unavailable.")
		}
	}
	if *storeFD != 0 {
		app.storeCall, err = store.Connect(uintptr(*storeFD))
		if err != nil {
			log.Fatal("The store helper is unavailable.")
		}
	}
	if *storageFD != 0 {
		app.storageCall, err = storageChannel(uintptr(*storageFD))
		if err != nil {
			log.Fatal("The storage helper is unavailable.")
		}
	}
	var transferVolume *os.File
	if *mountedTransfers {
		transferVolume, err = os.Open("transfer-volume")
		if err != nil {
			log.Fatal("The disposable transfer filesystem is unavailable.")
		}
		defer transferVolume.Close()
	}
	if err := serveShares(app, *shares, transferVolume); err != nil {
		log.Fatal("Cannot start the isolated file review: ", err)
	}
	fmt.Printf("Open %s in Safari.\n", localOrigin)
	fmt.Printf("Administrator robin · Temporary password: %s\n", robin)
	fmt.Printf("User morgan · Temporary password: %s\n", morgan)
	fmt.Println("Press Enter to discard this guest and its sessions.")
	server := httpServer(app)
	go func() {
		var line string
		fmt.Scanln(&line)
		server.Close()
	}()
	if err := server.ListenAndServeTLS("cert.pem", "key.pem"); err != nil && err != http.ErrServerClosed {
		log.Fatal("Could not start the local HTTPS service.")
	}
}
