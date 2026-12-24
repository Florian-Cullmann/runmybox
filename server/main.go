// RunMyBox's first offline service runs only in the disposable Debian review.
package main

import (
	"crypto/rand"
	"flag"
	"fmt"
	"log"
	"net/http"
	"os"
)

func main() {
	review := flag.Bool("review", false, "create an ephemeral local account for a disposable guest")
	flag.Parse()
	if !*review || os.Geteuid() == 0 {
		log.Fatal("Use the unprivileged Debian review launcher.")
	}
	root, err := os.OpenRoot("ui/dist")
	if err != nil {
		log.Fatal("Build the desktop before starting the service.")
	}
	defer root.Close()
	password := rand.Text()
	app, err := newService(root.FS(), localOrigin, reviewAccount(password))
	if err != nil {
		log.Fatal("The desktop build is unavailable.")
	}
	fmt.Printf("Open %s in Safari.\nReview user: robin\nTemporary password: %s\n", localOrigin, password)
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
