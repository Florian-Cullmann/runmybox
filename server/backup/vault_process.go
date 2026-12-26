package backup

import (
	"bufio"
	"crypto/aes"
	"crypto/cipher"
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"time"

	"github.com/Florian-Cullmann/runmybox/server/backup/internal/vault"
)

// The private launcher supplies a freshly built executable and its digest.
// Never take an executable, profile, directory or identity from a request.
func (r *Review) RegisterVault(binary, expected string) error {
	if runtime.GOOS != "darwin" || os.Geteuid() == 0 || r.app != nil {
		return errInvalid
	}
	binary, err := filepath.EvalSymlinks(binary)
	if err != nil || !filepath.IsAbs(binary) || !matchesBuild(binary, expected) {
		return errInvalid
	}
	for _, dir := range []string{"objects", "private"} {
		if err := r.root.Mkdir(dir, 0700); err != nil {
			return err
		}
	}
	// Denial probes have real fixtures, even with the backup source offline.
	for _, file := range []string{"private/credential", "private/notes.txt"} {
		if err := r.root.WriteFile(file, []byte(rand.Text()), 0600); err != nil {
			return err
		}
	}
	root, err := filepath.EvalSymlinks(r.root.Name())
	if err != nil {
		return err
	}
	dir := filepath.Join(root, "objects")
	info, err := r.root.Lstat("objects")
	if err != nil || !info.IsDir() {
		return errInvalid
	}
	var key [32]byte
	rand.Read(key[:])
	block, err := aes.NewCipher(key[:])
	if err != nil {
		return err
	}
	box, err := cipher.NewGCMWithRandomNonce(block)
	if err != nil {
		return err
	}
	r.app = &destination{binary: binary, revision: expected, dir: dir, original: info, box: box}
	r.plans[appStore] = Plan{Keep: 5}
	return nil
}

func matchesBuild(path, expected string) bool {
	info, err := os.Lstat(path)
	if err != nil || !info.Mode().IsRegular() || info.Mode().Perm()&0022 != 0 {
		return false
	}
	f, err := os.Open(path)
	if err != nil {
		return false
	}
	defer f.Close()
	h := sha256.New()
	_, err = io.Copy(h, f)
	return err == nil && hex.EncodeToString(h.Sum(nil)) == expected
}

// Allow only the runtime's loader and hardware queries, the pinned image and
// the disposable object directory. No other executables, network or shares.
const profile = `(version 1)
(deny default)
(import "dyld-support.sb")
(allow sysctl-read (sysctl-name "hw.pagesize" "hw.pagesize_compat" "hw.ncpu"))
(allow process-exec file-read* file-map-executable (literal (param "APP")))
(allow file-read* file-write* (subpath (param "OBJECTS")))`

type process struct {
	cmd           *exec.Cmd
	input, output *os.File
	reader        *bufio.Reader
}

func (d *destination) start() error {
	info, err := os.Lstat(d.dir)
	if d.worker != nil || err != nil || !os.SameFile(info, d.original) || !matchesBuild(d.binary, d.revision) {
		return errInvalid
	}
	cmd := exec.Command("/usr/bin/sandbox-exec", "-D", "APP="+d.binary, "-D", "OBJECTS="+d.dir, "-p", profile, d.binary)
	cmd.Dir = d.dir
	cmd.Env = []string{}
	input, err := cmd.StdinPipe()
	if err != nil {
		return err
	}
	output, err := cmd.StdoutPipe()
	if err != nil {
		input.Close()
		return err
	}
	if err := cmd.Start(); err != nil {
		return err
	}
	d.worker = &process{cmd, input.(*os.File), output.(*os.File), vault.Reader(output)}
	return d.ping()
}

func (r *Review) Close() {
	if r.app != nil {
		r.app.stop()
	}
}

func (d *destination) stop() {
	if d.worker != nil {
		d.worker.cmd.Process.Kill()
		d.worker.cmd.Wait()
		d.worker = nil
	}
	if d.pending != nil {
		d.interrupted = true
		d.incomplete++
		d.pending = nil
	}
}

func (d *destination) ping() error {
	_, err := d.call(vault.Request{Op: vault.Ping})
	if err != nil {
		d.stop()
	}
	return err
}

// A lost, oversized or late reply invalidates the whole channel. Never
// replay a write or let an unresponsive app block the other targets.
func (d *destination) call(req vault.Request) ([]byte, error) {
	p := d.worker
	if p == nil {
		return nil, errInvalid
	}
	deadline := time.Now().Add(2 * time.Second)
	var reply vault.Reply
	if p.input.SetWriteDeadline(deadline) != nil || p.output.SetReadDeadline(deadline) != nil ||
		json.NewEncoder(p.input).Encode(req) != nil || vault.Receive(p.reader, &reply) != nil ||
		len(reply.Data) > vault.MaxObject || req.Op != vault.Get && len(reply.Data) != 0 {
		d.stop()
		return nil, errInvalid
	}
	if !reply.OK {
		return nil, errInvalid
	}
	return reply.Data, nil
}
