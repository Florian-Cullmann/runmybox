package main

import (
	"errors"
	"fmt"
	"io"
	"slices"
	"strings"
	"time"

	"github.com/Florian-Cullmann/runmybox/catalog"
)

const staleWarning = "Stale catalog. New releases and revocations may be unknown."

// Optional read-only inventory. Match both source and package, never display name.
type installation struct {
	Instance        string           `json:"instance"`
	Source          string           `json:"source"`
	ID              string           `json:"id"`
	UpstreamVersion string           `json:"upstreamVersion"`
	Revision        uint64           `json:"revision"`
	Service         catalog.Service  `json:"service"`
	Identity        string           `json:"identity"`
	Access          []catalog.Access `json:"access"`
}

func printStatus(out io.Writer, src catalog.Source, s catalog.Snapshot) {
	trust := src.Publisher + " · community, confirm each version and revision"
	if src.Reviewed() {
		trust = "RunMyBox reviewed"
	}
	fmt.Fprintf(out, "%s · %s\n", src.ID, trust)
	if src.DisableScheduled {
		fmt.Fprintln(out, "  Scheduled checks disabled")
	}
	if s.Version == 0 {
		fmt.Fprintln(out, "  Unavailable. No verified catalog.")
	} else {
		fmt.Fprintf(out, "  Catalog %d · verified %s · expires %s\n", s.Version,
			s.LastSuccess.Format(time.RFC3339), s.Expires.Format(time.RFC3339))
	}
	if s.Stale {
		fmt.Fprintln(out, "  "+staleWarning)
	}
	if s.Failure != "" {
		fmt.Fprintf(out, "  Last check %s: %s\n", s.LastAttempt.Format(time.RFC3339), s.Failure)
	}
}

func browse(out io.Writer, images string, s catalog.Snapshot, installed []installation, command string, args []string) error {
	details := command == "show"
	query := ""
	if len(args) > 0 {
		query = args[len(args)-1]
	}
	for _, i := range installed {
		if i.Source == s.Source && (!details || i.ID == query) {
			if reason := s.Revoked(i.ID, i.Revision); reason != "" {
				fmt.Fprintf(out, "  REVOKED installation %s (%s r%d): %s\n", i.Instance, i.ID, i.Revision, reason)
			}
		}
	}
	for _, e := range s.Search(query) {
		if details && e.ID != query {
			continue
		}
		fmt.Fprintf(out, "  %s · %s · %s r%d\n", e.ID, e.Name, e.UpstreamVersion, e.Revision)
		if reason := s.Revoked(e.ID, e.Revision); reason != "" {
			fmt.Fprintln(out, "    REVOKED:", reason)
		}
		if details {
			fmt.Fprintf(out, "    Package sha256:%s · app identity %s\n", e.SHA256, e.Identity)
			for _, a := range e.Access {
				fmt.Fprintf(out, "    Requests %s %s at %s (%s)\n", a.Mode, a.Folder, a.Destination, a.Purpose)
			}
		}
		if e.IndexDigest != "" {
			fmt.Fprintf(out, "    Image index %s · %s\n", e.IndexDigest, catalog.ManifestStatus(images, e.IndexDigest))
		}
		for _, b := range e.Builds {
			app := b.Compose.Services.App
			_, pin, _ := strings.Cut(app.Image, "@")
			fmt.Fprintf(out, "    %s · %s\n", app.Platform, catalog.ManifestStatus(images, pin))
			if details {
				fmt.Fprintf(out, "    %s · tested %s\n", app.Image, b.TestedAt.Format(time.RFC3339))
				if b.UpgradeFrom > 0 {
					fmt.Fprintf(out, "    Upgrade tested from r%d\n", b.UpgradeFrom)
				}
				fmt.Fprintf(out, "    Changes: %s · compatibility: %s · recovery: %s\n", b.Changes, b.Compatibility, b.Recovery)
			}
		}
		if details {
			for _, i := range installed {
				if i.Source == s.Source && i.ID == e.ID {
					compare(out, i, e)
				}
			}
			return nil
		}
	}
	if details {
		return errors.New("package unavailable")
	}
	return nil
}

func compare(out io.Writer, i installation, e catalog.Entry) {
	fmt.Fprintf(out, "    %s · installed → requested (no changes applied)\n", i.Instance)
	fmt.Fprintf(out, "    Version: %s r%d → %s r%d\n", i.UpstreamVersion, i.Revision, e.UpstreamVersion, e.Revision)
	image := "no tested build for " + i.Service.Platform
	for _, b := range e.Builds {
		if b.Compose.Services.App.Platform == i.Service.Platform {
			image = b.Compose.Services.App.Image
		}
	}
	fmt.Fprintf(out, "    Image: %s → %s\n", i.Service.Image, image)
	if i.Identity != e.Identity {
		fmt.Fprintf(out, "    Identity: %s → %s (approval required)\n", i.Identity, e.Identity)
	}
	for _, a := range i.Access {
		if !slices.Contains(e.Access, a) {
			fmt.Fprintf(out, "    - %s %s at %s\n", a.Mode, a.Folder, a.Destination)
		}
	}
	for _, a := range e.Access {
		if !slices.Contains(i.Access, a) {
			fmt.Fprintf(out, "    + %s %s at %s (approval required)\n", a.Mode, a.Folder, a.Destination)
		}
	}
}
