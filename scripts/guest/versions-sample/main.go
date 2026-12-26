// Synthetic, network-isolated app. Each signed image has a fixed revision.
package main

import (
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"sync"
	"time"

	"github.com/Florian-Cullmann/runmybox/server/store/journal"
)

var revision string // fixed at build time
const address = "127.0.0.1:8080"

func schemaVersion() int {
	if revision == "5" {
		return 2
	}
	return 1
}

func main() {
	// Test the previous reader without starting a service or mounting data.
	if len(os.Args) == 2 && os.Args[1] == "validate" {
		raw, err := io.ReadAll(io.LimitReader(os.Stdin, journal.MaxSize+1))
		if err != nil {
			os.Exit(1)
		}
		if _, err := journal.Read(raw, schemaVersion()); err != nil {
			os.Exit(22)
		}
		return
	}
	if len(os.Args) == 2 && os.Args[1] == "probe" {
		client := &http.Client{Timeout: time.Second}
		res, err := client.Get("http://" + address + "/health")
		if err != nil || res.StatusCode != 200 {
			os.Exit(1)
		}
		defer res.Body.Close()
		if _, err := io.Copy(os.Stdout, io.LimitReader(res.Body, 256)); err != nil {
			os.Exit(1)
		}
		return
	}
	if run("/state") != nil {
		os.Exit(1)
	}
}

func save(dir string, raw []byte) error {
	if len(raw) > journal.MaxSize {
		return journal.Invalid
	}
	f, err := os.CreateTemp(dir, ".write-")
	if err != nil {
		return err
	}
	defer os.Remove(f.Name())
	if err = f.Chmod(0660); err == nil {
		_, err = f.Write(raw)
	}
	if err == nil {
		err = f.Sync()
	}
	closeErr := f.Close()
	if err != nil || closeErr != nil {
		return journal.Invalid
	}
	return os.Rename(f.Name(), filepath.Join(dir, journal.Name))
}

func run(dir string) error {
	path := filepath.Join(dir, journal.Name)
	schema := schemaVersion()
	raw, err := os.ReadFile(path)
	if err != nil {
		return err
	}
	if revision == "5" {
		if old, err := journal.Read(raw, 1); err == nil {
			if err := save(dir, old.Encode(2)); err != nil {
				return err
			}
		}
	}
	read := func() (journal.Data, error) {
		raw, err := os.ReadFile(path)
		if err != nil {
			return journal.Data{}, err
		}
		return journal.Read(raw, schema)
	}
	if _, err := read(); err != nil {
		return err
	}
	if revision == "4" { // Interrupt a real start after validating both stores.
		os.Exit(42)
	}
	handler := http.NewServeMux()
	handler.HandleFunc("GET /health", func(w http.ResponseWriter, _ *http.Request) {
		d, err := read()
		if err != nil {
			w.WriteHeader(503)
			return
		}
		note, _ := os.ReadFile("/data/field-notes/note.txt")
		fmt.Fprint(w, d.Summary(schema).Health(revision, string(note) == "Field notes.\n"))
	})
	// Only the guest review process enters this private network namespace.
	var write sync.Mutex
	handler.HandleFunc("POST /record", func(w http.ResponseWriter, _ *http.Request) {
		write.Lock()
		defer write.Unlock()
		d, err := read()
		if err == nil {
			d.Records = append(d.Records, fmt.Sprintf("Reading %d", len(d.Records)+1))
			d.Interval = d.Interval%60 + 1
			err = save(dir, d.Encode(schema))
		}
		if err != nil {
			w.WriteHeader(503)
			return
		}
		w.WriteHeader(204)
	})
	return http.ListenAndServe(address, handler)
}
