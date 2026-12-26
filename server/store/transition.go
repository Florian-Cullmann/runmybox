package store

import (
	"time"

	"github.com/Florian-Cullmann/runmybox/server/store/journal"
)

func (s *Versions) healthy(d deployment, want journal.Summary) bool {
	return s.engine.Probe(d.instance, want.Health(d.choice.Revision, d.instance.Folder != ""))
}

func (s *Versions) matches(d deployment, want journal.Summary) bool {
	data, err := s.engine.Read(d.slot, d.choice.Schema)
	return err == nil && data.Summary(d.choice.Schema) == want
}

func (s *Versions) start(d deployment, want journal.Summary) bool {
	return s.engine.Launch(d.instance, d.slot) == nil && s.healthy(d, want) && s.matches(d, want)
}

func (s *Versions) validPoint() bool {
	return s.point != nil && s.matches(s.previous, s.point.Data)
}

// Test the actual recovery procedure before allowing any incompatible
// writes. The stopped original is the restore point. Only the verified
// working copy is ever mounted into the new version.
func (s *Versions) stage(data journal.Data) (int, bool) {
	s.nextSlot++
	copy := s.active
	copy.slot = s.nextSlot
	if s.engine.Stage(copy.slot, data) != nil {
		return 0, false
	}
	want := data.Summary(1)
	if !s.matches(copy, want) || !s.start(copy, want) || s.engine.Remove(copy.instance.ID) != nil || !s.matches(copy, want) || !s.matches(s.active, want) {
		return 0, false
	}
	return copy.slot, true
}

// Every failure path preserves the bytes. Do not retry an uncertain stop,
// restore data, or reinstate a withdrawn read grant as automatic fallback.
func (s *Versions) execute(next deployment, before journal.Summary, until time.Time) {
	old := s.active
	s.blocked, s.outcome = true, "blocked"
	if s.engine.Remove(old.instance.ID) != nil {
		if s.reader != nil {
			s.outcome = "pending"
		}
		return
	}
	s.reader = nil
	unchanged := func() {
		if old.instance.Folder == "" && s.matches(old, before) && s.start(old, before) {
			s.blocked, s.outcome = false, "unchanged"
		}
	}
	// The generated app has one writer. Compare after verified removal too,
	// closing the interval between the last probe and quiescence.
	data, err := s.engine.Read(old.slot, old.choice.Schema)
	if err != nil || data.Summary(old.choice.Schema) != before {
		return
	}

	want := before
	var point *Point
	switch next.choice.Action {
	case "upgrade", "grantUpgrade":
		next.slot = old.slot
		if next.choice.Schema != old.choice.Schema {
			point = &Point{At: time.Now().UTC(), Data: before}
			var ok bool
			next.slot, ok = s.stage(data)
			if !ok {
				if s.engine.Remove(old.instance.ID) == nil {
					unchanged()
				}
				return
			}
			want = data.Summary(next.choice.Schema)
		}
	case "restore":
		if !s.validPoint() {
			unchanged()
			return
		}
		want = s.point.Data
	case "rollback":
		if next.slot != old.slot || next.choice.Schema != old.choice.Schema {
			return
		}
	default:
		return
	}
	if !time.Now().Before(until) {
		unchanged()
		return
	}
	if next.instance.Folder != "" {
		s.reader = &next
	}
	if !s.start(next, want) {
		// If the failed start touched the same store, even the previous
		// binary is unsafe until the exact preflight contents are proven.
		if s.engine.Remove(next.instance.ID) == nil {
			s.reader = nil
			unchanged()
		} else if s.reader != nil {
			s.outcome = "pending"
		}
		return
	}
	s.active, s.previous, s.point = next, old, point
	s.blocked, s.outcome = false, next.choice.Action
}
