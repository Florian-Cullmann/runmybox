//go:build !linux

package main

import "errors"

func serveShares(*service) error { return errors.New("the file review requires the Debian guest") }
