package main

import (
	"bytes"
	"context"
	"fmt"
	"io"
	"log"
	"net"
	"net/http"
	"os/exec"
	"strconv"
	"sync"
	"time"

	"github.com/Florian-Cullmann/runmybox/server/containers"
	"golang.org/x/sys/unix"
)

func privateDir(i containers.Instance) string {
	return "/srv/container-data/private-" + strconv.Itoa(i.UID)
}

// The guest launcher owns the parent and preallocates one leaf per fixed
// identity. Neither the app nor the helper can replace the leaf.
func safePrivate(i containers.Instance) bool {
	if i.UID < 61001 || i.UID > 61008 {
		return false
	}
	fd, err := unix.Openat2(unix.AT_FDCWD, privateDir(i), &unix.OpenHow{
		Flags: unix.O_PATH | unix.O_DIRECTORY | unix.O_CLOEXEC, Resolve: unix.RESOLVE_NO_SYMLINKS | unix.RESOLVE_NO_XDEV,
	})
	if err != nil {
		return false
	}
	defer unix.Close(fd)
	var st unix.Stat_t
	return unix.Fstat(fd, &st) == nil && st.Uid == uint32(i.UID) && st.Gid == st.Uid && st.Mode == unix.S_IFDIR|0700
}

func (d docker) reserve(i containers.Instance) (net.Listener, error) {
	if !i.Mappings.Valid() || (i.Mappings != (containers.Mappings{}) && i.Definition.Services.App.Image != d.sample) {
		return nil, refused
	}
	if i.Mappings.Volume != "" && !safePrivate(i) {
		return nil, containers.ErrStorage
	}
	if i.Mappings.Port == 0 {
		return nil, nil
	}
	listener, err := net.Listen("tcp4", "127.0.0.1:"+strconv.Itoa(i.Mappings.Port))
	if err != nil {
		return nil, containers.ErrPortBusy
	}
	return listener, nil
}

func (d docker) CheckMappings(i containers.Instance) error {
	l, err := d.reserve(i)
	if l != nil {
		return l.Close()
	}
	return err
}

// Expose only readiness on guest loopback. The app keeps --network=none.
// Never proxy request bytes, headers, cookies or application output.
func (d docker) serveHealth(i containers.Instance, l net.Listener) {
	var probe sync.Mutex
	server := &http.Server{
		ReadTimeout: 2 * time.Second, WriteTimeout: 4 * time.Second, MaxHeaderBytes: 4096,
		ErrorLog: log.New(io.Discard, "", 0),
		Handler: http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			if r.Method != "GET" || r.RequestURI != "/health" || r.ContentLength != 0 {
				w.WriteHeader(http.StatusNotFound)
				return
			}
			if !probe.TryLock() {
				w.WriteHeader(http.StatusServiceUnavailable)
				return
			}
			defer probe.Unlock()
			if _, err := d.Console(i, "health"); err != nil {
				w.WriteHeader(http.StatusServiceUnavailable)
				return
			}
			w.WriteHeader(http.StatusNoContent)
		}),
	}
	server.SetKeepAlivesEnabled(false)
	d.ports[i.ID] = server
	go server.Serve(l)
}

func (d docker) unpublish(id string) {
	if s := d.ports[id]; s != nil {
		s.Close()
		delete(d.ports, id)
	}
}

// Bound the CLI output independently of the size and number of log lines.
// A long line, timeout or command error fails closed without echoing bytes.
type boundedOutput struct{ buf bytes.Buffer }

func (b *boundedOutput) Write(p []byte) (int, error) {
	if b.buf.Len()+len(p) > 16<<10 {
		return 0, refused
	}
	return b.buf.Write(p)
}

func diagnostic(timeout time.Duration, args ...string) (string, error) {
	ctx, cancel := context.WithTimeout(context.Background(), timeout)
	defer cancel()
	cmd := exec.CommandContext(ctx, "/usr/bin/docker", args...)
	cmd.Env = []string{"PATH=/usr/bin:/bin", "HOME=/nonexistent"}
	var output boundedOutput
	cmd.Stdout = &output
	if err := cmd.Run(); err != nil {
		return "", refused
	}
	return output.buf.String(), nil
}

func (d docker) Inspect(i containers.Instance) (containers.Diagnostics, error) {
	stats, err := diagnostic(4*time.Second, "stats", "--no-stream", "--format", "{{.CPUPerc}} {{.MemUsage}} {{.PIDs}}", prefix+i.ID)
	if err != nil {
		return containers.Diagnostics{}, refused
	}
	if i.Definition.Services.App.Image != d.sample {
		return containers.ReadDiagnostics(stats, "")
	}
	logs, err := diagnostic(2*time.Second, "logs", "--timestamps", "--tail", "8", prefix+i.ID)
	if err != nil {
		return containers.Diagnostics{}, refused
	}
	return containers.ReadDiagnostics(stats, logs)
}

func (d docker) Console(i containers.Instance, operation string) (string, error) {
	if i.Definition.Services.App.Image != d.sample || (operation != "health" && operation != "storage") {
		return "", refused
	}
	// No shell, stdin, TTY, environment overrides or caller-provided argv.
	user := fmt.Sprintf("%d:%d", i.UID, i.UID)
	out, err := diagnostic(2*time.Second, "exec", "--user", user, prefix+i.ID, "/sample", operation)
	if err != nil {
		return "", refused
	}
	return containers.ConsoleResult(i, operation, out)
}
