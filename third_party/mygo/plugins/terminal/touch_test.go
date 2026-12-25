package terminal

import (
	"slices"
	"testing"
	"time"
)

// swipe drags a finger from (x, y) by dx and dy, and lifts it once it
// rested.
func swipe(tt *tester, x, y, dx, dy float32) {
	const n = 10
	tt.FingerDown(pt(x, y))
	for i := float32(1); i <= n; i++ {
		tt.Advance(16 * time.Millisecond)
		tt.FingerMove(pt(x+dx*i/n, y+dy*i/n))
	}
	tt.Advance(time.Second)
	tt.FingerUp(pt(x+dx, y+dy))
	tt.Frame()
}

// TestFingerScrolls: a finger going up or down scrolls the scrollback and
// keeps the selection, which one going across makes.
func TestFingerScrolls(t *testing.T) {
	term, tt, at, ch := scrolled(t)
	if !tt.SurfaceScrollsAt(pt(100, 100), -20) || !tt.SurfaceScrollsAt(pt(100, 100), 20) {
		t.Error("a native sheet around a wide terminal takes vertical drags")
	}
	bottom, _ := at()
	selection := func() string {
		term.mu.Lock()
		defer term.mu.Unlock()
		s, _ := term.selectionTextLocked()
		return s
	}
	swipe(tt, 40, ch*4.5, 60, 0)
	chosen := selection()
	if off, _ := at(); chosen == "" || off != bottom {
		t.Errorf("a finger going across selected %q and scrolled to %d, want some of a line and %d", chosen, off, bottom)
	}
	swipe(tt, 100, 20, 0, 120)
	// The first move only starts the pan, past the slop.
	if off, pull := at(); float32(bottom-off)*ch+pull < 100 || float32(bottom-off)*ch+pull > 120 {
		t.Errorf("a finger going down 120 went back %d rows and %v", bottom-off, pull)
	}
	if got := selection(); got != chosen {
		t.Errorf("scrolling left %q selected, want %q", got, chosen)
	}
}

// TestFingerFocuses: a tap gives the terminal the focus, for which a phone
// shows its keyboard, and scrolling does not.
func TestFingerFocuses(t *testing.T) {
	loadLib(t)
	term, err := New(Options{Conn: newPipe()})
	if err != nil {
		t.Fatal(err)
	}
	defer term.Close()
	tt := newTester(func() { View(term).Style(fill) }, 400, 200)
	swipe(tt, 100, 20, 0, 120)
	if tt.TextInputState().Active {
		t.Error("a finger going down took the focus")
	}
	tt.FingerDown(pt(100, 100))
	tt.FingerUp(pt(100, 100))
	tt.Frame()
	if !tt.TextInputState().Active {
		t.Error("a tap took no focus")
	}
}

// TestFingerTellsProgram: a program that takes the mouse hears a tap as a
// click, and a finger going up or down as the wheel alone.
func TestFingerTellsProgram(t *testing.T) {
	loadLib(t)
	conn := newPipe()
	term, err := New(Options{Conn: conn})
	if err != nil {
		t.Fatal(err)
	}
	defer term.Close()
	tt := newTester(func() { show(term) }, 400, 200)
	term.Feed([]byte("\x1b[?1000h\x1b[?1006h"))
	tt.Frame()
	conn.take(term)
	tt.FingerDown(pt(1, 1))
	if got := conn.take(term); got != "" {
		t.Errorf("a finger landing sent %q", got)
	}
	tt.FingerUp(pt(1, 1))
	tt.Frame()
	if got, want := conn.take(term), "\x1b[<0;1;1M\x1b[<0;1;1m"; got != want {
		t.Errorf("a tap sent %q, want %q", got, want)
	}
	ch := float32(term.v.cellH) / term.v.scale
	tt.FingerDown(pt(1, 1))
	tt.FingerMove(pt(1, 21))
	tt.FingerMove(pt(1, 21+2.5*ch))
	tt.FingerCancel()
	tt.Frame()
	if got, want := conn.take(term), "\x1b[<64;1;1M\x1b[<64;1;1M"; got != want {
		t.Errorf("a finger going down two rows sent %q, want %q", got, want)
	}
}

// TestFingerCopies: a finger held on a word chooses it, and held on what is
// selected keeps it, for the system's menu to copy.
func TestFingerCopies(t *testing.T) {
	loadLib(t)
	term, err := New(Options{Conn: newPipe()})
	if err != nil {
		t.Fatal(err)
	}
	defer term.Close()
	tt := newTester(func() { View(term).Style(fill) }, 400, 200)
	term.Feed([]byte("one two three four"))
	tt.Frame()
	cw, ch := float32(term.v.cellW)/term.v.scale, float32(term.v.cellH)/term.v.scale
	at := func(col float32) float32 { return float32(term.v.ox)/term.v.scale + (col+0.5)*cw }
	y := float32(term.v.oy)/term.v.scale + ch/2
	hold := func(col float32) string {
		tt.FingerDown(pt(at(col), y))
		tt.Advance(time.Second)
		tt.FingerUp(pt(at(col), y))
		tt.Frame()
		if menu, _ := tt.EditMenu(); !slices.Contains(menu, "copy") {
			t.Errorf("held on column %v, the menu has %q, want copy", col, menu)
		}
		tt.c.Clipboard().SetText("")
		term.v.Command("copy", true)
		return tt.Clipboard()
	}
	if got := hold(5); got != "two" {
		t.Errorf("a finger held on a word copies %q, want %q", got, "two")
	}
	if got := hold(10); got != "three" {
		t.Errorf("a finger held on another word copies %q, want %q", got, "three")
	}
	swipe(tt, at(4), y, 9*cw, 0)
	if got := hold(6); got != "two three" {
		t.Errorf("a finger held on what one selected copies %q, want %q", got, "two three")
	}
	// Hold on a word and drag across to extend the selection before lifting.
	tt.FingerDown(pt(at(5), y))
	tt.Advance(time.Second)
	tt.FingerMove(pt(at(10), y))
	tt.FingerUp(pt(at(10), y))
	tt.Frame()
	if menu, _ := tt.EditMenu(); !slices.Contains(menu, "copy") {
		t.Errorf("held and dragged, the menu has %q, want copy", menu)
	}
	tt.c.Clipboard().SetText("")
	term.v.Command("copy", true)
	if got := tt.Clipboard(); got != "two three" {
		t.Errorf("a finger held and dragged copies %q, want %q", got, "two three")
	}
}
