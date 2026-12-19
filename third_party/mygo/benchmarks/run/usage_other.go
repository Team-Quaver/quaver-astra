//go:build !darwin && !windows

package main

import (
	"errors"
	"runtime"
	"time"
)

// usage is what a process has used up to now.
type usage struct {
	cpu             time.Duration
	footprint, peak uint64
}

// usageOf is implemented on macOS and Windows.
func usageOf(int) (usage, error) { return usage{}, errors.New("the comparison runs on macOS or Windows") }

func windowOnScreen(int) bool { return false }

func machine() Machine {
	return Machine{OS: runtime.GOOS, CPUs: runtime.NumCPU()}
}
