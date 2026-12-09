// Command shotcheck checks that every screenshot the documentation promises
// exists in docs/img at the three OS labels (macos, windows, linux).
//
// The examples that need a set are found, not listed. An examples/<name>
// directory whose main.go calls Run (gowt.Run, or g.Run through an alias)
// opens a window, and docs/screenshots.md promises GOWT_SNAP to exactly those
// programs. So examples/gfxpng (renders a file, no window) and
// examples/controlexample (the translated SWT zoo, no facade main) need no
// set. The catalog writes one image per name of its samples table, and each
// app of examples/apps writes app-<name>-<os>.png.
//
// pendingSets are the examples added since the last docs-shots run (452c352,
// 2026-10-25): none of their three files exists yet, so they pass without a
// set. As soon as one OS of a pending set is in docs/img the whole set is
// required, and an entry whose set is complete is stale and must be removed.
// The five demo examples (chatmock, gfxcanvas, gfxeditor, materialpanel,
// panesoverlay) are re-shot in task 04; the other eleven by the same
// docs-shots run. examples/livereload and examples/hybrid were added after that
// run, and their sets wait for the same re-shoot on all three stands (macOS,
// Windows, Linux).
package main

import (
	"fmt"
	"go/ast"
	"go/parser"
	"go/token"
	"os"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
)

// osLabels are the <os> of docs/img/<name>-<os>.png, the three platforms
// tooling/docs-shots.sh and tooling/docs-shots-vm.sh shoot.
var osLabels = []string{"macos", "windows", "linux"}

var pendingSets = map[string]bool{
	"examples/booker":        true,
	"examples/chatmock":      true,
	"examples/circledraw":    true,
	"examples/counter":       true,
	"examples/gfxcanvas":     true,
	"examples/gfxeditor":     true,
	"examples/hybrid":        true,
	"examples/livereload":    true,
	"examples/materialpanel": true,
	"examples/openfiles":     true,
	"examples/panesoverlay":  true,
	"examples/print":         true,
	"examples/puzzle":        true,
	"examples/quit":          true,
	"examples/rex":           true,
	"examples/tempconv":      true,
	"examples/timer":         true,
}

// set is one group of screenshots: the example (repository path) that must
// have the files docs/img/<base>-<os>.png.
type set struct {
	example string
	base    string
}

// callsRun reports whether the Go file at path calls Run: gowt.Run or an
// alias such as g.Run. It is the signal that a program opens a window and
// honours GOWT_SNAP.
func callsRun(path string) (bool, error) {
	f, err := parser.ParseFile(token.NewFileSet(), path, nil, 0)
	if err != nil {
		return false, err
	}
	found := false
	ast.Inspect(f, func(n ast.Node) bool {
		call, ok := n.(*ast.CallExpr)
		if !ok {
			return true
		}
		switch fun := call.Fun.(type) {
		case *ast.Ident:
			found = found || fun.Name == "Run"
		case *ast.SelectorExpr:
			found = found || fun.Sel.Name == "Run"
		}
		return !found
	})
	return found, nil
}

// catalogSamples returns the names of examples/catalog/main.go's samples
// table, in table order.
func catalogSamples(path string) ([]string, error) {
	f, err := parser.ParseFile(token.NewFileSet(), path, nil, 0)
	if err != nil {
		return nil, err
	}
	var names []string
	for _, decl := range f.Decls {
		gen, ok := decl.(*ast.GenDecl)
		if !ok || gen.Tok != token.VAR {
			continue
		}
		for _, spec := range gen.Specs {
			value, ok := spec.(*ast.ValueSpec)
			if !ok || len(value.Names) != 1 || value.Names[0].Name != "samples" {
				continue
			}
			lit, ok := value.Values[0].(*ast.CompositeLit)
			if !ok {
				continue
			}
			for _, elt := range lit.Elts {
				sample, ok := elt.(*ast.CompositeLit)
				if !ok || len(sample.Elts) == 0 {
					continue
				}
				name, ok := sample.Elts[0].(*ast.BasicLit)
				if !ok || name.Kind != token.STRING {
					continue
				}
				s, err := strconv.Unquote(name.Value)
				if err != nil {
					continue
				}
				names = append(names, s)
			}
		}
	}
	return names, nil
}

// collect returns the screenshot sets of root: the windowed examples, the
// catalog samples and the apps, sorted by image name.
func collect(root string) ([]set, error) {
	var sets []set
	for _, group := range []struct{ dir, prefix string }{
		{"examples", "example-"},
		{"examples/apps", "app-"},
	} {
		entries, err := os.ReadDir(filepath.Join(root, group.dir))
		if err != nil {
			return nil, err
		}
		for _, entry := range entries {
			name := entry.Name()
			if !entry.IsDir() || name == "internal" {
				continue
			}
			// The catalog's pictures are its samples, not one window.
			if group.dir == "examples" && name == "catalog" {
				continue
			}
			example := group.dir + "/" + name
			opens, err := callsRun(filepath.Join(root, example, "main.go"))
			if os.IsNotExist(err) {
				continue
			}
			if err != nil {
				return nil, err
			}
			if opens {
				sets = append(sets, set{example: example, base: group.prefix + name})
			}
		}
	}

	samples, err := catalogSamples(filepath.Join(root, "examples/catalog/main.go"))
	if err != nil {
		return nil, err
	}
	for _, name := range samples {
		sets = append(sets, set{example: "examples/catalog", base: name})
	}

	sort.Slice(sets, func(i, j int) bool { return sets[i].base < sets[j].base })
	return sets, nil
}

func exists(path string) bool {
	info, err := os.Stat(path)
	return err == nil && !info.IsDir()
}

// check compares the sets with docs/img. It returns the missing sets (all
// absent files, or the absent files of a set that has at least one), the
// pending sets (nothing shot yet, but in the allowlist) and the stale
// allowlist entries (their set is complete, or they are no longer examples
// that need a set).
func check(root string, sets []set, pending map[string]bool) (missing, waiting, stale []string) {
	seen := map[string]bool{}
	for _, s := range sets {
		var absent []string
		for _, os := range osLabels {
			file := filepath.Join("docs/img", s.base+"-"+os+".png")
			if !exists(filepath.Join(root, file)) {
				absent = append(absent, file)
			}
		}
		if len(absent) == 0 {
			continue
		}
		if len(absent) == len(osLabels) && pending[s.example] {
			seen[s.example] = true
			waiting = append(waiting, s.example+" ("+strings.Join(absent, ", ")+")")
			continue
		}
		missing = append(missing, s.example+": "+strings.Join(absent, ", "))
	}
	var keys []string
	for example := range pending {
		keys = append(keys, example)
	}
	sort.Strings(keys)
	for _, example := range keys {
		if !seen[example] {
			stale = append(stale, example)
		}
	}
	return missing, waiting, stale
}

func main() {
	root, err := os.Getwd()
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(2)
	}
	sets, err := collect(root)
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(2)
	}
	missing, waiting, stale := check(root, sets, pendingSets)

	for _, s := range waiting {
		fmt.Println("pending:", s)
	}
	bad := len(missing) > 0 || len(stale) > 0
	if len(missing) > 0 {
		fmt.Fprintln(os.Stderr, "examples without screenshots in docs/img:")
		for _, s := range missing {
			fmt.Fprintln(os.Stderr, "  "+s)
		}
	}
	if len(stale) > 0 {
		fmt.Fprintln(os.Stderr, "stale entries in pendingSets (the set is complete or the example needs no set):")
		for _, s := range stale {
			fmt.Fprintln(os.Stderr, "  "+s)
		}
	}
	if bad {
		os.Exit(1)
	}
	fmt.Printf("docs/img: %d sets x %d OS - all present (%d pending)\n", len(sets), len(osLabels), len(waiting))
}
