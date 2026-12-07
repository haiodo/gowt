package client

import (
	"encoding/base64"
	"encoding/json"
	"net"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
	"time"
)

// listenFake serves a unix socket the way a QA app does, without a display and without the toolkit.
func listenFake(t *testing.T) (net.Listener, string) {
	t.Helper()
	if runtime.GOOS == "windows" {
		t.Skip("Windows apps fall back to a loopback port; the address file is covered by TestDialBadAddressFile")
	}
	d, err := os.MkdirTemp("/tmp", "qa-client")
	if err != nil {
		t.Skipf("no directory with a socket path under the unix limit: %v", err)
	}
	t.Cleanup(func() { os.RemoveAll(d) })
	sock := filepath.Join(d, "s")
	l, err := net.Listen("unix", sock)
	if err != nil {
		t.Fatalf("listen %s: %v", sock, err)
	}
	t.Cleanup(func() { l.Close() })
	return l, sock
}

// serveApp answers on l the way qa/server.go's serve does: one JSON request per line, one response
// line back, the answer of command i from script.
func serveApp(t *testing.T, l net.Listener, script func(i int, req Request) Response) {
	t.Helper()
	go func() {
		conn, err := l.Accept()
		if err != nil {
			return
		}
		defer conn.Close()
		dec, enc := json.NewDecoder(conn), json.NewEncoder(conn)
		for i := 0; ; i++ {
			var req Request
			if err := dec.Decode(&req); err != nil {
				return
			}
			if err := enc.Encode(script(i, req)); err != nil {
				return
			}
		}
	}()
}

// TestCall checks the wire form: the request carries the id and the raw arguments, the result comes
// back undecoded, and a command the app refused is an error with the app's text.
func TestCall(t *testing.T) {
	l, sock := listenFake(t)
	sent := make(chan Request, 2)
	serveApp(t, l, func(i int, req Request) Response {
		sent <- req
		if i == 0 {
			return Response{ID: req.ID, OK: true, Result: json.RawMessage(`{"pid":42,"goos":"darwin"}`)}
		}
		return Response{ID: req.ID, Error: `state: no handler "reset"`}
	})
	c, err := Dial(sock, Options{})
	if err != nil {
		t.Fatalf("dial: %v", err)
	}
	defer c.Close()

	r, err := c.Call("ping", nil, 5*time.Second)
	if err != nil {
		t.Fatalf("ping: %v", err)
	}
	p := <-sent
	if p.ID != 1 || p.Cmd != "ping" || p.Token != "" {
		t.Errorf("request = %+v, want id 1, cmd ping, no token", p)
	}
	if p.Args != nil {
		t.Errorf("Args = %s, want none", p.Args)
	}
	var res struct{ PID int }
	if err := json.Unmarshal(r, &res); err != nil || res.PID != 42 {
		t.Errorf("result %s decodes to %+v, %v", r, res, err)
	}

	_, err = c.Call("state", map[string]string{"name": "reset"}, 5*time.Second)
	if err == nil || err.Error() != `state: no handler "reset"` {
		t.Errorf("err = %v, want the app's error text", err)
	}
	s := <-sent
	if s.ID != 2 || s.Cmd != "state" || string(s.Args) != `{"name":"reset"}` {
		t.Errorf("request = %+v, want the arguments as sent", s)
	}
	if b := c.Broken(); b != nil {
		t.Errorf("Broken() = %v after a refused command, want nil", b)
	}
	log := c.Log()
	if !strings.Contains(log, "ping") || !strings.Contains(log, "-> error: state: no handler") {
		t.Errorf("Log() = %q, want a line per command with its outcome", log)
	}
}

// TestCallTimeoutPoisons checks that a call the app does not answer in time ends the connection for
// every call after it: the late answer to the first one would be read as the answer to the second.
func TestCallTimeoutPoisons(t *testing.T) {
	l, sock := listenFake(t)
	go func() {
		conn, err := l.Accept()
		if err != nil {
			return
		}
		defer conn.Close()
		dec := json.NewDecoder(conn)
		for {
			var req Request
			if err := dec.Decode(&req); err != nil {
				return
			}
		}
	}()
	c, err := Dial(sock, Options{})
	if err != nil {
		t.Fatalf("dial: %v", err)
	}
	defer c.Close()

	_, err = c.Call("dump", nil, 50*time.Millisecond)
	if err == nil || !strings.Contains(err.Error(), "connection to the app lost") {
		t.Fatalf("err = %v, want the lost connection", err)
	}
	if c.Broken() == nil {
		t.Error("Broken() = nil after a timeout")
	}
	_, second := c.Call("ping", nil, time.Second)
	if second == nil || second.Error() != err.Error() {
		t.Errorf("second call = %v, want the error of the first", second)
	}
}

// TestLostConnectionShowsLog checks that the call ends with the app's log from the crash on, not
// with its goroutine dump tail.
func TestLostConnectionShowsLog(t *testing.T) {
	path := filepath.Join(t.TempDir(), "app.log")
	log := "started\npanic: boom\n" + strings.Repeat("goroutine dump\n", 1000)
	if err := os.WriteFile(path, []byte(log), 0o600); err != nil {
		t.Fatal(err)
	}
	app, conn := net.Pipe()
	app.Close()
	exited := make(chan struct{})
	close(exited)
	c := &Client{conn: conn, dec: json.NewDecoder(conn), opt: Options{LogPath: path, Exited: exited}}
	_, err := c.Call("act", nil, time.Second)
	if err == nil || !strings.Contains(err.Error(), "connection to the app lost") || !strings.Contains(err.Error(), "panic: boom") {
		t.Errorf("err = %v, want the lost connection and the app log", err)
	}
}

// TestDialBadAddressFile checks the address file a Windows app writes next to the socket: without
// an address and a token there is nothing to dial.
func TestDialBadAddressFile(t *testing.T) {
	sock := filepath.Join(t.TempDir(), "s")
	if err := os.WriteFile(sock+".tcp", []byte("127.0.0.1:1\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	_, err := Dial(sock, Options{})
	if err == nil || !strings.Contains(err.Error(), "bad "+sock+".tcp") {
		t.Errorf("err = %v, want the bad address file", err)
	}
}

// TestShotPNG checks the decode of the answer of "shot": the PNG of a shot that went to a temporary
// file comes back base64 encoded.
func TestShotPNG(t *testing.T) {
	png := []byte("\x89PNG\r\n\x1a\nnot really a picture")
	raw := json.RawMessage(`{"png":"` + base64.StdEncoding.EncodeToString(png) + `"}`)
	b, err := ShotPNG(raw)
	if err != nil || string(b) != string(png) {
		t.Errorf("ShotPNG = %q, %v; want the bytes back", b, err)
	}
	if _, err := ShotPNG(json.RawMessage(`{"png":"!"}`)); err == nil {
		t.Error("ShotPNG of a bad payload = nil error")
	}
}

// TestCallLogsSettle checks the extra log line of a command that waited for the app to go quiet: the
// time to quiet next to the time of the whole call, so the action and the settle are told apart.
func TestCallLogsSettle(t *testing.T) {
	l, sock := listenFake(t)
	serveApp(t, l, func(i int, req Request) Response {
		switch req.Cmd {
		case "act":
			return Response{ID: req.ID, OK: true, Result: json.RawMessage(`{"settle_ms":396}`)}
		case "settle":
			return Response{ID: req.ID, Error: "settle: not quiet after 5s: waiting: 1 timer"}
		}
		return Response{ID: req.ID, OK: true}
	})
	c, err := Dial(sock, Options{})
	if err != nil {
		t.Fatalf("dial: %v", err)
	}
	defer c.Close()

	for _, cmd := range []string{"act", "dump"} {
		if _, err := c.Call(cmd, map[string]string{"action": "click"}, 5*time.Second); err != nil {
			t.Fatalf("%s: %v", cmd, err)
		}
	}
	// A settle that failed has no time to quiet to report, and the log keeps its error line.
	if _, err := c.Call("settle", nil, 5*time.Second); err == nil {
		t.Fatal("settle of a fake that refuses it: err = nil")
	}

	log := c.Log()
	if n := strings.Count(log, "took 396ms to settle"); n != 1 {
		t.Errorf("Log() = %q, want one settle line for the one command that reported it", log)
	}
	if !strings.Contains(log, "act took 396ms to settle") {
		t.Errorf("Log() = %q, want the time to quiet after act", log)
	}
	if strings.Contains(log, "dump took") {
		t.Errorf("Log() = %q, want no settle line for a command without settle_ms", log)
	}
}
