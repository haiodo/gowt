package main

import (
	"bytes"
	"fmt"
	"os/exec"
	"strings"
)

// build compiles the app at dir into bin with the tags of a QA run and returns what "go build" wrote.
// The QA tag comes first and an extra one repeats it at most once. The binary is written over the
// one the previous cycle started, which a running unix process keeps: the executable is replaced by
// rename, not opened for writing. Windows refuses to replace a running executable, so there the
// build of a running app fails and the app keeps running, as it does for any other build error.
func build(dir, bin string, extra []string) (string, error) {
	tags := make([]string, 0, 1+len(extra))
	tags = append(tags, "gowtqa")
	for _, tag := range extra {
		if tag != "gowtqa" {
			tags = append(tags, tag)
		}
	}
	args := []string{"build", "-tags", strings.Join(tags, ","), "-o", bin, "."}
	cmd := exec.Command("go", args...)
	cmd.Dir = dir
	var out bytes.Buffer
	cmd.Stdout, cmd.Stderr = &out, &out
	if err := cmd.Run(); err != nil {
		return out.String(), fmt.Errorf("go %s: %w", strings.Join(args, " "), err)
	}
	return out.String(), nil
}
