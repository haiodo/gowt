package main

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"time"

	"github.com/haiodo/gowt/qa"
	"github.com/haiodo/gowt/qa/client"
)

const (
	// callTimeout bounds a command that carries no time of its own; the server inside the app gives
	// up on the UI thread after 10 s.
	callTimeout = 15 * time.Second
	// pingTimeout bounds the answer of an app that may still be starting.
	pingTimeout = 5 * time.Second
	// launchTimeout is how long a started app may take to answer ping. The build is done by then,
	// so this covers the start alone.
	launchTimeout = 30 * time.Second
	// exitWait is how long a stopped app may take to go after "quit".
	exitWait = 5 * time.Second
	// defaultInterval is how often the sources are walked when -interval is not given.
	defaultInterval = 300 * time.Millisecond
)

// process is one running build: the command, the moment it goes, and the QA client of its socket.
type process struct {
	cmd    *exec.Cmd
	exited chan struct{}
	conn   *client.Client
}

// call sends one command to the app and waits for its answer.
func (p *process) call(cmd string, args any, timeout time.Duration) (json.RawMessage, error) {
	return p.conn.Call(cmd, args, timeout)
}

// launch starts the binary with the snapshot, "" for none, and waits until the app answers ping: the
// server restores the snapshot before it serves, so the answer means the window is up and in place.
// It returns the moment of that answer, or zero with r.app nil when the app did not start, printing
// why; the loop then waits for the next change.
func (r *runner) launch(ctx context.Context, out io.Writer, snapshot string) time.Time {
	logf, err := os.Create(r.logPath)
	if err != nil {
		fmt.Fprintf(out, "gowt-dev: %v; the app was not started\n", err)
		return time.Time{}
	}
	cmd := exec.Command(r.bin)
	cmd.Env = r.appEnv(snapshot)
	cmd.Stdout, cmd.Stderr = logf, logf
	err = cmd.Start()
	logf.Close()
	if err != nil {
		fmt.Fprintf(out, "gowt-dev: start %s: %v\n", r.bin, err)
		return time.Time{}
	}
	p := &process{cmd: cmd, exited: make(chan struct{})}
	go func() {
		cmd.Wait()
		close(p.exited)
	}()
	opts := client.Options{LogPath: r.logPath, Exited: p.exited}
	deadline := time.Now().Add(launchTimeout)
	for {
		select {
		case <-p.exited:
			fmt.Fprintf(out, "gowt-dev: start %s: exited before answering ping (%v)\n%s",
				r.bin, cmd.ProcessState, logTail(r.logPath))
			return time.Time{}
		default:
		}
		if p.conn == nil {
			if c, err := client.Dial(r.sock, opts); err == nil {
				p.conn = c
			}
		}
		if p.conn != nil {
			if _, err := p.conn.Call("ping", nil, pingTimeout); err == nil {
				r.app = p
				return time.Now()
			}
		}
		if time.Now().After(deadline) {
			fmt.Fprintf(out, "gowt-dev: %s did not answer the QA protocol in %v\n%s",
				r.bin, launchTimeout, logTail(r.logPath))
			r.kill(p)
			return time.Time{}
		}
		select {
		case <-ctx.Done():
			r.kill(p)
			return time.Time{}
		case <-time.After(50 * time.Millisecond):
		}
	}
}

// appEnv is the environment of the app: the one of this process without the QA variables of another
// run, plus the socket, the private data directory and, when there is one, the snapshot.
func (r *runner) appEnv(snapshot string) []string {
	env := make([]string, 0, len(os.Environ())+3)
	for _, kv := range os.Environ() {
		if strings.HasPrefix(kv, "GOWT_QA_") {
			continue
		}
		env = append(env, kv)
	}
	env = append(env, qa.EnvSocket+"="+r.sock, qa.EnvData+"="+filepath.Join(r.runDir, "data"))
	if snapshot != "" {
		env = append(env, qa.EnvSnapshot+"="+snapshot)
	}
	return env
}

// snapshot asks the running app for its state document and writes it where the next build reads it.
// Without a running app, or when the app or the file fails, it returns "" and the next build starts
// fresh; the reason is printed.
func (r *runner) snapshot(out io.Writer) string {
	if r.app == nil {
		return ""
	}
	data, err := r.app.call("snapshot", nil, callTimeout)
	if err != nil {
		fmt.Fprintf(out, "gowt-dev: snapshot: %v; the next build starts without one\n", err)
		return ""
	}
	if err := os.WriteFile(r.snapPath, data, 0o600); err != nil {
		fmt.Fprintf(out, "gowt-dev: %v; the next build starts without one\n", err)
		return ""
	}
	if !r.hinted && !hasRemembered(data) {
		r.hinted = true
		fmt.Fprintln(out, "gowt-dev: the snapshot holds no window state; a gowt.Remember on the window is what brings it back in place")
	}
	return r.snapPath
}

// hasRemembered reports whether a snapshot document carries the state of any widget, which is what
// puts a window back in place. A document this tool cannot read counts as one: the app reports it.
func hasRemembered(data []byte) bool {
	var doc struct {
		Remembered map[string]json.RawMessage `json:"remembered"`
	}
	if err := json.Unmarshal(data, &doc); err != nil {
		return true
	}
	return len(doc.Remembered) > 0
}

// stop asks the app to quit, kills it when it does not go within exitWait, and closes the connection.
func (r *runner) stop() {
	p := r.app
	if p == nil {
		return
	}
	r.app = nil
	if p.conn != nil {
		p.conn.Call("quit", nil, 2*time.Second)
	}
	select {
	case <-p.exited:
	case <-time.After(exitWait):
		p.cmd.Process.Kill()
		<-p.exited
	}
	if p.conn != nil {
		p.conn.Close()
		p.conn = nil
	}
}

// kill ends a process that never answered ping, so it never became r.app.
func (r *runner) kill(p *process) {
	if p.conn != nil {
		p.conn.Close()
		p.conn = nil
	}
	if p.cmd.Process != nil {
		p.cmd.Process.Kill()
	}
	<-p.exited
}

// logTail is the last of the app's log, for the line that reports a failure to start.
func logTail(path string) string {
	tail := strings.TrimSpace(client.LogTail(path))
	if tail == "" {
		return ""
	}
	return tail + "\n"
}

// maxSockPath is what fits in sockaddr_un.sun_path of macOS (104 with the terminating zero) and
// Linux (108), with a margin; a longer path makes the app fail at bind.
const maxSockPath = 100

// shortDir makes a private directory whose socket path fits the unix limit, as tooling/gowtmcp does:
// TMPDIR alone does not always, on macOS it is a long /var/folders path. Windows falls back to a
// loopback port, so any directory does there.
func shortDir() (string, error) {
	if runtime.GOOS == "windows" {
		return os.MkdirTemp("", "q")
	}
	var tried []string
	for _, base := range []string{os.Getenv("XDG_RUNTIME_DIR"), "/tmp", os.TempDir()} {
		if base == "" {
			continue
		}
		if len(base)+len("/q123456789/s") > maxSockPath {
			tried = append(tried, base)
			continue
		}
		if d, err := os.MkdirTemp(base, "q"); err == nil {
			return d, nil
		}
		tried = append(tried, base)
	}
	return "", fmt.Errorf("no directory for the app's socket with a path under %d bytes (unix socket limit); tried %s", maxSockPath, strings.Join(tried, ", "))
}
