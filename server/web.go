package main

import (
	"encoding/json"
	"net/http"

	"github.com/Florian-Cullmann/runmybox/server/store"
)

const (
	webInfoPath = "/api/v1/web-apps/"
	webPagePath = "/web-apps/"
)

func (app *service) webApp(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("instance")
	info := r.URL.Path == webInfoPath+id
	if !generatedID.MatchString(id) || r.URL.RawQuery != "" || r.URL.RawPath != "" || r.Method != http.MethodGet {
		problem(w, 400, "INVALID_REQUEST")
		return
	}
	// A browser navigation cannot send a custom token header. Require a
	// same-origin navigation, never credentials in the URL or in app HTML.
	if !info {
		dest := r.Header.Get("Sec-Fetch-Dest")
		if r.Header.Get("Sec-Fetch-Site") != "same-origin" || r.Header.Get("Sec-Fetch-Mode") != "navigate" ||
			(dest != "document" && dest != "iframe") {
			problem(w, 403, "ACCESS_DENIED")
			return
		}
	}

	result := app.webOperation(r, id, info)
	switch result.Code {
	case "SIGN_IN_REQUIRED", "SESSION_LOCKED":
		problem(w, 401, result.Code)
		return
	case "INVALID_REQUEST_TOKEN", "ACCESS_DENIED":
		problem(w, 403, result.Code)
		return
	case "":
	default:
		problem(w, 503, result.Code)
		return
	}
	page := result.Page
	if page == nil {
		problem(w, 503, "ACCESS_UNAVAILABLE")
		return
	}
	h := w.Header()
	if info {
		h.Set("Content-Type", "application/json")
		json.NewEncoder(w).Encode(map[string]any{"name": page.Name, "embed": page.Embeddable()})
		return
	}

	// Keep the app's own directives on both paths. Add an independent
	// sandbox even for top-level documents. Never relax XFO via frame-ancestors.
	ancestor := "'none'"
	if page.Embeddable() {
		ancestor = "'self'"
	}
	h.Set("Content-Security-Policy", "sandbox; default-src 'none'; style-src 'unsafe-inline'; base-uri 'none'; form-action 'none'; frame-ancestors "+ancestor)
	h.Add("Content-Security-Policy", page.Policy)
	if page.FrameOptions != "" {
		h.Set("X-Frame-Options", page.FrameOptions)
	}
	h.Set("Cross-Origin-Opener-Policy", "same-origin")
	h.Set("Content-Type", "text/html; charset=utf-8")
	w.Write(page.HTML)
}

// Serialize authorization and the service read with revocation. Release the
// lock before writing the bounded response to a possibly slow browser.
func (app *service) webOperation(r *http.Request, id string, info bool) store.Result {
	app.sessions.mu.Lock()
	defer app.sessions.mu.Unlock()
	handle := cookie(r, authCookie)
	entry, code := app.authenticateLocked(r, handle)
	if code != "" {
		return store.Result{Code: code}
	}
	if info && !validToken(entry, r.Header.Get(csrfHeader)) {
		return store.Result{Code: "INVALID_REQUEST_TOKEN"}
	}
	if app.storeCall == nil {
		return store.Result{Code: "STORE_DISABLED"}
	}
	return app.storeCall(store.Request{Auth: app.containerPrincipal(entry, handle), WebInstance: id})
}
