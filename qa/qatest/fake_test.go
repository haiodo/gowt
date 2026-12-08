package qatest

import (
	"encoding/json"
	"net"
	"os"
	"path/filepath"
	"runtime"
	"testing"

	"github.com/haiodo/gowt/qa/client"
)

// noFakeServer is why a test that dials serveFake skips on Windows.
const noFakeServer = "Windows apps fall back to a loopback port; a fake server needs no test of its own there"

// serveFake serves answer on a unix socket in a directory whose path is short, the way a QA app serves
// on the socket qatest gives it: one JSON request per line, one response. It needs no display and no
// toolkit.
func serveFake(t *testing.T, answer func(client.Request) client.Response) *client.Client {
	t.Helper()
	if runtime.GOOS == "windows" {
		t.Skip(noFakeServer)
	}
	d, err := os.MkdirTemp("/tmp", "qatest-fake")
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
			if err := enc.Encode(answer(req)); err != nil {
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
