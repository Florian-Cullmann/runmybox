package main

import (
	"errors"
	"fmt"
	"io"
	"os"
	"time"

	"github.com/Florian-Cullmann/runmybox/server/update"
	"golang.org/x/sys/unix"
)

var errConsole = errors.New("Recovery stopped. Check the original boot medium and account storage locally. Do not initialize a new system.")

// A lock follows an open directory even when the path no longer resolves
// to it. Never authorize a restart using accounts from a detached store.
func recoveryDirectory(path string, lock *os.File) bool {
	current, err := os.Lstat(path)
	if err != nil || !privateFile(current, os.ModeDir|0700) {
		return false
	}
	held, err := lock.Stat()
	return err == nil && os.SameFile(held, current)
}

func recoverAtConsole(accounts, slots, keyPath string, readLine func() (string, error), out io.Writer) error {
	lock, err := os.Open(slots)
	if err != nil {
		return errConsole
	}
	defer lock.Close()
	if unix.Flock(int(lock.Fd()), unix.LOCK_EX|unix.LOCK_NB) != nil {
		return errConsole
	}
	d, err := openAccounts(accounts, false)
	if err != nil {
		return errRecover
	}
	defer d.close()
	key, err := os.ReadFile(keyPath)
	if err != nil {
		return errConsole
	}
	media, err := update.Open(slots, key)
	if err != nil {
		return errConsole
	}
	defer media.Close()
	fmt.Fprintln(out, "Local recovery. Only an administrator can start the last verified version.")
	for attempt := 0; attempt < 3; attempt++ {
		fmt.Fprintln(out, "Administrator name")
		name, err := readLine()
		if err != nil {
			return errConsole
		}
		fmt.Fprintln(out, "Administrator password")
		password, err := readLine()
		if err != nil {
			return errConsole
		}
		user := d.authenticateAccount(name, password)
		if user == nil || !user.admin {
			fmt.Fprintln(out, "Administrator sign-in failed.")
			time.Sleep(time.Second)
			continue
		}
		fmt.Fprintln(out, "Type RECOVER to cancel any pending update and start the last verified version. Settings and app data stay unchanged.")
		choice, err := readLine()
		if err != nil || choice != "RECOVER" {
			return errors.New("Recovery canceled.")
		}
		if !recoveryDirectory(accounts, d.store.lock) || !d.store.unchanged() {
			return errRecover
		}
		if !recoveryDirectory(slots, lock) {
			return errConsole
		}
		b, err := media.Recover()
		if err != nil {
			return errConsole
		}
		fmt.Fprintln(out, "Starting verified version", update.Version(b.Version))
		return nil
	}
	return errors.New("Too many failed sign-ins. Recovery stopped.")
}
