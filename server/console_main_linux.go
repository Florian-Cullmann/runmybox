//go:build console_review

// This entry point exists only on the generated RAM image. No HTTP listener,
// session, shell or user-supplied path participates in authorization.
package main

import (
	"bufio"
	"fmt"
	"os"

	"golang.org/x/sys/unix"
)

func main() {
	if err := localConsole(); err != nil {
		fmt.Fprintln(os.Stderr, err)
		if err == errRecover {
			fmt.Fprintln(os.Stderr, "Check the original state drive. Repair or restore its account store locally before choosing resume.")
		}
		os.Exit(1)
	}
}

func localConsole() error {
	if len(os.Args) != 1 || os.Getppid() != 1 || os.Geteuid() != 1100 {
		return errConsole
	}
	for fd := 0; fd <= 2; fd++ {
		var stat unix.Stat_t
		if unix.Fstat(fd, &stat) != nil || stat.Mode&unix.S_IFMT != unix.S_IFCHR || stat.Rdev != unix.Mkdev(5, 1) {
			return errConsole
		}
	}
	original, err := unix.IoctlGetTermios(0, unix.TCGETS)
	if err != nil {
		return errConsole
	}
	t := *original
	t.Lflag &^= unix.ECHO | unix.ECHONL
	t.Lflag |= unix.ICANON
	if unix.IoctlSetTermios(0, unix.TCSETSF, &t) != nil {
		return errConsole
	}
	defer unix.IoctlSetTermios(0, unix.TCSETSF, original)
	in := bufio.NewReaderSize(os.Stdin, 1024)
	read := func() (string, error) {
		fds := []unix.PollFd{{Fd: 0, Events: unix.POLLIN}}
		for {
			n, err := unix.Poll(fds, 90_000)
			if err == unix.EINTR {
				continue
			}
			if err != nil || n != 1 || fds[0].Revents != unix.POLLIN {
				return "", errConsole
			}
			line, err := in.ReadSlice('\n')
			if err != nil {
				return "", errConsole
			}
			return string(line[:len(line)-1]), nil
		}
	}
	return recoverAtConsole("/state/local/accounts", "/media", "/boot.pub", read, os.Stdout)
}
