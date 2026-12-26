package vm

import (
	"errors"
	"os"
	"runtime"
	"strings"
	"syscall"
	"testing"
)

func TestUnavailableKVM(t *testing.T) {
	for _, tt := range []struct {
		err  error
		code string
	}{
		{syscall.ENOENT, "KVM_UNAVAILABLE"},
		{syscall.ENODEV, "KVM_UNAVAILABLE"},
		{syscall.ENXIO, "KVM_UNAVAILABLE"},
		{syscall.EACCES, "KVM_ACCESS_DENIED"},
		{syscall.EPERM, "KVM_ACCESS_DENIED"},
		{syscall.ELOOP, "KVM_INVALID_DEVICE"},
		{errWrongDevice, "KVM_INVALID_DEVICE"},
		{syscall.ENOSYS, "KVM_PROBE_UNSUPPORTED"},
		{syscall.EIO, "KVM_CHECK_FAILED"},
	} {
		t.Run(tt.err.Error(), func(t *testing.T) {
			opens := 0
			got := probeLinux(func(path string) (device, error) {
				opens++
				if path != "/dev/kvm" {
					t.Fatalf("unexpected device %q", path)
				}
				return nil, &os.PathError{Op: "open", Path: "/private/test-node", Err: tt.err}
			})
			if opens != 1 || got.Code != tt.code || got.Message == "" || strings.Contains(got.Message, "private") {
				t.Fatalf("got %+v after %d opens", got, opens)
			}
		})
	}
}

type reply struct {
	request, arg uintptr
	value        int
	err          error
}

type fakeDevice struct {
	t       *testing.T
	replies []reply
	closed  bool
}

func (d *fakeDevice) query(request, arg uintptr) (int, error) {
	d.t.Helper()
	if d.closed || len(d.replies) == 0 || request != d.replies[0].request || arg != d.replies[0].arg {
		d.t.Fatalf("unexpected ioctl %#x with argument %d", request, arg)
	}
	r := d.replies[0]
	d.replies = d.replies[1:]
	return r.value, r.err
}

func (d *fakeDevice) close() {
	if d.closed {
		d.t.Fatal("device closed twice")
	}
	d.closed = true
}

func TestKVMQueries(t *testing.T) {
	// Expect exactly the UAPI requests below. No KVM_CREATE_VM, even on success.
	version := reply{0xae00, 0, 12, nil}
	for _, tt := range []struct {
		name    string
		replies []reply
		code    string
		api     int
		max     int
	}{
		{"reported maximum", []reply{version, {0xae03, 66, 4096, nil}}, APIAvailable, 12, 4096},
		{"unknown maximum", []reply{version, {0xae03, 66, 0, nil}}, APIAvailable, 12, 0},
		{"older API", []reply{{0xae00, 0, 11, nil}}, "KVM_INCOMPATIBLE", 11, 0},
		{"different API", []reply{{0xae00, 0, 13, nil}}, "KVM_INCOMPATIBLE", 13, 0},
		{"invalid device", []reply{{0xae00, 0, 0, syscall.ENOTTY}}, "KVM_INVALID_DEVICE", 0, 0},
		{"query denied", []reply{{0xae00, 0, 0, syscall.EPERM}}, "KVM_ACCESS_DENIED", 0, 0},
		{"extension failed", []reply{version, {0xae03, 66, 0, errors.New("private error")}}, "KVM_CHECK_FAILED", 0, 0},
	} {
		t.Run(tt.name, func(t *testing.T) {
			dev := &fakeDevice{t: t, replies: tt.replies}
			got := probeLinux(func(string) (device, error) { return dev, nil })
			if !dev.closed || len(dev.replies) != 0 {
				t.Fatal("incomplete query or device left open")
			}
			if got.Code != tt.code || got.APIVersion != tt.api || got.MaxVCPUs != tt.max ||
				got.Message == "" || strings.Contains(got.Message, "private") {
				t.Fatalf("unexpected result %+v", got)
			}
		})
	}
}

func TestNonLinux(t *testing.T) {
	if runtime.GOOS == "linux" {
		t.Skip("only probe non-Linux hosts in this test")
	}
	if got := Probe(); got.Code != "KVM_NOT_LINUX" {
		t.Fatalf("unexpected non-Linux result %+v", got)
	}
}
