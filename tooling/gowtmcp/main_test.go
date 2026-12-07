package main

import (
	"strings"
	"testing"
)

func TestParseOptions(t *testing.T) {
	for _, tc := range []struct {
		name string
		args []string
		opts options
		err  string
	}{
		{name: "app", args: []string{"--app", "./bin/qaapp"}, opts: options{app: "./bin/qaapp"}},
		{name: "attach", args: []string{"--attach", "/tmp/q123/s"}, opts: options{attach: "/tmp/q123/s"}},
		{name: "equals", args: []string{"--attach=/tmp/q123/s"}, opts: options{attach: "/tmp/q123/s"}},
		{name: "both", args: []string{"--app", "./qaapp", "--attach", "/tmp/q/s"}, err: "give one of --app and --attach, not both"},
		{name: "neither", err: "give one of --app and --attach"},
		{name: "extra", args: []string{"--app", "./qaapp", "now"}, err: `unexpected arguments ["now"]`},
		{name: "unknown", args: []string{"--sock", "/tmp/q/s"}, err: "flag provided but not defined: -sock"},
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
			if opts != tc.opts {
				t.Errorf("parseOptions(%q) = %+v, want %+v", tc.args, opts, tc.opts)
			}
		})
	}
}
