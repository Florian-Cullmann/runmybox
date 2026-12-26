package main

import (
	"bufio"
	"context"
	"crypto/sha256"
	"crypto/tls"
	"errors"
	"fmt"
	"io/fs"
	"net"
	"net/http"
	"os"
	"time"
)

var errRecover = errors.New("Account storage is unavailable or already in use. Stop the service and check the original state directory and permissions locally. Do not initialize again.")

// Keep the TLS identity separate from the account store. Display the exact
// certificate used by the listener, including on an offline restart.
func runAccounts(site fs.FS, path string, initialize, review bool, system *systemReview) error {
	prefix := ""
	if system != nil {
		prefix = "state/local/"
	}
	cert, err := tls.LoadX509KeyPair(prefix+"cert.pem", prefix+"key.pem")
	if err != nil || cert.Leaf == nil || cert.Leaf.VerifyHostname("127.0.0.1") != nil ||
		time.Now().Before(cert.Leaf.NotBefore) || time.Now().After(cert.Leaf.NotAfter) {
		return errors.New("Check the local HTTPS certificate, private key and server clock.")
	}
	var commands chan string
	if review {
		commands = make(chan string)
		go func() {
			defer close(commands)
			scanner := bufio.NewScanner(os.Stdin)
			for scanner.Scan() {
				commands <- scanner.Text()
			}
		}()
	}
	for {
		app, err := accountService(site, path, initialize)
		if err != nil {
			return errRecover
		}
		app.updates = system
		restart, err := serveAccounts(app, cert, commands)
		app.directory.close()
		if err != nil || !restart {
			return err
		}
		// Never infer setup permission from a missing file on restart.
		initialize = app.sessions.setupPending()
	}
}

func serveAccounts(app *service, cert tls.Certificate, commands <-chan string) (bool, error) {
	if app.updates != nil && !app.sessions.setupPending() && systemProjection != nil {
		release, err := systemProjection(app)
		if err != nil {
			return false, err
		}
		defer release()
	}
	server := httpServer(app)
	var install <-chan struct{}
	if app.updates != nil {
		install = app.updates.restart
		server.ReadTimeout = 90 * time.Second
		server.WriteTimeout = 120 * time.Second
	}
	listener, err := net.Listen("tcp", server.Addr)
	if err != nil {
		return false, errors.New("The local HTTPS address is unavailable.")
	}
	server.TLSConfig = &tls.Config{Certificates: []tls.Certificate{cert}, MinVersion: tls.VersionTLS12}
	failed := make(chan struct{}, 1)
	app.directory.onFailure = func() { failed <- struct{}{} }
	fmt.Printf("Open %s in Safari. Confirm the SHA-256 certificate fingerprint before continuing.\n%X\n", localOrigin, sha256.Sum256(cert.Certificate[0]))
	if setup := app.sessions.setup; setup != nil {
		fmt.Printf("One-time setup code (10 minutes): %s\n", setup.code)
	}
	if app.updates != nil {
		pipe := os.NewFile(3, "review supervisor")
		if _, err := pipe.WriteString(app.updates.version()); err != nil {
			listener.Close()
			return false, err
		}
		pipe.Close()
	} else if commands != nil {
		fmt.Println("Type restart to restart the service. Press Enter to discard the guest.")
	}
	done := make(chan error, 1)
	go func() { done <- server.ServeTLS(listener, "", "") }()
	check := time.NewTicker(30 * time.Second)
	defer check.Stop()
	restart := false
	for {
		select {
		case <-check.C:
			app.checkAccounts()
			continue
		case err = <-done:
			if err == http.ErrServerClosed {
				err = nil
			}
		case <-failed:
			err = errRecover
		case <-install:
			err = errUpdateRestart
		case cmd := <-commands:
			restart = app.updates == nil && cmd == "restart"
		}
		break
	}
	// Drain in-flight requests before releasing the account store lock.
	if stopErr := server.Shutdown(context.Background()); stopErr != nil {
		return false, stopErr
	}
	return restart, err
}

// Detect a missing or damaged file even when there have been no writes.
func (app *service) checkAccounts() {
	app.sessions.mu.Lock()
	defer app.sessions.mu.Unlock()
	d := app.directory
	if d.store != nil && !d.store.unchanged() {
		d.failStorage()
	}
}
