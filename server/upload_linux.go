package main

import (
	"bytes"
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"os"
	"slices"
	"strconv"
	"strings"
	"syscall"

	"golang.org/x/sys/unix"
)

const uploadsRoute = "/api/v1/files/uploads/{share}"
const uploadChunkSize = 64 << 10
const maxUploadReceipts = 512

var destinationChanged = errors.New("upload destination changed")
var uploadBytesDiffer = errors.New("upload bytes differ")

type uploadMetadata struct {
	Name   string `json:"name"`
	Size   int64  `json:"size"`
	SHA256 string `json:"sha256"`
}

type uploadStart struct {
	ID    string           `json:"id"`
	Files []uploadMetadata `json:"files"`
}

type uploadChunk struct {
	Index   int    `json:"index"`
	Offset  int64  `json:"offset"`
	Content []byte `json:"content"`
}

type uploadFile struct {
	uploadMetadata
	Received int64 `json:"received"`
	Done     bool  `json:"done"`
}

type uploadBatch struct {
	id, actor, revision string
	destination         *share
	scratch             *transferScratch
	files               []uploadFile
	discarded           bool
}

type uploadView struct {
	ID        string       `json:"id"`
	Files     []uploadFile `json:"files"`
	Changed   bool         `json:"changed"`
	Discarded bool         `json:"discarded"`
}

func (batch *uploadBatch) view() uploadView {
	return uploadView{batch.id, slices.Clone(batch.files), batch.revision != batch.destination.revision, batch.discarded}
}

func (batch *uploadBatch) close() {
	batch.scratch.close()
	batch.scratch = nil
}

func (s *shareStore) uploadRoutes(mux *http.ServeMux) {
	for _, pattern := range []string{"GET " + uploadsRoute, "POST " + uploadsRoute,
		"POST " + uploadsRoute + "/{batch}/chunks", "POST " + uploadsRoute + "/{batch}/discard"} {
		mux.HandleFunc(pattern, s.uploadHTTP)
	}
}

func (s *shareStore) uploadHTTP(w http.ResponseWriter, r *http.Request) {
	var start uploadStart
	var chunk uploadChunk
	if r.Method == http.MethodPost {
		var valid bool
		switch {
		case r.PathValue("batch") == "":
			valid = decodeLimited(w, r, &start, 32<<10)
		case strings.HasSuffix(r.Pattern, "/chunks"):
			valid = decodeLimited(w, r, &chunk, 4096+4*((uploadChunkSize+2)/3))
		default:
			valid = decodeInput(w, r, &struct{}{})
		}
		if !valid {
			fileProblem(w, 400)
			return
		}
	}
	result, status := s.uploadOperation(r, start, chunk)
	switch status {
	case 200:
		w.Header().Set("Content-Type", "application/json")
		json.NewEncoder(w).Encode(result)
	case 412:
		problem(w, status, "UPLOAD_DESTINATION_CHANGED")
	case 422:
		problem(w, status, "UPLOAD_BYTES_DIFFER")
	default:
		fileProblem(w, status)
	}
}

func (s *shareStore) uploadOperation(r *http.Request, start uploadStart, chunk uploadChunk) (any, int) {
	s.app.sessions.mu.Lock()
	defer s.app.sessions.mu.Unlock()
	actor, status := s.caller(r)
	if status != 200 {
		return nil, status
	}
	target := s.findDirectory(r.PathValue("share"), r.URL.Query().Get("folder"))
	if !s.allowed(actor, target, true) {
		return nil, 404
	}
	if r.Method == http.MethodGet {
		result := []uploadView{}
		for _, batch := range s.uploads {
			if batch.actor == actor && batch.destination == target && batch.scratch != nil {
				result = append(result, batch.view())
			}
		}
		slices.SortFunc(result, func(a, b uploadView) int { return strings.Compare(a.ID, b.ID) })
		return result, 200
	}
	var batch *uploadBatch
	var err error
	id := r.PathValue("batch")
	if id == "" {
		batch, err = s.beginUpload(target, actor, start)
	} else {
		batch = s.uploads[id]
		if batch == nil || batch.actor != actor || batch.destination != target {
			return nil, 404
		}
		if strings.HasSuffix(r.Pattern, "/discard") {
			if batch.scratch != nil {
				batch.close()
				batch.discarded = true
			}
		} else {
			err = s.appendUpload(batch, chunk)
		}
	}
	if err != nil {
		switch {
		case errors.Is(err, destinationChanged):
			return nil, 412
		case errors.Is(err, uploadBytesDiffer):
			return nil, 422
		case errors.Is(err, syscall.EINVAL):
			return nil, 400
		case errors.Is(err, syscall.ENOENT):
			return nil, 404
		case errors.Is(err, syscall.EEXIST), errors.Is(err, syscall.EBUSY):
			return nil, 409
		case errors.Is(err, syscall.ENOSPC), errors.Is(err, syscall.EDQUOT):
			return nil, 507
		}
		return nil, 503
	}
	return batch.view(), 200
}

// Keep receipts for the review lifetime so a lost completion response can
// never turn a retry into a second file, even if the original is later moved.
func (s *shareStore) beginUpload(target *share, actor string, input uploadStart) (*uploadBatch, error) {
	if len(input.ID) != 36 || !validName(input.ID) || len(input.Files) == 0 || len(input.Files) > maxEntries {
		return nil, syscall.EINVAL
	}
	if previous := s.uploads[input.ID]; previous != nil {
		if previous.actor != actor || previous.destination != target || len(previous.files) != len(input.Files) {
			return nil, syscall.ENOENT
		}
		for i, file := range previous.files {
			if file.uploadMetadata != input.Files[i] {
				return nil, syscall.EBUSY
			}
		}
		return previous, nil
	}
	pending := len(input.Files)
	for _, batch := range s.uploads {
		if batch.scratch != nil {
			for _, file := range batch.files {
				if !file.Done {
					pending++
				}
			}
		}
	}
	if pending > maxEntries || len(s.uploads) >= maxUploadReceipts || len(target.files)+len(target.children)+len(input.Files) > maxEntries {
		return nil, syscall.ENOSPC
	}
	dir, err := s.openDirectory(target)
	if err != nil {
		return nil, err
	}
	defer dir.Close()
	occupied, err := occupiedNames(dir, target)
	if err != nil {
		return nil, err
	}
	files := make([]uploadFile, len(input.Files))
	for i, file := range input.Files {
		if !validName(file.Name) || file.Size < 0 || file.Size > s.fileLimit() || len(file.SHA256) != sha256.Size*2 {
			return nil, syscall.EINVAL
		}
		digest, err := hex.DecodeString(file.SHA256)
		if err != nil || hex.EncodeToString(digest) != file.SHA256 {
			return nil, syscall.EINVAL
		}
		key := strings.ToLower(file.Name)
		if occupied[key] {
			return nil, syscall.EEXIST
		}
		occupied[key] = true
		files[i].uploadMetadata = file
	}
	// Use a sibling of the registered shares on the destination mount. The
	// file API, editor and SMB never list or open these partial bytes.
	scratch, err := openTransferScratch(s.volumeFor(target))
	if err != nil {
		return nil, err
	}
	batch := &uploadBatch{id: input.ID, actor: actor, revision: target.revision, destination: target, scratch: scratch, files: files}
	s.uploads[input.ID] = batch
	return batch, nil
}

func (s *shareStore) appendUpload(batch *uploadBatch, chunk uploadChunk) error {
	if chunk.Index < 0 || chunk.Index >= len(batch.files) || chunk.Offset < 0 || len(chunk.Content) > uploadChunkSize {
		return syscall.EINVAL
	}
	file := &batch.files[chunk.Index]
	if file.Done {
		return nil
	}
	if batch.discarded {
		return syscall.ENOENT
	}
	if batch.revision != batch.destination.revision {
		return destinationChanged
	}
	length := int64(len(chunk.Content))
	if chunk.Offset > file.Size || length > file.Size-chunk.Offset || (length == 0 && chunk.Offset != file.Size) {
		return uploadBytesDiffer
	}
	if chunk.Offset > file.Received || (chunk.Offset < file.Received && length > file.Received-chunk.Offset) {
		return uploadBytesDiffer
	}
	name := strconv.Itoa(chunk.Index)
	fd, err := unix.Openat(int(batch.scratch.dir.Fd()), name, unix.O_RDWR|unix.O_CREAT|unix.O_NOFOLLOW|unix.O_CLOEXEC, 0600)
	if err != nil {
		return err
	}
	stage := os.NewFile(uintptr(fd), "partial upload")
	defer stage.Close()
	if chunk.Offset < file.Received {
		previous := make([]byte, len(chunk.Content))
		if _, err := stage.ReadAt(previous, chunk.Offset); err != nil {
			return err
		}
		if !bytes.Equal(previous, chunk.Content) {
			return uploadBytesDiffer
		}
	} else if length > 0 {
		if _, err := stage.WriteAt(chunk.Content, chunk.Offset); err != nil {
			return errors.Join(err, stage.Truncate(file.Received))
		}
		file.Received += length
	}
	if file.Received < file.Size {
		return nil
	}
	return s.publishUpload(batch, file, stage, name)
}

func (s *shareStore) publishUpload(batch *uploadBatch, file *uploadFile, stage *os.File, name string) error {
	var stat unix.Stat_t
	if err := unix.Fstat(int(stage.Fd()), &stat); err != nil {
		return err
	}
	if stat.Size != file.Size || stat.Nlink != 1 || stat.Mode&unix.S_IFMT != unix.S_IFREG {
		return uploadBytesDiffer
	}
	hash := sha256.New()
	if _, err := io.Copy(hash, stage); err != nil {
		return err
	}
	if hex.EncodeToString(hash.Sum(nil)) != file.SHA256 {
		return uploadBytesDiffer
	}
	if err := stage.Sync(); err != nil {
		return err
	}
	if err := s.publishNewFile(batch.destination, batch.scratch, name, file.Name, stat.Ino); err != nil {
		return err
	}
	file.Done = true
	batch.revision = batch.destination.revision
	if !slices.ContainsFunc(batch.files, func(file uploadFile) bool { return !file.Done }) {
		batch.close()
	}
	return nil
}

func (s *shareStore) publishNewFile(target *share, scratch *transferScratch, stage, name string, inode uint64) error {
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
	if occupied[strings.ToLower(name)] {
		return destinationChanged
	}
	return s.commitNewFile(target, dir, scratch, stage, name, inode)
}

func (s *shareStore) commitNewFile(target *share, dir *os.File, scratch *transferScratch, stage, name string, inode uint64) error {
	if err := unix.Renameat2(int(scratch.dir.Fd()), stage, int(dir.Fd()), name, unix.RENAME_NOREPLACE); err != nil {
		return err
	}
	s.registerDocument(&document{parent: target, name: name, id: rand.Text(), revision: rand.Text(), inode: inode})
	return s.syncPublishedDirs(dir, scratch.dir)
}
