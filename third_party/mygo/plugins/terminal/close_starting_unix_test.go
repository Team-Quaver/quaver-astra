//go:build (darwin && !ios) || (linux && !android)

package terminal

import (
	"os/signal"
	"syscall"
)

// ignoreHangup lets this process outlive the hangup closing its terminal sends.
func ignoreHangup() { signal.Ignore(syscall.SIGHUP) }
