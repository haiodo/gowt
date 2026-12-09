package main

import (
	"fmt"
	"go/ast"
	"go/token"
	"go/types"
	"io"
	"path/filepath"
	"sort"
	"strconv"

	"golang.org/x/tools/go/packages"
)

// webviewPath is the package whose Handle registrations the generator reads; only its function is
// a page command, so a same-named function elsewhere stays out.
const webviewPath = "github.com/haiodo/gowt/webview"

// command is one webview.Handle[T, R] registration: the page calls invoke(name, args) with T's
// fields and gets R back.
type command struct {
	name  string
	args  types.Type
	reply types.Type
}

// generate returns the .d.ts of the package in dir; command is the line recorded in the header and
// warn hears about the calls and types the generator cannot read.
func generate(dir, command string, warn io.Writer) ([]byte, error) {
	pkg, err := load(dir)
	if err != nil {
		return nil, err
	}
	cmds, err := registrations(pkg, warn)
	if err != nil {
		return nil, err
	}
	if len(cmds) == 0 {
		return nil, fmt.Errorf("%s: no webview.Handle[T, R] registration", pkg.PkgPath)
	}
	return emit(cmds, command, warn), nil
}

// load reads the package in dir with the syntax and the types of the package and of everything it
// imports: the type arguments of a Handle call are types, and a struct interface needs the fields
// of a type of another package too.
func load(dir string) (*packages.Package, error) {
	abs, err := filepath.Abs(dir)
	if err != nil {
		return nil, err
	}
	pkgs, err := packages.Load(&packages.Config{
		Mode: packages.NeedTypes | packages.NeedTypesInfo | packages.NeedSyntax | packages.NeedDeps,
		Dir:  abs,
	}, ".")
	if err != nil {
		return nil, err
	}
	if len(pkgs) != 1 {
		return nil, fmt.Errorf("%s: %d packages, want one", dir, len(pkgs))
	}
	pkg := pkgs[0]
	// A package that does not type-check has no trustworthy registrations: its calls and its type
	// arguments may be wrong in ways the generator cannot see.
	var bad []string
	packages.Visit(pkgs, nil, func(p *packages.Package) {
		for _, e := range p.Errors {
			bad = append(bad, e.Error())
		}
	})
	if len(bad) > 0 {
		return nil, fmt.Errorf("%s does not type-check: %v", pkg.PkgPath, bad)
	}
	if pkg.TypesInfo == nil || len(pkg.Syntax) == 0 {
		return nil, fmt.Errorf("%s: no syntax was loaded", pkg.PkgPath)
	}
	return pkg, nil
}

// registrations returns the typed Handle calls of pkg sorted by command name. A call anywhere in the
// package counts, a closure or a helper function too; one whose name is not a string literal is
// skipped, because a name the generator would have to guess is worse than a warning.
func registrations(pkg *packages.Package, warn io.Writer) ([]command, error) {
	var (
		cmds []command
		seen = map[string]bool{}
	)
	for _, file := range pkg.Syntax {
		var walkErr error
		ast.Inspect(file, func(n ast.Node) bool {
			if walkErr != nil {
				return false
			}
			call, ok := n.(*ast.CallExpr)
			if !ok {
				return true
			}
			cmd, ok, err := registration(pkg, call, warn)
			if err != nil {
				walkErr = err
				return false
			}
			if !ok {
				return true
			}
			if seen[cmd.name] {
				warnf(warn, "%s: command %q is registered more than once; the first one is used",
					pkg.Fset.Position(call.Pos()), cmd.name)
				return true
			}
			seen[cmd.name] = true
			cmds = append(cmds, cmd)
			return true
		})
		if walkErr != nil {
			return nil, walkErr
		}
	}
	sort.Slice(cmds, func(i, j int) bool { return cmds[i].name < cmds[j].name })
	return cmds, nil
}

// registration reads one call as a page command; ok is false when the call is not a Handle one.
func registration(pkg *packages.Package, call *ast.CallExpr, warn io.Writer) (cmd command, ok bool, err error) {
	id := handleID(pkg.TypesInfo, call)
	if id == nil {
		return command{}, false, nil
	}
	inst, ok := pkg.TypesInfo.Instances[id]
	if !ok || inst.TypeArgs == nil || inst.TypeArgs.Len() != 2 {
		return command{}, false, fmt.Errorf("%s: cannot read the type arguments of Handle",
			pkg.Fset.Position(call.Pos()))
	}
	if len(call.Args) != 3 {
		return command{}, false, fmt.Errorf("%s: Handle takes a view, a name and a function",
			pkg.Fset.Position(call.Pos()))
	}
	lit, ok := call.Args[1].(*ast.BasicLit)
	if !ok || lit.Kind != token.STRING {
		warnf(warn, "%s: the command name is not a string literal; the command is skipped",
			pkg.Fset.Position(call.Pos()))
		return command{}, false, nil
	}
	name, err := strconv.Unquote(lit.Value)
	if err != nil {
		return command{}, false, fmt.Errorf("%s: %w", pkg.Fset.Position(call.Pos()), err)
	}
	return command{name: name, args: inst.TypeArgs.At(0), reply: inst.TypeArgs.At(1)}, true, nil
}

// handleID returns the identifier of a call to webview.Handle, or nil when the call is another
// one: both webview.Handle(w, name, fn) and webview.Handle[T, R](w, name, fn) end at the same
// selector, while the method WebView.Handle has the same name and no type arguments.
func handleID(info *types.Info, call *ast.CallExpr) *ast.Ident {
	fun := call.Fun
	switch f := call.Fun.(type) {
	case *ast.IndexExpr:
		fun = f.X
	case *ast.IndexListExpr:
		fun = f.X
	}
	sel, ok := fun.(*ast.SelectorExpr)
	if !ok {
		return nil
	}
	fn, ok := info.Uses[sel.Sel].(*types.Func)
	if !ok || fn.Name() != "Handle" || fn.Pkg() == nil || fn.Pkg().Path() != webviewPath {
		return nil
	}
	if sig, ok := fn.Type().(*types.Signature); !ok || sig.Recv() != nil {
		return nil
	}
	return sel.Sel
}

// warnf writes one generator note to warn, which is stderr in a run and a buffer in a test.
func warnf(warn io.Writer, format string, args ...any) {
	fmt.Fprintf(warn, "gowttypes: "+format+"\n", args...)
}
