package main

import (
	"encoding/json"
	"net/http"
	"regexp"
)

const layoutPath = "/api/v1/desktop/layout"

type widgetPosition struct {
	Left int `json:"left"`
	Top  int `json:"top"`
}

type desktopPreferences struct {
	WebTabs    []string           `json:"webTabs,omitempty"`
	MuteHealth bool               `json:"muteHealth,omitempty"`
	Theme      string             `json:"theme,omitempty"`
	Clock      *widgetPosition    `json:"clock,omitempty"`
	Wallpaper  string             `json:"wallpaper,omitempty"`
	Shortcuts  []shortcutPosition `json:"shortcuts,omitempty"`
	// Omit nil for the registry defaults, but preserve an explicit empty list.
	Pins []string `json:"pins,omitzero"`
}

type shortcutPosition struct {
	AppID string `json:"appId"`
	Left  *int   `json:"left"`
	Top   *int   `json:"top"`
}

func (p *desktopPreferences) valid() bool {
	if p == nil {
		return true
	}
	if p.Theme != "" && p.Theme != "light" && p.Theme != "dark" {
		return false
	}
	if len(p.WebTabs) > 100 {
		return false
	}
	for _, list := range [][]string{p.Pins, p.WebTabs} {
		seen := make(map[string]bool, len(list))
		for _, id := range list {
			if !layoutAppID.MatchString(id) || seen[id] {
				return false
			}
			seen[id] = true
		}
	}
	if pos := p.Clock; pos != nil && (pos.Left < 0 || pos.Left > 1e6 || pos.Top < 0 || pos.Top > 1e6) {
		return false
	}
	switch p.Wallpaper {
	case "", "lake", "tide", "dusk", "iris":
	default:
		return false
	}
	if len(p.Shortcuts) > 100 {
		return false
	}
	seen := make(map[string]bool)
	for _, s := range p.Shortcuts {
		if !layoutAppID.MatchString(s.AppID) || seen[s.AppID] ||
			s.Left == nil || *s.Left < 0 || *s.Left > 1e6 ||
			s.Top == nil || *s.Top < 0 || *s.Top > 1e6 {
			return false
		}
		seen[s.AppID] = true
	}
	return true
}

type desktopLayout struct {
	Preferences *desktopPreferences `json:"preferences,omitempty"`
	Version     int                 `json:"version"`
	Revision    int                 `json:"revision"`
	Windows     []layoutWindow      `json:"windows"`
}

type layoutWindow struct {
	AppID  string `json:"appId"`
	Number int    `json:"number"`
	Layer  int    `json:"layer"` // Zero is minimized. The highest visible layer has focus.
	Mode   string `json:"mode"`
	Normal struct {
		Left   float64 `json:"left"`
		Top    float64 `json:"top"`
		Width  float64 `json:"width"`
		Height float64 `json:"height"`
	} `json:"normal"`
	Context *struct {
		Version int             `json:"version"`
		Data    json.RawMessage `json:"data"`
	} `json:"context,omitempty"`
}

var layoutAppID = regexp.MustCompile(`^[a-z][a-z0-9-]{0,63}$`)

func (l desktopLayout) valid() bool {
	if !l.Preferences.valid() || l.Version != 1 || l.Windows == nil || len(l.Windows) > 100 {
		return false
	}
	type instance struct {
		app    string
		number int
	}
	seen := make(map[instance]bool)
	layers := make(map[int]bool)
	for _, win := range l.Windows {
		id := instance{win.AppID, win.Number}
		if !layoutAppID.MatchString(win.AppID) || win.Number < 1 || win.Number > 1e9 || seen[id] {
			return false
		}
		seen[id] = true
		if win.Layer < 0 || win.Layer > len(l.Windows) || (win.Layer != 0 && layers[win.Layer]) {
			return false
		}
		layers[win.Layer] = true
		switch win.Mode {
		case "normal", "left", "right", "maximized":
		default:
			return false
		}
		b := win.Normal
		if b.Left < 0 || b.Top < 0 || b.Width <= 0 || b.Height <= 0 || b.Left+b.Width > 1e6 || b.Top+b.Height > 1e6 {
			return false
		}
		if c := win.Context; c != nil && (c.Version < 1 || len(c.Data) == 0 || len(c.Data) > 4096) {
			return false
		}
		// Never restore a terminal reference or any process output.
		if win.Context != nil && (win.AppID == "process-viewer" || win.AppID == "terminal") {
			return false
		}
		if c := win.Context; win.AppID == "store" && c != nil {
			var id string
			if c.Version != 1 || json.Unmarshal(c.Data, &id) != nil || !generatedID.MatchString(id) {
				return false
			}
		}
	}
	return true
}

func (app *service) layout(w http.ResponseWriter, r *http.Request) {
	var next desktopLayout
	if r.Method == http.MethodPut && (!decodeLimited(w, r, &next, 60<<10) || !next.valid()) {
		problem(w, 400, "INVALID_REQUEST")
		return
	}
	result, code := app.layoutOperation(r, next)
	switch code {
	case "SIGN_IN_REQUIRED", "SESSION_LOCKED":
		problem(w, 401, code)
	case "LAYOUT_CHANGED":
		problem(w, 409, code)
	case "ACCESS_UNAVAILABLE":
		problem(w, 503, code)
	case "":
		if r.Method == http.MethodPut {
			w.WriteHeader(http.StatusNoContent)
			return
		}
		w.Header().Set("Content-Type", "application/json")
		json.NewEncoder(w).Encode(result)
	default:
		problem(w, 403, code)
	}
}

// Only advertise monitoring to operators. This capability never enters a saved layout.
type layoutReply struct {
	desktopLayout
	CanMonitor bool `json:"canMonitor,omitempty"`
}

// Layouts belong to accounts, not session handles. Replace an immutable
// snapshot under the policy lock, without extending the idle deadline.
func (app *service) layoutOperation(r *http.Request, next desktopLayout) (layoutReply, string) {
	app.sessions.mu.Lock()
	defer app.sessions.mu.Unlock()
	entry, code := app.authenticateLocked(r, cookie(r, authCookie))
	if code != "" {
		return layoutReply{}, code
	}
	// A tab can retain an old token while its cookie now belongs to another user.
	if !validToken(entry, r.Header.Get(csrfHeader)) {
		return layoutReply{}, "INVALID_REQUEST_TOKEN"
	}
	user := app.directory.users[entry.user]
	if r.Method == http.MethodPut {
		if next.Revision != user.layout.Revision {
			return layoutReply{}, "LAYOUT_CHANGED"
		}
		next.Revision++
		user.layout = next
		if code := app.directory.persist(); code != "" {
			return layoutReply{}, code
		}
	}
	layout := user.layout
	if layout.Version == 0 {
		layout = desktopLayout{Version: 1, Windows: []layoutWindow{}}
	}
	return layoutReply{layout, user.admin}, ""
}
