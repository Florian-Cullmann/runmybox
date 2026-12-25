package main

import (
	"crypto/rand"
	"encoding/json"
	"net/http"
	"syscall"
	"time"

	"golang.org/x/sys/unix"
)

const (
	archiveURL = "/api/v1/files/archive"
	undoURL    = "/api/v1/files/undo"
	deleteURL  = "/api/v1/files/delete"
)

// Like a permission review, these references belong to one active session.
// A newer action must never change the meaning of an old window's button.
type fileActions struct {
	undo     *undoAction
	deletion *deleteReview
	link     *linkReview
}

func (s *shareStore) actionRoutes(mux *http.ServeMux) {
	for _, path := range []string{archiveURL, undoURL, deleteURL + "/review", deleteURL + "/confirm", deleteURL + "/cancel"} {
		mux.HandleFunc("POST "+path, s.fileAction)
	}
}

func (s *shareStore) fileAction(w http.ResponseWriter, r *http.Request) {
	var input any
	limit := int64(4096)
	switch r.URL.Path {
	case archiveURL:
		input = &archiveRequest{}
		limit = 32 << 10
	case deleteURL + "/review":
		input = &deleteTarget{}
	default:
		input = &decision{}
	}
	if !decodeLimited(w, r, input, limit) {
		fileProblem(w, 400)
		return
	}
	result, status := s.applyAction(r, input)
	if status != 200 {
		fileProblem(w, status)
	} else if result == nil {
		w.WriteHeader(204)
	} else {
		w.Header().Set("Content-Type", "application/json")
		json.NewEncoder(w).Encode(result)
	}
}

func (s *shareStore) applyAction(r *http.Request, input any) (any, int) {
	sessions := s.app.sessions
	sessions.mu.Lock()
	defer sessions.mu.Unlock()
	actor, status := s.caller(r)
	if status != 200 {
		return nil, status
	}
	handle := cookie(r, authCookie)
	entry := sessions.active[handle]
	var err error
	switch op := input.(type) {
	case *archiveRequest:
		err = s.archive(r.Context(), actor, *op)
	case *deleteTarget:
		review, err := s.reviewDelete(actor, *op)
		if err != nil {
			return nil, mutationStatus(err)
		}
		entry.files.deletion = review
		sessions.active[handle] = entry
		return review, 200
	case *decision:
		if r.URL.Path == undoURL {
			action := entry.files.undo
			if action == nil || action.token != op.Token {
				return nil, 409
			}
			entry.files.undo = nil
			sessions.active[handle] = entry
			err = s.reverse(r.Context(), actor, action, true)
		} else {
			review := entry.files.deletion
			if review == nil || review.Token != op.Token {
				return nil, 409
			}
			entry.files.deletion = nil
			sessions.active[handle] = entry
			if r.URL.Path == deleteURL+"/confirm" {
				err = s.deleteFile(actor, review)
			}
		}
	}
	if err != nil {
		return nil, mutationStatus(err)
	}
	return nil, 200
}

type deleteTarget struct {
	Share, Folder, ID, Name, Revision string
}

type deleteReview struct {
	Token   string `json:"token"`
	Path    string `json:"path"`
	Shared  bool   `json:"shared"`
	target  deleteTarget
	policy  int
	expires time.Time
}

func (s *shareStore) hasDraft(doc *document) bool {
	if _, ok := s.shared[doc.id]; ok {
		return true
	}
	for key := range s.drafts {
		if key.document == doc.id {
			return true
		}
	}
	return false
}

func (s *shareStore) deletable(actor string, target deleteTarget) (*document, error) {
	sh := s.findDirectory(target.Share, target.Folder)
	if !s.allowed(actor, sh, true) {
		return nil, syscall.ENOENT
	}
	doc := sh.files[target.Name]
	if doc == nil || doc.id != target.ID {
		return nil, syscall.ENOENT
	}
	if doc.protected {
		return nil, syscall.EACCES
	}
	if doc.revision != target.Revision || doc.writer != 0 || s.hasDraft(doc) {
		return nil, syscall.EBUSY
	}
	if _, err := s.info(doc); err != nil {
		return nil, syscall.ENOENT
	}
	return doc, nil
}

func (s *shareStore) reviewDelete(actor string, target deleteTarget) (*deleteReview, error) {
	doc, err := s.deletable(actor, target)
	if err != nil {
		return nil, err
	}
	path := doc.name
	root := doc.parent
	for root.parent != nil {
		path = root.name + " / " + path
		root = root.parent
	}
	return &deleteReview{Token: rand.Text(), Path: root.id + " / " + path, Shared: root.group != "",
		target: target, policy: s.app.directory.revision, expires: s.app.sessions.now().Add(2 * time.Minute)}, nil
}

func (s *shareStore) deleteFile(actor string, review *deleteReview) error {
	if !s.app.sessions.now().Before(review.expires) || s.app.directory.revision != review.policy {
		return syscall.EBUSY
	}
	doc, err := s.deletable(actor, review.target)
	if err != nil {
		return err
	}
	parent, err := s.openDirectory(doc.parent)
	if err != nil {
		return err
	}
	defer parent.Close()
	if err := unix.Unlinkat(int(parent.Fd()), doc.name, 0); err != nil {
		return err
	}
	delete(s.documents, doc.id)
	delete(doc.parent.files, doc.name)
	doc.parent.changed()
	return nil
}
