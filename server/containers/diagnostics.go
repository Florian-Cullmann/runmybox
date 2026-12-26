package containers

import (
	"regexp"
	"strconv"
	"strings"
	"time"
)

// Parse the helper's fixed docker stats template, never forwarding command
// output or accepting arbitrary display strings from an image.
var usage = regexp.MustCompile(`^([0-9]{1,4}(?:\.[0-9]{1,3})?)% ([0-9]{1,10}(?:\.[0-9]{1,6})?)(B|KiB|MiB) / 128MiB ([0-9]{1,3})$`)

func ReadDiagnostics(stats, logs string) (Diagnostics, error) {
	fields := usage.FindStringSubmatch(strings.TrimSpace(stats))
	if fields == nil {
		return Diagnostics{}, invalid
	}
	cpu, _ := strconv.ParseFloat(fields[1], 64)
	memory, _ := strconv.ParseFloat(fields[2], 64)
	processes, _ := strconv.Atoi(fields[4])
	switch fields[3] {
	case "B":
		memory /= 1024 * 1024
	case "KiB":
		memory /= 1024
	}
	d := Diagnostics{CPU: cpu, MemoryMiB: memory, Processes: processes, Logs: []LogEntry{}}
	// The daemon supplies the timestamp. Admit only complete, known event
	// lines. No partial masking, raw messages, environment or stderr.
	for line := range strings.Lines(logs) {
		stamp, event, ok := strings.Cut(strings.TrimSuffix(line, "\n"), " ")
		if !ok {
			continue
		}
		switch event {
		case "started", "created", "retained", "heartbeat", "storageError":
			if when, err := time.Parse(time.RFC3339Nano, stamp); err == nil {
				d.Logs = append(d.Logs, LogEntry{Time: when, Event: event})
			}
		}
	}
	return d, nil
}

// Console requests are one-shot probes, not a stream. Verify the executing
// identity as well as the entire output before releasing a result code.
func ConsoleResult(i Instance, operation, output string) (string, error) {
	switch operation {
	case "health":
		if output == strconv.Itoa(i.UID)+" healthy\n" {
			return "healthy", nil
		}
	case "storage":
		status := "detached"
		if i.Mappings.Volume == "private" {
			status = "mounted"
		}
		if output == strconv.Itoa(i.UID)+" "+status+"\n" {
			return status, nil
		}
	}
	return "", invalid
}
