// testexec records test process termination for go test -exec.
package main

import (
	"encoding/json"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"
	"time"
)

type runMetadata struct {
	Started     string   `json:"started"`
	Executable  string   `json:"executable"`
	Args        []string `json:"args"`
	PID         int      `json:"pid"`
	Duration    string   `json:"duration"`
	ExitCode    int      `json:"exit_code"`
	ExitHex     string   `json:"exit_hex"`
	GOOS        string   `json:"goos"`
	GOARCH      string   `json:"goarch"`
	GOTRACEBACK string   `json:"gotraceback"`
	GODEBUG     string   `json:"godebug"`
	GOFLAGS     string   `json:"goflags"`
}

func isTestBinary(path string) bool {
	base := filepath.Base(path)
	if runtime.GOOS == "windows" {
		return strings.HasSuffix(base, ".test.exe")
	}
	return strings.HasSuffix(base, ".test")
}

func writeMetadata(path string, meta runMetadata) error {
	data, err := json.MarshalIndent(meta, "", "  ")
	if err != nil {
		return err
	}
	return os.WriteFile(path, append(data, '\n'), 0644)
}

func procdumpArgs(pid int, crashDir string) []string {
	return []string{"-accepteula", "-ma", "-e", "1", "-f", "C0000005", "-n", "1", strconv.Itoa(pid), crashDir}
}

func main() {
	if len(os.Args) < 2 {
		fmt.Fprintln(os.Stderr, "testexec: missing executable")
		os.Exit(1)
	}
	cmd := exec.Command(os.Args[1], os.Args[2:]...)
	cmd.Stdin, cmd.Stdout, cmd.Stderr = os.Stdin, os.Stdout, os.Stderr
	started := time.Now()
	crashDir := os.Getenv("GOWT_CRASH_DIR")
	procdump := os.Getenv("GOWT_PROCDUMP")
	capture := procdump != "" && crashDir != "" && isTestBinary(os.Args[1])
	if err := cmd.Start(); err != nil {
		fmt.Fprintf(os.Stderr, "testexec: start executable=%q args=%q error=%v\n", os.Args[1], os.Args[2:], err)
		os.Exit(1)
	}
	var pause *processPause
	if capture {
		var suspendErr error
		pause, suspendErr = suspendProcess(cmd.Process.Pid)
		if suspendErr != nil {
			fmt.Fprintf(os.Stderr, "testexec: suspend pid=%d error=%v\n", cmd.Process.Pid, suspendErr)
		}
	}
	fmt.Fprintf(os.Stderr, "testexec: start pid=%d executable=%q args=%q\n", cmd.Process.Pid, os.Args[1], os.Args[2:])
	var monitor *exec.Cmd
	var monitorLog *os.File
	var metadataPath string
	if capture {
		logPath := filepath.Join(crashDir, fmt.Sprintf("procdump-%d.log", cmd.Process.Pid))
		metadataPath = filepath.Join(crashDir, fmt.Sprintf("procdump-%d.json", cmd.Process.Pid))
		logErr := os.MkdirAll(crashDir, 0755)
		if logErr == nil {
			monitorLog, logErr = os.Create(logPath)
		}
		if logErr != nil {
			fmt.Fprintf(os.Stderr, "testexec: procdump log=%q error=%v\n", logPath, logErr)
		} else {
			fmt.Fprintf(os.Stderr, "testexec: procdump log=%q\n", logPath)
			monitor = exec.Command(procdump, procdumpArgs(cmd.Process.Pid, crashDir)...)
			monitor.Stdout, monitor.Stderr = monitorLog, monitorLog
			if err := monitor.Start(); err != nil {
				fmt.Fprintf(os.Stderr, "testexec: procdump start error=%v\n", err)
				monitor = nil
			}
		}
		if pause != nil {
			if monitor != nil {
				if waitErr := pause.waitDebugger(3 * time.Second); waitErr != nil {
					fmt.Fprintf(os.Stderr, "testexec: debugger wait pid=%d error=%v\n", cmd.Process.Pid, waitErr)
				}
			}
			if resumeErr := pause.resume(); resumeErr != nil {
				fmt.Fprintf(os.Stderr, "testexec: resume pid=%d error=%v\n", cmd.Process.Pid, resumeErr)
			}
		}
	}
	err := cmd.Wait()
	duration := time.Since(started)
	code := cmd.ProcessState.ExitCode()
	fmt.Fprintf(os.Stderr, "testexec: complete pid=%d duration=%s exit=%d hex=0x%08X error=%v\n", cmd.Process.Pid, duration, code, uint32(code), err)
	if monitor != nil {
		done := make(chan error, 1)
		go func() { done <- monitor.Wait() }()
		select {
		case err := <-done:
			fmt.Fprintf(os.Stderr, "testexec: procdump complete error=%v\n", err)
		case <-time.After(15 * time.Second):
			fmt.Fprintf(os.Stderr, "testexec: procdump timeout error=%v\n", monitor.Process.Kill())
			<-done
		}
	}
	if monitorLog != nil {
		monitorLog.Close()
	}
	if capture {
		meta := runMetadata{
			Started:     started.UTC().Format(time.RFC3339Nano),
			Executable:  os.Args[1],
			Args:        os.Args[2:],
			PID:         cmd.Process.Pid,
			Duration:    duration.String(),
			ExitCode:    code,
			ExitHex:     fmt.Sprintf("0x%08X", uint32(code)),
			GOOS:        runtime.GOOS,
			GOARCH:      runtime.GOARCH,
			GOTRACEBACK: os.Getenv("GOTRACEBACK"),
			GODEBUG:     os.Getenv("GODEBUG"),
			GOFLAGS:     os.Getenv("GOFLAGS"),
		}
		if metaErr := writeMetadata(metadataPath, meta); metaErr != nil {
			fmt.Fprintf(os.Stderr, "testexec: metadata path=%q error=%v\n", metadataPath, metaErr)
		}
	}
	if capture && code != 0 {
		binary, copyErr := os.ReadFile(os.Args[1])
		if copyErr == nil {
			copyErr = os.WriteFile(filepath.Join(crashDir, fmt.Sprintf("%d-%s", cmd.Process.Pid, filepath.Base(os.Args[1]))), binary, 0755)
		}
		if copyErr != nil {
			fmt.Fprintf(os.Stderr, "testexec: copy executable error=%v\n", copyErr)
		}
	}
	if code < 0 {
		code = 1
	}
	os.Exit(code)
}
