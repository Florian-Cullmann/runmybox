package backup

import (
	"cmp"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"io"
	"os"
	"slices"
	"strings"
	"time"
)

// Each built-in destination carries its own index. The app receives only
// sealed archives. RunMyBox holds the trusted list of published app IDs.
type archive struct {
	Format  int
	Store   string
	Created time.Time
	Order   int
	Entries []entry
}

type Point struct {
	ID      string    `json:"id"`
	Created time.Time `json:"created"`
	Items   []string  `json:"items"`
	order   int
}

type history struct {
	Points     []Point `json:"points"`
	Incomplete int     `json:"incomplete"`
	Corrupt    int     `json:"corrupt"`
}

func digest(data []byte) string {
	sum := sha256.Sum256(data)
	return hex.EncodeToString(sum[:])
}

func storeDir(store string) string {
	if slices.Contains(folders, store) {
		return "source/versions-" + store
	}
	return store
}

func (r *Review) available(store string) bool {
	dir := storeDir(store)
	return (slices.Contains(targets, store) || slices.Contains(folders, store) && directory(r.root, "source")) &&
		directory(r.root, dir)
}

func (r *Review) read(store, id string) (archive, error) {
	if len(id) != 64 || strings.Trim(id, "0123456789abcdef") != "" {
		return archive{}, errInvalid
	}
	var data []byte
	var err error
	if store == appStore {
		data, err = r.app.read(id)
	} else {
		if !r.available(store) {
			return archive{}, errInvalid
		}
		data, err = readFile(r.root, storeDir(store)+"/"+id+".json", 64<<10)
		if digest(data) != id {
			return archive{}, errInvalid
		}
	}
	if err != nil {
		return archive{}, err
	}
	return r.decode(store, data)
}

func (r *Review) decode(store string, data []byte) (archive, error) {
	var a archive
	names := covered(store)
	if json.Unmarshal(data, &a) != nil ||
		a.Format != 1 || a.Store != store || a.Order < 1 || a.Created.IsZero() || a.Created.After(r.hour) ||
		len(a.Entries) != len(names) {
		return archive{}, errInvalid
	}
	for i, e := range a.Entries {
		isDir := slices.Contains(folders, e.Name)
		if e.Name != names[i] || len(e.Data) > 4096 || isDir != (e.Data == nil) || !e.valid() ||
			(isDir && e.Mode != 0750) || (!isDir && e.Mode != 0600 && e.Mode != 0640) {
			return archive{}, errInvalid
		}
	}
	return a, nil
}

// Bound scans even if an interrupted or damaged review left extra files.
func (r *Review) inspect(store string) (history, error) {
	if store == appStore && r.app != nil {
		return r.appHistory()
	}
	h := history{Points: []Point{}}
	if !r.available(store) {
		return h, errInvalid
	}
	dir, err := r.root.Open(storeDir(store))
	if err != nil {
		return h, err
	}
	defer dir.Close()
	list, err := dir.ReadDir(161)
	if (err != nil && err != io.EOF) || len(list) > 160 {
		return h, errInvalid
	}
	for _, file := range list {
		if strings.HasSuffix(file.Name(), ".partial") {
			h.Incomplete++
			continue
		}
		id, suffix := strings.CutSuffix(file.Name(), ".json")
		a, err := r.read(store, id)
		if !suffix || err != nil {
			h.Corrupt++
			continue
		}
		h.Points = append(h.Points, Point{id, a.Created, covered(store), a.Order})
	}
	slices.SortFunc(h.Points, func(a, b Point) int {
		return cmp.Or(b.Created.Compare(a.Created), cmp.Compare(b.order, a.order))
	})
	return h, nil
}

func (r *Review) snapshot(store string) ([]byte, error) {
	data, err := capture(r.root, "source", covered(store))
	if err != nil {
		return nil, err
	}
	r.serial++
	return json.Marshal(archive{1, store, r.hour, r.serial, data})
}

func (r *Review) save(store string) error {
	if store == appStore {
		if err := r.beginUpload(); err != nil {
			return err
		}
		return r.finishUpload()
	}
	h, err := r.inspect(store)
	if err != nil || h.Corrupt+h.Incomplete+len(h.Points) >= 160 {
		return errInvalid
	}
	raw, err := r.snapshot(store)
	if err != nil {
		return err
	}
	id := digest(raw)
	base := storeDir(store) + "/" + id
	if err := writeNew(r.root, base+".partial", entry{Mode: 0600, Modified: r.hour.Unix(), Data: raw}); err != nil {
		return err
	}
	// A partial write is never eligible for recovery or retention pruning.
	actual, err := readFile(r.root, base+".partial", 64<<10)
	if err != nil || digest(actual) != id {
		return errInvalid
	}
	if err := r.root.Rename(base+".partial", base+".json"); err != nil {
		return err
	}
	if _, err := r.read(store, id); err != nil {
		return err
	}
	h.Points = append([]Point{{id, r.hour, covered(store), r.serial}}, h.Points...)
	var drop []Point
	if p, ok := r.local[store]; ok {
		drop = expired(h.Points, r.hour, p)
	} else if keep := r.plans[store].Keep; len(h.Points) > keep {
		drop = h.Points[keep:]
	}
	for _, old := range drop {
		if err := r.root.Remove(storeDir(store) + "/" + old.ID + ".json"); err != nil && !errors.Is(err, os.ErrNotExist) {
			return err
		}
	}
	return nil
}

// Newest first. Keep every recent point, then the newest available point
// from each UTC day. Never invent versions for missed intervals.
func expired(points []Point, now time.Time, p Policy) []Point {
	var drop []Point
	var previous time.Time
	for _, point := range points {
		age := now.Sub(point.Created)
		if age < time.Duration(p.Hours)*time.Hour {
			continue
		}
		day := point.Created.Truncate(24 * time.Hour)
		if age >= time.Duration(p.Hours+24*p.Days)*time.Hour || day.Equal(previous) {
			drop = append(drop, point)
		}
		previous = day
	}
	return drop
}
