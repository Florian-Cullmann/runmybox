// A generated-data destination. Run only inside the backup review sandbox.
package main

import (
	"encoding/hex"
	"encoding/json"
	"errors"
	"io"
	"net"
	"os"

	"github.com/Florian-Cullmann/runmybox/server/backup/internal/vault"
)

// Fail closed before accepting bytes. The launcher plants the denied fixtures
// outside the object directory and passes no environment or access token.
func confined() bool {
	if len(os.Environ()) != 0 {
		return false
	}
	denied := func(file string) bool {
		f, err := os.Open(file)
		if err == nil {
			f.Close()
			return false
		}
		return errors.Is(err, os.ErrPermission)
	}
	if !denied("../private/notes.txt") || !denied("../private/credential") {
		return false
	}
	for _, name := range []string{"source/Reports/brief.txt", "source/Surveys/notes.txt", "A", "B"} {
		if !denied("../"+name) && !denied("../offline-"+name) {
			return false
		}
	}
	listener, err := net.Listen("tcp4", "127.0.0.1:0")
	if err == nil {
		listener.Close()
		return false
	}
	return errors.Is(err, os.ErrPermission)
}

func main() {
	if !confined() {
		os.Exit(1)
	}
	reader, writer := vault.Reader(os.Stdin), json.NewEncoder(os.Stdout)
	var store objects
	for {
		var req vault.Request
		if vault.Receive(reader, &req) != nil {
			return
		}
		data, err := store.apply(req)
		if writer.Encode(vault.Reply{OK: err == nil, Data: data}) != nil {
			return
		}
	}
}

type objects struct {
	partial string
	size    int
}

func (s *objects) apply(req vault.Request) ([]byte, error) {
	if req.Op == vault.Ping && req.ID == "" && len(req.Data) == 0 {
		return nil, nil
	}
	id := req.ID
	if _, err := hex.DecodeString(id); len(id) != 64 || err != nil {
		return nil, os.ErrInvalid
	}
	switch req.Op {
	case vault.Begin, vault.Finish:
		if len(req.Data) == 0 || s.size+len(req.Data) > vault.MaxObject {
			return nil, os.ErrInvalid
		}
		flags := os.O_WRONLY
		if req.Op == vault.Begin && s.partial == "" {
			flags |= os.O_CREATE | os.O_EXCL
		} else if req.Op == vault.Finish && s.partial == id {
			flags |= os.O_APPEND
		} else {
			return nil, os.ErrInvalid
		}
		file, err := os.OpenFile(id+".partial", flags, 0600)
		if err != nil {
			return nil, err
		}
		_, err = file.Write(req.Data)
		closeErr := file.Close()
		if err != nil || closeErr != nil {
			return nil, os.ErrInvalid
		}
		if req.Op == vault.Begin {
			s.partial, s.size = id, len(req.Data)
			return nil, nil
		}
		*s = objects{}
		return nil, os.Rename(id+".partial", id+".blob")
	case vault.Get:
		file, err := os.Open(id + ".blob")
		if err != nil {
			return nil, err
		}
		defer file.Close()
		data, err := io.ReadAll(io.LimitReader(file, vault.MaxObject+1))
		if err != nil || len(data) > vault.MaxObject {
			return nil, os.ErrInvalid
		}
		return data, nil
	case vault.Remove:
		err := os.Remove(id + ".blob")
		if os.IsNotExist(err) {
			return nil, nil
		}
		return nil, err
	default:
		return nil, os.ErrInvalid
	}
}
