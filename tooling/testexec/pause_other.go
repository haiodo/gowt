//go:build !windows

package main

import "time"

type processPause struct{}

func suspendProcess(pid int) (*processPause, error) { return nil, nil }

func (p *processPause) waitDebugger(timeout time.Duration) error { return nil }

func (p *processPause) resume() error { return nil }
