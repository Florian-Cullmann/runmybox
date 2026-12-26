package main

import (
	"encoding/json"
	"math/bits"
	"net/http"
	"time"

	"golang.org/x/sys/unix"
)

const healthPath = "/api/v1/health"

// Only fixed resource and state codes cross the desktop boundary. Empty
// readings mean no source is configured. Unknown readings cannot clear a fault.
type healthReading struct {
	source                         string
	capacity, available            int64
	drive, service, backup, update string
}

type healthCheck struct {
	Resource     string `json:"resource"`
	Level        string `json:"level"`
	ID           uint64 `json:"id,omitempty"`
	Changed      int64  `json:"changed,omitempty"`
	Acknowledged bool   `json:"acknowledged,omitempty"`
	Stale        bool   `json:"stale,omitempty"`
}

type healthView struct {
	Source string        `json:"source"`
	Used   *int          `json:"used,omitempty"`
	Checks []healthCheck `json:"checks"`
}

type incident struct {
	check healthCheck
	seen  map[*account]bool
}

// The session lock covers observation, acknowledgement and authorization.
// Retain at most the latest transition for each resource, in memory only.
type healthMonitor struct {
	sample func() healthReading
	last   map[string]incident
	next   uint64
}

func (app *service) readHealthLocked(handle string, entry session) healthReading {
	if app.health.sample != nil {
		return app.health.sample()
	}
	if app.updates != nil {
		reading := healthReading{source: "boot", service: "critical"}
		capacity, available, fallback, err := app.updates.media.Health(app.updates.running)
		if err == nil {
			reading.service, reading.update = "ok", "ok"
			if fallback {
				reading.update = "warning"
			}
			reading.capacity, reading.available = capacity, available
		}
		return reading
	}
	if app.storageCall != nil {
		reading := healthReading{source: "pool", drive: "unknown", service: "critical"}
		reply := app.callStorageLocked(handle, entry, "status", storageInput{})
		v := reply.View
		if reply.Code != "" || v == nil {
			return reading
		}
		reading.service = "ok"
		reading.capacity, reading.available = v.Capacity, v.Available
		switch v.Health {
		case "healthy":
			reading.drive = "ok"
		case "reduced":
			reading.drive = "critical"
		}
		return reading
	}

	// Measure only the filesystem behind the service's already registered
	// folders. Never enumerate devices, open a user file or accept a path.
	reading := healthReading{source: "folders", service: "critical"}
	dir, err := app.directory.data.Open(".")
	if err != nil {
		return reading
	}
	defer dir.Close()
	var stats unix.Statfs_t
	if unix.Fstatfs(int(dir.Fd()), &stats) == nil {
		reading.capacity, reading.available = int64(stats.Blocks), int64(stats.Bavail)
		reading.service = "ok"
	}
	return reading
}

func (m *healthMonitor) observe(r healthReading, now time.Time) healthView {
	if m.last == nil {
		m.last = make(map[string]incident)
	}
	view := healthView{Source: r.source}
	space := "unknown"
	if r.capacity > 0 && r.available >= 0 && r.available <= r.capacity {
		// Floor the exact percentage even for large volumes. Rounding up
		// would warn before the configured threshold.
		hi, lo := bits.Mul64(uint64(r.capacity-r.available), 100)
		percent, _ := bits.Div64(hi, lo, uint64(r.capacity))
		used := int(percent)
		view.Used = &used
		switch {
		case used >= 98:
			space = "critical"
		case used >= 90:
			space = "warning"
		default:
			space = "ok"
		}
	}
	type signal struct{ resource, level string }
	signals := []signal{{"space", space}, {"drive", r.drive}, {"service", r.service}, {"backup", r.backup}}
	if r.source == "boot" {
		signals = []signal{{"space", space}, {"service", r.service}, {"update", r.update}}
	} else if r.source == "pool" && r.update != "" {
		signals = append(signals, signal{"update", r.update})
	}
	for _, sample := range signals {
		resource, level := sample.resource, sample.level
		prev, exists := m.last[resource]
		active := level == "warning" || level == "critical"
		check := healthCheck{Resource: resource, Level: level}
		switch {
		case level == "" || level == "unknown":
			if exists && prev.check.Level != "recovered" {
				check = prev.check
				check.Stale = true
			} else if level == "" {
				check.Level = "unmonitored"
			}
		case exists && (prev.check.Level == level || (!active && prev.check.Level == "recovered")):
			check = prev.check
		case active || exists:
			if !active {
				check.Level = "recovered"
			}
			m.next++
			check.ID, check.Changed = m.next, now.UnixMilli()
			m.last[resource] = incident{check, make(map[*account]bool)}
		}
		view.Checks = append(view.Checks, check)
	}
	return view
}

func (app *service) healthRoutes(mux *http.ServeMux) {
	mux.HandleFunc("GET "+healthPath, app.systemHealth)
	mux.HandleFunc("POST "+healthPath, app.systemHealth)
}

func (app *service) systemHealth(w http.ResponseWriter, r *http.Request) {
	var input struct {
		Acknowledge uint64 `json:"acknowledge"`
	}
	if r.Method == http.MethodPost && (!decodeInput(w, r, &input) || input.Acknowledge == 0) {
		problem(w, 400, "INVALID_REQUEST")
		return
	}
	view, code := app.healthOperation(r, input.Acknowledge)
	switch code {
	case "":
		w.Header().Set("Content-Type", "application/json")
		json.NewEncoder(w).Encode(view)
	case "SIGN_IN_REQUIRED", "SESSION_LOCKED":
		problem(w, 401, code)
	case "ACCESS_UNAVAILABLE":
		problem(w, 503, code)
	case "HEALTH_CHANGED":
		problem(w, 409, code)
	default:
		problem(w, 403, code)
	}
}

func (app *service) healthOperation(r *http.Request, acknowledge uint64) (healthView, string) {
	s := app.sessions
	s.mu.Lock()
	defer s.mu.Unlock()
	handle := cookie(r, authCookie)
	entry, code := app.authenticateLocked(r, handle)
	if code != "" {
		return healthView{}, code
	}
	if !validToken(entry, r.Header.Get(csrfHeader)) {
		return healthView{}, "INVALID_REQUEST_TOKEN"
	}
	user := app.directory.users[entry.user]
	if !user.admin {
		return healthView{}, "ACCESS_DENIED"
	}
	view := app.health.observe(app.readHealthLocked(handle, entry), s.now())
	for i := range view.Checks {
		check := &view.Checks[i]
		if check.ID == 0 || check.Level == "recovered" {
			continue
		}
		seen := app.health.last[check.Resource].seen
		if check.ID == acknowledge && !check.Stale {
			seen[user] = true
			acknowledge = 0
		}
		check.Acknowledged = seen[user]
	}
	if acknowledge != 0 {
		return healthView{}, "HEALTH_CHANGED"
	}
	return view, ""
}
