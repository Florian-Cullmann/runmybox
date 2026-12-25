package main

import (
	"bytes"
	"encoding/json"
	"io"
	"maps"
	"net/http"
	"path"
	"slices"
	"strings"
	"unicode/utf8"

	"golang.org/x/sys/unix"
)

const searchURL = "/api/v1/files/search"

type fileSearch struct {
	Share, Folder, Query, Format string
}

type fileMatch struct {
	ID       string `json:"id"`
	Revision string `json:"revision"`
}

// Keep terms out of URLs. Only signed-in desktop sessions can POST here.
func (s *shareStore) searchFiles(w http.ResponseWriter, r *http.Request) {
	var input fileSearch
	if !decodeInput(w, r, &input) {
		fileProblem(w, 400)
		return
	}
	input.Query = strings.TrimSpace(input.Query)
	if input.Query == "" || utf8.RuneCountInString(input.Query) > 256 || strings.ContainsRune(input.Query, 0) ||
		(input.Format != "" && input.Format != "txt" && input.Format != "csv") {
		fileProblem(w, 400)
		return
	}
	matches, status := s.searchFolder(r, input)
	if status != 200 {
		fileProblem(w, status)
		return
	}
	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(matches)
}

// Use the listing's grant, file identity and writer checks. A search can
// examine up to 128 MiB. Release the shared lock between reads so a large
// folder cannot hold up a lock, logout, policy change or SMB operation.
func (s *shareStore) searchFolder(r *http.Request, input fileSearch) ([]fileMatch, int) {
	term := []byte(strings.ToLower(input.Query))
	mu := &s.app.sessions.mu
	mu.Lock()
	defer mu.Unlock()
	actor, status := s.caller(r)
	if status != 200 {
		return nil, status
	}
	sh := s.findDirectory(input.Share, input.Folder)
	if !s.allowed(actor, sh, false) {
		return nil, 404
	}
	revision := sh.revision
	matches := []fileMatch{}
	var buf []byte
	for _, name := range slices.Sorted(maps.Keys(sh.files)) {
		if r.Context().Err() != nil {
			return nil, 503
		}
		ext := strings.ToLower(path.Ext(name))
		if ext != ".txt" && ext != ".csv" || input.Format != "" && ext != "."+input.Format {
			continue
		}
		doc := sh.files[name]
		if doc.writer != 0 {
			continue
		}
		f, st, err := s.open(doc, unix.O_RDONLY)
		if err != nil {
			continue
		}
		if int64(cap(buf)) < st.Size {
			buf = make([]byte, st.Size)
		}
		buf = buf[:st.Size]
		_, err = io.ReadFull(f, buf)
		f.Close()
		if err != nil {
			return nil, 503
		}

		mu.Unlock()
		found := utf8.Valid(buf) && !bytes.ContainsRune(buf, 0) && bytes.Contains(bytes.ToLower(buf), term)
		mu.Lock()
		if _, status := s.caller(r); status != 200 {
			return nil, status
		}
		if !s.allowed(actor, sh, false) {
			return nil, 404
		}
		if sh.revision != revision {
			return nil, 409
		}
		if found {
			matches = append(matches, fileMatch{doc.id, doc.revision})
		}
	}
	return matches, 200
}
