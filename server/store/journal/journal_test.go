package journal

import (
	"bytes"
	"testing"
)

func TestStrictRecordsAndSettings(t *testing.T) {
	initial := Data{Records: []string{"one", "two"}, Interval: 5}
	newer := initial.Encode(2)
	d, err := Read(newer, 2)
	if err != nil || !bytes.Equal(initial.Encode(1), d.Encode(1)) {
		t.Fatal("migration lost a value")
	}
	if _, err := Read(newer, 1); err == nil {
		t.Fatal("old service accepted new records")
	}
	for _, bad := range [][]byte{nil, {}, initial.Encode(1),
		bytes.Replace(newer, []byte("5000"), []byte("5001"), 1),
		bytes.Replace(newer, []byte(`"number":2`), []byte(`"number":1`), 1),
		bytes.Replace(newer, []byte(`"intervalMs":5000`), []byte(`"interval":5`), 1),
	} {
		if _, err := Read(bad, 2); err == nil {
			t.Fatalf("accepted invalid records or settings: %q", bad)
		}
	}
}
