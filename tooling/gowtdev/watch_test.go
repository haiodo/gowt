package main

import (
	"os"
	"path/filepath"
	"sort"
	"testing"
	"time"
)

func TestScanPicksTheFilesOfTheBuild(t *testing.T) {
	dir := t.TempDir()
	writeFile(t, filepath.Join(dir, "main.go"), "package main\n")
	writeFile(t, filepath.Join(dir, "go.mod"), "module example\n")
	writeFile(t, filepath.Join(dir, "go.sum"), "\n")
	writeFile(t, filepath.Join(dir, "notes.txt"), "not a source\n")
	writeFile(t, filepath.Join(dir, "sub", "window.go"), "package sub\n")
	writeFile(t, filepath.Join(dir, ".hidden", "build.go"), "package hidden\n")
	writeFile(t, filepath.Join(dir, "vendor", "dep", "dep.go"), "package dep\n")
	writeFile(t, filepath.Join(dir, "testdata", "example.go"), "package testdata\n")

	files, err := scan(dir)
	if err != nil {
		t.Fatalf("scan: %v", err)
	}
	got := sortedKeys(files)
	want := []string{
		filepath.Join(dir, "go.mod"),
		filepath.Join(dir, "go.sum"),
		filepath.Join(dir, "main.go"),
		filepath.Join(dir, "sub", "window.go"),
	}
	if !equal(got, want) {
		t.Errorf("scan found %q, want %q", got, want)
	}
}

func TestChangesReportsAddedModifiedAndRemoved(t *testing.T) {
	dir := t.TempDir()
	modified := filepath.Join(dir, "main.go")
	removed := filepath.Join(dir, "old.go")
	added := filepath.Join(dir, "new.go")
	writeFile(t, modified, "package main\n")
	writeFile(t, removed, "package main\n")
	before, err := scan(dir)
	if err != nil {
		t.Fatalf("scan: %v", err)
	}
	if got := changes(before, before); len(got) != 0 {
		t.Fatalf("changes of a walk with itself = %q, want none", got)
	}

	writeFile(t, modified, "package main\n\nfunc main() {}\n")
	later := time.Now().Add(time.Second)
	if err := os.Chtimes(modified, later, later); err != nil {
		t.Fatal(err)
	}
	writeFile(t, added, "package main\n")
	if err := os.Remove(removed); err != nil {
		t.Fatal(err)
	}
	now, err := scan(dir)
	if err != nil {
		t.Fatalf("scan: %v", err)
	}
	got := changes(before, now)
	want := []string{added, modified, removed}
	sort.Strings(want)
	if !equal(got, want) {
		t.Errorf("changes = %q, want %q", got, want)
	}
}

func TestScanOfAMissingDirectory(t *testing.T) {
	if _, err := scan(filepath.Join(t.TempDir(), "absent")); err == nil {
		t.Fatal("scan of a directory that does not exist reported no error")
	}
}

// writeFile writes a file of a test, making the directories on the way.
func writeFile(t *testing.T, path, content string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(content), 0o600); err != nil {
		t.Fatal(err)
	}
}

// sortedKeys returns the paths of a walk, sorted.
func sortedKeys(files map[string]stamp) []string {
	paths := make([]string, 0, len(files))
	for path := range files {
		paths = append(paths, path)
	}
	sort.Strings(paths)
	return paths
}

// equal reports whether two sorted path lists are the same.
func equal(a, b []string) bool {
	if len(a) != len(b) {
		return false
	}
	for i := range a {
		if a[i] != b[i] {
			return false
		}
	}
	return true
}
