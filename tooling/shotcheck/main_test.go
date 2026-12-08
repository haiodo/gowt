package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func writeFile(t *testing.T, root, rel, text string) {
	t.Helper()
	path := filepath.Join(root, rel)
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(text), 0o644); err != nil {
		t.Fatal(err)
	}
}

func TestCallsRun(t *testing.T) {
	cases := map[string]bool{
		"package main\n\nfunc main() { gowt.Run(func(*gowt.App) {}) }\n":                   true,
		"package main\n\nfunc main() { g.Run(func(*g.App) {}) }\n":                         true,
		"package main\n\nfunc main() { Run(nil) }\n":                                       true,
		"package main\n\nfunc main() { gowt.Quit() }\n":                                    false,
		"package main\n\n// GOWT_SNAP renders hello.png with no window.\nfunc main() {}\n": false,
	}
	for src, want := range cases {
		path := filepath.Join(t.TempDir(), "main.go")
		if err := os.WriteFile(path, []byte(src), 0o644); err != nil {
			t.Fatal(err)
		}
		got, err := callsRun(path)
		if err != nil {
			t.Fatalf("callsRun(%q): %v", src, err)
		}
		if got != want {
			t.Errorf("callsRun(%q) = %v, want %v", src, got, want)
		}
	}
}

func TestCatalogSamples(t *testing.T) {
	root := t.TempDir()
	writeFile(t, root, "examples/catalog/main.go", `package main

type sample struct {
	name string
	ui   gowt.Option
}

var samples = []sample{
	{"label", gowt.Label("A label")},
	{"button", gowt.Button("Push")},
	{"ctabs", gowt.CTabs()},
}

func main() { gowt.Run(nil) }
`)
	got, err := catalogSamples(filepath.Join(root, "examples/catalog/main.go"))
	if err != nil {
		t.Fatal(err)
	}
	if strings.Join(got, ",") != "label,button,ctabs" {
		t.Fatalf("samples = %v", got)
	}
}

func TestCollect(t *testing.T) {
	root := t.TempDir()
	writeFile(t, root, "examples/hello/main.go", "package main\n\nfunc main() { gowt.Run(nil) }\n")
	writeFile(t, root, "examples/gfxpng/main.go", "package main\n\nfunc main() {}\n")
	// A directory without main.go is no set; examples/controlexample is one in the real tree.
	writeFile(t, root, "examples/controlexample/README.md", "translated SWT zoo\n")
	writeFile(t, root, "examples/apps/chat/main.go", "package main\n\nfunc main() { gowt.Run(nil) }\n")
	writeFile(t, root, "examples/apps/internal/kit/kit.go", "package kit\n")
	writeFile(t, root, "examples/catalog/main.go", `package main

var samples = []sample{
	{"label", gowt.Label("x")},
	{"button", gowt.Button("x")},
}

func main() { gowt.Run(nil) }
`)
	sets, err := collect(root)
	if err != nil {
		t.Fatal(err)
	}
	var bases []string
	for _, s := range sets {
		bases = append(bases, s.base)
	}
	if want := "app-chat,button,example-hello,label"; strings.Join(bases, ",") != want {
		t.Fatalf("sets = %v, want %s", bases, want)
	}
}

func TestCheck(t *testing.T) {
	root := t.TempDir()
	shot := func(base string, os ...string) {
		for _, o := range os {
			writeFile(t, root, "docs/img/"+base+"-"+o+".png", "png")
		}
	}
	shot("example-hello", "macos", "windows", "linux")
	shot("example-gfxcanvas", "macos", "windows") // half a set: the missing OS is a gap

	sets := []set{
		{example: "examples/hello", base: "example-hello"},
		{example: "examples/gfxcanvas", base: "example-gfxcanvas"},
		{example: "examples/print", base: "example-print"},
		{example: "examples/chatmock", base: "example-chatmock"},
	}
	pending := map[string]bool{
		"examples/chatmock": true,
		"examples/hello":    true, // complete: stale
		"examples/gone":     true, // not an example: stale
	}

	missing, waiting, stale := check(root, sets, pending)
	// The gate prints a missing set as collect's example name, which keeps its slashes, and then
	// the files as filepath.Join builds them: img builds a file the same way, so the test is
	// platform neutral while the message stays platform native.
	img := func(base, os string) string { return filepath.Join("docs/img", base+"-"+os+".png") }
	wantMissing := []string{
		"examples/gfxcanvas: " + img("example-gfxcanvas", "linux"),
		"examples/print: " + img("example-print", "macos") + ", " + img("example-print", "windows") + ", " + img("example-print", "linux"),
	}
	if strings.Join(missing, "|") != strings.Join(wantMissing, "|") {
		t.Fatalf("missing = %v, want %v", missing, wantMissing)
	}
	wantWaiting := "examples/chatmock (" + img("example-chatmock", "macos") + ", " + img("example-chatmock", "windows") + ", " + img("example-chatmock", "linux") + ")"
	if len(waiting) != 1 || waiting[0] != wantWaiting {
		t.Fatalf("waiting = %v, want %q", waiting, wantWaiting)
	}
	if strings.Join(stale, ",") != "examples/gone,examples/hello" {
		t.Fatalf("stale = %v", stale)
	}
}
