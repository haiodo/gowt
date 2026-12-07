// Command gowt-dev runs a gowt app while it is written: it watches the app's sources, rebuilds on a
// change, asks the running app for a snapshot, stops it and starts the new build with that snapshot,
// so the window comes back in place. A build that fails prints the compiler's output and leaves the
// running app alone; the next change tries again.
//
//	gowt-dev                     # the app in the current directory
//	gowt-dev ./examples/qa       # another app
//	gowt-dev -bin ./bin/app .    # keep the build where the app is usually built
//
// The app is built with -tags gowtqa and started with GOWT_QA_SOCKET and GOWT_QA_DATA, and from the
// second start on with GOWT_QA_SNAPSHOT: package gowt serves the QA protocol in that build, and a QA
// build opens its windows without taking the focus (qaQuiet, qaNoActivate), so a restart does not
// pull the user out of what they are doing. What puts the window back in place is a gowt.Remember on
// it: only remembered widgets are in a snapshot.
package main

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"io"
	"os"
	"os/signal"
	"path/filepath"
	"strings"
	"time"
)

func main() {
	opts, err := parseOptions(os.Args[1:])
	if err != nil {
		fmt.Fprintln(os.Stderr, "gowt-dev:", err)
		fmt.Fprint(os.Stderr, usage)
		os.Exit(2)
	}
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt)
	defer stop()
	if err := run(ctx, opts, os.Stderr); err != nil {
		fmt.Fprintln(os.Stderr, "gowt-dev:", err)
		os.Exit(1)
	}
}

const usage = `usage: gowt-dev [flags] [app dir]

  app dir          the app to run, "." by default

  -bin <path>      the binary the loop builds and starts, <app dir>/gowt-dev-app by default
  -tags <a,b>      extra build tags after gowtqa, for example -tags debugctx
  -interval <dur>  how often the sources are walked for a change, 300ms by default

The app is built with -tags gowtqa and runs as a QA build. A gowt.Remember on its window is what
lets the window come back in place.
`

// options are the flags of one run: which app, where its build goes, and how often the sources are
// looked at.
type options struct {
	dir      string        // the app's directory: "go build" runs there, its sources are watched
	bin      string        // the binary every build writes; "" means <dir>/gowt-dev-app
	tags     []string      // extra build tags, after gowtqa
	interval time.Duration // how often the sources are walked for a change
}

// parseOptions reads the command line: flags, then at most one directory.
func parseOptions(args []string) (options, error) {
	fs := flag.NewFlagSet("gowt-dev", flag.ContinueOnError)
	fs.SetOutput(io.Discard)
	bin := fs.String("bin", "", "the binary the loop builds and starts")
	tags := fs.String("tags", "", "extra build tags after gowtqa")
	interval := fs.Duration("interval", defaultInterval, "how often the sources are walked")
	if err := fs.Parse(args); err != nil {
		return options{}, err
	}
	opts := options{dir: ".", bin: *bin, interval: *interval}
	switch fs.NArg() {
	case 0:
	case 1:
		opts.dir = fs.Arg(0)
	default:
		return options{}, fmt.Errorf("unexpected arguments %q", fs.Args()[1:])
	}
	if opts.dir == "" {
		return options{}, errors.New("the app dir is empty")
	}
	if opts.interval <= 0 {
		return options{}, fmt.Errorf("-interval must be positive, got %v", *interval)
	}
	for _, tag := range strings.Split(*tags, ",") {
		if tag = strings.TrimSpace(tag); tag != "" {
			opts.tags = append(opts.tags, tag)
		}
	}
	return opts, nil
}

// runner is one development session: the app, the binary every build writes, and the private
// directory the run owns - the socket, the data directory, the log and the snapshot.
type runner struct {
	dir      string
	bin      string
	tags     []string
	interval time.Duration
	runDir   string // data, app.log and snapshot.json; removed on exit
	sockDir  string // the socket, in a directory whose path fits a unix socket
	sock     string
	logPath  string
	snapPath string
	app      *process // what runs now, nil between a stop and the next start
	hinted   bool     // the snapshot held no window state once, and the hint was printed
}

// run is the development loop: it builds and starts the app, then for every change of a source file
// snapshots what runs, stops it, builds again and starts the new build with the snapshot. It
// returns nil when ctx is cancelled, once the app is stopped and the run's directories are gone.
func run(ctx context.Context, opts options, out io.Writer) error {
	dir, err := filepath.Abs(opts.dir)
	if err != nil {
		return err
	}
	info, err := os.Stat(dir)
	if err != nil {
		return err
	}
	if !info.IsDir() {
		return fmt.Errorf("%s is not a directory", dir)
	}
	bin := opts.bin
	if bin == "" {
		bin = filepath.Join(dir, "gowt-dev-app")
	} else if bin, err = filepath.Abs(bin); err != nil {
		return err
	}
	r, err := newRunner(dir, bin, opts)
	if err != nil {
		return err
	}
	defer r.cleanup()

	before, err := scan(r.dir)
	if err != nil {
		return err
	}
	r.firstStart(ctx, out)
	tick := time.NewTicker(r.interval)
	defer tick.Stop()
	for {
		select {
		case <-ctx.Done():
			return nil
		case <-tick.C:
			// The change is counted from the walk that finds it: a file saved between two ticks
			// is reported no earlier than the tick after it.
			change := time.Now()
			now, err := scan(r.dir)
			if err != nil {
				fmt.Fprintf(out, "gowt-dev: %v\n", err)
				continue
			}
			changed := changes(before, now)
			before = now
			if len(changed) > 0 {
				r.cycle(ctx, out, change)
			}
		}
	}
}

// newRunner makes the private directories of one run: the data directory the app writes instead of
// the user's own, the log, the snapshot file, and the socket.
func newRunner(dir, bin string, opts options) (*runner, error) {
	runDir, err := os.MkdirTemp("", "gowtdev")
	if err != nil {
		return nil, err
	}
	r := &runner{dir: dir, bin: bin, tags: opts.tags, interval: opts.interval, runDir: runDir,
		logPath: filepath.Join(runDir, "app.log"), snapPath: filepath.Join(runDir, "snapshot.json")}
	if err := os.Mkdir(filepath.Join(runDir, "data"), 0o700); err != nil {
		os.RemoveAll(runDir)
		return nil, err
	}
	if r.sockDir, err = shortDir(); err != nil {
		os.RemoveAll(runDir)
		return nil, err
	}
	r.sock = filepath.Join(r.sockDir, "s")
	return r, nil
}

// firstStart builds the app and starts it without a snapshot: there is no state to keep yet. A build
// that fails leaves nothing running, and the next change builds again.
func (r *runner) firstStart(ctx context.Context, out io.Writer) {
	change := time.Now()
	buildOut, err := build(r.dir, r.bin, r.tags)
	built := time.Now()
	if err != nil {
		writeOutput(out, buildOut)
		fmt.Fprintln(out, budget{change: change, built: built}.buildFailed(false))
		return
	}
	ready := r.launch(ctx, out, "")
	if ready.IsZero() {
		return
	}
	fmt.Fprintln(out, budget{change: change, built: built, ready: ready}.startLine())
}

// cycle turns one change of the sources into the new window: it builds first, so that a build that
// fails leaves the running app alone, then snapshots what runs, stops it and starts the new build.
func (r *runner) cycle(ctx context.Context, out io.Writer, change time.Time) {
	buildOut, err := build(r.dir, r.bin, r.tags)
	built := time.Now()
	if err != nil {
		writeOutput(out, buildOut)
		fmt.Fprintln(out, budget{change: change, built: built}.buildFailed(r.app != nil))
		return
	}
	snapshot := r.snapshot(out)
	r.stop()
	ready := r.launch(ctx, out, snapshot)
	if ready.IsZero() {
		return
	}
	fmt.Fprintln(out, budget{change: change, built: built, ready: ready}.line())
}

// writeOutput prints what a command wrote, with a final newline when it left one out.
func writeOutput(out io.Writer, text string) {
	if text == "" {
		return
	}
	fmt.Fprint(out, text)
	if !strings.HasSuffix(text, "\n") {
		fmt.Fprintln(out)
	}
}

// cleanup stops the app and removes the directories of the run.
func (r *runner) cleanup() {
	r.stop()
	if r.runDir != "" {
		os.RemoveAll(r.runDir)
		r.runDir = ""
	}
	if r.sockDir != "" {
		os.RemoveAll(r.sockDir)
		r.sockDir = ""
	}
}
