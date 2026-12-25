package main

import (
	"context"
	"crypto/rand"
	"net/http"
	"slices"
	"strings"
	"syscall"
)

type undoItem struct{ before, after, revision string }

type undoAction struct {
	token                             string
	original, current                 *share
	originalRevision, currentRevision string
	items                             []undoItem
}

// Capture the post-commit revisions, including Keep both names and all
// descendants. Retain neither file contents nor client-supplied paths.
func (s *shareStore) rememberUndo(handle string, original, current *share, items []undoItem) {
	entry := s.app.sessions.active[handle]
	entry.files.undo = &undoAction{rand.Text(), original, current, original.revision, current.revision, items}
	s.app.sessions.active[handle] = entry
}

func (s *shareStore) availableUndo(r *http.Request, actor string) string {
	action := s.app.sessions.active[cookie(r, authCookie)].files.undo
	if action == nil || s.reverse(r.Context(), actor, action, false) != nil {
		return ""
	}
	if action.original == action.current {
		return "rename " + action.token
	}
	return "move " + action.token
}

func (s *shareStore) containsDraft(entry transferEntry) bool {
	if entry.file != nil {
		return s.hasDraft(entry.file)
	}
	return slices.ContainsFunc(entry.children, s.containsDraft)
}

// Both advertising and executing Undo check the same plan under the policy
// lock. Reuse transfer staging and rollback, but never offer an alternate
// name or reverse only part of a selection.
func (s *shareStore) reverse(ctx context.Context, actor string, action *undoAction, commit bool) error {
	source, target := action.current, action.original
	if !s.allowed(actor, source, true) || !s.allowed(actor, target, true) {
		return syscall.ENOENT
	}
	if source.revision != action.currentRevision || target.revision != action.originalRevision {
		return syscall.EBUSY
	}
	from, err := s.openDirectory(source)
	if err != nil {
		return err
	}
	defer from.Close()
	to, err := s.openDirectory(target)
	if err != nil {
		return err
	}
	defer to.Close()
	names, err := to.Readdirnames(-1)
	if err != nil {
		return err
	}
	occupied := make(map[string]bool)
	for _, name := range names {
		// Case-only renames can return to their own original spelling.
		if source != target || name != action.items[0].after {
			occupied[strings.ToLower(name)] = true
		}
	}
	if source != target && len(names)+len(action.items) > maxEntries {
		return syscall.ENOSPC
	}
	depth := entryDepth(target)
	var budget transferBudget
	plans := make([]plannedTransfer, len(action.items))
	for i, item := range action.items {
		key := strings.ToLower(item.before)
		if occupied[key] {
			return syscall.EEXIST
		}
		occupied[key] = true
		entry := transferEntry{file: source.files[item.after], folder: source.children[item.after]}
		if entry.revision() != item.revision {
			return syscall.EBUSY
		}
		if err := s.scanTransfer(ctx, &entry, &budget, depth, true); err != nil {
			return err
		}
		if s.containsDraft(entry) {
			return syscall.EBUSY
		}
		plans[i] = plannedTransfer{entry, item.before}
	}
	if !commit {
		return nil
	}
	return s.commitTransfer(ctx, from, to, target, plans, true)
}
