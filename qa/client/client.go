// Package client speaks the QA protocol of a gowt app: one JSON request per line over the app's
// socket, one answer. It imports no testing and links no toolkit, so a program that is not a test -
// an MCP bridge for the app, an editor plugin - drives the app with it. Package qa/qatest is the
// testing layer on top: assertions, artifacts and the app process.
//
// A build with -tags gowtqa and GOWT_QA_SOCKET set serves the commands ping, windows, dump, find,
// act, settle, answer, dialogs, shot, profile, memory, jobs, state, snapshot, restore and quit. Dial
// connects to it.
package client

import (
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"net"
	"os"
	"regexp"
	"strings"
	"sync"
	"time"
)

// Request is one command. Token is set only on the loopback port a Windows app writes next to the
// socket.
type Request struct {
	ID    int64           `json:"id"`
	Cmd   string          `json:"cmd"`
	Args  json.RawMessage `json:"args,omitempty"`
	Token string          `json:"token,omitempty"`
}

// Response is the answer to one Request: Result holds the JSON of the command, or Error the text of
// why the app refused it.
type Response struct {
	ID     int64           `json:"id"`
	OK     bool            `json:"ok"`
	Result json.RawMessage `json:"result,omitempty"`
	Error  string          `json:"error,omitempty"`
}

// Options say where the app's log is and when its process is gone; both only shape the error of a
// lost connection.
type Options struct {
	// LogPath is the app's log. The error of a lost connection ends with its tail, from the crash
	// on; empty leaves the tail out.
	LogPath string
	// Exited is closed when the app process is gone. A lost connection waits for it, up to
	// exitWait, before it reads the log: a crash prints its cause before the goroutine dumps.
	Exited <-chan struct{}
}

const exitWait = 2 * time.Second

// Client is one connection to the QA server of a running app. Calls are serialised: the app's UI
// thread does one thing at a time anyway.
type Client struct {
	conn  net.Conn
	dec   *json.Decoder
	token string
	opt   Options

	mu     sync.Mutex
	nextID int64
	log    []string
	broken error
}

// Dial connects to the unix socket the app listens on, or to the loopback port a Windows app wrote
// next to it: sock+".tcp" holds "<addr> <token>".
func Dial(sock string, opt Options) (*Client, error) {
	conn, token, err := dial(sock)
	if err != nil {
		return nil, err
	}
	return &Client{conn: conn, dec: json.NewDecoder(conn), token: token, opt: opt}, nil
}

// dial connects to the unix socket, or to the loopback port a Windows app wrote next to it.
func dial(sock string) (net.Conn, string, error) {
	if b, err := os.ReadFile(sock + ".tcp"); err == nil {
		f := strings.Fields(string(b))
		if len(f) != 2 {
			return nil, "", errors.New("bad " + sock + ".tcp")
		}
		c, err := net.Dial("tcp", f[0])
		return c, f[1], err
	}
	c, err := net.Dial("unix", sock)
	return c, "", err
}

// Call sends one command and returns the raw JSON result, nil for a command that has none. A
// command the app refused fails with the app's error text. A timeout or a broken connection poisons
// the client: the next call would read the late answer to this one, so every call after it returns
// the same error.
func (c *Client) Call(cmd string, args any, timeout time.Duration) (json.RawMessage, error) {
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.broken != nil {
		return nil, c.broken
	}
	raw, err := json.Marshal(args)
	if err != nil {
		return nil, err
	}
	if args == nil {
		raw = nil
	}
	c.nextID++
	req := Request{ID: c.nextID, Cmd: cmd, Token: c.token}
	if raw != nil {
		req.Args = json.RawMessage(raw)
	}
	start := time.Now()
	c.conn.SetDeadline(start.Add(timeout))
	var resp Response
	err = json.NewEncoder(c.conn).Encode(req)
	if err == nil {
		err = c.dec.Decode(&resp)
	}
	took := time.Since(start).Round(time.Millisecond)
	if err != nil {
		c.broken = fmt.Errorf("%s: connection to the app lost: %w", cmd, err)
		c.log = append(c.log, fmt.Sprintf("%s %s %s: %v", start.Format("15:04:05.000"), cmd, raw, err))
		if errors.Is(err, os.ErrDeadlineExceeded) {
			return nil, c.broken
		}
		// The app is going away: the end of its log names the panic or the exception.
		if c.opt.Exited != nil {
			select {
			case <-c.opt.Exited:
			case <-time.After(exitWait):
			}
		}
		return nil, fmt.Errorf("%w\napp log:\n%s", c.broken, LogTail(c.opt.LogPath))
	}
	status := "ok"
	if !resp.OK {
		status = "error: " + resp.Error
	}
	c.log = append(c.log, fmt.Sprintf("%s %s %s -> %s (%v)", start.Format("15:04:05.000"), cmd, raw, status, took))
	if resp.OK {
		if ms, ok := settleMS(resp.Result); ok {
			c.log = append(c.log, fmt.Sprintf("%s %s took %dms to settle", start.Add(took).Format("15:04:05.000"), cmd, ms))
		}
	}
	if !resp.OK {
		return nil, errors.New(resp.Error)
	}
	return resp.Result, nil
}

// settleMS reads the time a command spent waiting for the app to go quiet: "act" and "settle" report
// it as settle_ms in their result, and no other command has it.
func settleMS(raw json.RawMessage) (int64, bool) {
	var res struct {
		SettleMS *int64 `json:"settle_ms"`
	}
	if len(raw) == 0 || json.Unmarshal(raw, &res) != nil || res.SettleMS == nil {
		return 0, false
	}
	return *res.SettleMS, true
}

// Broken is the error that poisoned the connection, a timeout or a lost one; nil while it still
// answers.
func (c *Client) Broken() error {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.broken
}

// Log is the commands sent on this connection and their outcome, one per line, each starting with
// the time it was sent. A command that waited for the app to go quiet has a second line, "<cmd> took
// <ms>ms to settle", so the action and the settle after it are told apart: what a failure report
// carries.
func (c *Client) Log() string {
	c.mu.Lock()
	defer c.mu.Unlock()
	return strings.Join(c.log, "\n") + "\n"
}

// Close closes the connection; the app keeps running.
func (c *Client) Close() error {
	if c.conn == nil {
		return nil
	}
	return c.conn.Close()
}

// ShotPNG decodes the answer of the "shot" command: a shot that went to a temporary file for want
// of a path comes back as the PNG, base64 encoded.
func ShotPNG(raw json.RawMessage) ([]byte, error) {
	var res struct{ PNG string }
	if err := json.Unmarshal(raw, &res); err != nil {
		return nil, err
	}
	return base64.StdEncoding.DecodeString(res.PNG)
}

const logTailMax = 4096

// crashStart finds the line a crash begins with; the goroutine dumps after it fill any tail.
var crashStart = regexp.MustCompile(`(?m)^(\*\*\* Terminating app|panic: |fatal error: |SIG[A-Z]+: )`)

// LogTail returns the end of the app log at path: from the first line of a crash on, since the
// exception or goroutine dump that follows would fill the end, or the last bytes. A missing file
// reads as empty.
func LogTail(path string) string {
	b, _ := os.ReadFile(path)
	if loc := crashStart.FindIndex(b); loc != nil {
		b = b[loc[0]:min(len(b), loc[0]+logTailMax)]
	} else if len(b) > logTailMax {
		b = b[len(b)-logTailMax:]
	}
	return string(b)
}
