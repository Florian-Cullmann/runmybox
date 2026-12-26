// Package processviewer defines the bounded, read-only process view.
// Only the disposable review supplies a source from its own PID namespace.
package processviewer

import "slices"

type Row struct {
	PID   int32  `json:"pid"`
	State string `json:"state"`
}

type Source func() ([]Row, error)

// Snapshot accepts only fixed states. Even a process name could contain
// operator input. Never pass through command lines, labels or source errors.
func (read Source) Snapshot() ([]Row, bool) {
	if read == nil {
		return nil, false
	}
	rows, err := read()
	if err != nil || rows == nil || len(rows) > 256 {
		return nil, false
	}
	for _, row := range rows {
		if row.PID <= 0 {
			return nil, false
		}
		switch row.State {
		case "running", "sleeping", "stopped":
		default:
			return nil, false
		}
	}
	return slices.Clone(rows), true
}
