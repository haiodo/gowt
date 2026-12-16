package main

import (
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
	"unicode/utf8"
)

func TestParseDescription(t *testing.T) {
	tests := []struct {
		name string
		src  string
		want string
	}{
		{
			name: "prefix strip",
			src:  "// Command hello is the smallest gowt program.\npackage main\n",
			want: "The smallest gowt program.",
		},
		{
			name: "multi-line join",
			src:  "// Command hello is one window.\n// A label and a button.\npackage main\n",
			want: "One window. A label and a button.",
		},
		{
			name: "no leading is",
			src:  "// Command hello shows the widgets.\npackage main\n",
			want: "Shows the widgets.",
		},
		{
			name: "no comment",
			src:  "package main\n",
			want: "No description.",
		},
		{
			name: "other command",
			src:  "// Command other is not this one.\npackage main\n",
			want: "No description.",
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := parseDescription(tt.src, "hello"); got != tt.want {
				t.Errorf("parseDescription() = %q, want %q", got, tt.want)
			}
		})
	}
}

func TestParseDescriptionKeepsFullText(t *testing.T) {
	long := "// Command hello is " + strings.Repeat("word ", 60) + "end.\npackage main\n"
	got := parseDescription(long, "hello")
	if !strings.HasSuffix(got, "end.") || !strings.HasPrefix(got, "Word ") {
		t.Fatalf("parseDescription() = %q, want full text", got)
	}
	if utf8.RuneCountInString(got) <= descLimit {
		t.Errorf("parseDescription() length = %d, want > %d", utf8.RuneCountInString(got), descLimit)
	}
}

func TestTruncate(t *testing.T) {
	long := strings.Repeat("word ", 60) + "end."
	got := truncate(long, descLimit)
	if !strings.HasSuffix(got, "...") {
		t.Fatalf("truncate() = %q, want ellipsis", got)
	}
	if utf8.RuneCountInString(got) > descLimit+3 {
		t.Errorf("truncate() length = %d, want <= %d", utf8.RuneCountInString(got), descLimit+3)
	}
	last := strings.TrimSuffix(got, "...")
	if i := strings.LastIndexByte(last, ' '); i >= 0 {
		last = last[i+1:]
	}
	if last != "word" {
		t.Errorf("truncate() cut inside a word: %q", got)
	}
}

func TestDiscover(t *testing.T) {
	root := t.TempDir()
	longDesc := "// Command long is " + strings.Repeat("word ", 40) + "end.\npackage main\n"
	files := map[string]string{
		"go.mod":                        "module test\n",
		"examples/master/main.go":       "package main\n",
		"examples/hello/main.go":        "// Command hello is a demo.\npackage main\n",
		"examples/alpha/main.go":        "// Command alpha does things.\npackage main\n",
		"examples/long/main.go":         longDesc,
		"examples/nomain/readme.txt":    "nothing\n",
		"examples/apps/chat/main.go":    "// Command chat is a chat app.\npackage main\n",
		"examples/apps/notmain/x.go":    "package internal\n",
		"examples/controlexample/x.go":  "package main\n",
		"examples/apps/controlexample/": "",
	}
	for name, content := range files {
		path := filepath.Join(root, filepath.FromSlash(name))
		if strings.HasSuffix(name, "/") {
			if err := os.MkdirAll(path, 0o755); err != nil {
				t.Fatal(err)
			}
			continue
		}
		if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, []byte(content), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	got, err := discover(root)
	if err != nil {
		t.Fatal(err)
	}
	fullDesc := parseDescription(longDesc, "long")
	want := []entry{
		{num: 1, name: "alpha", relDir: "./examples/alpha", desc: "Does things.", cardDesc: "Does things."},
		{num: 2, name: "hello", relDir: "./examples/hello", desc: "A demo.", cardDesc: "A demo."},
		{num: 3, name: "long", relDir: "./examples/long", desc: fullDesc, cardDesc: truncate(fullDesc, descLimit)},
		{num: 4, name: "chat", relDir: "./examples/apps/chat", desc: "A chat app.", cardDesc: "A chat app.", app: true},
	}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("discover() = %+v, want %+v", got, want)
	}
	if got[2].cardDesc == fullDesc || !strings.HasSuffix(got[2].cardDesc, "...") {
		t.Errorf("cardDesc = %q, want truncated", got[2].cardDesc)
	}
}

func TestEntryTitle(t *testing.T) {
	e := entry{num: 7, name: "booker"}
	if got, want := e.title(), "7. booker"; got != want {
		t.Errorf("title() = %q, want %q", got, want)
	}
	first := entry{num: 1, name: "booker"}
	if got, want := first.title(), "1. booker"; got != want {
		t.Errorf("title() = %q, want %q", got, want)
	}
}

func TestBreadcrumb(t *testing.T) {
	e := entry{num: 3, name: "brush"}
	if got, want := breadcrumb(e), "gowt examples / 3. brush"; got != want {
		t.Errorf("breadcrumb() = %q, want %q", got, want)
	}
}

func TestLoadSourceSingleFile(t *testing.T) {
	dir := t.TempDir()
	mainSrc := "package main\n\nfunc main() {}\n"
	if err := os.WriteFile(filepath.Join(dir, "main.go"), []byte(mainSrc), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "main_test.go"), []byte("package main\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "notes.txt"), []byte("ignore\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.Mkdir(filepath.Join(dir, "sub"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "sub", "x.go"), []byte("package x\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	got, err := loadSource(dir)
	if err != nil {
		t.Fatal(err)
	}
	if got != mainSrc {
		t.Errorf("loadSource() = %q, want %q", got, mainSrc)
	}
}

func TestLoadSourceMultipleSorted(t *testing.T) {
	dir := t.TempDir()
	files := map[string]string{
		"main.go":      "package main\n\nfunc main() {}",
		"parts.go":     "package main\n\n// parts\n",
		"a_test.go":    "package main\n",
		"z_ignore.txt": "no\n",
	}
	for name, content := range files {
		if err := os.WriteFile(filepath.Join(dir, name), []byte(content), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	got, err := loadSource(dir)
	if err != nil {
		t.Fatal(err)
	}
	want := "// --- main.go ---\npackage main\n\nfunc main() {}\n// --- parts.go ---\npackage main\n\n// parts\n"
	if got != want {
		t.Errorf("loadSource() = %q, want %q", got, want)
	}
}

func TestLoadSourceErrors(t *testing.T) {
	if got, err := loadSource(filepath.Join(t.TempDir(), "missing")); err == nil || got != "" {
		t.Errorf("loadSource(missing) = %q, %v; want error", got, err)
	}
	empty := t.TempDir()
	if got, err := loadSource(empty); err == nil || got != "" {
		t.Errorf("loadSource(empty) = %q, %v; want error", got, err)
	}
}

func TestFindRoot(t *testing.T) {
	root := t.TempDir()
	if err := os.MkdirAll(filepath.Join(root, "examples", "hello"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(root, "go.mod"), []byte("module test\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	nested := filepath.Join(root, "examples", "hello")
	if err := os.MkdirAll(filepath.Join(nested, "sub"), 0o755); err != nil {
		t.Fatal(err)
	}
	got, err := findRoot(filepath.Join(nested, "sub"))
	if err != nil {
		t.Fatal(err)
	}
	if got != root {
		t.Errorf("findRoot() = %q, want %q", got, root)
	}
}

func TestScreenshotPath(t *testing.T) {
	root := t.TempDir()
	imgDir := filepath.Join(root, "docs", "img")
	if err := os.MkdirAll(imgDir, 0o755); err != nil {
		t.Fatal(err)
	}
	touch := func(name string) string {
		p := filepath.Join(imgDir, name)
		if err := os.WriteFile(p, nil, 0o644); err != nil {
			t.Fatal(err)
		}
		return p
	}

	mac := touch("example-hello-macos.png")
	if got, ok := screenshotPath(root, "hello", false, "darwin"); !ok || got != mac {
		t.Errorf("preferred = %q, %v; want %q, true", got, ok, mac)
	}

	win := touch("example-fallback-windows.png")
	if got, ok := screenshotPath(root, "fallback", false, "linux"); !ok || got != win {
		t.Errorf("fallback = %q, %v; want %q, true", got, ok, win)
	}

	app := touch("app-chat-macos.png")
	if got, ok := screenshotPath(root, "chat", true, "darwin"); !ok || got != app {
		t.Errorf("app shot = %q, %v; want %q, true", got, ok, app)
	}

	if got, ok := screenshotPath(root, "chat", false, "darwin"); ok || got != "" {
		t.Errorf("wrong prefix = %q, %v; want empty, false", got, ok)
	}
	if got, ok := screenshotPath(root, "missing", false, "darwin"); ok || got != "" {
		t.Errorf("missing = %q, %v; want empty, false", got, ok)
	}
}

func TestRunCommand(t *testing.T) {
	root := t.TempDir()
	cmd := runCommand(root, "./examples/hello")
	if want := []string{"go", "run", "./examples/hello"}; !reflect.DeepEqual(cmd.Args, want) {
		t.Errorf("Args = %q, want %q", cmd.Args, want)
	}
	if cmd.Dir != root {
		t.Errorf("Dir = %q, want %q", cmd.Dir, root)
	}
	if cmd.Stdout != os.Stdout || cmd.Stderr != os.Stderr {
		t.Error("Stdout or Stderr not wired to os.Stdout/os.Stderr")
	}
	if cmd.Process != nil {
		t.Error("command was started by runCommand")
	}
}
