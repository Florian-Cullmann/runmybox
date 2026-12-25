package main

import (
	"bytes"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func cli(t *testing.T, home string, wantError bool, args ...string) string {
	t.Helper()
	var out, warnings bytes.Buffer
	err := execute(home, args, &out, &warnings)
	if (err != nil) != wantError {
		t.Fatalf("%v: unexpected result: %v, %s", args, err, warnings.String())
	}
	if err != nil {
		return out.String() + err.Error()
	}
	return out.String()
}

func contains(t *testing.T, text string, parts ...string) {
	t.Helper()
	for _, part := range parts {
		if !strings.Contains(text, part) {
			t.Fatalf("missing %q in %s", part, text)
		}
	}
}

func read(t *testing.T, path string) []byte {
	t.Helper()
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	return data
}

func move(t *testing.T, from, to string) {
	t.Helper()
	if err := os.Rename(from, to); err != nil {
		t.Fatal(err)
	}
}

func TestOfflineCatalogWalkthrough(t *testing.T) {
	home := filepath.Join(t.TempDir(), "review")
	cli(t, home, false, "demo")
	cli(t, home, true, "demo") // never replace an existing home
	inventory := filepath.Join(home, "installed.json")
	before := read(t, inventory)
	contains(t, cli(t, home, false, "list"), "No verified catalog")
	contains(t, cli(t, home, false, "check"), "Catalog 1")
	if text := cli(t, home, false, "check"); text != "" {
		t.Fatalf("unnecessary check: %s", text)
	}
	contains(t, cli(t, home, false, "list"), "RunMyBox reviewed", "community, confirm each version and revision", "Timer", "linux/amd64", "linux/arm64", "local manifest digest matches", "download required")
	result := cli(t, home, false, "list", "gALL")
	if strings.Count(result, "Gallery") != 2 || strings.Contains(result, "Timer") {
		t.Fatalf("search mixed the sources or included unrelated packages: %s", result)
	}
	if strings.Contains(cli(t, home, false, "show", "friends", "gallery"), "gallery-local") {
		t.Fatal("community package inherited an installation")
	}

	feed := filepath.Join(home, "feeds", "runmybox")
	move(t, feed, filepath.Join(home, "v1"))
	contains(t, cli(t, home, true, "refresh"), "source unavailable", "friends", "Catalog 1")
	want := `{"services":{"app":{"image":"registry.example.invalid/demo/gallery@sha256:8e0389c5eac17a7f7c2b869a946a844d5ca13cb74b7f4b25c20f13d47054d2df","platform":"linux/arm64"}}}`
	if got := cli(t, home, false, "compose", "runmybox", "gallery", "linux/arm64"); got != want+"\n" {
		t.Fatalf("unexpected offline export: %s", got)
	}
	contains(t, cli(t, home, true, "compose", "runmybox", "gallery", "linux/amd64"), "no tested build")
	move(t, filepath.Join(home, "v2"), feed)
	cli(t, home, false, "refresh", "runmybox")
	move(t, feed, filepath.Join(home, "v2"))
	contains(t, cli(t, home, false, "show", "runmybox", "gallery"), "Catalog 2", "Version: 1.0 r1 → 1.1 r2", "8e0389c5", "aa713dad", "download required", "- read-only photos", "+ read-write photos", "approval required")
	move(t, filepath.Join(home, "v3"), feed)
	cli(t, home, false, "refresh", "runmybox")
	contains(t, cli(t, home, false, "list"), "REVOKED installation gallery-local", "REVOKED: Example withdrawal")
	contains(t, cli(t, home, true, "compose", "runmybox", "gallery", "linux/arm64"), "revoked package")
	if !bytes.Equal(before, read(t, inventory)) {
		t.Fatal("catalog check changed the installed image or grants")
	}
}

func TestBadSourceDoesNotBlockAnother(t *testing.T) {
	home := filepath.Join(t.TempDir(), "review")
	cli(t, home, false, "demo")
	dir := filepath.Join(home, "feeds", "runmybox")
	if err := writeFile(dir, "release.sig", read(t, filepath.Join(home, "feeds", "friends", "release.sig"))); err != nil {
		t.Fatal(err)
	}
	contains(t, cli(t, home, true, "refresh"), "runmybox: untrusted release signature", "No verified catalog")
	contains(t, cli(t, home, false, "show", "friends", "gallery"), "Catalog 1", "friends/gallery")
	contains(t, cli(t, home, true, "show", "runmybox", "gallery"), "package unavailable")
}
