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
	entry  transferEntry
	target string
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
		conflicts, err = s.transfer(r.Context(), actor, cookie(r, authCookie), input)
	}
	s.app.sessions.mu.Unlock()
	if status != 200 {
		fileProblem(w, status)
		return
	}
	if err != nil {
		fileProblem(w, mutationStatus(err))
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

func mutationStatus(err error) int {
	switch {
	case errors.Is(err, syscall.EINVAL):
		return 400
	case errors.Is(err, syscall.EACCES):
		return 403
	case errors.Is(err, syscall.ENOENT):
		return 404
	case errors.Is(err, syscall.EBUSY), errors.Is(err, syscall.EEXIST):
		return 409
	case errors.Is(err, syscall.ENOSPC), errors.Is(err, syscall.EDQUOT):
		return 507
	default:
		return 503
	}
}

// The session lock covers validation, disk changes and publication to both
// SMB and HTTPS callers.
func (s *shareStore) transfer(ctx context.Context, actor, handle string, input fileTransfer) ([]string, error) {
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
	var budget transferBudget
	depth := entryDepth(target)
	seen := make(map[string]bool, len(plans))
	for i, item := range input.Items {
		if !validName(item.Name) || item.Revision == "" || seen[item.Name] {
			return nil, syscall.EINVAL
		}
		seen[item.Name] = true
		entry := transferEntry{file: source.files[item.Name], folder: source.children[item.Name]}
		if entry.revision() != item.Revision {
			return nil, syscall.EBUSY
		}
		for dir := target; dir != nil; dir = dir.parent {
			if dir == entry.folder {
				return nil, syscall.EINVAL
			}
		}
		if err := s.scanTransfer(ctx, &entry, &budget, depth, move); err != nil {
			return nil, err
		}
		plans[i].entry = entry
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

	occupied, err := occupiedNames(to, target)
	if err != nil {
		return nil, err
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
	if len(target.files)+len(target.children)+len(plans) > maxEntries || !move && len(s.dirs)+budget.folders > maxDirectories {
		return nil, syscall.ENOSPC
	}
	for i := range plans {
		if plans[i].target == "" {
			name := unusedTransferName(plans[i].entry.name(), plans[i].entry.folder != nil, occupied)
			occupied[strings.ToLower(name)] = true
			plans[i].target = name
		}
	}
	if err := s.commitTransfer(ctx, from, to, target, plans, move); err != nil {
		return nil, err
	}
	if move {
		items := make([]undoItem, len(plans))
		for i, plan := range plans {
			items[i] = undoItem{input.Items[i].Name, plan.target, plan.entry.revision()}
		}
		s.rememberUndo(handle, source, target, items)
	}
	return nil, nil
}

func unusedTransferName(name string, folder bool, occupied map[string]bool) string {
	var ext string
	if !folder {
		ext = path.Ext(name)
	}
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
	return stageFile(dir, stage, func(file io.Writer) error {
		_, err := io.CopyN(file, source, stat.Size)
		return err
	})
}

func stageFile(dir int, stage string, write func(io.Writer) error) (uint64, error) {
	fd, err := unix.Openat(dir, stage, unix.O_WRONLY|unix.O_CREAT|unix.O_EXCL|unix.O_CLOEXEC, 0600)
	if err != nil {
		return 0, err
	}
	file := os.NewFile(uintptr(fd), "staged transfer")
	var copied unix.Stat_t
	err = write(file)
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
	crossMove := false
	if move {
		var err error
		crossMove, err = crossesMount(from, to)
		if err != nil {
			return err
		}
	}
	staged := !move || crossMove
	origin := from
	if staged {
		scratch, err := openTransferScratch(to)
		if err != nil {
			return err
		}
		defer scratch.close()
		origin = scratch.dir
		for i := range plans {
			if err := stageEntry(ctx, &plans[i].entry, int(origin.Fd()), plans[i].target, s.stageCopy); err != nil {
				return err
			}
		}
	}

	var originals *transferScratch
	var originalPaths []transferRename
	if crossMove {
		// Reserve originals with renames within the source mount after all of the
		// destination bytes have been staged. Keep them until publication succeeds.
		var err error
		originals, err = openTransferScratch(from)
		if err != nil {
			return err
		}
		defer originals.close()
		for _, plan := range plans {
			name := plan.entry.name()
			originalPaths = append(originalPaths, transferRename{name, name})
		}
		reserved, err := renameTransfer(ctx, from, originals.dir, originalPaths)
		if err != nil {
			if !originals.restore(from, originalPaths[:reserved]) {
				return syscall.EIO
			}
			return err
		}
	}

	paths := make([]transferRename, len(plans))
	for i, plan := range plans {
		name := plan.target
		if !staged {
			name = plan.entry.name()
		}
		paths[i] = transferRename{name, plan.target}
	}
	completed, err := renameTransfer(ctx, origin, to, paths)
	if err == nil && crossMove {
		err = to.Sync()
	}
	if err != nil {
		undone := undoTransfer(origin, to, paths[:completed], func(i int) {
			plan := plans[i]
			s.recordEntry(target, plan.target, plan.entry, move && !crossMove)
		})
		if originals != nil && !originals.restore(from, originalPaths) {
			undone = false
		}
		if !undone {
			return syscall.EIO
		}
		return err
	}
	for _, plan := range plans {
		s.recordEntry(target, plan.target, plan.entry, move)
	}
	return nil
}

type transferRename struct{ from, to string }

func renameTransfer(ctx context.Context, src, dst *os.File, paths []transferRename) (int, error) {
	for i, path := range paths {
		if err := ctx.Err(); err != nil {
			return i, err
		}
		if err := unix.Renameat2(int(src.Fd()), path.from, int(dst.Fd()), path.to, unix.RENAME_NOREPLACE); err != nil {
			return i, err
		}
	}
	return len(paths), nil
}

func undoTransfer(src, dst *os.File, paths []transferRename, failed func(int)) bool {
	ok := true
	for i := len(paths) - 1; i >= 0; i-- {
		path := paths[i]
		if err := unix.Renameat2(int(dst.Fd()), path.to, int(src.Fd()), path.from, unix.RENAME_NOREPLACE); err != nil {
			ok = false
			failed(i)
		}
	}
	return ok
}

type transferScratch struct {
	parent *os.Root
	dir    *os.File
	name   string
	keep   bool
}

func openTransferScratch(parent *os.File) (*transferScratch, error) {
	root, err := os.OpenRoot("/proc/self/fd/" + strconv.Itoa(int(parent.Fd())))
	if err != nil {
		return nil, err
	}
	name := ".runmybox-transfer-" + rand.Text()
	if err := root.Mkdir(name, 0700); err != nil {
		root.Close()
		return nil, err
	}
	dir, err := root.Open(name)
	if err != nil {
		root.Remove(name)
		root.Close()
		return nil, err
	}
	return &transferScratch{parent: root, dir: dir, name: name}, nil
}

func (scratch *transferScratch) restore(original *os.File, paths []transferRename) bool {
	// Retain the reserved bytes if the source filesystem itself prevents a
	// rollback. Cleanup only disposes of a successfully published original.
	scratch.keep = !undoTransfer(original, scratch.dir, paths, func(int) {})
	return !scratch.keep
}

func (scratch *transferScratch) close() {
	scratch.dir.Close()
	if !scratch.keep {
		scratch.parent.RemoveAll(scratch.name)
	}
	scratch.parent.Close()
}

func occupiedNames(dir *os.File, target *share) (map[string]bool, error) {
	// Account for both registered names and unexpected disk entries. Never return names discovered only on disk to a client.
	entries, err := dir.Readdirnames(-1)
	if err != nil {
		return nil, err
	}
	occupied := make(map[string]bool, len(entries))
	for _, name := range entries {
		occupied[strings.ToLower(name)] = true
	}
	for name := range target.files {
		occupied[strings.ToLower(name)] = true
	}
	for name := range target.children {
		occupied[strings.ToLower(name)] = true
	}
	return occupied, nil
}
