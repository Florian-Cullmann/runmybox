//go:build !linux

package main

import (
	"errors"
	"os"
)

type fileActions struct{}

func serveShares(*service, bool, *os.File) error {
	return errors.New("the file review requires the Debian guest")
}
