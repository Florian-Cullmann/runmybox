package update

import "errors"

const (
	reserveName    = ".recovery-space"
	emergencyBytes = 64 << 10
)

// Recover never selects a version supplied by a caller. The boot console owns
// both locks and has authenticated an active administrator before this call.
func (m *Media) Recover() (Boot, error) {
	r, err := m.load()
	if err != nil {
		return Boot{}, err
	}
	return m.returnToActive(r, true)
}

func (m *Media) returnToActive(r record, interrupted bool) (Boot, error) {
	rel, err := m.image(r.Active, r.Digest)
	if err != nil {
		return Boot{}, err
	}
	if r.Pending == "" {
		return Boot{Release: rel}, nil
	}
	r.Failed = r.Active + 1
	r.Interrupted = interrupted
	r.Pending = ""
	r.Trying = false
	if err = m.save(r); errors.Is(err, Space) {
		// Never delete a release or any account or application data. Consume
		// only the dedicated allocation made before staging the candidate.
		info, e := m.dir.Lstat(reserveName)
		if e != nil || !m.present() || !info.Mode().IsRegular() || info.Size() != emergencyBytes || m.dir.Remove(reserveName) != nil {
			return Boot{}, Space
		}
		err = m.save(r)
	}
	if err != nil {
		return Boot{}, err
	}
	return Boot{Release: rel}, nil
}
