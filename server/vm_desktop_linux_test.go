package main

import (
	"bufio"
	"context"
	"crypto/tls"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"syscall"
	"testing"
	"time"

	"github.com/Florian-Cullmann/runmybox/server/vm"
)

// This runner is deliberately absent from normal server binaries. Only the
// unprivileged user in the disconnected disposable Debian host can run it.
const vmReviewDir = "/var/tmp/vm-review"

type debianVM struct{}

// The descriptor points to a new, exclusively created private image. mkfs
// never receives a disk name from the desktop or a previously used image.
func (debianVM) Prepare(file *os.File, id string) error {
	seed, err := os.MkdirTemp(".", "seed-")
	if err != nil {
		return err
	}
	defer os.RemoveAll(seed)
	if err := os.WriteFile(filepath.Join(seed, "first-start"), []byte(id+"\n"), 0600); err != nil {
		return err
	}
	ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
	defer cancel()
	cmd := exec.CommandContext(ctx, "/usr/sbin/mke2fs", "-q", "-t", "ext4", "-m", "0", "-E", "lazy_itable_init=0,lazy_journal_init=0", "-d", seed, "/proc/self/fd/3")
	cmd.ExtraFiles = []*os.File{file}
	cmd.Stderr = os.Stderr
	return cmd.Run()
}

func guestArgs(network string) []string {
	args := []string{"-machine", "virt,accel=tcg", "-cpu", "max", "-m", "384", "-nodefaults", "-no-user-config",
		"-display", "none", "-monitor", "none", "-serial", "stdio", "-no-reboot",
		"-sandbox", "on,obsolete=deny,elevateprivileges=deny,spawn=deny,resourcecontrol=deny",
		"-kernel", "kernel", "-initrd", "guest.gz", "-append", "console=ttyAMA0 rdinit=/init quiet panic=1",
		"-add-fd", "fd=3,set=1", "-add-fd", "fd=4,set=1",
		"-drive", "if=none,id=private,file=/dev/fdset/1,format=raw",
		"-device", "virtio-blk-pci,drive=private,serial=rmb-test"}
	switch network {
	case "off":
		return append(args, "-nic", "none")
	case "isolated":
		// A new one-port virtual hub inside this QEMU process. No tap, socket,
		// host bridge, guest forwarding, shared network or user-mode NAT.
		return append(args, "-netdev", "hubport,id=lab,hubid=0", "-device", "virtio-net-pci,netdev=lab,romfile=")
	}
	return nil
}

func (debianVM) Run(file *os.File, rec vm.Record, ready func(string, bool) bool, stop <-chan struct{}) error {
	args := guestArgs(rec.Network)
	if args == nil {
		return vm.ErrRequest
	}
	cmd := exec.Command(vmReviewDir+"/tools/usr/bin/qemu-system-aarch64", args...)
	// Linux associates Pdeathsig with the creating OS thread.
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()
	cmd.SysProcAttr = &syscall.SysProcAttr{Pdeathsig: syscall.SIGKILL}
	// QEMU probes read-only before switching to the writable descriptor.
	// Reopen the pinned inode. Never resolve a second path supplied by a user.
	readOnly, err := os.Open(fmt.Sprintf("/proc/self/fd/%d", file.Fd()))
	if err != nil {
		return err
	}
	defer readOnly.Close()
	cmd.ExtraFiles = []*os.File{file, readOnly}
	cmd.Stderr = os.Stderr
	tty, err := cmd.StdinPipe()
	if err != nil {
		return err
	}
	defer tty.Close()
	serial, err := cmd.StdoutPipe()
	if err != nil {
		return err
	}
	defer serial.Close()
	if err = cmd.Start(); err != nil {
		return err
	}
	lines := make(chan string)
	done := make(chan struct{})
	go func() {
		defer close(lines)
		scanner := bufio.NewScanner(serial)
		for scanner.Scan() {
			line := strings.TrimSpace(scanner.Text())
			if !strings.HasPrefix(line, "RMB ") {
				continue
			}
			select {
			case lines <- line:
			case <-done:
				return
			}
		}
	}()
	defer close(done)
	timer := time.NewTimer(80 * time.Second)
	defer timer.Stop()
	booted, stopping, clean := false, false, false
	abort := func() error {
		cmd.Process.Kill()
		cmd.Wait()
		return vm.ErrUnavailable
	}
	for {
		select {
		case line, ok := <-lines:
			if !ok {
				if !clean {
					return abort()
				}
				// Wait for actual process termination, even after a clean unmount.
				result := make(chan error, 1)
				go func() { result <- cmd.Wait() }()
				select {
				case err := <-result:
					return err
				case <-timer.C:
					cmd.Process.Kill()
					<-result
					return vm.ErrUnavailable
				}
			}
			fields := strings.Fields(line)
			switch {
			case len(fields) == 5 && fields[1] == "ready" && fields[2] == rec.Network &&
				(fields[3] == "new" || fields[3] == "retained") && !booted && !stopping:
				if !ready(fields[4], fields[3] == "retained") {
					return abort()
				}
				timer.Stop()
				booted = true
			case line == "RMB unmounted" && stopping:
				clean = true
			default:
				if len(fields) == 3 && fields[1] == "failure" {
					fmt.Fprintln(os.Stderr, "Debian guest failed at", fields[2])
				} else {
					fmt.Fprintln(os.Stderr, "Unexpected Debian guest state")
				}
				return abort()
			}
		case <-stop:
			stop = nil
			if !booted || stopping {
				return abort()
			}
			if _, err := io.WriteString(tty, "shutdown\n"); err != nil {
				return abort()
			}
			stopping = true
			timer.Reset(25 * time.Second)
		case <-timer.C:
			return abort()
		}
	}
}

func TestVMArguments(t *testing.T) {
	for _, mode := range []string{"off", "isolated"} {
		args := " " + strings.Join(guestArgs(mode), " ") + " "
		if !strings.Contains(args, " -nodefaults ") || !strings.Contains(args, " -monitor none ") ||
			strings.Count(args, " -drive ") != 1 || !strings.Contains(args, "file=/dev/fdset/1,format=raw") {
			t.Fatal("unexpected virtual devices")
		}
		for _, option := range []string{" -virtfs ", " -fsdev ", " -chardev ", " -qmp ", " -incoming ", "hostfwd", "guestfwd", " -net ", "tap,", "user,", "socket,", "vhost", "vfio", "usb-host"} {
			if strings.Contains(args, option) {
				t.Fatalf("forbidden argument %s", option)
			}
		}
		if mode == "off" && (!strings.Contains(args, " -nic none ") || strings.Contains(args, " -netdev ")) {
			t.Fatal("default network enabled")
		}
		if mode == "isolated" && (!strings.Contains(args, " -netdev hubport,id=lab,hubid=0 -device virtio-net-pci,netdev=lab,romfile= ") || strings.Count(args, " -netdev ") != 1) {
			t.Fatal("unexpected hub peer")
		}
	}
	if guestArgs("bridge") != nil {
		t.Fatal("unknown network accepted")
	}
}

func TestVMDebian(t *testing.T) {
	profile := os.Getenv("RUNMYBOX_VM_REVIEW")
	if profile == "" {
		t.Skip("use the dedicated Debian launcher")
	}
	host, err := os.Hostname()
	path, _ := os.Getwd()
	if err != nil || host != "lima-review" || path != vmReviewDir || runtime.GOARCH != "arm64" || os.Geteuid() != 1100 ||
		(profile != "owner" && profile != "other" && profile != "demo") {
		t.Fatal("unexpected VM test environment")
	}
	interfaces, err := net.Interfaces()
	if err != nil {
		t.Fatal(err)
	}
	for _, iface := range interfaces {
		if iface.Flags&net.FlagUp != 0 && iface.Flags&net.FlagLoopback == 0 {
			t.Fatal("unexpected network")
		}
	}
	creds, err := os.ReadFile(profile + ".keys")
	keys := strings.Fields(string(creds))
	if err != nil || len(keys) != 2 {
		t.Fatal("missing test credentials")
	}
	name := "accounts-" + profile
	if os.Getenv("RUNMYBOX_VM_NEW") == "yes" {
		d, err := initializeAdmin(name, profile, keys[0])
		if err != nil {
			t.Fatal(err)
		}
		if d.createUser("member", keys[1]) != "" || d.persist() != "" {
			t.Fatal("test member")
		}
		d.close()
	}
	app, err := accountService(os.DirFS("ui/dist"), name, false)
	if err != nil {
		t.Fatal(err)
	}
	defer app.directory.close()
	if len(app.directory.users) != 2 || app.directory.users[profile] == nil || !app.directory.users[profile].admin {
		t.Fatal("profile changed")
	}
	root, err := os.OpenRoot("machines")
	if err != nil {
		t.Fatal(err)
	}
	defer root.Close()
	controller := vm.New(root, debianVM{})
	defer controller.Close()
	app.enableVMReview(controller, vm.Probe())
	server := httpServer(app)
	server.TLSConfig = &tls.Config{MinVersion: tls.VersionTLS12}
	listener, err := net.Listen("tcp4", server.Addr)
	if err != nil {
		t.Fatal(err)
	}
	result := make(chan error, 1)
	go func() { result <- server.ServeTLS(listener, "cert.pem", "key.pem") }()
	fmt.Println("VM test desktop ready")
	stop := make(chan struct{})
	go func() { bufio.NewReader(os.Stdin).ReadString('\n'); close(stop) }()
	select {
	case <-stop:
		if err := server.Shutdown(context.Background()); err != nil {
			t.Fatal(err)
		}
		if err := <-result; !errors.Is(err, http.ErrServerClosed) {
			t.Fatal(err)
		}
	case err := <-result:
		t.Fatal(err)
	}
}
