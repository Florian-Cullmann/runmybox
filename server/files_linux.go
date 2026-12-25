package main

import (
	"crypto/subtle"
	"encoding/json"
	"errors"
	"net/http"
	"slices"
	"strconv"
	"strings"
	"syscall"
)

const sharesURL = "/api/v1/shares"
const createURL = "/api/v1/files/create"
const renameURL = "/api/v1/files/rename"

type createFile struct {
	Share, Name string
	Content     []byte
}
type renameFile struct{ Share, Name, Revision, NewName string }

type shareListing struct {
	ids     []string
	undo    string
	sharing string
}

type directoryListing struct {
	files []fileInfo
	drive string
}

func (s *shareStore) routes(mux *http.ServeMux) {
	mux.HandleFunc("POST "+searchURL, s.searchFiles)
	s.editorRoutes(mux)
	s.uploadRoutes(mux)
	s.actionRoutes(mux)
	if s.lan == nil {
		s.linkRoutes(mux)
	}
	for _, pattern := range []string{"GET " + sharesURL, "GET " + sharesURL + "/{share}/entries",
		"GET " + sharesURL + "/{share}/entries/{name}", "GET " + sharesURL + "/{share}/entries/{name}/content",
		"POST " + createURL, "POST " + renameURL} {
		mux.HandleFunc(pattern, s.files)
	}
	mux.HandleFunc("POST "+transferURL, s.transferFiles)
}

func (s *shareStore) files(w http.ResponseWriter, r *http.Request) {
	var create createFile
	var rename renameFile
	if r.Method == http.MethodPost {
		// Allow base64 plus metadata without increasing the limits on
		// sign-in, permissions or rename requests.
		var input any = &rename
		limit := int64(4096)
		if r.URL.Path == createURL {
			input = &create
			limit += 4 * ((s.fileLimit() + 2) / 3)
		}
		if !decodeLimited(w, r, input, limit) {
			problem(w, 400, "INVALID_REQUEST")
			return
		}
	}
	result, status := s.operation(r, create, rename)
	if status != 200 {
		fileProblem(w, status)
		return
	}
	if data, ok := result.([]byte); ok {
		w.Header().Set("Content-Type", "application/octet-stream")
		w.Header().Set("Content-Disposition", "attachment")
		w.Write(data)
		return
	}
	if listing, ok := result.(shareListing); ok {
		w.Header().Set("X-RunMyBox-Upload-Limit", strconv.FormatInt(s.fileLimit(), 10))
		if listing.sharing != "" {
			w.Header().Set("X-RunMyBox-Sharing", listing.sharing)
		}
		if listing.undo != "" {
			w.Header().Set("X-RunMyBox-Undo", listing.undo)
		}
		result = listing.ids
	}
	if listing, ok := result.(directoryListing); ok {
		w.Header().Set("X-RunMyBox-Drive", listing.drive)
		result = listing.files
	}
	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(result)
}

func fileProblem(w http.ResponseWriter, status int) {
	problem(w, status, map[int]string{400: "INVALID_REQUEST", 401: "SIGN_IN_REQUIRED", 403: "ACCESS_DENIED",
		404: "NOT_FOUND", 409: "CONFLICT", 503: "ACCESS_UNAVAILABLE", 507: "INSUFFICIENT_STORAGE"}[status])
}

func (s *shareStore) caller(r *http.Request) (string, int) {
	if auth := r.Header.Values("Authorization"); len(auth) > 0 {
		if s.viewerKey == "" || len(auth) != 1 || len(r.CookiesNamed(authCookie)) > 0 || subtle.ConstantTimeCompare([]byte(auth[0]), []byte("Bearer "+s.viewerKey)) != 1 {
			return "", 401
		}
		if r.Method == http.MethodPost {
			return "", 403
		}
		return viewer, 200
	}
	entry, code := s.app.authenticateLocked(r, cookie(r, authCookie))
	if code == "SIGN_IN_REQUIRED" || code == "SESSION_LOCKED" {
		return "", 401
	}
	tokens := r.Header.Values(csrfHeader)
	if code != "" || len(tokens) > 1 || len(tokens) == 1 && !validToken(entry, tokens[0]) {
		return "", 403
	}
	return entry.user, 200
}

func (s *shareStore) operation(r *http.Request, create createFile, rename renameFile) (any, int) {
	s.app.sessions.mu.Lock()
	defer s.app.sessions.mu.Unlock()
	actor, status := s.caller(r)
	if status != 200 {
		return nil, status
	}
	id, name := r.PathValue("share"), r.PathValue("name")
	switch r.URL.Path {
	case sharesURL:
		ids := []string{}
		for _, sh := range s.shares {
			if s.allowed(actor, sh, false) {
				ids = append(ids, sh.id)
			}
		}
		listing := shareListing{ids: ids, undo: s.availableUndo(r, actor)}
		if user := s.app.directory.users[actor]; s.lan == nil && user != nil && user.admin {
			listing.sharing = "off"
			if s.links.enabled {
				listing.sharing = "on"
			}
		}
		return listing, 200
	case createURL:
		id, name = create.Share, create.Name
	case renameURL:
		id, name = rename.Share, rename.Name
	}
	sh := s.findDirectory(id, r.URL.Query().Get("folder"))
	if !s.allowed(actor, sh, r.Method == http.MethodPost) {
		return nil, 404
	}
	if name == "" && r.Method != http.MethodPost {
		files := []fileInfo{}
		for _, child := range sh.children {
			if info, err := s.directoryInfo(child); err == nil {
				files = append(files, info)
			}
		}
		for _, doc := range sh.files {
			if doc.writer != 0 {
				continue
			}
			if info, err := s.info(doc); err == nil {
				info.CanRename = info.CanRename && actor != viewer
				files = append(files, info)
			}
		}
		slices.SortFunc(files, func(a, b fileInfo) int { return strings.Compare(a.Name, b.Name) })
		drive := "primary"
		if s.volumeFor(sh) != s.root {
			drive = "transfers"
		}
		return directoryListing{files: files, drive: drive}, 200
	}
	if !validName(name) {
		return nil, 400
	}
	doc := sh.files[name]
	var err error
	if r.URL.Path == createURL {
		doc, err = s.create(sh, name, create.Content)
	} else {
		if doc == nil {
			return nil, 404
		}
		if doc.writer != 0 {
			return nil, 409
		}
		if expected := r.URL.Query().Get("revision"); expected != "" && expected != doc.revision {
			return nil, 409
		}
		if r.URL.Path == renameURL {
			if rename.Revision == "" || doc.revision != rename.Revision {
				return nil, 409
			}
			err = s.rename(sh, doc, rename.NewName)
			if err == nil {
				s.rememberUndo(cookie(r, authCookie), sh, sh, []undoItem{{rename.Name, doc.name, doc.revision}})
			}
		}
	}
	if err != nil {
		switch {
		case errors.Is(err, syscall.ENOENT):
			return nil, 404
		case errors.Is(err, syscall.EEXIST), errors.Is(err, syscall.EBUSY):
			return nil, 409
		case errors.Is(err, syscall.EINVAL):
			return nil, 400
		case errors.Is(err, syscall.EACCES):
			return nil, 403
		case errors.Is(err, syscall.ENOSPC), errors.Is(err, syscall.EDQUOT):
			return nil, 507
		}
		return nil, 503
	}
	info, err := s.info(doc)
	if err != nil {
		return nil, 404
	}
	if strings.HasSuffix(r.Pattern, "/content") {
		data := make([]byte, info.Size)
		n, err := s.read(doc, data, 0)
		if err != nil || n != len(data) {
			return nil, 503
		}
		return data, 200
	}
	info.CanRename = info.CanRename && actor != viewer
	return info, 200
}
