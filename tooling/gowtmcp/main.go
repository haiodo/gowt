// Command gowt-mcp serves a gowt app to an MCP client: snapshot, act, settle, jobs, dialogs, shot
// and state over stdio. It lives in its own module so the app and the library do not depend on the
// MCP SDK.
//
//	gowt-mcp --app ./bin/qaapp        # build the app with -tags gowtqa; the server starts it
//	gowt-mcp --attach /tmp/q123/s     # or drive a QA build that already runs
//
// The app is the same QA server package qa/qatest drives; the protocol is spoken by qa/client.
package main

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"io"
	"os"
	"os/signal"

	"github.com/modelcontextprotocol/go-sdk/mcp"
)

// version is the Implementation version an MCP client sees.
const version = "0.1.0"

const usage = `usage: gowt-mcp (--app <binary> | --attach <socket>)

  --app <binary>     start this QA build of the app (go build -tags gowtqa) with its own socket,
                     data directory and log, and stop it when the MCP client goes away
  --attach <socket>  drive a QA build that already listens on this socket

The server speaks MCP over stdin and stdout.
`

func main() {
	opts, err := parseOptions(os.Args[1:])
	if err != nil {
		fmt.Fprintln(os.Stderr, "gowt-mcp:", err)
		fmt.Fprint(os.Stderr, usage)
		os.Exit(2)
	}
	if err := run(context.Background(), opts); err != nil {
		fmt.Fprintln(os.Stderr, "gowt-mcp:", err)
		os.Exit(1)
	}
}

// options say which app the server drives: the one it starts, or the one it attaches to.
type options struct {
	app    string // --app: a binary to start
	attach string // --attach: the socket of a running app
}

// parseOptions reads the command line: exactly one of --app and --attach, nothing else.
func parseOptions(args []string) (options, error) {
	fs := flag.NewFlagSet("gowt-mcp", flag.ContinueOnError)
	fs.SetOutput(io.Discard)
	app := fs.String("app", "", "QA build of the app to start")
	attach := fs.String("attach", "", "socket of a running QA build")
	if err := fs.Parse(args); err != nil {
		return options{}, err
	}
	opts := options{app: *app, attach: *attach}
	switch {
	case opts.app != "" && opts.attach != "":
		return options{}, errors.New("give one of --app and --attach, not both")
	case opts.app == "" && opts.attach == "":
		return options{}, errors.New("give one of --app and --attach")
	case fs.NArg() > 0:
		return options{}, fmt.Errorf("unexpected arguments %q", fs.Args())
	}
	return opts, nil
}

// run connects to the app and serves MCP over stdio until the client disconnects or interrupts.
func run(ctx context.Context, opts options) error {
	var a *app
	var err error
	if opts.app != "" {
		a, err = launch(opts.app)
	} else {
		a, err = attach(opts.attach)
	}
	if err != nil {
		return err
	}
	defer a.stop()

	ctx, stop := signal.NotifyContext(ctx, os.Interrupt)
	defer stop()
	return newServer(a).Run(ctx, &mcp.StdioTransport{})
}
