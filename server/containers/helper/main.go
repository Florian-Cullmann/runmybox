//go:build linux

// The desktop's only route to Docker. The isolated guest launcher passes
// a private socket on standard input and output.
package main

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"os"
	"os/exec"
	"strings"
	"time"

	"github.com/Florian-Cullmann/runmybox/server/containers"
)

const (
	source = "/srv/container-data/field-notes"
	prefix = "runmybox-"
)

var refused = errors.New("operation could not be verified")

func main() {
	host, _ := os.Hostname()
	switch {
	case host != "lima-review" || os.Geteuid() == 0 || len(os.Args) != 2:
		os.Exit(1)
	case os.Args[1] == "versions":
		serveVersions()
		return
	case os.Args[1] == "store":
		serveStore()
		return
	}
	d := docker{sample: os.Args[1], ports: make(map[string]*http.Server)}
	if !d.Available(containers.Service{Image: os.Args[1], Platform: "linux/arm64"}) {
		os.Exit(1)
	}
	manager := containers.NewManager(d, os.Args[1])
	dec, enc := json.NewDecoder(os.Stdin), json.NewEncoder(os.Stdout)
	for {
		var req containers.Request
		if err := dec.Decode(&req); err != nil {
			return
		}
		if err := enc.Encode(manager.Handle(req)); err != nil {
			return
		}
	}
}

type docker struct {
	sample string
	ports  map[string]*http.Server
}

func invoke(args ...string) ([]byte, error) {
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
	defer cancel()
	cmd := exec.CommandContext(ctx, "/usr/bin/docker", args...)
	cmd.Env = []string{"PATH=/usr/bin:/bin", "HOME=/nonexistent"}
	return cmd.Output()
}

func (docker) Available(s containers.Service) bool {
	// This guest has no registry cache or trusted platform manifests. Only
	// local content IDs imported inside the isolated VM may execute.
	if !strings.HasPrefix(s.Image, "sha256:") || s.Platform != "linux/arm64" {
		return false
	}
	raw, err := invoke("image", "inspect", "--format", "{{json .}}", s.Image)
	var image struct {
		ID, OS, Architecture, Variant string
		Config                        struct{ Volumes map[string]any }
	}
	return err == nil && json.Unmarshal(raw, &image) == nil && image.ID == s.Image && image.OS == "linux" &&
		image.Architecture == "arm64" && (image.Variant == "" || image.Variant == "v8") && len(image.Config.Volumes) == 0
}

func (d docker) States() (map[string]string, error) {
	raw, err := invoke("container", "ls", "--all", "--filter", "label=runmybox.review", "--format", "{{.Names}} {{.State}}")
	if err != nil {
		return nil, err
	}
	result := map[string]string{}
	for line := range strings.Lines(string(raw)) {
		name, state, ok := strings.Cut(strings.TrimSpace(line), " ")
		if !ok || !strings.HasPrefix(name, prefix) || state == "" {
			return nil, refused
		}
		result[strings.TrimPrefix(name, prefix)] = state
	}
	for id := range d.ports {
		if result[id] != "running" {
			d.unpublish(id)
		}
	}
	return result, nil
}

func (d docker) Remove(id string) error {
	d.unpublish(id)
	// Absence must be verified even after a timeout or external exit.
	_, _ = invoke("container", "rm", "--force", prefix+id)
	if states, err := d.States(); err != nil || states[id] != "" {
		// Isolate a surviving reader where possible. Even a successful
		// freeze leaves revocation pending until removal is verified.
		_, _ = invoke("container", "pause", prefix+id)
		return refused
	}
	return nil
}

func (d docker) Start(i containers.Instance) error {
	return d.start(i, "")
}

func (d docker) start(i containers.Instance, journalDir string) error {
	s := i.Definition.Services.App
	args := []string{"run", "--detach", "--name", prefix + i.ID, "--label", "runmybox.review",
		"--pull=never", "--platform=linux/arm64", "--network=none", "--ipc=none", "--read-only",
		"--cap-drop=ALL", "--security-opt=no-new-privileges", "--no-healthcheck",
		"--pids-limit=64", "--cpus=0.5", "--memory=128m", "--memory-swap=128m",
		"--user", fmt.Sprintf("%d:%d", i.UID, i.UID)}
	if i.Folder != "" {
		if i.Folder != containers.ManagedFolder || !safeFolder() {
			return refused
		}
		args = append(args, "--mount", "type=bind,src="+source+",dst="+mountDestination()+",readonly,bind-nonrecursive")
	}
	if s.Image == d.sample {
		args = append(args, "--log-driver=json-file", "--log-opt=max-size=65536", "--log-opt=max-file=1")
	} else {
		args = append(args, "--log-driver=none")
	}
	if journalDir != "" {
		args = append(args, "--mount", "type=bind,src="+journalDir+",dst=/state,bind-nonrecursive")
	}
	if i.Mappings.Volume != "" {
		args = append(args, "--env", "PRIVATE_STATE=1", "--mount", "type=bind,src="+privateDir(i)+",dst=/state,bind-nonrecursive")
	}
	if s.Environment != nil {
		args = append(args, "--env", "INTERVAL_SECONDS="+s.Environment.Interval)
	}
	listener, err := d.reserve(i)
	if err != nil {
		return err
	}
	_, err = invoke(append(args, s.Image)...)
	if err == nil {
		if states, e := d.States(); e == nil && states[i.ID] == "running" {
			if listener != nil {
				d.serveHealth(i, listener)
			}
			return nil
		}
	}
	if listener != nil {
		listener.Close()
	}
	_ = d.Remove(i.ID)
	return refused
}
