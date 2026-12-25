// Command catalog reviews local static releases without a service connection.
package main

import (
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"time"

	"github.com/Florian-Cullmann/runmybox/catalog"
)

const usage = "catalog -home DIR demo | refresh [source] | check | run | list [query] | show SOURCE ID | compose SOURCE ID PLATFORM"

func main() {
	home := flag.String("home", "", "private directory for source configuration and cached catalogs")
	flag.Usage = func() { fmt.Fprintln(os.Stderr, usage) }
	flag.Parse()
	if err := execute(*home, flag.Args(), os.Stdout, os.Stderr); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}

func readJSON(path string, value any) error {
	f, err := os.Open(path)
	if err != nil {
		return err
	}
	defer f.Close()
	d := json.NewDecoder(f)
	d.DisallowUnknownFields()
	if err := d.Decode(value); err != nil {
		return err
	}
	if d.Decode(new(any)) != io.EOF {
		return errors.New("unexpected data after configuration")
	}
	return nil
}

func execute(home string, args []string, out, warnings io.Writer) error {
	if home == "" || len(args) == 0 {
		return errors.New(usage)
	}
	command, args := args[0], args[1:]
	switch {
	case command == "demo" && len(args) == 0:
		return demo(home)
	case command == "run" && len(args) == 0:
		// Re-read preferences at each tick. The due time survives restarts.
		for {
			if err := execute(home, []string{"check"}, out, warnings); err != nil {
				fmt.Fprintln(warnings, err)
			}
			time.Sleep(time.Minute)
		}
	case command == "check" && len(args) == 0,
		(command == "list" || command == "refresh") && len(args) <= 1,
		command == "show" && len(args) == 2, command == "compose" && len(args) == 3:
	default:
		return errors.New(usage)
	}

	var sources []catalog.Source
	if err := readJSON(filepath.Join(home, "sources.json"), &sources); err != nil {
		return err
	}
	if err := catalog.ValidateSources(sources); err != nil {
		return err
	}
	var installed []installation
	if command == "list" || command == "show" {
		if err := readJSON(filepath.Join(home, "installed.json"), &installed); err != nil && !errors.Is(err, os.ErrNotExist) {
			return err
		}
	}
	cache := catalog.Cache{Directory: filepath.Join(home, "cache")}
	var problems error
	found := false
	for _, src := range sources {
		if len(args) > 0 && command != "list" && src.ID != args[0] {
			continue
		}
		found = true
		if command == "refresh" || command == "check" {
			if !filepath.IsAbs(src.Directory) {
				src.Directory = filepath.Join(home, src.Directory)
			}
			ran, err := cache.Refresh(src, command == "check")
			if err != nil {
				problems = errors.Join(problems, fmt.Errorf("%s: %w", src.ID, err))
			}
			if !ran {
				continue
			}
		}
		snap, err := cache.Inspect(src)
		if err != nil {
			problems = errors.Join(problems, fmt.Errorf("%s unavailable: %w", src.ID, err))
			continue
		}
		if command == "compose" {
			if snap.Stale {
				fmt.Fprintln(warnings, staleWarning)
			}
			compose, err := snap.Compose(args[1], args[2])
			if err != nil {
				return err
			}
			return json.NewEncoder(out).Encode(compose)
		}
		printStatus(out, src, snap)
		if command == "list" || command == "show" {
			err := browse(out, filepath.Join(home, "images"), snap, installed, command, args)
			problems = errors.Join(problems, err)
		}
	}
	if !found {
		return errors.New("source unavailable")
	}
	return problems
}
