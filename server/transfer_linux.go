package main

import (
	"context"
	"crypto/rand"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"os"
	"path"
	"strconv"
	"strings"
	"syscall"

	"golang.org/x/sys/unix"
)

const transferURL = "/api/v1/files/transfer"

type fileLocation struct{ Share, Folder string }

type transferItem struct {
	Name, Revision string
	KeepBoth       bool
}

type fileTransfer struct {
	Mode                string
	Source, Destination fileLocation
	Items               []transferItem
}

type plannedTransfer struct {
	source  *document
	target  string
	staging string
	inode   uint64
}

func (s *shareStore) transferFiles(w http.ResponseWriter, r *http.Request) {
	var input fileTransfer
	if !decodeLimited(w, r, &input, 32<<10) ||
		(input.Mode != "copy" && input.Mode != "move") || len(input.Items) == 0 || len(input.Items) > maxEntries {
		fileProblem(w, 400)
		return
	}
	s.app.sessions.mu.Lock()
	actor, status := s.caller(r)
	var conflicts []string
	var err error
	if status == 200 {
		conflicts, err = s.transfer(r.Context(), actor, input)
	}
	s.app.sessions.mu.Unlock()
	if status != 200 {
		fileProblem(w, status)
		return
	}
	if err != nil {
		switch {
		case errors.Is(err, syscall.EINVAL):
			status = 400
		case errors.Is(err, syscall.EACCES):
			status = 403
		case errors.Is(err, syscall.ENOENT):
			status = 404
		case errors.Is(err, syscall.EBUSY), errors.Is(err, syscall.EEXIST):
			status = 409
		case errors.Is(err, syscall.ENOSPC), errors.Is(err, syscall.EDQUOT):
			status = 507
		default:
			status = 503
		}
		fileProblem(w, status)
		return
	}
	if len(conflicts) != 0 {
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(409)
		json.NewEncoder(w).Encode(map[string][]string{"conflicts": conflicts})
		return
	}
	w.WriteHeader(204)
}

// The session lock covers plan validation, disk changes and index publication
// for both SMB and HTTPS callers. The registered tree stays on one mount.
func (s *shareStore) transfer(ctx context.Context, actor string, input fileTransfer) ([]string, error) {
	move := input.Mode == "move"
	source := s.findDirectory(input.Source.Share, input.Source.Folder)
	target := s.findDirectory(input.Destination.Share, input.Destination.Folder)
	if !s.allowed(actor, source, move) || !s.allowed(actor, target, true) {
		return nil, syscall.ENOENT
	}
	if move && source == target {
		return nil, syscall.EINVAL
	}
	plans := make([]plannedTransfer, len(input.Items))
	seen := make(map[string]bool, len(plans))
	for i, item := range input.Items {
		if !validName(item.Name) || item.Revision == "" || seen[item.Name] {
			return nil, syscall.EINVAL
		}
		seen[item.Name] = true
		doc := source.files[item.Name]
		if doc == nil || doc.writer != 0 || doc.revision != item.Revision {
			return nil, syscall.EBUSY
		}
		if move && doc.protected {
			return nil, syscall.EACCES
		}
		if _, err := s.info(doc); err != nil {
			return nil, err
		}
		plans[i].source = doc
	}
	from, err := s.openDirectory(source)
	if err != nil {
		return nil, err
	}
	defer from.Close()
	to, err := s.openDirectory(target)
	if err != nil {
		return nil, err
	}
	defer to.Close()

	// Account for both registered names and unexpected disk entries. Only the
	// proposed source names are returned to the caller.
	entries, err := to.Readdirnames(-1)
	if err != nil {
		return nil, err
	}
	occupied := make(map[string]bool, len(entries)+len(plans))
	for _, name := range entries {
		occupied[strings.ToLower(name)] = true
	}
	for name := range target.files {
		occupied[strings.ToLower(name)] = true
	}
	var conflicts []string
	for i, item := range input.Items {
		key := strings.ToLower(item.Name)
		if occupied[key] {
			if !item.KeepBoth {
				conflicts = append(conflicts, item.Name)
			}
			continue
		}
		occupied[key] = true
		plans[i].target = item.Name
	}
	if len(conflicts) > 0 {
		return conflicts, nil
	}
	if len(target.files)+len(plans) > maxEntries {
		return nil, syscall.ENOSPC
	}
	for i := range plans {
		if plans[i].target == "" {
			name := unusedFileName(plans[i].source.name, occupied)
			occupied[strings.ToLower(name)] = true
			plans[i].target = name
		}
	}
	return nil, s.commitTransfer(ctx, from, to, target, plans, move)
}

func unusedFileName(name string, occupied map[string]bool) string {
	ext := path.Ext(name)
	for n := 2; ; n++ {
		suffix := " - " + strconv.Itoa(n)
		// Keep the same extension when it and a base character fit. Trim the
		// base for a long name so it remains within the component limit.
		if len(ext)+len(suffix) >= 120 {
			ext = ""
		}
		base := strings.TrimSuffix(name, ext)
		base = base[:min(len(base), 120-len(ext)-len(suffix))]
		candidate := base + suffix + ext
		if !occupied[strings.ToLower(candidate)] {
			return candidate
		}
	}
}

func (s *shareStore) stageCopy(doc *document, dir int, stage string) (uint64, error) {
	source, stat, err := s.open(doc, unix.O_RDONLY)
	if err != nil {
		return 0, err
	}
	defer source.Close()
	fd, err := unix.Openat(dir, stage, unix.O_WRONLY|unix.O_CREAT|unix.O_EXCL|unix.O_CLOEXEC, 0600)
	if err != nil {
		return 0, err
	}
	file := os.NewFile(uintptr(fd), "staged transfer")
	var copied unix.Stat_t
	_, err = io.CopyN(file, source, stat.Size)
	if err == nil {
		err = file.Sync()
	}
	if err == nil {
		err = unix.Fstat(fd, &copied)
	}
	if err = errors.Join(err, file.Close()); err != nil {
		unix.Unlinkat(dir, stage, 0)
		return 0, err
	}
	return copied.Ino, nil
}

func (s *shareStore) commitTransfer(ctx context.Context, from, to *os.File, target *share, plans []plannedTransfer, move bool) error {
	srcFD, dstFD := int(from.Fd()), int(to.Fd())
	if !move {
		// Finish all writes before any copy can appear in either client.
		defer func() {
			for _, plan := range plans {
				if plan.staging != "" {
					unix.Unlinkat(dstFD, plan.staging, 0)
				}
			}
		}()
		for i := range plans {
			if err := ctx.Err(); err != nil {
				return err
			}
			stage := ".runmybox-transfer-" + rand.Text()
			inode, err := s.stageCopy(plans[i].source, dstFD, stage)
			if err != nil {
				return err
			}
			plans[i].staging, plans[i].inode = stage, inode
		}
	}
	for i, plan := range plans {
		fd, name := srcFD, plan.source.name
		if !move {
			fd, name = dstFD, plan.staging
		}
		err := ctx.Err()
		if err == nil {
			err = unix.Renameat2(fd, name, dstFD, plan.target, unix.RENAME_NOREPLACE)
		}
		if err != nil {
			for j := i - 1; j >= 0; j-- {
				previous := plans[j]
				var rollback error
				if move {
					rollback = unix.Renameat2(dstFD, previous.target, srcFD, previous.source.name, unix.RENAME_NOREPLACE)
				} else {
					rollback = unix.Unlinkat(dstFD, previous.target, 0)
				}
				if rollback != nil {
					// Keep both clients consistent with a change the disk could not undo.
					s.recordTransfer(target, previous, move)
					err = syscall.EIO
				}
			}
			return err
		}
	}
	for _, plan := range plans {
		s.recordTransfer(target, plan, move)
	}
	return nil
}

func (s *shareStore) recordTransfer(target *share, plan plannedTransfer, move bool) {
	doc := plan.source
	if move {
		delete(doc.parent.files, doc.name)
		doc.parent, doc.name, doc.revision = target, plan.target, rand.Text()
		target.files[plan.target] = doc
		return
	}
	s.registerDocument(&document{parent: target, id: rand.Text(), name: plan.target, revision: rand.Text(), inode: plan.inode})
}
