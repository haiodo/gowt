//go:build windows

package main

import (
	"fmt"
	"time"
	"unsafe"

	"golang.org/x/sys/windows"
)

var (
	ntdll                   = windows.NewLazySystemDLL("ntdll.dll")
	kernel32                = windows.NewLazySystemDLL("kernel32.dll")
	procNtSuspendProcess    = ntdll.NewProc("NtSuspendProcess")
	procNtResumeProcess     = ntdll.NewProc("NtResumeProcess")
	procCheckRemoteDebugger = kernel32.NewProc("CheckRemoteDebuggerPresent")
)

type processPause struct {
	handle windows.Handle
}

func suspendProcess(pid int) (*processPause, error) {
	handle, err := windows.OpenProcess(windows.PROCESS_SUSPEND_RESUME|windows.PROCESS_QUERY_INFORMATION, false, uint32(pid))
	if err != nil {
		return nil, err
	}
	if status, _, _ := procNtSuspendProcess.Call(uintptr(handle)); status != 0 {
		windows.CloseHandle(handle)
		return nil, fmt.Errorf("NtSuspendProcess status=0x%08X", uint32(status))
	}
	return &processPause{handle: handle}, nil
}

func (p *processPause) waitDebugger(timeout time.Duration) error {
	deadline := time.Now().Add(timeout)
	for {
		var present int32
		ok, _, err := procCheckRemoteDebugger.Call(uintptr(p.handle), uintptr(unsafe.Pointer(&present)))
		if ok == 0 {
			return fmt.Errorf("CheckRemoteDebuggerPresent: %w", err)
		}
		if present != 0 {
			return nil
		}
		if time.Now().After(deadline) {
			return fmt.Errorf("debugger not attached within %s", timeout)
		}
		time.Sleep(5 * time.Millisecond)
	}
}

func (p *processPause) resume() error {
	var err error
	if status, _, _ := procNtResumeProcess.Call(uintptr(p.handle)); status != 0 {
		err = fmt.Errorf("NtResumeProcess status=0x%08X", uint32(status))
	}
	if closeErr := windows.CloseHandle(p.handle); err == nil {
		err = closeErr
	}
	p.handle = 0
	return err
}
