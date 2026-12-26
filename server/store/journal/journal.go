// Package journal describes the generated app's complete persistent store.
// One atomic file commits settings and records together. No user paths.
package journal

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"

	"github.com/Florian-Cullmann/runmybox/catalog"
)

const (
	Name    = "journal.json"
	MaxSize = 4096
)

var Invalid = errors.New("invalid journal")

type Data struct {
	Records  []string `json:"records"`
	Interval int      `json:"interval"`
}

type entry struct {
	Number int    `json:"number"`
	Text   string `json:"text"`
}
type migrated struct {
	Entries    []entry `json:"entries"`
	IntervalMS int     `json:"intervalMs"`
}

// Only the generated schemas are accepted. A default for an unreadable or
// absent setting would make an unsafe rollback look like a healthy start.
func Read(raw []byte, schema int) (Data, error) {
	var data Data
	switch schema {
	case 1:
		if json.Unmarshal(raw, &data) != nil {
			return Data{}, Invalid
		}
	case 2:
		var newer migrated
		if json.Unmarshal(raw, &newer) != nil {
			return Data{}, Invalid
		}
		data.Interval = newer.IntervalMS / 1000
		for _, record := range newer.Entries {
			data.Records = append(data.Records, record.Text)
		}
	default:
		return Data{}, Invalid
	}
	if len(raw) > MaxSize || len(data.Records) == 0 || data.Interval < 1 || data.Interval > 60 || !bytes.Equal(raw, data.Encode(schema)) {
		return Data{}, Invalid
	}
	return data, nil
}

func (d Data) Encode(schema int) []byte {
	var value any = d
	if schema == 2 {
		v := migrated{IntervalMS: d.Interval * 1000}
		for n, record := range d.Records {
			v.Entries = append(v.Entries, entry{n + 1, record})
		}
		value = v
	}
	raw, _ := json.Marshal(value)
	return raw
}

type Summary struct {
	Schema   int    `json:"schema"`
	Count    int    `json:"count"`
	Interval int    `json:"interval"`
	Hash     string `json:"hash"`
}

func (d Data) Summary(schema int) Summary {
	return Summary{schema, len(d.Records), d.Interval, catalog.Describe(d.Encode(schema)).SHA256}
}

// Keep service output deterministic and free of stored record text.
func (s Summary) Health(revision string, reader bool) string {
	return fmt.Sprintf("%s %d %d %d %s %t", revision, s.Schema, s.Count, s.Interval, s.Hash, reader)
}
