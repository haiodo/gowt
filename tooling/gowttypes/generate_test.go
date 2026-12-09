package main

import (
	"bytes"
	"io"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// TestGenerate compares the whole .d.ts of the fixture with the file beside it: the interfaces, the
// field names of the tags, the command map, the overloads and the order are what the page author
// reads, and a second run must write the same bytes.
func TestGenerate(t *testing.T) {
	const command = "gowttypes -dir testdata/hybridapp -out testdata/hybridapp/want.d.ts"
	var warn bytes.Buffer
	got, err := generate("testdata/hybridapp", command, &warn)
	if err != nil {
		t.Fatal(err)
	}
	want, err := os.ReadFile("testdata/hybridapp/want.d.ts")
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(got, want) {
		t.Fatalf("generate wrote:\n%s\nwant:\n%s", got, want)
	}
	// The two types without a rule are reported once each, with the command that carries them.
	wantWarn := `gowttypes: command "save": []byte has no TypeScript rule; it is written as unknown
` +
		`gowttypes: command "save": interface{} has no TypeScript rule; it is written as unknown` + "\n"
	if w := warn.String(); w != wantWarn {
		t.Errorf("warnings:\n%s", w)
	}
	again, err := generate("testdata/hybridapp", command, io.Discard)
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(got, again) {
		t.Error("a second run wrote a different file")
	}
}

// TestGenerateNoCommands pins the failure of a package whose Handle call has no type arguments, and
// that the file is not written at all instead of written empty.
func TestGenerateNoCommands(t *testing.T) {
	_, err := generate("testdata/nocommands", "gowttypes", io.Discard)
	if err == nil || !strings.Contains(err.Error(), "no webview.Handle[T, R] registration") {
		t.Fatalf("generate = _, %v; want the no-registration error", err)
	}
	out := filepath.Join(t.TempDir(), "gowt.d.ts")
	if err := run(options{dir: "testdata/nocommands", out: out, command: "gowttypes"}, io.Discard); err == nil {
		t.Fatal("run succeeded on a package without a typed registration")
	}
	if _, err := os.Stat(out); !os.IsNotExist(err) {
		t.Fatalf("the .d.ts was written: %v", err)
	}
}
