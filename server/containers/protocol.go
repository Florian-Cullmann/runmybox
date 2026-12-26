package containers

import (
	"encoding/json"
	"net"
	"os"
	"time"
)

// Command is the entire browser input. Directory and session information
// travel only on the launcher's private channel, never in browser input.
type Command struct {
	Action     string    `json:"action"`
	Target     string    `json:"target,omitempty"`
	Folder     string    `json:"folder,omitempty"`
	Definition string    `json:"definition,omitempty"`
	Token      string    `json:"token,omitempty"`
	Mappings   *Mappings `json:"mappings,omitempty"`
	Operation  string    `json:"operation,omitempty"`
}

func (c *Command) UnmarshalJSON(data []byte) error {
	return object(data, map[string]any{"action": &c.Action, "target": &c.Target, "folder": &c.Folder, "definition": &c.Definition,
		"token": &c.Token, "mappings": &c.Mappings, "operation": &c.Operation})
}

type Group struct {
	ID      string   `json:"id"`
	Name    string   `json:"name"`
	Members []string `json:"members"`
}

type Request struct {
	Actor, Session string
	Expires        time.Time
	Directory      int
	Users          []string
	Groups         []Group
	Command        Command
}

type Instance struct {
	ID         string     `json:"id"`
	Owner      string     `json:"owner"`
	UID        int        `json:"uid"`
	Definition Definition `json:"definition"`
	Revision   string     `json:"revision"`
	Folder     string     `json:"folder"`
	State      string     `json:"state"`
	Mappings   Mappings   `json:"mappings"`
}

type Principal struct {
	ID      string   `json:"id"`
	Name    string   `json:"name"`
	Group   bool     `json:"group"`
	Members []string `json:"members"`
	Granted bool     `json:"granted"`
}

type View struct {
	Admin      bool        `json:"admin"`
	Installer  bool        `json:"installer"`
	Sample     string      `json:"sample,omitempty"`
	Principals []Principal `json:"principals,omitempty"`
	Installers []string    `json:"installers,omitempty"`
	Instances  []Instance  `json:"instances"`
}

type Review struct {
	Token     string     `json:"token"`
	Action    string     `json:"action"`
	Instance  *Instance  `json:"instance,omitempty"`
	Principal *Principal `json:"principal,omitempty"`
	Before    []string   `json:"before,omitempty"`
	After     []string   `json:"after,omitempty"`
	Mappings  *Mappings  `json:"mappings,omitempty"`
}

type Result struct {
	Code        string       `json:"code,omitempty"`
	View        *View        `json:"view,omitempty"`
	Review      *Review      `json:"review,omitempty"`
	Definition  *Definition  `json:"definition,omitempty"`
	Diagnostics *Diagnostics `json:"diagnostics,omitempty"`
	Console     string       `json:"console,omitempty"`
}

type Reply struct {
	Result  Result
	SignOut []string
}

// The launcher hands just these two processes opposite ends of a socket
// pair. There is no listening address or reusable credential. Operations
// are serialized by the session lock. Never retry an uncertain write.
func Connect(fd uintptr) (func(Request) Reply, error) {
	file := os.NewFile(fd, "container-helper")
	defer file.Close()
	conn, err := net.FileConn(file)
	if err != nil {
		return nil, err
	}
	enc, dec := json.NewEncoder(conn), json.NewDecoder(conn)
	return func(req Request) Reply {
		var reply Reply
		if conn.SetDeadline(time.Now().Add(16*time.Second)) != nil || enc.Encode(req) != nil || dec.Decode(&reply) != nil {
			conn.Close()
			return Reply{Result: Result{Code: "ACCESS_UNAVAILABLE"}}
		}
		return reply
	}, nil
}
