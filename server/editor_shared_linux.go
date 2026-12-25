package main

import (
	"crypto/rand"
	"net/http"
	"strings"
)

const sharedURL = "/api/v1/editor/shared"

// A document has at most one unsaved shared version. It is independent of
// the account-specific checkpoints, including those of the user who saves.
type sharedDraft struct {
	revision, fileRevision, text string
}

type sharedState struct {
	Name          string  `json:"name"`
	Revision      string  `json:"revision"`
	FileRevision  string  `json:"fileRevision"`
	Text          string  `json:"text"`
	Unsaved       bool    `json:"unsaved"`
	SavedConflict *string `json:"savedConflict,omitempty"`
}

type sharedUpdate struct {
	Action       string  `json:"action"`
	Revision     string  `json:"revision"`
	FileRevision string  `json:"fileRevision"`
	Text         *string `json:"text,omitempty"`
}

func canCollaborate(d *document) bool {
	root := d.parent
	for root.parent != nil {
		root = root.parent
	}
	return root.group != ""
}

func (s *shareStore) sharedEditor(w http.ResponseWriter, r *http.Request) {
	var update sharedUpdate
	if r.Method == http.MethodPost && !decodeLimited(w, r, &update, 6*maxEditorBytes+4096) {
		problem(w, 400, "INVALID_REQUEST")
		return
	}
	result, status := s.editShared(r, update)
	if state, ok := result.(sharedState); ok {
		tag := `"` + state.Revision + "." + state.FileRevision + `"`
		w.Header().Set("ETag", tag)
		if r.Method == http.MethodGet && r.Header.Get("If-None-Match") == tag {
			w.WriteHeader(http.StatusNotModified)
			return
		}
	}
	writeEditorResult(w, result, status)
}

func (s *shareStore) editShared(r *http.Request, u sharedUpdate) (any, int) {
	s.app.sessions.mu.Lock()
	defer s.app.sessions.mu.Unlock()
	actor, status := s.caller(r)
	if status != 200 {
		return nil, status
	}
	if actor == viewer {
		return nil, 403
	}
	d, saved, crlf, status := s.editorDocument(actor, r.PathValue("id"))
	if status != 200 {
		return nil, status
	}
	if !canCollaborate(d) {
		return nil, 404
	}
	state := sharedState{Name: d.name, Text: saved, Revision: d.revision, FileRevision: d.revision}
	if draft, ok := s.shared[d.id]; ok {
		state.Text, state.Revision, state.Unsaved = draft.text, draft.revision, true
		if draft.fileRevision != d.revision {
			state.SavedConflict = &saved
		}
	}
	if r.Method != http.MethodPost {
		return state, 200
	}

	// Compare both displayed versions, even for an explicit resolution.
	// A second edit or file replacement during review requires another look.
	if u.Revision != state.Revision || u.FileRevision != d.revision ||
		state.SavedConflict != nil && u.Action != "resolve" {
		return state, 409
	}
	switch u.Action {
	case "edit", "resolve":
		if u.Text == nil || strings.ContainsAny(*u.Text, "\x00\r") || len(encodedText(*u.Text, crlf)) > maxEditorBytes {
			return nil, 422
		}
		if !state.Unsaved && len(s.shared) >= maxDrafts {
			return nil, 507
		}
		state.Text, state.Revision, state.Unsaved, state.SavedConflict = *u.Text, rand.Text(), true, nil
		s.shared[d.id] = sharedDraft{state.Revision, d.revision, state.Text}
	case "save":
		if !state.Unsaved || u.Text != nil {
			return nil, 400
		}
		if err := s.saveText(d, encodedText(state.Text, crlf)); err != nil {
			return nil, 503
		}
		delete(s.shared, d.id)
		state.Revision, state.FileRevision, state.Unsaved = d.revision, d.revision, false
	default:
		return nil, 400
	}
	return state, 200
}
