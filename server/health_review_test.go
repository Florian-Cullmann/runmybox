package main

import (
	"bufio"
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
	"strconv"
	"testing"
	"time"
)

// The review listener, generated failures and console are absent from server builds.
// Run only via scripts/health-review.sh. No browser endpoint can inject a signal.
func TestHealthReview(t *testing.T) {
	if os.Getenv("RUNMYBOX_HEALTH_REVIEW") != "1" {
		t.Skip("interactive local review")
	}
	const address = "127.0.0.1:8444"
	const origin = "https://" + address
	data, err := os.OpenRoot(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	defer data.Close()
	site, err := os.OpenRoot("ui/dist")
	if err != nil {
		t.Fatal("Build the UI before starting this review.")
	}
	defer site.Close()
	admin, member := rand.Text(), rand.Text()
	app, err := newService(site.FS(), origin, data, admin, member)
	if err != nil {
		t.Fatal("Build the UI before starting this review.")
	}
	fixture := healthyFixture()
	app.health.sample = func() healthReading { return fixture }

	key, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	now := time.Now()
	cert := &x509.Certificate{SerialNumber: big.NewInt(now.UnixNano()), NotBefore: now.Add(-time.Minute),
		NotAfter: now.Add(time.Hour), IPAddresses: []net.IP{net.IPv4(127, 0, 0, 1)},
		KeyUsage: x509.KeyUsageDigitalSignature, ExtKeyUsage: []x509.ExtKeyUsage{x509.ExtKeyUsageServerAuth}}
	der, err := x509.CreateCertificate(rand.Reader, cert, cert, &key.PublicKey, key)
	if err != nil {
		t.Fatal(err)
	}
	listener, err := net.Listen("tcp4", address)
	if err != nil {
		t.Fatal(err)
	}
	server := httpServer(app)
	server.Addr = address
	server.TLSConfig = &tls.Config{MinVersion: tls.VersionTLS12,
		Certificates: []tls.Certificate{{Certificate: [][]byte{der}, PrivateKey: key}}}
	defer server.Close()
	go server.ServeTLS(listener, "", "")
	fmt.Printf("Open %s in a new private Safari window. SHA-256 fingerprint: %X\n", origin, sha256.Sum256(der))
	fmt.Printf("Administrator robin: %s\nMember morgan: %s\n", admin, member)
	fmt.Println("Type a percentage (0–100), missing, service, backup or recover. Press Enter to stop.")
	lines := bufio.NewScanner(os.Stdin)
	for lines.Scan() {
		cmd := lines.Text()
		if cmd == "" {
			break
		}
		app.sessions.mu.Lock()
		switch cmd {
		case "missing":
			fixture.drive = "critical"
		case "service":
			fixture.service = "critical"
		case "backup":
			fixture.backup = "critical"
		case "recover":
			fixture = healthyFixture()
		default:
			if n, err := strconv.Atoi(cmd); err == nil && n >= 0 && n <= 100 {
				fixture.available = int64(100-n) * 100
			} else {
				fmt.Println("Unknown command.")
			}
		}
		app.health.observe(fixture, time.Now())
		app.sessions.mu.Unlock()
	}
}
