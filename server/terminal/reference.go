// Package terminal models a single session-bound reference. It has no
// command, input, output or process interface.
package terminal

import "crypto/rand"

// Open and Probe are in-memory test doubles only. They must own no
// resources or background work. Dropping the reference ends all access.
type Open func() Probe
type Probe func() bool

type Reference struct {
	id    string
	probe Probe
}

func (open Open) Start() *Reference {
	if open == nil {
		return nil
	}
	probe := open()
	if probe == nil {
		return nil
	}
	return &Reference{id: rand.Text(), probe: probe}
}

func (r *Reference) ID() string { return r.id }

func (r *Reference) Continue() bool { return r.probe() }
