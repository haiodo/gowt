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

// check compares the sets with docs/img and returns the missing sets: the
// absent files of each set that has at least one.
func check(root string, sets []set) (missing []string) {
	for _, s := range sets {
		var absent []string
		for _, os := range osLabels {
			file := filepath.Join("docs/img", s.base+"-"+os+".png")
			if !exists(filepath.Join(root, file)) {
				absent = append(absent, file)
			}
		}
		if len(absent) > 0 {
			missing = append(missing, s.example+": "+strings.Join(absent, ", "))
		}
	}
	return missing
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
	missing := check(root, sets)

	if len(missing) > 0 {
		fmt.Fprintln(os.Stderr, "examples without screenshots in docs/img:")
		for _, s := range missing {
			fmt.Fprintln(os.Stderr, "  "+s)
		}
		os.Exit(1)
	}
	fmt.Printf("docs/img: %d sets x %d OS - all present\n", len(sets), len(osLabels))
}
