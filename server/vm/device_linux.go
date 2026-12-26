package vm

import (
	"runtime"
	"strconv"

	"golang.org/x/sys/unix"
)

type kvmFD int

// Probe reports this process's access to the Linux KVM API.
func Probe() Capability { return probeLinux(openKVM) }

func openKVM(path string) (device, error) {
	// Pin the node without opening a device driver. Only re-open the verified
	// Linux misc device (MISC_MAJOR, KVM_MINOR), even if the path changes.
	ref, err := unix.Openat2(unix.AT_FDCWD, path, &unix.OpenHow{
		Flags: unix.O_PATH | unix.O_CLOEXEC, Resolve: unix.RESOLVE_NO_SYMLINKS,
	})
	if err != nil {
		return nil, err
	}
	defer unix.Close(ref)
	var node unix.Stat_t
	if err := unix.Fstat(ref, &node); err != nil {
		return nil, err
	}
	if node.Mode&unix.S_IFMT != unix.S_IFCHR || uint64(node.Rdev) != unix.Mkdev(10, 232) {
		return nil, errWrongDevice
	}
	// Check effective read/write permissions without requesting a writable fd.
	if err := unix.Faccessat2(ref, "", unix.R_OK|unix.W_OK, unix.AT_EMPTY_PATH|unix.AT_EACCESS); err != nil {
		return nil, err
	}
	fd, err := unix.Open("/proc/self/fd/"+strconv.Itoa(ref), unix.O_RDONLY|unix.O_CLOEXEC|unix.O_NOCTTY|unix.O_NONBLOCK, 0)
	if err != nil {
		return nil, err
	}
	return kvmFD(fd), nil
}

func (fd kvmFD) query(request, arg uintptr) (int, error) {
	// These Linux ABIs encode _IO with _IOC_NONE = 1 at bit 29.
	switch runtime.GOARCH {
	case "ppc64", "ppc64le", "mips", "mipsle", "mips64", "mips64le":
		request |= 1 << 29
	}
	value, _, errno := unix.Syscall(unix.SYS_IOCTL, uintptr(fd), request, arg)
	if errno != 0 {
		return 0, errno
	}
	return int(value), nil
}

func (fd kvmFD) close() { unix.Close(int(fd)) }
