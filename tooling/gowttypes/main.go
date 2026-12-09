// Command gowttypes writes the page's TypeScript declarations from the typed command registrations
// of a gowt app: one interface per type a webview.Handle[T, R] call uses, the map of the commands,
// the invoke overloads of each command, and window.gowt with its declare global.
//
// The tool is a module of its own, like tooling/gowtmcp and tooling/gowtdev, so that
// golang.org/x/tools/go/packages never enters the dependencies of the library or of an app. `go run`
// therefore runs it from its own directory:
//
//	cd tooling/gowttypes
//	go run . -dir ../../examples/hybrid -out ../../examples/hybrid/page/gowt.d.ts
package main

import (
	"errors"
	"flag"
	"fmt"
	"io"
	"os"
	"strings"
)

const usage = `usage: gowttypes -dir <package dir> -out <file.ts>

  -dir <dir>   the directory of the app's package, the one that calls webview.Handle[T, R]
  -out <file>  the .d.ts to write, beside the page's script

A package with no webview.Handle[T, R] registration is an error, and no file is written then.
`

func main() {
	opts, err := parseOptions(os.Args[1:])
	if err != nil {
		fmt.Fprintln(os.Stderr, "gowttypes:", err)
		fmt.Fprint(os.Stderr, usage)
		os.Exit(2)
	}
	if err := run(opts, os.Stderr); err != nil {
		fmt.Fprintln(os.Stderr, "gowttypes:", err)
		os.Exit(1)
	}
}

// options are the flags of one run: the package to read and the file to write.
type options struct {
	dir     string // -dir: the directory of the app's package
	out     string // -out: the .d.ts to write
	command string // the flags as they were given, recorded in the file's header
}

// parseOptions reads the command line: -dir and -out, both needed, nothing else.
func parseOptions(args []string) (options, error) {
	fs := flag.NewFlagSet("gowttypes", flag.ContinueOnError)
	fs.SetOutput(io.Discard)
	dir := fs.String("dir", "", "the directory of the package to read")
	out := fs.String("out", "", "the .d.ts to write")
	if err := fs.Parse(args); err != nil {
		return options{}, err
	}
	if *dir == "" || *out == "" {
		return options{}, errors.New("both -dir and -out are needed")
	}
	if fs.NArg() > 0 {
		return options{}, fmt.Errorf("unexpected argument %q", fs.Arg(0))
	}
	return options{dir: *dir, out: *out, command: "gowttypes " + strings.Join(args, " ")}, nil
}

// run writes the page's types for the package in opts.dir; a package without a typed registration
// fails before the file is touched, so it leaves no empty .d.ts behind.
func run(opts options, warn io.Writer) error {
	text, err := generate(opts.dir, opts.command, warn)
	if err != nil {
		return err
	}
	return os.WriteFile(opts.out, text, 0o644)
}
