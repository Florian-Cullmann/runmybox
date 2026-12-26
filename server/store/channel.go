package store

import (
	"encoding/json"
	"net"
	"os"
	"time"
)

// The launcher provides both peers with an inherited socket, no listener.
// Serialize calls with the desktop session lock. Never retry a lost reply.
func Connect(fd uintptr) (func(Request) Result, error) {
	file := os.NewFile(fd, "store-helper")
	defer file.Close()
	conn, err := net.FileConn(file)
	if err != nil {
		return nil, err
	}
	enc, dec := json.NewEncoder(conn), json.NewDecoder(conn)
	return func(req Request) Result {
		var result Result
		if conn.SetDeadline(time.Now().Add(16*time.Second)) != nil || enc.Encode(req) != nil || dec.Decode(&result) != nil {
			conn.Close()
			return fail("ACCESS_UNAVAILABLE")
		}
		return result
	}, nil
}
