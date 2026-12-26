package containers

import (
	"errors"
	"time"
)

// Empty values disable a mapping. Both choices must be explicit, including
// when detaching storage. No browser-supplied path, address or executable.
type Mappings struct {
	Volume string `json:"volume"`
	Port   int    `json:"port"`
}

func (m *Mappings) UnmarshalJSON(data []byte) error {
	var volume *string
	var port *int
	if object(data, map[string]any{"volume": &volume, "port": &port}) != nil || volume == nil || port == nil {
		return invalid
	}
	*m = Mappings{Volume: *volume, Port: *port}
	return nil
}

func (m Mappings) Valid() bool {
	return (m.Volume == "" || m.Volume == "private") && (m.Port == 0 || m.Port >= 18080 && m.Port <= 18087)
}

type Diagnostics struct {
	CPU       float64    `json:"cpu"`
	MemoryMiB float64    `json:"memoryMiB"`
	Processes int        `json:"processes"`
	Logs      []LogEntry `json:"logs"`
}

type LogEntry struct {
	Time  time.Time `json:"time"`
	Event string    `json:"event"`
}

// Only the guest helper implements management. Other engines may continue
// to use the installation and lifecycle API without granting these rights.
type management interface {
	CheckMappings(Instance) error
	Inspect(Instance) (Diagnostics, error)
	Console(Instance, string) (string, error)
}

var (
	ErrPortBusy = errors.New("port busy")
	ErrStorage  = errors.New("private storage unavailable")
)

func mappingError(err error) string {
	switch err {
	case ErrPortBusy:
		return "PORT_BUSY"
	case ErrStorage:
		return "STORAGE_UNAVAILABLE"
	default:
		return unavailable
	}
}

func (m *Manager) checkMappings(v View, i Instance, next Mappings) string {
	if !v.Admin {
		return denied
	}
	if i.State != "stopped" {
		return stale
	}
	if !next.Valid() || next == i.Mappings || i.Definition.Services.App.Image != m.sample {
		return "INVALID_MAPPING"
	}
	for _, other := range m.instances {
		if next.Port != 0 && other.ID != i.ID && other.Mappings.Port == next.Port {
			return "PORT_BUSY"
		}
	}
	engine, ok := m.engine.(management)
	if !ok {
		return unavailable
	}
	i.Mappings = next
	if err := engine.CheckMappings(i); err != nil {
		return mappingError(err)
	}
	return ""
}

func (m *Manager) reviewMappings(c Command, v View) (Review, string) {
	if !v.Admin {
		return Review{}, denied
	}
	if c.Mappings == nil || c != (Command{Action: "configure", Target: c.Target, Mappings: c.Mappings}) {
		return Review{}, bad
	}
	for _, i := range v.Instances {
		if i.ID == c.Target {
			next := *c.Mappings
			if code := m.checkMappings(v, i, next); code != "" {
				return Review{}, code
			}
			return Review{Action: c.Action, Instance: &i, Mappings: &next}, ""
		}
	}
	return Review{}, denied
}

func (m *Manager) diagnose(r Request, v View) Reply {
	c := r.Command
	// Visibility alone is insufficient. A former installer can still stop
	// their service but cannot inspect it after losing their last grant.
	if !v.Admin && !v.Installer {
		return fail(denied)
	}
	for _, i := range v.Instances {
		if i.ID != c.Target {
			continue
		}
		if i.State != "running" {
			return fail(stale)
		}
		engine, ok := m.engine.(management)
		if !ok {
			return fail(unavailable)
		}
		if !m.now().Before(r.Expires) {
			return fail(denied)
		}
		var result Result
		switch c.Action {
		case "inspect":
			if c != (Command{Action: "inspect", Target: i.ID}) {
				return fail(bad)
			}
			data, err := engine.Inspect(i)
			if err != nil {
				return fail(unavailable)
			}
			result.Diagnostics = &data
		case "console":
			if i.Definition.Services.App.Image != m.sample {
				return fail(denied)
			}
			if (c.Operation != "health" && c.Operation != "storage") ||
				c != (Command{Action: "console", Target: i.ID, Operation: c.Operation}) {
				return fail(bad)
			}
			out, err := engine.Console(i, c.Operation)
			if err != nil {
				return fail(unavailable)
			}
			result.Console = out
		}
		if !m.now().Before(r.Expires) {
			return fail(denied)
		}
		return Reply{Result: result}
	}
	return fail(denied)
}
