package main

import (
	"archive/zip"
	"context"
	"errors"
	"hash/crc32"
	"io"
	"os"
	"strings"
	"syscall"

	"golang.org/x/sys/unix"
)

const (
	maxArchiveBytes = 8 << 20
	maxArchiveDepth = 12
)

type archiveItem struct{ Name, Revision string }
type archiveRequest struct {
	Mode, Name string
	Location   fileLocation
	Items      []archiveItem
}

func zipName(name string) bool { return strings.HasSuffix(strings.ToLower(name), ".zip") }

// The output is always a single new sibling. Never merge an archive into a
// live tree. Publish the entire staged file or directory in one exclusive rename.
func (s *shareStore) archive(ctx context.Context, actor string, input archiveRequest) error {
	target := s.findDirectory(input.Location.Share, input.Location.Folder)
	if !s.allowed(actor, target, true) {
		return syscall.ENOENT
	}
	if !validName(input.Name) || len(input.Items) == 0 || len(input.Items) > maxEntries {
		return syscall.EINVAL
	}
	if len(target.files)+len(target.children) >= maxEntries {
		return syscall.ENOSPC
	}
	dir, err := s.openDirectory(target)
	if err != nil {
		return err
	}
	defer dir.Close()
	occupied, err := occupiedNames(dir, target)
	if err != nil {
		return err
	}
	if occupied[strings.ToLower(input.Name)] {
		return syscall.EEXIST
	}
	depth := entryDepth(target)
	if depth > maxTreeDepth {
		return syscall.EINVAL
	}
	scratch, err := openTransferScratch(dir)
	if err != nil {
		return err
	}
	defer scratch.close()
	fd := int(scratch.dir.Fd())
	var staged transferEntry
	switch input.Mode {
	case "create":
		if !zipName(input.Name) {
			return syscall.EINVAL
		}
		staged.inode, err = stageFile(fd, input.Name, func(w io.Writer) error {
			return s.writeZIP(ctx, w, target, input.Items)
		})
	case "extract":
		if len(input.Items) != 1 || !zipName(input.Items[0].Name) {
			return syscall.EINVAL
		}
		source := target.files[input.Items[0].Name]
		if source == nil || source.revision != input.Items[0].Revision || source.writer != 0 {
			return syscall.EBUSY
		}
		staged, err = s.extractZIP(ctx, source, fd, input.Name, depth)
	default:
		return syscall.EINVAL
	}
	if err != nil {
		return err
	}
	if err := ctx.Err(); err != nil {
		return err
	}
	if err := unix.Renameat2(fd, input.Name, int(dir.Fd()), input.Name, unix.RENAME_NOREPLACE); err != nil {
		return err
	}
	s.recordEntry(target, input.Name, staged, false)
	return nil
}

// Include headers and the central directory in the same 1 MiB file limit.
type zipOutput struct {
	io.Writer
	remaining int
}

func (w *zipOutput) Write(p []byte) (int, error) {
	if len(p) > w.remaining {
		return 0, syscall.EINVAL
	}
	w.remaining -= len(p)
	return w.Writer.Write(p)
}

func (s *shareStore) writeZIP(ctx context.Context, output io.Writer, parent *share, items []archiveItem) error {
	writer := zip.NewWriter(&zipOutput{output, maxFile})
	var budget transferBudget
	seen := make(map[string]bool)
	for _, item := range items {
		entry := transferEntry{file: parent.files[item.Name], folder: parent.children[item.Name]}
		if item.Revision == "" || entry.revision() != item.Revision {
			return syscall.EBUSY
		}
		if err := s.scanTransfer(ctx, &entry, &budget, 1, false); err != nil {
			return err
		}
		if budget.entries > maxEntries || budget.bytes > maxArchiveBytes {
			return syscall.EINVAL
		}
		if err := s.addZIP(ctx, writer, seen, entry, "", 1); err != nil {
			return err
		}
	}
	return writer.Close()
}

func (s *shareStore) addZIP(ctx context.Context, writer *zip.Writer, seen map[string]bool, entry transferEntry, prefix string, depth int) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	name := prefix + entry.name()
	key := strings.ToLower(name)
	if !validName(entry.name()) || seen[key] || depth > maxArchiveDepth {
		return syscall.EINVAL
	}
	seen[key] = true
	if entry.folder != nil {
		if _, err := writer.Create(name + "/"); err != nil {
			return err
		}
		for _, child := range entry.children {
			if err := s.addZIP(ctx, writer, seen, child, name+"/", depth+1); err != nil {
				return err
			}
		}
		return nil
	}
	file, stat, err := s.open(entry.file, unix.O_RDONLY)
	if err != nil {
		return err
	}
	defer file.Close()
	part, err := writer.Create(name)
	if err != nil {
		return err
	}
	_, err = io.CopyN(part, file, stat.Size)
	return err
}

func (s *shareStore) extractZIP(ctx context.Context, source *document, dir int, name string, depth int) (transferEntry, error) {
	var root transferEntry
	file, stat, err := s.open(source, unix.O_RDONLY)
	if err != nil {
		return root, err
	}
	defer file.Close()
	reader, err := zip.NewReader(file, stat.Size)
	if err != nil || len(reader.File) > maxEntries {
		return root, syscall.EINVAL
	}
	plan := zipPlan{files: make(map[*document]*zip.File), explicit: make(map[string]bool)}
	root.folder = &share{name: name}
	for _, part := range reader.File {
		if err := plan.add(&root, part, depth); err != nil {
			return root, err
		}
	}
	if len(s.dirs)+plan.folders+1 > maxDirectories {
		return root, syscall.ENOSPC
	}
	err = stageEntry(ctx, &root, dir, name, func(doc *document, dir int, name string) (uint64, error) {
		return stageFile(dir, name, func(w io.Writer) error { return inflateZIP(w, plan.files[doc]) })
	})
	return root, err
}

type zipPlan struct {
	files             map[*document]*zip.File
	explicit          map[string]bool
	entries, folders  int
	compressed, bytes uint64
}

func (plan *zipPlan) add(root *transferEntry, part *zip.File, depth int) error {
	// Accept only compression level, data descriptor and UTF-8 flags.
	if part.Flags & ^uint16(0x080e) != 0 || (part.Method != zip.Store && part.Method != zip.Deflate) ||
		part.UncompressedSize64 > maxFile || part.CompressedSize64 > maxFile {
		return syscall.EINVAL
	}
	plan.compressed += part.CompressedSize64
	plan.bytes += part.UncompressedSize64
	if plan.bytes > maxArchiveBytes || plan.compressed > maxFile {
		return syscall.EINVAL
	}
	folder := strings.HasSuffix(part.Name, "/")
	if folder && (part.Mode().Type() != os.ModeDir || part.UncompressedSize64 != 0) ||
		!folder && !part.Mode().IsRegular() {
		return syscall.EINVAL
	}
	path := strings.TrimSuffix(part.Name, "/")
	parts := strings.Split(path, "/")
	if plan.explicit[path] || len(parts) > maxArchiveDepth || depth+len(parts) > maxTreeDepth {
		return syscall.EINVAL
	}
	plan.explicit[path] = true
	// Never clean paths or pass a ZIP path to the OS. Count implicit
	// parents too, even if they have no central directory record.
	parent := root
	for i, component := range parts {
		if !validName(component) {
			return syscall.EINVAL
		}
		isDir := i < len(parts)-1 || folder
		var child *transferEntry
		for j := range parent.children {
			other := &parent.children[j]
			if strings.EqualFold(other.name(), component) {
				if !isDir || other.folder == nil || other.name() != component {
					return syscall.EINVAL
				}
				child = other
				break
			}
		}
		if child == nil {
			plan.entries++
			if plan.entries > maxEntries {
				return syscall.EINVAL
			}
			parent.children = append(parent.children, transferEntry{})
			child = &parent.children[len(parent.children)-1]
			if isDir {
				plan.folders++
				child.folder = &share{name: component}
			} else {
				child.file = &document{name: component}
				plan.files[child.file] = part
			}
		}
		parent = child
	}
	return nil
}

func inflateZIP(w io.Writer, part *zip.File) error {
	reader, err := part.Open()
	if err != nil {
		return syscall.EINVAL
	}
	defer reader.Close()
	hash := crc32.NewIEEE()
	size := int64(part.UncompressedSize64)
	n, err := io.Copy(io.MultiWriter(w, hash), io.LimitReader(reader, size+1))
	if errors.Is(err, syscall.ENOSPC) || errors.Is(err, syscall.EDQUOT) {
		return err
	}
	if err != nil || n != size || hash.Sum32() != part.CRC32 {
		return syscall.EINVAL
	}
	return nil
}
