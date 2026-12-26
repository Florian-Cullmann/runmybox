package main

import (
	"encoding/json"
	"net/http"

	"github.com/Florian-Cullmann/runmybox/server/containers"
	"github.com/Florian-Cullmann/runmybox/server/store"
)

const storePath = "/api/v1/store"

func (app *service) store(w http.ResponseWriter, r *http.Request) {
	c := containers.StoreCommand{Action: "status"}
	if r.Method == http.MethodPost {
		c = containers.StoreCommand{}
		if !decodeLimited(w, r, &c, 1024) || c.Action == "status" || c.Action == "" {
			problem(w, 400, "INVALID_REQUEST")
			return
		}
	}
	result := app.storeOperation(r, c)
	switch result.Code {
	case "":
		w.Header().Set("Content-Type", "application/json")
		json.NewEncoder(w).Encode(result)
	case "SIGN_IN_REQUIRED", "SESSION_LOCKED":
		problem(w, 401, result.Code)
	case "INVALID_REQUEST_TOKEN", "ACCESS_DENIED", "ADMIN_REQUIRED", "APPROVAL_REQUIRED":
		problem(w, 403, result.Code)
	case "INVALID_REQUEST", "INVALID_DEFINITION", "SETTING_REQUIRED":
		problem(w, 400, result.Code)
	case "STORE_DISABLED", "ACCESS_UNAVAILABLE", "CATALOG_UNAVAILABLE", "REVOCATION_PENDING":
		problem(w, 503, result.Code)
	default:
		problem(w, 409, result.Code)
	}
}

func (app *service) storeOperation(r *http.Request, c containers.StoreCommand) store.Result {
	app.sessions.mu.Lock()
	defer app.sessions.mu.Unlock()
	auth, code := app.containerRequestLocked(r, cookie(r, authCookie))
	if code != "" {
		return store.Result{Code: code}
	}
	if app.storeCall == nil {
		return store.Result{Code: "STORE_DISABLED"}
	}
	return app.storeCall(store.Request{Auth: auth, Command: c})
}
