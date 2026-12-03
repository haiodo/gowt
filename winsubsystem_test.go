package gowt_test

import (
	"encoding/binary"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

// IMAGE_SUBSYSTEM_WINDOWS_GUI and IMAGE_SUBSYSTEM_WINDOWS_CUI from winnt.h.
const (
	subsystemWindowsGUI = 2
	subsystemWindowsCUI = 3
)

// peSubsystem reads OptionalHeader.Subsystem: 68 bytes from the start of the optional header, not
// from the start of the file. PE32 and PE32+ lay out everything up to there the same way.
func peSubsystem(t *testing.T, path string) uint16 {
	t.Helper()
	b, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	if len(b) < 0x40 {
		t.Fatalf("%s: %d bytes, no DOS header", path, len(b))
	}
	pe := int(binary.LittleEndian.Uint32(b[0x3C:])) // e_lfanew
	if len(b) < pe+24 || string(b[pe:pe+4]) != "PE\x00\x00" {
		t.Fatalf("%s: no PE signature at %#x", path, pe)
	}
	opt := pe + 24 // the 4 signature bytes and the 20 of the COFF header
	if len(b) < opt+70 {
		t.Fatalf("%s: %d bytes, truncated optional header", path, len(b))
	}
	if magic := binary.LittleEndian.Uint16(b[opt:]); magic != 0x10b && magic != 0x20b {
		t.Fatalf("%s: optional header magic %#x", path, magic)
	}
	return binary.LittleEndian.Uint16(b[opt+68:])
}

// TestWindowsGUISubsystem checks the linker flag on both Windows architectures; the build without
// the flag is the control that catches a parser which always sees the GUI subsystem.
func TestWindowsGUISubsystem(t *testing.T) {
	if testing.Short() {
		t.Skip("cross-compiles the hello example")
	}
	for _, arch := range []string{"amd64", "arm64"} {
		t.Run(arch, func(t *testing.T) {
			for _, tc := range []struct {
				name  string
				flags []string
				want  uint16
			}{
				{"windowsgui", []string{"-ldflags=-H=windowsgui"}, subsystemWindowsGUI},
				{"console", nil, subsystemWindowsCUI},
			} {
				t.Run(tc.name, func(t *testing.T) {
					exe := buildHello(t, arch, tc.flags...)
					if got := peSubsystem(t, exe); got != tc.want {
						t.Errorf("%s subsystem %d, want %d", filepath.Base(exe), got, tc.want)
					}
				})
			}
		})
	}
}

func buildHello(t *testing.T, arch string, flags ...string) string {
	t.Helper()
	exe := filepath.Join(t.TempDir(), "hello.exe")
	args := append([]string{"build", "-o", exe}, flags...)
	args = append(args, "./examples/hello")
	cmd := exec.Command("go", args...)
	cmd.Env = append(os.Environ(), "GOOS=windows", "GOARCH="+arch, "CGO_ENABLED=0")
	if out, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("go %s: %v\n%s", strings.Join(args, " "), err, out)
	}
	return exe
}
