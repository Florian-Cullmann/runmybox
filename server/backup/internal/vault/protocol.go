// Package vault defines the private, one-request-at-a-time sample app channel.
// The service chooses object IDs. No paths, source names or credentials cross it.
package vault

import (
	"bufio"
	"encoding/json"
	"errors"
	"io"
)

const (
	Ping      = "ping"
	Begin     = "begin"
	Finish    = "finish"
	Get       = "get"
	Remove    = "remove"
	MaxObject = 64 << 10
)

type Request struct {
	Op   string
	ID   string
	Data []byte
}

type Reply struct {
	OK   bool
	Data []byte
}

func Reader(r io.Reader) *bufio.Reader {
	// Leave room for base64 and the envelope. Reject an unterminated frame.
	return bufio.NewReaderSize(r, 90<<10)
}

func Receive(r *bufio.Reader, dst any) error {
	line, err := r.ReadSlice('\n')
	if err != nil || json.Unmarshal(line, dst) != nil {
		return errors.New("invalid vault frame")
	}
	return nil
}
