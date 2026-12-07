package qatest

import (
	"encoding/json"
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

// session is one running QA build of the app and the connection to it.
type session struct {
	cmd      *exec.Cmd
	exited   chan struct{}
	dir      string // data directory and app.log live here
	sockDir  string // the socket, in a directory with a short path
	data     string // the app's data directory
	c        *client.Client
	startAt  time.Time
	snapshot []byte // the document the app restored at startup, if any
}

const launchTimeout = 30 * time.Second

// snapshotFile sits in the app's private data directory and holds the document qatest.StartFrom sets;
// the app reads it from GOWT_QA_SNAPSHOT and never has to know the name.
const snapshotFile = "qatest-snapshot.json"

func launch(binary string, args []string, snapshot []byte) (*session, error) {
	bin, err := filepath.Abs(binary)
	if err != nil {
		return nil, err
	}
	dir, err := os.MkdirTemp("", "gowtqa")
	if err != nil {
		return nil, err
	}
	sockDir, err := shortDir()
	if err != nil {
		os.RemoveAll(dir)
		return nil, err
	}
	sock, data, logPath := filepath.Join(sockDir, "s"), filepath.Join(dir, "data"), filepath.Join(dir, "app.log")
	if err := os.Mkdir(data, 0o700); err != nil {
		return nil, err
	}
	logf, err := os.Create(logPath)
	if err != nil {
		return nil, err
	}
	defer logf.Close()
	cmd := exec.Command(bin, args...)
	cmd.Env = append(os.Environ(), qa.EnvSocket+"="+sock, qa.EnvData+"="+data)
	if len(snapshot) > 0 {
		path := filepath.Join(data, snapshotFile)
		if err := os.WriteFile(path, snapshot, 0o600); err != nil {
			return nil, fmt.Errorf("write the snapshot: %w", err)
		}
		cmd.Env = append(cmd.Env, qa.EnvSnapshot+"="+path)
	}
	cmd.Stdout, cmd.Stderr = logf, logf
	if err := cmd.Start(); err != nil {
		return nil, fmt.Errorf("start %s: %w", bin, err)
	}
	s := &session{cmd: cmd, exited: make(chan struct{}), dir: dir, sockDir: sockDir, data: data, startAt: time.Now(), snapshot: snapshot}
	go func() { cmd.Wait(); close(s.exited) }()
	opts := client.Options{LogPath: logPath, Exited: s.exited}
	deadline := time.Now().Add(launchTimeout)
	for {
		select {
		case <-s.exited:
			return nil, fmt.Errorf("%s exited before answering ping (%v)\n%s", bin, cmd.ProcessState, client.LogTail(logPath))
		default:
		}
		if s.c == nil {
			if c, err := client.Dial(sock, opts); err == nil {
				s.c = c
			}
		}
		if s.c != nil {
			if _, err := s.call("ping", nil, 5*time.Second); err == nil {
				return s, nil
			}
		}
		if time.Now().After(deadline) {
			s.stop()
			return nil, fmt.Errorf("%s did not answer ping in %v\n%s", bin, launchTimeout, client.LogTail(logPath))
		}
		time.Sleep(50 * time.Millisecond)
	}
}

// maxSockPath is what fits in sockaddr_un.sun_path of macOS (104 with the terminating zero) and
// Linux (108), with a margin.
const maxSockPath = 100

// shortDir makes a private directory whose socket path fits the unix limit. TMPDIR alone does not
// always: on macOS it is a long /var/folders path, and a CI may set it much longer. Windows falls
// back to a loopback port when the app cannot bind, so any directory does there.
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
	return "", fmt.Errorf("qatest: no directory for the app's socket with a path under %d bytes (unix socket limit); tried %s", maxSockPath, strings.Join(tried, ", "))
}

// call sends one command to the app and waits for its answer.
func (s *session) call(cmd string, args any, timeout time.Duration) (json.RawMessage, error) {
	return s.c.Call(cmd, args, timeout)
}

// broken is the error that ended the connection, if any; a test that sees one gets a fresh app.
func (s *session) broken() error {
	if s.c == nil {
		return nil
	}
	return s.c.Broken()
}

// commandLog is the commands this session sent, for the artifacts of a failed test.
func (s *session) commandLog() string {
	if s.c == nil {
		return ""
	}
	return s.c.Log()
}

// stop asks the app to quit, kills it after a grace period and removes its directory unless
// GOWT_QA_KEEP is set.
func (s *session) stop() {
	if s.c != nil && s.c.Broken() == nil {
		s.call("quit", nil, 2*time.Second)
	}
	select {
	case <-s.exited:
	case <-time.After(5 * time.Second):
		s.cmd.Process.Kill()
		<-s.exited
	}
	if s.c != nil {
		s.c.Close()
	}
	if os.Getenv(qa.EnvKeep) == "" {
		os.RemoveAll(s.dir)
		os.RemoveAll(s.sockDir)
	}
}
