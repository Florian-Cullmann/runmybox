package main

import (
	"context"
	"crypto/rand"
	"syscall"

	"golang.org/x/sys/unix"
)

const maxTreeDepth = 24

func entryDepth(parent *share) int {
	depth := 1
	for dir := parent; dir.parent != nil; dir = dir.parent {
		depth++
	}
	return depth
}

type transferEntry struct {
	file     *document
	folder   *share
	children []transferEntry
	inode    uint64 // Inode of a staged copy, if one is needed.
}

func (entry transferEntry) name() string {
	if entry.folder != nil {
		return entry.folder.name
	}
	return entry.file.name
}

func (entry transferEntry) revision() string {
	if entry.folder != nil {
		return entry.folder.revision
	}
	if entry.file != nil {
		return entry.file.revision
	}
	return ""
}

type transferBudget struct {
	entries, folders int
	bytes            int64
}

func (s *shareStore) scanTransfer(ctx context.Context, entry *transferEntry, budget *transferBudget, depth int, move bool) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	budget.entries++
	if depth > maxTreeDepth || budget.entries > maxDirectories {
		return syscall.ENOSPC
	}
	if entry.folder == nil {
		if entry.file.writer != 0 {
			return syscall.EBUSY
		}
		if move && entry.file.protected {
			return syscall.EACCES
		}
		info, err := s.info(entry.file)
		if err != nil {
			return err
		}
		budget.bytes += info.Size
		if budget.bytes > maxEntries*maxFile {
			return syscall.ENOSPC
		}
		return nil
	}
	budget.folders++
	folder := entry.folder
	dir, err := s.openDirectory(folder)
	if err != nil {
		return err
	}
	names, err := dir.Readdirnames(-1)
	dir.Close()
	if err != nil {
		return err
	}
	// An atomic directory rename would carry everything in it. Refuse an
	// inconsistent tree so it cannot carry unregistered content to a share.
	if len(names) != len(folder.files)+len(folder.children) {
		return syscall.EBUSY
	}
	entry.children = make([]transferEntry, 0, len(names))
	for _, name := range names {
		child := transferEntry{file: folder.files[name], folder: folder.children[name]}
		if child.file == nil && child.folder == nil {
			return syscall.EBUSY
		}
		if err := s.scanTransfer(ctx, &child, budget, depth+1, move); err != nil {
			return err
		}
		entry.children = append(entry.children, child)
	}
	return nil
}

func stageEntry(ctx context.Context, entry *transferEntry, dir int, name string, write func(*document, int, string) (uint64, error)) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	if entry.folder == nil {
		inode, err := write(entry.file, dir, name)
		entry.inode = inode
		return err
	}
	if err := unix.Mkdirat(dir, name, 0700); err != nil {
		return err
	}
	fd, err := unix.Openat(dir, name, unix.O_DIRECTORY|unix.O_RDONLY|unix.O_NOFOLLOW|unix.O_CLOEXEC, 0)
	if err != nil {
		return err
	}
	defer unix.Close(fd)
	var stat unix.Stat_t
	if err := unix.Fstat(fd, &stat); err != nil {
		return err
	}
	entry.inode = stat.Ino
	for i := range entry.children {
		child := &entry.children[i]
		if err := stageEntry(ctx, child, fd, child.name(), write); err != nil {
			return err
		}
	}
	return unix.Fsync(fd)
}

func (s *shareStore) recordEntry(target *share, name string, entry transferEntry, move bool) {
	if entry.folder == nil {
		doc := entry.file
		if !move {
			s.registerDocument(&document{parent: target, id: rand.Text(), name: name, revision: rand.Text(), inode: entry.inode})
			return
		}
		delete(doc.parent.files, doc.name)
		doc.parent.changed()
		doc.parent, doc.name, doc.revision = target, name, rand.Text()
		if entry.inode != 0 {
			doc.inode = entry.inode
		}
		target.files[name] = doc
		target.changed()
		return
	}
	folder := entry.folder
	if move {
		delete(folder.parent.children, folder.name)
		folder.parent.changed()
		folder.parent, folder.name, folder.dir = target, name, target.dir+"/"+name
		folder.moves++
		if entry.inode != 0 {
			folder.inode = entry.inode
		}
		target.children[name] = folder
		folder.changed()
	} else {
		folder = &share{parent: target, id: rand.Text(), name: name, dir: target.dir + "/" + name}
		s.registerDirectory(folder, entry.inode)
	}
	for _, child := range entry.children {
		s.recordEntry(folder, child.name(), child, move)
	}
}
