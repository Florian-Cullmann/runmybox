// Package backup exercises recovery on a private tree of generated data.
// The review is the only writer. No client chooses a filesystem path.
package backup

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path"
	"slices"
	"syscall"
	"time"
)

var (
	folders = []string{"Reports", "Surveys"}
	targets = []string{"A", "B"}
	scope   = []string{
		"Reports", "Reports/brief.txt", "Reports/count.csv",
		"Surveys", "Surveys/notes.txt", "Surveys/depth.csv",
		"settings.json", "ledger.json",
	}
	errInvalid = errors.New("invalid sample data")
)

func covered(item string) []string {
	switch item {
	case "A", "B":
		return scope
	case appStore:
		return covered(appScope)
	case "Reports":
		return scope[:3]
	case "Surveys":
		return scope[3:6]
	default:
		if slices.Contains(scope, item) {
			return []string{item}
		}
		return nil
	}
}

// The sample app commits one complete checkpoint under the review lock.
// An export includes its format, configuration and all committed records.
type ledger struct {
	Version int
	Unit    string
	Entries []int
	Total   int
}

func (l *ledger) commit(amount int) {
	l.Entries = append(l.Entries, amount)
	l.Total += amount
}

func openLedger(data []byte) (ledger, error) {
	var l ledger
	if json.Unmarshal(data, &l) != nil || l.Version != 1 || l.Unit != "units" || len(l.Entries) == 0 {
		return l, errInvalid
	}
	sum := 0
	for _, amount := range l.Entries {
		if amount < 1 || amount > 10000 {
			return l, errInvalid
		}
		sum += amount
	}
	if sum != l.Total {
		return l, errInvalid
	}
	return l, nil
}

type settings struct {
	Theme    string
	Language string
}

type entry struct {
	Name     string
	Mode     fs.FileMode
	Modified int64
	Data     []byte
}

func (e entry) valid() bool {
	switch e.Name {
	case "ledger.json":
		_, err := openLedger(e.Data)
		return err == nil
	case "settings.json":
		var s settings
		return json.Unmarshal(e.Data, &s) == nil && (s.Theme == "light" || s.Theme == "dark") && s.Language == "en"
	default:
		return true
	}
}

func (r *Review) writeSamples() error {
	r.revision++
	n := r.revision
	app := ledger{Version: 1, Unit: "units"}
	app.commit(12)
	app.commit(n)
	data, _ := json.Marshal(app)
	prefs, _ := json.Marshal(settings{[]string{"dark", "light"}[n%2], "en"})
	for name, payload := range map[string][]byte{
		"Reports/brief.txt": []byte(fmt.Sprintf("Report revision %d\n", n)),
		"Reports/count.csv": []byte(fmt.Sprintf("count\n%d\n", n*10)),
		"Surveys/notes.txt": []byte(fmt.Sprintf("Survey revision %d\n", n)),
		"Surveys/depth.csv": []byte(fmt.Sprintf("depth\n%d\n", n*2)),
		"settings.json":     prefs, "ledger.json": data,
	} {
		mode := fs.FileMode(0600)
		if path.Dir(name) == "Reports" {
			mode = 0640
		}
		if err := writeNew(r.root, "sample.tmp", entry{name, mode, r.hour.Unix() - 60 + int64(n%60), payload}); err != nil {
			return err
		}
		if err := r.root.Rename("sample.tmp", "source/"+name); err != nil {
			return err
		}
	}
	for _, folder := range folders {
		if err := setMetadata(r.root, "source/"+folder, entry{folder, 0750, r.hour.Unix(), nil}); err != nil {
			return err
		}
	}
	return nil
}

func directory(root *os.Root, name string) bool {
	stat, err := root.Lstat(name)
	return err == nil && stat.IsDir()
}

func readFile(root *os.Root, name string, max int64) ([]byte, error) {
	info, err := root.Lstat(name)
	if err != nil || !info.Mode().IsRegular() || info.Size() > max || info.Sys().(*syscall.Stat_t).Nlink != 1 {
		return nil, errInvalid
	}
	file, err := root.Open(name)
	if err != nil {
		return nil, err
	}
	defer file.Close()
	data, err := io.ReadAll(io.LimitReader(file, max+1))
	if err != nil || int64(len(data)) != info.Size() {
		return nil, errInvalid
	}
	return data, nil
}

func setMetadata(root *os.Root, file string, e entry) error {
	if err := root.Chmod(file, e.Mode); err != nil {
		return err
	}
	stamp := time.Unix(e.Modified, 0)
	return root.Chtimes(file, stamp, stamp)
}

func writeNew(root *os.Root, file string, e entry) error {
	f, err := root.OpenFile(file, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0600)
	if err != nil {
		return err
	}
	_, err = f.Write(e.Data)
	closeErr := f.Close()
	if err != nil || closeErr != nil {
		return errInvalid
	}
	return setMetadata(root, file, e)
}

func capture(root *os.Root, base string, names []string) ([]entry, error) {
	if !directory(root, base) || len(names) == 0 {
		return nil, errInvalid
	}
	var entries []entry
	for _, name := range names {
		file := base + "/" + name
		if !directory(root, path.Dir(file)) {
			return nil, errInvalid
		}
		info, err := root.Lstat(file)
		if err != nil {
			return nil, err
		}
		e := entry{name, info.Mode().Perm(), info.ModTime().Unix(), nil}
		if slices.Contains(folders, name) {
			if !info.IsDir() {
				return nil, errInvalid
			}
			// A folder restore must never drop an unreviewed child.
			children, err := fs.ReadDir(root.FS(), file)
			if err != nil {
				return nil, err
			}
			for _, child := range children {
				if !slices.Contains(names, name+"/"+child.Name()) {
					return nil, errInvalid
				}
			}
		} else {
			e.Data, err = readFile(root, file, 4096)
			if err != nil || !e.valid() {
				return nil, errInvalid
			}
		}
		entries = append(entries, e)
	}
	return entries, nil
}

func equal(a, b []entry) bool {
	return slices.EqualFunc(a, b, func(x, y entry) bool {
		return x.Name == y.Name && x.Mode == y.Mode && x.Modified == y.Modified && bytes.Equal(x.Data, y.Data)
	})
}
