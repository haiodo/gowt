package main

// The watcher polls the app's sources: every interval it walks the directory for the Go files of the
// build and the module files, stamps them, and reports the paths that differ from the walk before.
//
// A filesystem notification library (fsnotify) would report a save sooner, but it costs a dependency
// and a syscall interface per OS - kqueue on macOS with a descriptor per watched directory, FSEvents,
// ReadDirectoryChangesW on Windows - for a directory that holds a few dozen Go files and is walked
// in about a millisecond. The poll keeps this tool to the Go toolchain and qa/client.

import (
	"io/fs"
	"path/filepath"
	"sort"
	"strings"
	"time"
)

// stamp is what the watcher keeps of one source file: the size together with the modification time,
// since a filesystem may write both within the resolution of its timestamps.
type stamp struct {
	mod  time.Time
	size int64
}

// watched reports whether path takes part in the app's build: a Go source, or go.mod and go.sum.
func watched(path string) bool {
	base := filepath.Base(path)
	if base == "go.mod" || base == "go.sum" {
		return true
	}
	return strings.HasSuffix(base, ".go")
}

// skipped reports whether the go tool ignores a directory of that name: it skips "." and "_" names
// and testdata, and vendor holds the packages the app does not edit.
func skipped(name string) bool {
	return name == "vendor" || name == "testdata" ||
		strings.HasPrefix(name, ".") || strings.HasPrefix(name, "_")
}

// scan walks dir and returns the stamp of every source file under it, by path.
func scan(dir string) (map[string]stamp, error) {
	files := map[string]stamp{}
	err := filepath.WalkDir(dir, func(path string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if d.IsDir() {
			if path != dir && skipped(d.Name()) {
				return filepath.SkipDir
			}
			return nil
		}
		if !d.Type().IsRegular() || !watched(path) {
			return nil
		}
		info, err := d.Info()
		if err != nil {
			return err
		}
		files[path] = stamp{mod: info.ModTime(), size: info.Size()}
		return nil
	})
	if err != nil {
		return nil, err
	}
	return files, nil
}

// changes returns the paths that differ between two walks, sorted: added, modified and removed.
func changes(before, now map[string]stamp) []string {
	var paths []string
	for path, s := range now {
		if old, ok := before[path]; !ok || old != s {
			paths = append(paths, path)
		}
	}
	for path := range before {
		if _, ok := now[path]; !ok {
			paths = append(paths, path)
		}
	}
	sort.Strings(paths)
	return paths
}
