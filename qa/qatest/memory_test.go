package qatest

import (
	"encoding/json"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"sync"
	"testing"

	"github.com/haiodo/gowt/qa"
	"github.com/haiodo/gowt/qa/client"
)

// memApp is a fake QA app that answers "memory" with the readings it was given, one per command, the
// way qa/server.go answers: figures, and a heap profile when the command names a file.
type memApp struct {
	mu       sync.Mutex
	readings []qa.Mem // the answer of each "memory" command, in order
	gcs      int      // the commands that asked for a collection
	heaps    []string // the heap profile files the commands named
}

func (a *memApp) answer(req client.Request) client.Response {
	resp := client.Response{ID: req.ID, OK: true}
	if req.Cmd != "memory" {
		return resp
	}
	var args struct {
		GC   bool   `json:"gc"`
		Heap string `json:"heap"`
	}
	if err := json.Unmarshal(req.Args, &args); err != nil {
		resp.OK, resp.Error = false, "memory: "+err.Error()
		return resp
	}
	a.mu.Lock()
	defer a.mu.Unlock()
	if args.GC {
		a.gcs++
	}
	if args.Heap != "" {
		a.heaps = append(a.heaps, args.Heap)
		if err := os.WriteFile(args.Heap, []byte("a heap profile"), 0o644); err != nil {
			resp.OK, resp.Error = false, "memory: "+err.Error()
			return resp
		}
	}
	m := qa.Mem{}
	if len(a.readings) > 0 {
		m, a.readings = a.readings[0], a.readings[1:]
	}
	resp.Result, _ = json.Marshal(m)
	return resp
}

func (a *memApp) state() (gcs int, heaps []string) {
	a.mu.Lock()
	defer a.mu.Unlock()
	return a.gcs, append([]string(nil), a.heaps...)
}

// TestSessionMemory checks the two commands of a test that reads memory: the figures of the app as it
// answered them, and a heap profile in the artifact directory of the test.
func TestSessionMemory(t *testing.T) {
	footprint, handles := uint64(24<<20), 12
	a := &memApp{readings: []qa.Mem{{
		Alloc: 1 << 20, HeapAlloc: 1 << 19, HeapInuse: 1 << 18, Sys: 1 << 21, NumGC: 3, Goroutines: 5,
		PhysFootprint: &footprint, Handles: &handles,
	}}}
	s := &session{dir: t.TempDir(), c: serveFake(t, a.answer)}
	base := t.TempDir()
	t.Setenv(qa.EnvArtifacts, base)

	t.Run("Memory", func(t *testing.T) {
		m := (&Client{t: t, s: s}).Memory()
		if m.Alloc != 1<<20 || m.HeapAlloc != 1<<19 || m.HeapInuse != 1<<18 || m.Sys != 1<<21 || m.NumGC != 3 || m.Goroutines != 5 {
			t.Errorf("memory = %+v, want the figures the app answered", m)
		}
		if m.PhysFootprint == nil || *m.PhysFootprint != 24<<20 || m.Handles == nil || *m.Handles != 12 {
			t.Errorf("phys_footprint %v, handles %v: want the figures the app answered", m.PhysFootprint, m.Handles)
		}
		if gcs, _ := a.state(); gcs != 1 {
			t.Errorf("%d commands asked for a collection, want the one of Memory", gcs)
		}
	})

	t.Run("HeapProfile", func(t *testing.T) {
		want := filepath.Join(base, "TestSessionMemory_HeapProfile", "ui.heap.pprof")
		if path := (&Client{t: t, s: s}).HeapProfile("ui"); path != want {
			t.Errorf("HeapProfile returns %q, want %q", path, want)
		}
		if b, err := os.ReadFile(want); err != nil || string(b) != "a heap profile" {
			t.Errorf("%s = %q, %v; want the file the app wrote", want, b, err)
		}
		if _, heaps := a.state(); len(heaps) != 1 || heaps[0] != want {
			t.Errorf("the app wrote %q, want %q", heaps, want)
		}
	})
}

// TestSessionCheckGrowth checks a growth under the limit: the scenario runs the times asked and the
// growth is the difference of the two readings.
func TestSessionCheckGrowth(t *testing.T) {
	h0, h1 := 10, 12
	a := &memApp{readings: []qa.Mem{
		{Alloc: 1 << 20, HeapAlloc: 1 << 19, NumGC: 3, Goroutines: 5, Handles: &h0},
		{Alloc: 1<<20 + 512<<10, HeapAlloc: 1 << 19, NumGC: 5, Goroutines: 6, Handles: &h1},
	}}
	c := &Client{t: t, s: &session{dir: t.TempDir(), c: serveFake(t, a.answer)}}
	runs := 0
	g := c.CheckGrowth("type", 3, MemLimit{Alloc: 1 << 20, Goroutines: 2, Handles: 4}, func() { runs++ })
	if runs != 3 {
		t.Errorf("the scenario ran %d times, want 3", runs)
	}
	if want := (Growth{Alloc: 512 << 10, Goroutines: 1, Handles: 2}); g != want {
		t.Errorf("growth = %+v, want %+v", g, want)
	}
}

// growthChildEnv turns TestSessionCheckGrowthFails into the child whose failure is the subject.
const growthChildEnv = "QATEST_GROWTH_CHILD"

// TestSessionCheckGrowthFails runs a growth over the limit in a child test, since the test itself must
// pass: the threshold fails the child with the figures, which its exit code and output show.
func TestSessionCheckGrowthFails(t *testing.T) {
	if runtime.GOOS == "windows" {
		// The subject is the child's failure, and the child needs serveFake: where that skips, the
		// child skips too, and a skipped child exits 0 the way a pass does.
		t.Skip(noFakeServer)
	}
	if os.Getenv(growthChildEnv) == "" {
		cmd := exec.Command(os.Args[0], "-test.run=^TestSessionCheckGrowthFails$")
		cmd.Env = append(os.Environ(), growthChildEnv+"=1")
		out, err := cmd.CombinedOutput()
		if err == nil {
			t.Fatalf("the child passed; a growth over the limit must fail it\n%s", out)
		}
		if want := "alloc bytes +1048576 (limit 1024)"; !strings.Contains(string(out), want) {
			t.Errorf("the child said:\n%s\nwant the figures of the growth, %q", out, want)
		}
		return
	}
	handles := 3
	a := &memApp{readings: []qa.Mem{
		{Alloc: 1 << 20, Goroutines: 2, Handles: &handles},
		{Alloc: 2 << 20, Goroutines: 6, Handles: &handles},
	}}
	c := &Client{t: t, s: &session{dir: t.TempDir(), c: serveFake(t, a.answer)}}
	c.CheckGrowth("button", 2, MemLimit{Alloc: 1024}, func() {})
}
