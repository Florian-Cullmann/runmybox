//go:build !linux

package main

import "errors"

func serveShares(*service, bool) error {
	return errors.New("the file review requires the Debian guest")
}
