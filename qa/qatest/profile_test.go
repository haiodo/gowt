package qatest

import (
	"encoding/json"
	"net"
	"os"
	"path/filepath"
	"runtime"
	"sync"
	"testing"

	"github.com/haiodo/gowt/qa"
	"github.com/haiodo/gowt/qa/client"
)

// profileApp is a fake QA app that answers "profile" the way qa/server.go does: it creates the file
// the client names and records what it was asked. It needs no display.
type profileApp struct {
	mu      sync.Mutex
	running string   // the file of the profile being recorded
	files   []string // every file it was asked to write
	stops   int      // how many times a profile was stopped
}

func (a *profileApp) answer(req client.Request) client.Response {
	resp := client.Response{ID: req.ID, OK: true}
	if req.Cmd != "profile" {
		return resp
	}
	var args struct {
		Path string `json:"path"`
		Stop bool   `json:"stop"`
	}
	if err := json.Unmarshal(req.Args, &args); err != nil {
		resp.OK, resp.Error = false, "profile: "+err.Error()
		return resp
	}
	a.mu.Lock()
	defer a.mu.Unlock()
	if args.Stop {
		a.stops++
		resp.Result, _ = json.Marshal(map[string]any{"path": a.running, "ms": 42})
		a.running = ""
		return resp
	}
	a.running = args.Path
	a.files = append(a.files, args.Path)
	if err := os.WriteFile(args.Path, []byte("a cpu profile"), 0o644); err != nil {
		resp.OK, resp.Error = false, "profile: "+err.Error()
		return resp
	}
	resp.Result, _ = json.Marshal(map[string]string{"path": args.Path})
	return resp
}

func (a *profileApp) state() (files []string, stops int) {
	a.mu.Lock()
	defer a.mu.Unlock()
	return append([]string(nil), a.files...), a.stops
}

// serveProfileApp serves a.answer on a unix socket in a directory whose path is short, as the app's.
func serveProfileApp(t *testing.T, a *profileApp) *client.Client {
	t.Helper()
	if runtime.GOOS == "windows" {
		t.Skip("Windows apps fall back to a loopback port; the profile needs no test of its own there")
	}
	d, err := os.MkdirTemp("/tmp", "qatest-profile")
	if err != nil {
		t.Skipf("no directory with a socket path under the unix limit: %v", err)
	}
	sock := filepath.Join(d, "s")
	l, err := net.Listen("unix", sock)
	if err != nil {
		os.RemoveAll(d)
		t.Fatalf("listen %s: %v", sock, err)
	}
	t.Cleanup(func() { l.Close(); os.RemoveAll(d) })
	go func() {
		conn, err := l.Accept()
		if err != nil {
			return
		}
		defer conn.Close()
		dec, enc := json.NewDecoder(conn), json.NewEncoder(conn)
		for {
			var req client.Request
			if err := dec.Decode(&req); err != nil {
				return
			}
			if err := enc.Encode(a.answer(req)); err != nil {
				return
			}
		}
	}()
	c, err := client.Dial(sock, client.Options{})
	if err != nil {
		t.Fatalf("dial %s: %v", sock, err)
	}
	t.Cleanup(func() { c.Close() })
	return c
}

// TestSessionProfile checks the profile of a test: the file is the one in the artifact directory of
// the test, the stop returns it, and a profile the test never stopped is stopped when the test ends.
func TestSessionProfile(t *testing.T) {
	base := t.TempDir()
	t.Setenv(qa.EnvArtifacts, base)
	a := &profileApp{}
	s := &session{dir: t.TempDir(), c: serveProfileApp(t, a)}

	t.Run("Stop", func(t *testing.T) {
		want := filepath.Join(base, "TestSessionProfile_Stop", "send.pprof")
		c := &Client{t: t, s: s}
		stop := c.StartProfile("send")
		if path := stop(); path != want {
			t.Errorf("stop returns %q, want %q", path, want)
		}
		if b, err := os.ReadFile(want); err != nil || string(b) != "a cpu profile" {
			t.Errorf("%s = %q, %v; want the file the app wrote", want, b, err)
		}
		if path := stop(); path != "" {
			t.Errorf("a second stop returns %q, want nothing", path)
		}
		files, stops := a.state()
		if len(files) != 1 || files[0] != want || stops != 1 {
			t.Errorf("the app saw files %q and %d stops, want %q once", files, stops, want)
		}
	})

	t.Run("LeftRunning", func(t *testing.T) {
		c := &Client{t: t, s: s} // the profile of this test ends with it
		c.StartProfile("slow")
	})
	files, stops := a.state()
	if len(files) != 2 || len(files[1]) == 0 || stops != 2 {
		t.Errorf("the app saw files %q and %d stops, want the second profile stopped at the end of its test", files, stops)
	}
}
