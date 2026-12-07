//go:build gowtqa

package qa

import (
	"encoding/json"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
)

// memoryCmd sends one "memory" command and returns its answer.
func memoryCmd(t *testing.T, s *server, args map[string]any) (any, error) {
	t.Helper()
	raw, err := json.Marshal(args)
	if err != nil {
		t.Fatal(err)
	}
	return s.run(request{Cmd: "memory", Args: raw})
}

// The heap profile goes where the test says, for the reason the CPU profile does: the app's working
// directory is not the test's.
func TestMemoryRefusesBadArgs(t *testing.T) {
	s := &server{h: syncHost()}
	for _, c := range []struct {
		name string
		args map[string]any
		want string
	}{
		{"relative heap path", map[string]any{"heap": "heap.pprof"}, "is relative"},
		{"heap path of another type", map[string]any{"heap": 1}, "cannot unmarshal"},
	} {
		t.Run(c.name, func(t *testing.T) {
			if _, err := memoryCmd(t, s, c.args); err == nil || !strings.Contains(err.Error(), c.want) {
				t.Errorf("err = %v, want %q", err, c.want)
			}
		})
	}
	if _, err := os.Stat("heap.pprof"); !os.IsNotExist(err) {
		os.Remove("heap.pprof")
		t.Error("a refused heap profile wrote heap.pprof into the working directory")
	}
}

// TestMemoryFigures reads the figures of the test process: the Go heap and the goroutines everywhere,
// phys_footprint on macOS and the native handles wherever the system counts them.
func TestMemoryFigures(t *testing.T) {
	s := &server{h: syncHost()}
	v, err := memoryCmd(t, s, map[string]any{"gc": true})
	if err != nil {
		t.Fatalf("memory: %v", err)
	}
	m, ok := v.(Mem)
	if !ok {
		t.Fatalf("the answer is %T, want Mem", v)
	}
	if m.Alloc == 0 || m.HeapAlloc == 0 || m.HeapInuse == 0 || m.Sys == 0 {
		t.Errorf("alloc %d, heap_alloc %d, heap_inuse %d, sys %d: want a non-zero heap", m.Alloc, m.HeapAlloc, m.HeapInuse, m.Sys)
	}
	if m.NumGC == 0 {
		t.Error("num_gc = 0 after a collection")
	}
	if m.Goroutines < 1 {
		t.Errorf("goroutines = %d, want at least the one that is running", m.Goroutines)
	}
	switch runtime.GOOS {
	case "darwin":
		if m.PhysFootprint == nil || *m.PhysFootprint == 0 {
			t.Errorf("phys_footprint = %v, want the footprint of the process", m.PhysFootprint)
		}
	default:
		if m.PhysFootprint != nil {
			t.Errorf("phys_footprint = %d on %s, want the field absent", *m.PhysFootprint, runtime.GOOS)
		}
	}
	if m.Handles == nil || *m.Handles < 3 {
		t.Errorf("handles = %v, want the three standard ones at least", m.Handles)
	}

	// The absent figure is absent from the JSON too: a zero would read as a measured zero.
	b, err := json.Marshal(m)
	if err != nil {
		t.Fatal(err)
	}
	var fields map[string]json.RawMessage
	if err := json.Unmarshal(b, &fields); err != nil {
		t.Fatal(err)
	}
	// The native handles are there on the systems that count them, the footprint on macOS.
	handles := runtime.GOOS == "darwin" || runtime.GOOS == "linux" || runtime.GOOS == "windows"
	for _, f := range []struct {
		name string
		want bool
	}{
		{"phys_footprint", runtime.GOOS == "darwin"},
		{"handles", handles},
	} {
		_, present := fields[f.name]
		if present != f.want {
			t.Errorf("%s in %s: want the field present only where the platform reports it", f.name, b)
		}
	}
}

// A heap profile is the gzip pprof writes, in the file the test named; the command answers the figures
// of the collection it made on the way.
func TestMemoryHeapProfile(t *testing.T) {
	s := &server{h: syncHost()}
	path := filepath.Join(t.TempDir(), "heap.pprof")
	v, err := memoryCmd(t, s, map[string]any{"heap": path})
	if err != nil {
		t.Fatalf("memory: %v", err)
	}
	if m := v.(Mem); m.Alloc == 0 {
		t.Errorf("alloc = 0 after writing the profile, want the heap it read")
	}
	b, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("read %s: %v", path, err)
	}
	if len(b) < 2 || b[0] != 0x1f || b[1] != 0x8b {
		t.Errorf("%s is not the gzip of a profile: %d bytes starting with % x", path, len(b), b[:min(len(b), 4)])
	}
}
