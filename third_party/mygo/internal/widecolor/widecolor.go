// Package widecolor tells the package that paints colors outside the
// sRGB gamut (style.Oklch, style.P3), ui, when the first such color is
// made, so that apps that make none do not link what paints them.
//
// ui registers a Hook; the first wide color calls its EnableWide. The
// method is reached only through Made, which only the constructors of
// wide colors reach, so the linker keeps EnableWide, and what it turns
// on, only in apps that make wide colors.
package widecolor

import "sync"

// Hook is turned on when the program makes its first wide color.
type Hook interface {
	// EnableWide turns on what paints wide colors. It is called once,
	// from the goroutine that made the first wide color, or that
	// registers the hook after it.
	EnableWide()
}

var (
	mu   sync.Mutex
	hook Hook
	// enable is enableHook once a wide color was made, nil before: a
	// variable, so that Register does not reach EnableWide.
	enable func(h Hook)
)

// Register sets the hook, turning it on at once if a wide color was made
// before, as one made by a package initialized before the hook's. Safe
// from any goroutine.
func Register(h Hook) {
	mu.Lock()
	hook = h
	on := enable
	mu.Unlock()
	if on != nil {
		on(h)
	}
}

// Made tells that a wide color was made: its first call turns the hook
// on. Safe from any goroutine.
func Made() {
	mu.Lock()
	if enable != nil {
		mu.Unlock()
		return
	}
	enable = enableHook
	h := hook
	mu.Unlock()
	if h != nil {
		enableHook(h)
	}
}

func enableHook(h Hook) { h.EnableWide() }
