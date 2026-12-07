package main

import (
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func TestParseOptions(t *testing.T) {
	for _, tc := range []struct {
		name string
		args []string
		opts options
		err  string
	}{
		{name: "default", opts: options{dir: ".", interval: defaultInterval}},
		{name: "dir", args: []string{"./examples/qa"}, opts: options{dir: "./examples/qa", interval: defaultInterval}},
		{name: "bin", args: []string{"-bin", "./bin/app", "."}, opts: options{dir: ".", bin: "./bin/app", interval: defaultInterval}},
		{name: "tags", args: []string{"-tags", "debugctx, gowtqa"}, opts: options{dir: ".", tags: []string{"debugctx", "gowtqa"}, interval: defaultInterval}},
		{name: "interval", args: []string{"-interval", "1s"}, opts: options{dir: ".", interval: time.Second}},
		{name: "unknown flag", args: []string{"-watch", "x"}, err: "flag provided but not defined: -watch"},
		{name: "two dirs", args: []string{"a", "b"}, err: `unexpected arguments ["b"]`},
		{name: "empty dir", args: []string{""}, err: "the app dir is empty"},
		{name: "zero interval", args: []string{"-interval", "0"}, err: "-interval must be positive"},
		{name: "negative interval", args: []string{"-interval", "-1s"}, err: "-interval must be positive"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			opts, err := parseOptions(tc.args)
			switch {
			case tc.err == "" && err != nil:
				t.Fatalf("parseOptions(%q): %v", tc.args, err)
			case tc.err != "" && err == nil:
				t.Fatalf("parseOptions(%q) = %+v, want error %q", tc.args, opts, tc.err)
			case tc.err != "" && !strings.Contains(err.Error(), tc.err):
				t.Fatalf("parseOptions(%q) error %q, want it to contain %q", tc.args, err, tc.err)
			}
			if opts.dir != tc.opts.dir || opts.bin != tc.opts.bin || opts.interval != tc.opts.interval ||
				strings.Join(opts.tags, ",") != strings.Join(tc.opts.tags, ",") {
				t.Errorf("parseOptions(%q) = %+v, want %+v", tc.args, opts, tc.opts)
			}
		})
	}
}

func TestAppEnvReplacesTheQAVariablesOfAnotherRun(t *testing.T) {
	runDir := t.TempDir()
	t.Setenv("GOWT_QA_SOCKET", "/old/s")
	t.Setenv("GOWT_QA_DATA", "/old/data")
	t.Setenv("GOWT_QA_SNAPSHOT", "/old/snapshot.json")
	t.Setenv("GOWT_DEV_TEST_MARK", "kept")
	r := &runner{runDir: runDir, sock: "/new/s"}

	env := envMap(r.appEnv(""))
	if got, want := env["GOWT_QA_SOCKET"], "/new/s"; got != want {
		t.Errorf("%s = %q, want %q", "GOWT_QA_SOCKET", got, want)
	}
	if got, want := env["GOWT_QA_DATA"], filepath.Join(runDir, "data"); got != want {
		t.Errorf("%s = %q, want %q", "GOWT_QA_DATA", got, want)
	}
	if _, ok := env["GOWT_QA_SNAPSHOT"]; ok {
		t.Errorf("GOWT_QA_SNAPSHOT = %q without a snapshot, want it absent", env["GOWT_QA_SNAPSHOT"])
	}
	if got, want := env["GOWT_DEV_TEST_MARK"], "kept"; got != want {
		t.Errorf("GOWT_DEV_TEST_MARK = %q, want %q", got, want)
	}

	snapshot := filepath.Join(runDir, "snapshot.json")
	if got, want := envMap(r.appEnv(snapshot))["GOWT_QA_SNAPSHOT"], snapshot; got != want {
		t.Errorf("%s = %q, want %q", "GOWT_QA_SNAPSHOT", got, want)
	}
}

// envMap reads an environment list into a map, the last value of a name winning.
func envMap(env []string) map[string]string {
	m := make(map[string]string, len(env))
	for _, kv := range env {
		if name, value, ok := strings.Cut(kv, "="); ok {
			m[name] = value
		}
	}
	return m
}

func TestHasRemembered(t *testing.T) {
	for _, tc := range []struct {
		name string
		doc  string
		want bool
	}{
		{name: "window", doc: `{"remembered":{"app.window":{"x":1,"y":2}},"stores":{}}`, want: true},
		{name: "nothing remembered", doc: `{"remembered":{},"stores":{}}`},
		{name: "stores only", doc: `{"stores":{"theme":"dark"}}`},
		{name: "unknown document", doc: `not a document`, want: true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			if got := hasRemembered([]byte(tc.doc)); got != tc.want {
				t.Errorf("hasRemembered(%s) = %v, want %v", tc.doc, got, tc.want)
			}
		})
	}
}
