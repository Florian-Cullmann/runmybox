package journal

// The helper only implements these tested paths, all from the same base.
// Signed metadata alone cannot enable a new migration procedure.
type Revision struct {
	Version, Changes, Compatibility, Recovery string
}

const compatible = "Use current records and settings with r1"

var Revisions = [...]Revision{
	{"1.0", "Initial journal", "unknown", "Keep records and settings together"},
	{"1.1", "Same record and interval format", "compatible", compatible},
	{"1.0", "Also read the field note", "compatible", compatible},
	{"1.2", "Interrupted startup before writes", "compatible", compatible},
	{"2.0", "Number entries and convert seconds to milliseconds", "incompatible", "Verify a stopped copy with r1 and retain the original for confirmed recovery"},
}
