package main

import (
	"bufio"
	"context"
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/sha256"
	"crypto/tls"
	"crypto/x509"
	"fmt"
	"math/big"
	"net"
	"os"
	"path/filepath"
	"runtime"
	"testing"
	"time"

	"github.com/Florian-Cullmann/runmybox/server/backup"
)

// A separate test executable keeps the host review out of every normal
// desktop mode. Bind only loopback, with a fresh in-memory TLS identity.
func TestBackupDesktop(t *testing.T) {
	if os.Getenv("RUNMYBOX_BACKUP_REVIEW") != "1" || os.Geteuid() == 0 {
		t.Skip("Start with scripts/backup-review.sh")
	}
	const origin = "https://localhost:8741"
	site, err := os.OpenRoot("ui/dist")
	if err != nil {
		t.Fatal(err)
	}
	defer site.Close()
	data, err := os.OpenRoot(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	defer data.Close()
	password := rand.Text()
	app, err := newService(site.FS(), origin, data, password, rand.Text())
	if err != nil {
		t.Fatal(err)
	}
	root, err := os.OpenRoot(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	defer root.Close()
	now := time.Now().UTC()
	review, err := backup.New(root, now)
	if err != nil {
		t.Fatal(err)
	}
	defer review.Close()
	if runtime.GOOS == "darwin" {
		if err := review.RegisterVault(filepath.Join(os.TempDir(), "vault"), os.Getenv("RUNMYBOX_VAULT_SHA256")); err != nil {
			t.Fatal(err)
		}
	}
	app.backups = &backupReview{review, now.Truncate(time.Hour)}
	key, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	cert := &x509.Certificate{SerialNumber: big.NewInt(1), DNSNames: []string{"localhost"},
		NotBefore: now.Add(-time.Minute), NotAfter: now.Add(24 * time.Hour),
		KeyUsage: x509.KeyUsageDigitalSignature, ExtKeyUsage: []x509.ExtKeyUsage{x509.ExtKeyUsageServerAuth}}
	der, err := x509.CreateCertificate(rand.Reader, cert, cert, &key.PublicKey, key)
	if err != nil {
		t.Fatal(err)
	}
	server := httpServer(app)
	server.Addr = "127.0.0.1:8741"
	server.TLSConfig = &tls.Config{MinVersion: tls.VersionTLS12,
		Certificates: []tls.Certificate{{Certificate: [][]byte{der}, PrivateKey: key}}}
	listener, err := net.Listen("tcp", server.Addr)
	if err != nil {
		t.Fatal(err)
	}
	done := make(chan error, 1)
	go func() { done <- server.ServeTLS(listener, "", "") }()
	fmt.Printf("Generated recovery test on this machine: %s\n", root.Name())
	fmt.Printf("Open %s in Safari. Check certificate SHA-256: %X\n", origin, sha256.Sum256(der))
	fmt.Printf("Administrator robin · Temporary password: %s\n", password)
	fmt.Println("Press Enter to discard the desktop and all test data.")
	stop := make(chan struct{})
	go func() { bufio.NewReader(os.Stdin).ReadString('\n'); close(stop) }()
	timer := time.NewTicker(time.Minute)
	defer timer.Stop()
	for {
		select {
		case now := <-timer.C:
			app.backupTick(now)
		case err := <-done:
			t.Fatal(err)
		case <-stop:
			if err := server.Shutdown(context.Background()); err != nil {
				t.Fatal(err)
			}
			return
		}
	}
}
