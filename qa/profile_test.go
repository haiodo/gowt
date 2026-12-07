//go:build gowtqa

package qa

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

// profileArgs sends one "profile" command and returns its answer.
func profileCmd(t *testing.T, s *server, args map[string]any) (any, error) {
	t.Helper()
	raw, err := json.Marshal(args)
	if err != nil {
		t.Fatal(err)
	}
	return s.run(request{Cmd: "profile", Args: raw})
}

// The command never picks the file itself: the app's working directory is not the test's, so only an
// absolute path keeps the profile out of it.
func TestProfileRefusesNoPath(t *testing.T) {
	s := &server{h: syncHost()}
	for _, c := range []struct {
		name string
		args map[string]any
		want string
	}{
		{"no arguments", nil, "no path"},
		{"empty arguments", map[string]any{}, "no path"},
		{"relative path", map[string]any{"path": "cpu.pprof"}, "is relative"},
		{"start and stop", map[string]any{"path": filepath.Join(t.TempDir(), "cpu.pprof"), "stop": true}, "give one of them"},
	} {
		t.Run(c.name, func(t *testing.T) {
			if _, err := profileCmd(t, s, c.args); err == nil || !strings.Contains(err.Error(), c.want) {
				t.Errorf("err = %v, want %q", err, c.want)
			}
		})
	}
	if _, err := os.Stat("cpu.pprof"); !os.IsNotExist(err) {
		os.Remove("cpu.pprof")
		t.Error("a refused profile wrote cpu.pprof into the working directory")
	}
}

// A profile runs from the start command to the stop command, which answers with the file it wrote:
// what a test does in between - an action and its settle - is what the samples are about.
func TestProfileStartStop(t *testing.T) {
	s := &server{h: syncHost()}
	path := filepath.Join(t.TempDir(), "cpu.pprof")

	v, err := profileCmd(t, s, map[string]any{"path": path})
	if err != nil {
		t.Fatalf("start: %v", err)
	}
	if got := v.(map[string]string)["path"]; got != path {
		t.Errorf("start answers path %q, want %q", got, path)
	}
	if _, err := profileCmd(t, s, map[string]any{"path": path}); err == nil || !strings.Contains(err.Error(), "still writing") {
		t.Fatalf("second start: err = %v, want the running profile named", err)
	}

	busy(time.Now().Add(100 * time.Millisecond))

	v, err = profileCmd(t, s, map[string]any{"stop": true})
	if err != nil {
		t.Fatalf("stop: %v", err)
	}
	res := v.(map[string]any)
	if res["path"] != path {
		t.Errorf("stop answers path %v, want %q", res["path"], path)
	}
	if ms := res["ms"].(int64); ms < 90 {
		t.Errorf("the profile covered %dms, want at least the 100ms of work", ms)
	}
	if _, err := profileCmd(t, s, map[string]any{"stop": true}); err == nil || !strings.Contains(err.Error(), "no CPU profile is running") {
		t.Errorf("second stop: err = %v, want the missing profile named", err)
	}

	b, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("read %s: %v", path, err)
	}
	if len(b) < 2 || b[0] != 0x1f || b[1] != 0x8b {
		t.Errorf("%s is not the gzip of a profile: %d bytes starting with % x", path, len(b), b[:min(len(b), 4)])
	}
}

// busy keeps the processor occupied until deadline, so the sampler has something to see.
func busy(deadline time.Time) {
	n := 0
	for time.Now().Before(deadline) {
		n++
	}
	_ = n
}
