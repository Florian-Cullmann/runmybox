package main

import (
	"crypto/rand"
	"encoding/json"
	"io"
	"net/http"
	"os"
	"regexp"
	"slices"
	"strings"
	"unicode/utf16"
	"unicode/utf8"

	"golang.org/x/sys/unix"
)

const (
	editorURL      = "/api/v1/editor/documents"
	maxEditorBytes = 64 << 10
	maxVersions    = 8
	maxDrafts      = 256
)

// Drafts belong to an account and a registered document, independently of
// its name, its saved bytes, the layout and any particular login.
type editorKey struct{ actor, document string }

type editorDraft struct {
	Revision     string `json:"revision"`
	FileRevision string `json:"fileRevision"`
	Text         string `json:"text"`
	Cursor       int    `json:"cursor"`
}

type editorState struct {
	CanCollaborate bool          `json:"canCollaborate"`
	Name           string        `json:"name"`
	FileRevision   string        `json:"fileRevision"`
	Saved          string        `json:"saved"`
	Drafts         []editorDraft `json:"drafts"`
}

type editorUpdate struct {
	Action       string       `json:"action"`
	Previous     string       `json:"previous"`
	Draft        *editorDraft `json:"draft"`
	FileRevision string       `json:"fileRevision"`
	Versions     []string     `json:"versions"`
}

type editorFile struct {
	ID   string `json:"id"`
	Path string `json:"path"`
}

var editorRevision = regexp.MustCompile(`^[0-9a-f]{8}(-[0-9a-f]{4}){3}-[0-9a-f]{12}$`)

func (s *shareStore) editorRoutes(mux *http.ServeMux) {
	mux.HandleFunc("GET "+sharedURL+"/{id}", s.sharedEditor)
	mux.HandleFunc("POST "+sharedURL+"/{id}", s.sharedEditor)
	mux.HandleFunc("GET "+editorURL, s.editor)
	mux.HandleFunc("GET "+editorURL+"/{id}", s.editor)
	mux.HandleFunc("POST "+editorURL+"/{id}", s.editor)
}

func (s *shareStore) editor(w http.ResponseWriter, r *http.Request) {
	var update editorUpdate
	if r.Method == http.MethodPost && !decodeLimited(w, r, &update, 6*maxEditorBytes+4096) {
		problem(w, 400, "INVALID_REQUEST")
		return
	}
	result, status := s.edit(r, update)
	writeEditorResult(w, result, status)
}

func writeEditorResult(w http.ResponseWriter, result any, status int) {
	if result == nil {
		problem(w, status, map[int]string{400: "INVALID_REQUEST", 401: "SIGN_IN_REQUIRED", 403: "ACCESS_DENIED",
			404: "NOT_FOUND", 422: "UNSUPPORTED_TEXT", 507: "DRAFT_LIMIT", 503: "ACCESS_UNAVAILABLE"}[status])
		return
	}
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	json.NewEncoder(w).Encode(result)
}

func editableName(name string) bool { return strings.HasSuffix(strings.ToLower(name), ".txt") }

func (s *shareStore) editorFiles(actor string) []editorFile {
	files := []editorFile{}
	for _, sh := range s.dirs {
		if !s.allowed(actor, sh, true) {
			continue
		}
		for _, d := range sh.files {
			if d.writer != 0 || !editableName(d.name) {
				continue
			}
			info, err := s.info(d)
			if err != nil || info.Size > maxEditorBytes {
				continue
			}
			name := d.name
			for dir := sh; dir != nil; dir = dir.parent {
				component := dir.name
				if dir.parent == nil {
					component = dir.id
				}
				name = component + " / " + name
			}
			files = append(files, editorFile{ID: d.id, Path: name})
		}
	}
	slices.SortFunc(files, func(a, b editorFile) int { return strings.Compare(a.Path, b.Path) })
	return files
}

// Both editor modes call this under sessions.mu on every read and write.
func (s *shareStore) editorDocument(actor, id string) (*document, string, bool, int) {
	d := s.documents[id]
	if d == nil || !s.allowed(actor, d.parent, true) {
		return nil, "", false, 404
	}
	if d.writer != 0 {
		return nil, "", false, 503
	}
	f, stat, err := s.open(d, unix.O_RDONLY)
	if err != nil {
		return nil, "", false, 404
	}
	defer f.Close()
	if stat.Size > maxEditorBytes || !editableName(d.name) {
		return nil, "", false, 422
	}
	data, err := io.ReadAll(io.LimitReader(f, maxEditorBytes+1))
	if err != nil {
		return nil, "", false, 503
	}
	text := string(data)
	normalized := strings.ReplaceAll(text, "\r\n", "\n")
	crlf := text != normalized
	if len(data) > maxEditorBytes || !utf8.Valid(data) || strings.ContainsAny(normalized, "\x00\r") ||
		crlf && strings.Count(text, "\r\n") != strings.Count(normalized, "\n") {
		return nil, "", false, 422
	}
	return d, normalized, crlf, 200
}

func encodedText(text string, crlf bool) string {
	if crlf {
		return strings.ReplaceAll(text, "\n", "\r\n")
	}
	return text
}

func (s *shareStore) edit(r *http.Request, u editorUpdate) (any, int) {
	s.app.sessions.mu.Lock()
	defer s.app.sessions.mu.Unlock()
	actor, status := s.caller(r)
	if status != 200 {
		return nil, status
	}
	if actor == viewer {
		return nil, 403
	}
	id := r.PathValue("id")
	if id == "" {
		return s.editorFiles(actor), 200
	}
	d, normalized, crlf, status := s.editorDocument(actor, id)
	if status != 200 {
		return nil, status
	}
	key := editorKey{actor, d.id}
	state := editorState{CanCollaborate: canCollaborate(d), Name: d.name, FileRevision: d.revision, Saved: normalized,
		Drafts: append([]editorDraft{}, s.drafts[key]...)}
	if r.Method == http.MethodGet {
		return state, 200
	}
	if u.Action == "checkpoint" {
		return s.checkpoint(key, state, u)
	}
	if u.Action != "save" && u.Action != "discard" && u.Action != "choose" {
		return nil, 400
	}
	if u.FileRevision != d.revision || len(u.Versions) != len(state.Drafts) {
		return state, 409
	}
	for i, version := range u.Versions {
		if state.Drafts[i].Revision != version {
			return state, 409
		}
	}
	if len(state.Drafts) == 0 {
		return state, 409
	}
	switch u.Action {
	case "save":
		draft := state.Drafts[0]
		if len(state.Drafts) != 1 || draft.FileRevision != d.revision {
			return state, 409
		}
		contents := encodedText(draft.Text, crlf)
		if len(contents) > maxEditorBytes {
			return nil, 422
		}
		if err := s.saveText(d, contents); err != nil {
			return nil, 503
		}
		state.FileRevision, state.Saved = d.revision, draft.Text
	case "choose":
		i := indexDraft(state.Drafts, u.Previous)
		if i < 0 {
			return nil, 400
		}
		draft := state.Drafts[i]
		// Resolution is a new revision. A stale editor's checkpoint must
		// become a separate version even when it started from this choice.
		draft.Revision, draft.FileRevision = rand.Text(), d.revision
		state.Drafts = []editorDraft{draft}
		s.drafts[key] = state.Drafts
		return state, 200
	}
	delete(s.drafts, key)
	state.Drafts = []editorDraft{}
	return state, 200
}

func indexDraft(drafts []editorDraft, revision string) int {
	return slices.IndexFunc(drafts, func(d editorDraft) bool { return d.Revision == revision })
}

func (s *shareStore) checkpoint(key editorKey, state editorState, u editorUpdate) (any, int) {
	d := u.Draft
	if d == nil || !editorRevision.MatchString(d.Revision) || d.FileRevision == "" || len(d.FileRevision) > 64 ||
		len(d.Text) > maxEditorBytes || strings.ContainsAny(d.Text, "\x00\r") || d.Cursor < 0 {
		return nil, 400
	}
	length := 0
	for _, char := range d.Text {
		length += utf16.RuneLen(char)
	}
	if d.Cursor > length {
		return nil, 400
	}
	if i := indexDraft(state.Drafts, d.Revision); i >= 0 {
		if state.Drafts[i] != *d {
			return nil, 400
		}
		return state, 200
	}
	if i := indexDraft(state.Drafts, u.Previous); i >= 0 {
		d.FileRevision = state.Drafts[i].FileRevision
		state.Drafts[i] = *d
	} else {
		count := 0
		for _, drafts := range s.drafts {
			count += len(drafts)
		}
		if len(state.Drafts) == maxVersions || count == maxDrafts {
			return nil, 507
		}
		state.Drafts = append(state.Drafts, *d)
	}
	s.drafts[key] = state.Drafts
	return state, 200
}

// Replace the inode only once all bytes have been written. The share view
// and the editor continue to refer to the same registered document.
func (s *shareStore) saveText(d *document, text string) error {
	parent, err := s.openDirectory(d.parent)
	if err != nil {
		return err
	}
	defer parent.Close()
	dir := int(parent.Fd())
	name := ".editor-" + rand.Text()
	fd, err := unix.Openat(dir, name, unix.O_WRONLY|unix.O_CREAT|unix.O_EXCL|unix.O_CLOEXEC, 0600)
	if err != nil {
		return err
	}
	defer unix.Unlinkat(dir, name, 0)
	f := os.NewFile(uintptr(fd), "editor temporary file")
	var stat unix.Stat_t
	_, err = f.WriteString(text)
	if err == nil {
		err = f.Sync()
	}
	if err == nil {
		err = unix.Fstat(fd, &stat)
	}
	closeErr := f.Close()
	if err != nil {
		return err
	}
	if closeErr != nil {
		return closeErr
	}
	if err := unix.Renameat(dir, name, dir, d.name); err != nil {
		return err
	}
	d.inode, d.revision = stat.Ino, rand.Text()
	d.parent.changed()
	return nil
}
