package main

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"time"

	"github.com/haiodo/gowt/qa"
	"github.com/haiodo/gowt/qa/client"
)

// app is the QA app the tools drive: a process this server started with --app, or one it attached
// to with --attach. Only a started process is stopped and has its directories removed.
type app struct {
	conn    *client.Client
	cmd     *exec.Cmd
	exited  chan struct{}
	dir     string // the app's data directory and app.log
	sockDir string // the socket, in a directory whose path fits a unix socket
	sock    string
	logPath string
	origin  string // how a session names the app: the --app path, or the --attach socket
	binary  string // the absolute binary of an app this server started; "" when attached
}

const (
	// callTimeout bounds a command that carries no time of its own; the server inside the app
	// gives up on the UI thread after 10 s and settle after 5 s.
	callTimeout = 15 * time.Second
	// pingTimeout bounds the answer of an app that may still be starting.
	pingTimeout = 5 * time.Second
	// launchTimeout is how long a started app may take to answer ping.
	launchTimeout = 30 * time.Second
	// exitWait is how long a stopped app may take to go after "quit".
	exitWait = 5 * time.Second
)

// attach connects to the QA server of an app that already runs.
func attach(sock string) (*app, error) {
	hint := fmt.Sprintf("is a QA build (go build -tags gowtqa) listening there with %s set?", qa.EnvSocket)
	c, err := client.Dial(sock, client.Options{})
	if err != nil {
		return nil, fmt.Errorf("attach %s: %w: %s", sock, err, hint)
	}
	a := &app{conn: c, sock: sock, origin: sock}
	if _, err := a.call("ping", nil, pingTimeout); err != nil {
		c.Close()
		return nil, fmt.Errorf("attach %s: %w: %s", sock, err, hint)
	}
	return a, nil
}

// launch starts a QA build of the app with its own socket, data directory and log, and waits until
// it answers ping.
func launch(binary string) (*app, error) {
	bin, err := filepath.Abs(binary)
	if err != nil {
		return nil, err
	}
	dir, err := os.MkdirTemp("", "gowtmcp")
	if err != nil {
		return nil, err
	}
	cleanup := func() { os.RemoveAll(dir) }
	sockDir, err := shortDir()
	if err != nil {
		cleanup()
		return nil, err
	}
	data := filepath.Join(dir, "data")
	if err := os.Mkdir(data, 0o700); err != nil {
		cleanup()
		os.RemoveAll(sockDir)
		return nil, err
	}
	logPath := filepath.Join(dir, "app.log")
	logf, err := os.Create(logPath)
	if err != nil {
		cleanup()
		os.RemoveAll(sockDir)
		return nil, err
	}
	sock := filepath.Join(sockDir, "s")
	cmd := exec.Command(bin)
	cmd.Env = append(os.Environ(), qa.EnvSocket+"="+sock, qa.EnvData+"="+data)
	cmd.Stdout, cmd.Stderr = logf, logf
	err = cmd.Start()
	logf.Close()
	if err != nil {
		cleanup()
		os.RemoveAll(sockDir)
		return nil, fmt.Errorf("start %s: %w", bin, err)
	}
	a := &app{cmd: cmd, exited: make(chan struct{}), dir: dir, sockDir: sockDir, sock: sock, logPath: logPath, origin: binary, binary: bin}
	go func() {
		cmd.Wait()
		close(a.exited)
	}()
	opts := client.Options{LogPath: logPath, Exited: a.exited}
	deadline := time.Now().Add(launchTimeout)
	for {
		select {
		case <-a.exited:
			msg := fmt.Sprintf("%s exited before answering ping (%v)", bin, cmd.ProcessState)
			tail := strings.TrimSpace(client.LogTail(logPath))
			a.stop()
			if tail != "" {
				msg += "\n" + tail
			}
			return nil, errors.New(msg)
		default:
		}
		if a.conn == nil {
			if c, err := client.Dial(sock, opts); err == nil {
				a.conn = c
			}
		}
		if a.conn != nil {
			if _, err := a.call("ping", nil, pingTimeout); err == nil {
				return a, nil
			}
		}
		if time.Now().After(deadline) {
			msg := fmt.Sprintf("%s did not answer the QA protocol in %v; build it with -tags gowtqa", bin, launchTimeout)
			tail := strings.TrimSpace(client.LogTail(logPath))
			a.stop()
			if tail != "" {
				msg += "\n" + tail
			}
			return nil, errors.New(msg)
		}
		time.Sleep(50 * time.Millisecond)
	}
}

// call sends one command to the app and waits for its answer.
func (a *app) call(cmd string, args any, timeout time.Duration) (json.RawMessage, error) {
	if a.conn == nil {
		return nil, errors.New("the app is not connected")
	}
	return a.conn.Call(cmd, args, timeout)
}

// stop asks an app this server started to quit, kills it when it does not, and removes the
// directories of the run. An attached app keeps running; only the connection is closed.
func (a *app) stop() {
	if a.cmd != nil && a.conn != nil && a.conn.Broken() == nil {
		a.conn.Call("quit", nil, 2*time.Second)
	}
	if a.cmd != nil {
		select {
		case <-a.exited:
		case <-time.After(exitWait):
			a.cmd.Process.Kill()
			<-a.exited
		}
	}
	if a.conn != nil {
		a.conn.Close()
		a.conn = nil
	}
	if a.dir != "" {
		os.RemoveAll(a.dir)
		a.dir = ""
	}
	if a.sockDir != "" {
		os.RemoveAll(a.sockDir)
		a.sockDir = ""
	}
}

// maxSockPath is what fits in sockaddr_un.sun_path of macOS (104 with the terminating zero) and
// Linux (108), with a margin; a longer path makes the app fail at bind.
const maxSockPath = 100

// shortDir makes a private directory whose socket path fits the unix limit: TMPDIR alone does not
// always, on macOS it is a long /var/folders path. Windows falls back to a loopback port, so any
// directory does there.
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
