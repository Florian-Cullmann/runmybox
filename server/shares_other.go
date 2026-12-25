//go:build !linux

package main

import (
	"errors"
	"io/fs"
	"os"
)

type fileActions struct{}

func serveShares(*service, bool, *os.File) error {
	return errors.New("the file review requires the Debian guest")
}

func runLAN(fs.FS) error { return errors.New("the LAN review requires the Debian guest") }
