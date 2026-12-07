package main

import (
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
)

// fakeGo puts a "go" in front of PATH that writes its arguments and directory to a file and then
// runs body as a shell command.
func fakeGo(t *testing.T, body string) (argsPath, dirPath string) {
	t.Helper()
	if runtime.GOOS == "windows" {
		t.Skip("the fake go is a shell script")
	}
	bin := t.TempDir()
	argsPath = filepath.Join(bin, "args.txt")
	dirPath = filepath.Join(bin, "dir.txt")
	script := "#!/bin/sh\nprintf '%s\\n' \"$*\" >> " + argsPath + "\npwd >> " + dirPath + "\n" + body + "\n"
	if err := os.WriteFile(filepath.Join(bin, "go"), []byte(script), 0o755); err != nil {
		t.Fatal(err)
	}
	t.Setenv("PATH", bin+string(os.PathListSeparator)+os.Getenv("PATH"))
	return argsPath, dirPath
}

func TestBuildReportsTheOutputOfAFailedBuild(t *testing.T) {
	fakeGo(t, "echo 'main.go:3:2: undefined: foo' >&2\nexit 1")
	out, err := build(t.TempDir(), filepath.Join(t.TempDir(), "app"), nil)
	if err == nil {
		t.Fatal("build of a broken app reported no error")
	}
	if !strings.Contains(out, "main.go:3:2: undefined: foo") {
		t.Errorf("build output %q does not hold the compiler's message", out)
	}
	if !strings.Contains(err.Error(), "go build") {
		t.Errorf("build error %q does not name the command", err)
	}
}

func TestBuildUsesTheQATagAndTheExtraOnes(t *testing.T) {
	argsPath, dirPath := fakeGo(t, "exit 0")
	dir := t.TempDir()
	bin := filepath.Join(dir, "gowt-dev-app")
	if _, err := build(dir, bin, []string{"debugctx", "gowtqa"}); err != nil {
		t.Fatalf("build: %v", err)
	}
	if got, want := readFile(t, argsPath), "build -tags gowtqa,debugctx -o "+bin+" ."; got != want {
		t.Errorf("go %s, want go %s", got, want)
	}
	if got := readFile(t, dirPath); got != dir {
		t.Errorf("go build ran in %q, want %q", got, dir)
	}
}

// readFile reads a file of a test without its final newline.
func readFile(t *testing.T, path string) string {
	t.Helper()
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	return strings.TrimSuffix(string(data), "\n")
}
