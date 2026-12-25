package main

import (
	"crypto/hmac"
	"crypto/sha256"
	"io"
	"net/http"
	"slices"
	"time"

	"golang.org/x/sys/unix"
)

const guestURL = "/api/v1/guest"

type guestRequest struct {
	Secret, Password string
	Name             string
	Content          []byte
}

func (s *shareStore) guest(w http.ResponseWriter, r *http.Request) {
	// No ambient authority. The outer handler also requires HTTPS, the
	// configured Origin and a single custom header. Never issue cookies here.
	if r.Header.Get(csrfHeader) != "guest" || len(r.Header.Values("Cookie")) != 0 ||
		len(r.Header.Values("Authorization")) != 0 || r.URL.RawQuery != "" {
		fileProblem(w, 403)
		return
	}
	upload := r.URL.Path == guestURL+"/upload"
	limit := int64(4096)
	if upload {
		limit += 4 * ((maxFile + 2) / 3)
	}
	var input guestRequest
	if !decodeLimited(w, r, &input, limit) || len(input.Secret) > 128 || len(input.Password) > 512 ||
		(upload && (!validName(input.Name) || input.Content == nil || len(input.Content) > maxFile)) ||
		(!upload && (input.Name != "" || input.Content != nil)) {
		fileProblem(w, 400)
		return
	}
	name, data, ok := s.useLink(input, upload)
	if !ok {
		// One failure for bad credentials, unavailable targets and collisions.
		// Never disclose other files, destination paths or link status.
		fileProblem(w, 403)
		return
	}
	if upload {
		w.WriteHeader(204)
		return
	}
	w.Header().Set("Content-Type", "application/octet-stream")
	w.Header().Set("Content-Disposition", `attachment; filename="`+name+`"`)
	w.Header().Set("Content-Security-Policy", "sandbox; default-src 'none'")
	w.Write(data)
}

// Reserve verification work per link, independently of local account attempts.
// Do not stall the desktop or prevent revocation during password verification.
func (s *shareStore) beginGuest(digest [sha256.Size]byte, upload bool) (*guestLink, time.Time) {
	sessions := s.app.sessions
	sessions.mu.Lock()
	defer sessions.mu.Unlock()
	now := sessions.now()
	for _, link := range s.links.active {
		if link.digest != digest || upload != (link.target.Mode == "upload") || !s.links.enabled || !now.Before(link.summary.ExpiresAt) {
			continue
		}
		if !now.Before(link.retryAt) {
			link.retryAt = now.Add(time.Minute)
			link.attempts = 0
		}
		if link.attempts >= 5 {
			return nil, time.Time{}
		}
		link.attempts++
		return link, link.retryAt
	}
	return nil, time.Time{}
}

func (s *shareStore) useLink(input guestRequest, upload bool) (string, []byte, bool) {
	link, retryAt := s.beginGuest(sha256.Sum256([]byte(input.Secret)), upload)
	if link == nil || !hmac.Equal(derivePassword(link.salt, input.Password), link.verifier) {
		return "", nil, false
	}
	sessions := s.app.sessions
	sessions.mu.Lock()
	defer sessions.mu.Unlock()
	if !slices.Contains(s.links.active, link) {
		return "", nil, false
	}
	folder, doc := s.resolveLink(link)
	if folder == nil {
		return "", nil, false
	}
	if link.retryAt == retryAt {
		link.attempts--
	}
	if upload {
		return "", nil, s.guestUpload(folder, link, input)
	}
	data, err := s.linkBytes(doc)
	return doc.name, data, err == nil && sha256.Sum256(data) == link.content && sessions.now().Before(link.summary.ExpiresAt)
}

// Pin the actual saved bytes as well as the registered revision. Even an
// in-place change outside the registry must not publish different content.
func (s *shareStore) linkBytes(doc *document) ([]byte, error) {
	file, stat, err := s.open(doc, unix.O_RDONLY)
	if err != nil {
		return nil, err
	}
	defer file.Close()
	data := make([]byte, stat.Size)
	_, err = io.ReadFull(file, data)
	return data, err
}

func (s *shareStore) guestUpload(folder *share, link *guestLink, input guestRequest) bool {
	scratch, err := openTransferScratch(s.volumeFor(folder))
	if err != nil {
		return false
	}
	defer scratch.close()
	inode, err := stageFile(int(scratch.dir.Fd()), "file", func(w io.Writer) error {
		_, err := w.Write(input.Content)
		return err
	})
	return err == nil && s.app.sessions.now().Before(link.summary.ExpiresAt) &&
		s.publishNewFile(folder, scratch, "file", input.Name, inode) == nil
}
