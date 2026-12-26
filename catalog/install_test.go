package catalog

import "testing"

func TestInstallationSnapshot(t *testing.T) {
	f := setup(t)
	f.app.Interval = "required"
	f.app.LoopbackPort = 18080
	f.publish()
	f.refresh()
	err := f.cache.WithSnapshot(f.source, func(s Snapshot) {
		if s.Packages[0].Interval != "required" || s.Packages[0].LoopbackPort != 18080 {
			t.Fatal("missing signed requirements")
		}
		if _, err := f.cache.Refresh(f.source, false); err == nil {
			t.Fatal("refresh replaced catalog during installation")
		}
	})
	must(t, err)
	f.refresh()
	for _, invalid := range []Package{{Interval: "unsupported"}, {LoopbackPort: 22}} {
		bad := f.app
		bad.Interval, bad.LoopbackPort = invalid.Interval, invalid.LoopbackPort
		if bad.validate(f.now) == nil {
			t.Fatal("unsupported setting accepted")
		}
	}
}
