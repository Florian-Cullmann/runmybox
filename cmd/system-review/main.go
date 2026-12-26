// The disposable review has two entry points. Build offline test releases on
// the development machine, or boot an already provisioned pair of slots.
package main

import (
	"archive/zip"
	"bytes"
	"crypto/ed25519"
	"crypto/tls"
	"crypto/x509"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"time"

	"github.com/Florian-Cullmann/runmybox/server/update"
	"golang.org/x/sys/unix"
)

func main() {
	if os.Geteuid() == 0 {
		os.Exit(1)
	}
	switch {
	case len(os.Args) == 3 && os.Args[1] == "prepare" && (os.Args[2] == "linux/arm64" || os.Args[2] == "darwin/arm64"):
		if err := prepare(os.Args[2]); err != nil {
			fmt.Fprintln(os.Stderr, "Could not build test releases.", err)
			os.Exit(1)
		}
	case len(os.Args) == 2 && (os.Args[1] == "initialize" || os.Args[1] == "resume"):
		os.Exit(boot(os.Args[1] == "initialize"))
	default:
		os.Exit(2)
	}
}

func prepare(platform string) error {
	for _, dir := range []string{"media", "packages"} {
		if err := os.Mkdir(dir, 0700); err != nil {
			return err
		}
	}
	var site bytes.Buffer
	writer := zip.NewWriter(&site)
	if err := writer.AddFS(os.DirFS("ui/dist")); err != nil {
		return err
	}
	if err := writer.Close(); err != nil {
		return err
	}
	pub, key, err := ed25519.GenerateKey(nil)
	if err != nil {
		return err
	}
	if err = os.WriteFile("boot.pub", pub, 0444); err != nil {
		return err
	}
	m, err := update.Open("media", pub)
	if err != nil {
		return err
	}
	defer m.Close()
	for i := uint32(1); i <= 4; i++ {
		// Version four intentionally fails to execute for the fallback exercise.
		program := []byte("Unbootable review image")
		if i != 4 {
			program, err = os.ReadFile(fmt.Sprintf("service-%d", i))
			if err != nil {
				return err
			}
		}
		raw, err := update.Pack(key, platform, i, update.Schema, program, site.Bytes())
		if err != nil {
			return err
		}
		if i == 1 {
			if err = m.Initialize(raw); err != nil {
				return err
			}
			continue
		}
		if err = os.WriteFile("packages/"+update.Version(i)+".rmb", raw, 0600); err != nil {
			return err
		}
		if i == 2 {
			raw[len(raw)-1] ^= 1
			if err = os.WriteFile("packages/damaged.rmb", raw, 0600); err != nil {
				return err
			}
			incompatible, err := update.Pack(key, platform, i, update.Schema+1, program, site.Bytes())
			if err != nil {
				return err
			}
			if err = os.WriteFile("packages/migration.rmb", incompatible, 0600); err != nil {
				return err
			}
		}
	}
	return nil
}

func boot(first bool) int {
	key, err := os.ReadFile("boot.pub")
	if err != nil {
		return 1
	}
	lock, err := os.Open("media")
	if err != nil {
		return 1
	}
	defer lock.Close()
	if unix.Flock(int(lock.Fd()), unix.LOCK_EX|unix.LOCK_NB) != nil {
		return 1
	}
	media, err := update.Open("media", key)
	if err != nil {
		return 1
	}
	defer media.Close()
	for {
		b, err := media.Start()
		if err != nil || first && (b.Version != 1 || b.Trial) {
			fmt.Println("System image unavailable.")
			return 1
		}
		if b.Trial {
			fmt.Println("Starting trial", update.Version(b.Version))
		}
		code, started := launch(media, b, first)
		if started || !b.Trial {
			return code
		}
		if projection != nil {
			// A second service cannot repeat FUSE_INIT on a consumed mount.
			// Leave the trial unconfirmed for a clean boot with fresh handles.
			fmt.Println("Trial failed. Restart with a fresh file view for recovery.")
			return 1
		}
		fmt.Println("Trial failed. Returning to the verified release.")
	}
}

// Supplied only by the deployment review build after setup. Descriptor 3
// in the child is always the readiness pipe.
var projection *os.File

func launch(media *update.Media, b update.Boot, first bool) (int, bool) {
	dir, err := os.MkdirTemp("ram", "release-")
	if err != nil {
		return 1, false
	}
	defer os.RemoveAll(dir)
	program := filepath.Join(dir, "service")
	if os.WriteFile(program, b.Program, 0700) != nil || os.WriteFile(filepath.Join(dir, "desktop.zip"), b.Site, 0600) != nil {
		return 1, false
	}
	args := []string{"-state", "state/local/accounts", "-review", "-system-review"}
	if first {
		args = append(args, "-initialize")
	}
	ready, notify, err := os.Pipe()
	if err != nil {
		return 1, false
	}
	defer ready.Close()
	cmd := exec.Command(program, args...)
	cmd.Stdin, cmd.Stdout, cmd.Stderr = os.Stdin, os.Stdout, os.Stderr
	cmd.ExtraFiles = []*os.File{notify}
	if !first && projection != nil {
		cmd.ExtraFiles = append(cmd.ExtraFiles, projection)
	}
	err = cmd.Start()
	notify.Close()
	if projection != nil {
		projection.Close()
	}
	if err != nil {
		return 1, false
	}
	done := make(chan bool, 1)
	go func() {
		raw, err := io.ReadAll(io.LimitReader(ready, 32))
		done <- err == nil && string(raw) == update.Version(b.Version)
	}()
	var ok bool
	select {
	case ok = <-done:
	case <-time.After(25 * time.Second):
	}
	if !ok || !healthy() || (b.Trial && media.Confirm(b) != nil) {
		cmd.Process.Kill()
		cmd.Wait()
		return 1, false
	}
	fmt.Println("System ready", update.Version(b.Version))
	err = cmd.Wait()
	if err == nil {
		return 0, true
	}
	var exit *exec.ExitError
	if errors.As(err, &exit) && exit.ExitCode() == 42 {
		return 42, true
	}
	return 1, true
}

// Confirm a trial only after this child has signalled its compiled release,
// loaded the existing account state and served the login page over pinned TLS.
func healthy() bool {
	pem, err := os.ReadFile("state/local/cert.pem")
	if err != nil {
		return false
	}
	pool := x509.NewCertPool()
	if !pool.AppendCertsFromPEM(pem) {
		return false
	}
	transport := &http.Transport{TLSClientConfig: &tls.Config{RootCAs: pool, MinVersion: tls.VersionTLS12}}
	defer transport.CloseIdleConnections()
	client := &http.Client{Timeout: 10 * time.Second, Transport: transport, CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}
	res, err := client.Get("https://127.0.0.1:8443/login")
	if err != nil {
		return false
	}
	defer res.Body.Close()
	raw, err := io.ReadAll(io.LimitReader(res.Body, 1<<20))
	return err == nil && res.StatusCode == 200 && (bytes.Contains(raw, []byte("runmybox-login")) || bytes.Contains(raw, []byte("runmybox-setup")))
}
