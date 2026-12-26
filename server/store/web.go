package store

import (
	"bufio"
	"io"
	"net/http"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/Florian-Cullmann/runmybox/catalog"
	"github.com/Florian-Cullmann/runmybox/server/containers"
)

// Only the isolated review runtime can read the fixed, script-free page.
// Neither side of the private channel accepts a URL or browser headers.
type webRuntime interface {
	WebResponse(containers.Instance) (string, error)
}

type WebPage struct {
	Name, Policy, FrameOptions string
	HTML                       []byte
}

func (s *Installer) supportsWeb(i Installation) bool {
	_, ok := s.runtime.(webRuntime)
	return ok && s.source.Reviewed() && !i.Revoked && i.Instance.State == "running" &&
		((i.ID == "clock" && i.Instance.UID == 61001) || (i.ID == "reader" && i.Instance.UID == 61002))
}

// StoreStatus already checked the session and selected only instances the
// caller may see. Reconcile live state and revocations on every navigation.
func (s *Installer) webPage(req Request, v *containers.View) Result {
	if req.Command != (containers.StoreCommand{}) {
		return fail("INVALID_REQUEST")
	}
	result := fail("ACCESS_DENIED")
	err := s.cache.WithSnapshot(s.source, func(snap catalog.Snapshot) {
		for _, item := range s.installed(v, snap) {
			if item.Instance.ID != req.WebInstance || !item.Web {
				continue
			}
			raw, err := s.runtime.(webRuntime).WebResponse(item.Instance)
			page := readPage(raw)
			if err != nil || page == nil || !time.Now().Before(req.Auth.Expires) {
				result = fail("ACCESS_UNAVAILABLE")
				return
			}
			page.Name = item.Name
			result = Result{Page: page}
			return
		}
	})
	if err != nil {
		return fail("CATALOG_UNAVAILABLE")
	}
	return result
}

// Match only the review profile. An unknown policy, a second policy, a
// redirect or an encoded response must never turn into an embeddable page.
const pagePolicy = "default-src 'none'; style-src 'unsafe-inline'"

func (p WebPage) Embeddable() bool {
	return p.FrameOptions == "" && p.Policy == pagePolicy
}

func readPage(raw string) *WebPage {
	if len(raw) > 16<<10 {
		return nil
	}
	res, err := http.ReadResponse(bufio.NewReader(strings.NewReader(raw)), nil)
	if err != nil {
		return nil
	}
	defer res.Body.Close()
	h := res.Header
	if res.StatusCode != http.StatusOK || len(h.Values("Content-Type")) != 1 ||
		h.Get("Content-Type") != "text/html; charset=utf-8" || len(h.Values("Content-Encoding")) != 0 ||
		len(h.Values("Content-Security-Policy")) != 1 || len(h.Values("X-Frame-Options")) > 1 {
		return nil
	}
	page := WebPage{Policy: h.Get("Content-Security-Policy"), FrameOptions: h.Get("X-Frame-Options")}
	if page.Policy != pagePolicy && page.Policy != pagePolicy+"; frame-ancestors 'none'" {
		return nil
	}
	if len(h.Values("X-Frame-Options")) != 0 && page.FrameOptions != "DENY" && page.FrameOptions != "SAMEORIGIN" {
		return nil
	}
	page.HTML, err = io.ReadAll(res.Body)
	if err != nil || len(page.HTML) == 0 || !utf8.Valid(page.HTML) {
		return nil
	}
	return &page
}
