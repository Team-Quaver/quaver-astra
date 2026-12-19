package ui

import (
	"testing"
	"time"

	"github.com/egoist/mygo/style"
)

// An app's motion setting overrides the desktop's: MotionReduced jumps
// where the desktop asks for full motion, MotionFull moves where it asks
// for less, and MotionSystem follows it again; Preferences tells what
// the window does, and the desktop's changes still arrive.
func TestMotionSetting(t *testing.T) {
	open := NewSignal(false)
	var c *Context
	tt := NewTester(func() {
		c = Current()
		Column().Children(func() {
			Collapsible("Advanced", open, func() {
				Box().Style(style.Height(100))
			})
			Button("After")
		})
	}, 400, 400)
	y := func() float32 { r, _ := tt.Find("After"); return r.Y }
	type step struct {
		desktop bool
		setting MotionSetting
		reduce  bool
	}
	for _, s := range []step{
		{false, MotionReduced, true},
		{true, MotionFull, false},
		{true, MotionSystem, true},
		{false, MotionSystem, false},
	} {
		tt.SetReduceMotion(s.desktop)
		c.SetMotion(s.setting)
		if got := c.Preferences().ReduceMotion; got != s.reduce {
			t.Errorf("desktop %v, setting %v: Preferences().ReduceMotion %v, want %v", s.desktop, s.setting, got, s.reduce)
		}
		open.Set(!open.Peek())
		tt.Frame()
		at := y()
		tt.Advance(500 * time.Millisecond)
		if moved := at != y(); moved == s.reduce {
			t.Errorf("desktop %v, setting %v: moved over time %v, want %v", s.desktop, s.setting, moved, !s.reduce)
		}
	}
}
