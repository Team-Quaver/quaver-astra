package terminal

import (
	"sync"
	"time"
)

// Wait out quick tab switches. Once idle, compress a bounded amount
// at a time, letting output and a returning view in between steps.
const (
	compressionIdle = 5 * time.Second
	compressionStep = 10 * time.Millisecond
)

// Each unmount gets a new compression, guarded by Terminal.mu. A timer
// already firing when a view returns must not run for a later unmount.
type compression struct {
	timer    *time.Timer
	activity uint64
	read     bool
}

// scheduleCompression starts an idle wait, if none is underway. Called
// with t.mu held after output and after reads that can unpack history.
func (t *Terminal) scheduleCompression() {
	c := t.compression
	if c == nil || c.timer != nil {
		return
	}
	// The alternate screen reports no scrollback, but Ghostty can
	// still compress the primary screen behind it.
	if t.term.ScrollbackRows() == 0 && !t.term.AltScreen() {
		return
	}
	c.activity = t.term.Activity()
	c.timer = time.AfterFunc(compressionIdle, func() { t.compress(c) })
}

// Reading the scrollback can unpack pages without changing the activity
// token (Text). Postpone a pending step or start a new idle wait.
func (t *Terminal) afterScrollbackRead() {
	if c := t.compression; c != nil && c.timer != nil {
		c.read = true
		return
	}
	t.scheduleCompression()
}

// Only the timer callbacks take this lock. A whole window's worth of
// tabs going away together shouldn't compress on every core at once.
var compressMu sync.Mutex

func (t *Terminal) compress(c *compression) {
	compressMu.Lock()
	defer compressMu.Unlock()
	t.mu.Lock()
	defer t.mu.Unlock()
	if t.compression != c {
		return
	}
	// Sampling here saves resetting a timer on every write.
	// Ghostty changes the token when the set of cold pages may change.
	if activity := t.term.Activity(); activity != c.activity || c.read {
		c.read = false
		c.activity = activity
		c.timer.Reset(compressionIdle)
	} else if t.term.Compress() {
		c.timer.Reset(compressionStep)
	} else {
		c.timer = nil
	}
}

// stopCompression runs under t.mu on mount and Close.
func (t *Terminal) stopCompression() {
	if c := t.compression; c != nil && c.timer != nil {
		c.timer.Stop()
	}
	t.compression = nil
}
