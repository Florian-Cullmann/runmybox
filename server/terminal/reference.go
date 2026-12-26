// Package terminal owns a session-bound connection to an isolated test shell.
// Its protocol carries fixed operation names. It cannot pass through shell text.
package terminal

import "crypto/rand"

type Open func() *Connection

type Connection struct {
	Alive func() bool
	Run   func(string) (string, bool)
	Stop  func()
}

type Reference struct {
	id         string
	connection *Connection
}

func (open Open) Start() *Reference {
	if open == nil {
		return nil
	}
	link := open()
	if link == nil {
		return nil
	}
	if link.Alive == nil || link.Run == nil || link.Stop == nil {
		if link.Stop != nil {
			link.Stop()
		}
		return nil
	}
	return &Reference{id: rand.Text(), connection: link}
}

func (r *Reference) ID() string { return r.id }

func (r *Reference) Continue() bool { return r.connection != nil && r.connection.Alive() }

func Supported(action string) bool {
	switch action {
	case "identity", "location", "list", "samples", "root", "note":
		return true
	}
	return false
}

func (r *Reference) Run(action string) (string, bool) {
	if r.connection == nil || !Supported(action) {
		return "", false
	}
	output, ok := r.connection.Run(action)
	if !ok || len(output) > 512 {
		return "", false
	}
	for _, c := range output {
		if (c < 32 && c != '\n') || c > 126 {
			return "", false
		}
	}
	return output, true
}

// Stop is synchronous. Callers hold the policy lock until the worker has
// acknowledged termination or its private channel has been closed.
func (r *Reference) Close() {
	if r != nil && r.connection != nil {
		r.connection.Stop()
		r.connection = nil
	}
}
