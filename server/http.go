package main

import (
	"crypto/rand"
	"encoding/json"
	"io"
	"io/fs"
	"mime"
	"net/http"
	"os"
	"path"
	"strings"
	"time"

	"github.com/Florian-Cullmann/runmybox/server/containers"
	"github.com/Florian-Cullmann/runmybox/server/store"
)

const (
	authCookie  = "__Host-runmybox"
	loginCookie = "__Host-runmybox-login"
	csrfHeader  = "X-CSRF-Token"
	sessionPath = "/api/v1/session"
	lockPath    = sessionPath + "/lock"
	unlockPath  = sessionPath + "/unlock"
)

type service struct {
	origin        string
	directory     *directory
	sessions      *sessions
	tools         operatorTools
	health        healthMonitor
	containerCall func(containers.Request) containers.Reply
	storeCall     func(store.Request) store.Result
	storageCall   func(storageRequest) storageReply
	fileRoutes    func(*http.ServeMux)
	backups       *backupReview
	updates       *systemReview
	site          fs.FS
	index         string
}

func newService(site fs.FS, origin string, data *os.Root, robin, morgan string) (*service, error) {
	dir, err := newDirectory(data, robin, morgan)
	if err != nil {
		return nil, err
	}
	return desktopService(site, origin, dir)
}

func desktopService(site fs.FS, origin string, dir *directory) (*service, error) {
	index, err := fs.ReadFile(site, "index.html")
	if err != nil {
		return nil, err
	}
	return &service{origin: origin, directory: dir, sessions: newSessions(), site: site, index: string(index)}, nil
}

func problem(w http.ResponseWriter, status int, code string) {
	w.Header().Set("Content-Type", "application/problem+json")
	if status == http.StatusUnauthorized {
		w.Header().Set("WWW-Authenticate", "Session realm=\"RunMyBox\"")
	}
	w.WriteHeader(status)
	json.NewEncoder(w).Encode(map[string]any{"status": status, "code": code, "requestId": rand.Text()})
}

func cookie(r *http.Request, name string) string {
	values := r.CookiesNamed(name)
	if len(values) != 1 {
		return ""
	}
	return values[0].Value
}

func setCookie(w http.ResponseWriter, name, handle string) {
	c := &http.Cookie{Name: name, Value: handle, Path: "/", Secure: true, HttpOnly: true, SameSite: http.SameSiteStrictMode}
	if handle == "" {
		c.MaxAge = -1
	}
	http.SetCookie(w, c)
}

func (app *service) handler() http.Handler {
	mux := http.NewServeMux()
	app.healthRoutes(mux)
	app.accessRoutes(mux)
	app.operatorRoutes(mux)
	app.storageRoutes(mux)
	mux.HandleFunc("GET "+webInfoPath+"{instance}", app.webApp)
	mux.HandleFunc("GET "+webPagePath+"{instance}", app.webApp)
	mux.HandleFunc("GET "+storePath, app.store)
	mux.HandleFunc("POST "+storePath, app.store)
	mux.HandleFunc("GET "+containersPath, app.containers)
	mux.HandleFunc("POST "+containersPath, app.containers)
	mux.HandleFunc("GET "+layoutPath, app.layout)
	mux.HandleFunc("PUT "+layoutPath, app.layout)
	if app.fileRoutes != nil {
		app.fileRoutes(mux)
	}
	app.backupRoutes(mux)
	app.updateRoutes(mux)
	mux.HandleFunc("GET /login", app.loginPage)
	mux.HandleFunc("GET /assets/{file}", app.asset)
	mux.HandleFunc("POST "+sessionPath, app.login)
	mux.HandleFunc("POST "+setupPath, app.setupAdministrator)
	mux.HandleFunc("POST "+unlockPath, app.login)
	mux.HandleFunc("POST "+lockPath, app.protected)
	mux.HandleFunc("GET /{$}", app.protected)
	mux.HandleFunc("GET "+sessionPath, app.protected)
	mux.HandleFunc("POST "+sessionPath+"/activity", app.protected)
	mux.HandleFunc("DELETE "+sessionPath, app.protected)
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		h := w.Header()
		h.Set("Cache-Control", "no-store")
		h.Set("X-Content-Type-Options", "nosniff")
		h.Set("Referrer-Policy", "no-referrer")
		h.Set("Content-Security-Policy", "default-src 'self'; base-uri 'none'; frame-ancestors 'none'; form-action 'self'; object-src 'none'; img-src 'self' data: blob:; media-src blob:; style-src 'self' 'unsafe-inline'; frame-src https: 'self'")
		if r.TLS == nil || "https://"+r.Host != app.origin {
			problem(w, 403, "ACCESS_DENIED")
			return
		}
		if r.Method != http.MethodGet && r.Method != http.MethodHead {
			origins := r.Header.Values("Origin")
			if len(origins) != 1 || origins[0] != app.origin || len(r.Header.Values(csrfHeader)) != 1 {
				problem(w, 403, "INVALID_REQUEST_TOKEN")
				return
			}
		}
		mux.ServeHTTP(w, r)
	})
}

// Public files contain only the compiled UI and bundled examples. Never
// expose directory listings, arbitrary paths or the guest's data directory.
func (app *service) asset(w http.ResponseWriter, r *http.Request) {
	file := r.PathValue("file")
	if !fs.ValidPath(file) || strings.Contains(file, "/") || strings.HasPrefix(file, ".") {
		http.NotFound(w, r)
		return
	}
	data, err := fs.ReadFile(app.site, "assets/"+file)
	if err != nil {
		http.NotFound(w, r)
		return
	}
	if path.Ext(file) == ".html" {
		// The built-in Browser embeds two static, script-free help pages.
		w.Header().Set("Content-Security-Policy", "sandbox; default-src 'none'; style-src 'unsafe-inline'; frame-ancestors 'self'")
	}
	w.Header().Set("Content-Type", mime.TypeByExtension(path.Ext(file)))
	w.Write(data)
}

func (app *service) loginPage(w http.ResponseWriter, r *http.Request) {
	handle, entry, ok := app.sessions.loginPage(cookie(r, loginCookie), cookie(r, authCookie))
	if !ok {
		problem(w, 503, "ACCESS_UNAVAILABLE")
		return
	}
	form := "runmybox-login"
	if entry.locked {
		form = "runmybox-unlock"
	} else {
		setCookie(w, loginCookie, handle)
		if app.sessions.setupPending() {
			form = "runmybox-setup"
		}
	}
	// rand.Text contains only the base32 alphabet.
	meta := "<meta name=\"" + form + "\" content=\"" + entry.csrf + "\">"
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	io.WriteString(w, strings.Replace(app.index, "</head>", meta+"</head>", 1))
}

func decodeInput(w http.ResponseWriter, r *http.Request, input any) bool {
	return decodeLimited(w, r, input, 4096)
}

func decodeLimited(w http.ResponseWriter, r *http.Request, input any, limit int64) bool {
	content, _, _ := mime.ParseMediaType(r.Header.Get("Content-Type"))
	d := json.NewDecoder(http.MaxBytesReader(w, r.Body, limit))
	d.DisallowUnknownFields()
	return content == "application/json" && d.Decode(input) == nil && d.Decode(&struct{}{}) == io.EOF
}

func (app *service) login(w http.ResponseWriter, r *http.Request) {
	var input credentials
	if !decodeInput(w, r, &input) || input.Password == "" || (input.Username == "") != (r.URL.Path == unlockPath) {
		problem(w, 400, "INVALID_REQUEST")
		return
	}
	handle, entry, code := app.sessions.signIn(cookie(r, loginCookie), r.Header.Get(csrfHeader), cookie(r, authCookie), input, app.directory)
	app.loginResponse(w, handle, entry, code)
}

func (app *service) loginResponse(w http.ResponseWriter, handle string, entry session, code string) {
	switch code {
	case "INVALID_REQUEST":
		problem(w, 400, code)
	case "SETUP_CLOSED":
		problem(w, 409, code)
	case "SETUP_EXPIRED":
		problem(w, 410, code)
	case "ACCESS_UNAVAILABLE":
		problem(w, 503, code)
	case "INVALID_REQUEST_TOKEN":
		problem(w, 403, code)
	case "SIGN_IN_FAILED":
		problem(w, 401, code)
	case "TOO_MANY_ATTEMPTS":
		w.Header().Set("Retry-After", "60")
		problem(w, 429, code)
	case "":
		setCookie(w, loginCookie, "")
		setCookie(w, authCookie, handle)
		app.sessionDetails(w, entry)
	default:
		problem(w, 500, "ACCESS_UNAVAILABLE")
	}
}

func (app *service) sessionDetails(w http.ResponseWriter, entry session) {
	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(map[string]any{
		"user": entry.user, "csrf": entry.csrf, "expiresAt": entry.expires().UTC(),
		"remainingMs": entry.expires().Sub(app.sessions.now()).Milliseconds(),
	})
}

// Callers hold sessions.mu through the authorized operation. Only the
// session routes implement logout and renew the idle deadline.
func (app *service) authenticateLocked(r *http.Request, handle string) (session, string) {
	store := app.sessions
	if app.directory.unavailable() {
		return session{}, "ACCESS_UNAVAILABLE"
	}
	entry, ok := store.lookup(handle)
	if !ok || entry.owner == nil {
		return session{}, "SIGN_IN_REQUIRED"
	}
	// A replacement account must never inherit an existing sign-in.
	if app.directory.users[entry.user] != entry.owner {
		delete(store.active, handle)
		return session{}, "SIGN_IN_REQUIRED"
	}
	logout := r.Method == http.MethodDelete && r.URL.Path == sessionPath
	if entry.locked && !logout {
		return session{}, "SESSION_LOCKED"
	}
	if r.Method != http.MethodGet && r.Method != http.MethodHead && !validToken(entry, r.Header.Get(csrfHeader)) {
		return session{}, "INVALID_REQUEST_TOKEN"
	}
	if !logout && !entry.owner.desktop {
		store.revokeToolsLocked(entry.owner, entry.owner.tools)
		return session{}, "ACCESS_DENIED"
	}
	return entry, ""
}

func (app *service) authorize(r *http.Request, handle string) (session, string) {
	store := app.sessions
	store.mu.Lock()
	defer store.mu.Unlock()
	entry, code := app.authenticateLocked(r, handle)
	if code != "" {
		return session{}, code
	}
	if r.Method == http.MethodDelete {
		delete(store.active, handle)
		return session{}, ""
	}
	if r.Method == http.MethodPost {
		if r.URL.Path == lockPath {
			// Block new work immediately without prolonging this session.
			entry.locked = true
			entry.pending = nil
			entry.files = fileActions{}
			entry.terminal = nil
		} else {
			entry.idle = store.now().Add(idleTTL)
		}
		store.active[handle] = entry
	}
	return entry, ""
}

func (app *service) protected(w http.ResponseWriter, r *http.Request) {
	handle := cookie(r, authCookie)
	entry, code := app.authorize(r, handle)
	switch {
	case (code == "SIGN_IN_REQUIRED" || code == "SESSION_LOCKED") && r.URL.Path == "/":
		target := "/login"
		if code == "SIGN_IN_REQUIRED" && handle != "" {
			target += "?expired"
		}
		http.Redirect(w, r, target, http.StatusSeeOther)
	case code == "SIGN_IN_REQUIRED" || code == "SESSION_LOCKED":
		problem(w, 401, code)
	case code == "ACCESS_UNAVAILABLE":
		problem(w, 503, code)
	case code != "":
		problem(w, 403, code)
	case r.Method == http.MethodDelete:
		setCookie(w, authCookie, "")
		// All signed-out tabs navigate to /login together. Give them one
		// anonymous handle before they can race to replace each other's forms.
		if login, _, ok := app.sessions.loginPage("", ""); ok {
			setCookie(w, loginCookie, login)
		}
		w.WriteHeader(http.StatusNoContent)
	case r.URL.Path == lockPath:
		w.WriteHeader(http.StatusNoContent)
	case r.URL.Path == "/":
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		io.WriteString(w, app.index)
	default:
		app.sessionDetails(w, entry)
	}
}

const localOrigin = "https://127.0.0.1:8443"

func httpServer(app *service) *http.Server {
	return &http.Server{Addr: "127.0.0.1:8443", Handler: app.handler(), ReadHeaderTimeout: 5 * time.Second,
		ReadTimeout: 10 * time.Second, WriteTimeout: 20 * time.Second, IdleTimeout: 60 * time.Second, MaxHeaderBytes: 16 << 10}
}
