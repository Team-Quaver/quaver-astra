package main

import (
	"slices"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"
)

// testPiano is a piano whose keys sound nowhere: it notes what it strikes,
// as tests must not sound on the machine running them.
func testPiano() (*piano, *[]int) {
	p := newPiano()
	var struck []int
	p.strike = func(note int) func() {
		struck = append(struck, note)
		return func() {}
	}
	return p, &struck
}

func TestView(t *testing.T) {
	p, struck := testPiano()
	tt := ui.NewTester(p.view, keyboardWidth+48, 330)
	for _, s := range songs {
		if !tt.HasText(s.name) {
			t.Errorf("no %q button in %q", s.name, tt.Texts())
		}
	}
	// The computer's keys play from C4 while held, and Left
	// moves them an octave down.
	tt.KeyPress(0, ui.KeyZ)
	tt.KeyRelease(0, ui.KeyZ)
	tt.Key(0, ui.KeyLeft)
	tt.Key(0, ui.KeyQ)
	if !slices.Equal(*struck, []int{60, 60}) || !tt.HasText("Keys Z–M and Q–I play from C3 · Space sustains · ← → change octaves") {
		t.Errorf("struck %v, texts %q", *struck, tt.Texts())
	}
	// A press on the keyboard plays the key under it.
	r, _ := tt.Find("Piano")
	*struck = nil
	tt.ClickAt(ui.Point{X: r.X + whiteWidth*r.W/keyboardWidth/2, Y: r.Y + r.H - 10})
	if !slices.Equal(*struck, []int{48}) {
		t.Errorf("a click on C3 struck %v", *struck)
	}
	if u := tt.Untracked(); len(u) > 0 {
		t.Errorf("signals read once, outside any binding, at %v", u)
	}
}

// A tune plays on the window's clock, and Stop ends it.
func TestPlay(t *testing.T) {
	p, struck := testPiano()
	tt := ui.NewTester(p.view, keyboardWidth+48, 330)
	if err := tt.Click("Ode to Joy"); err != nil {
		t.Fatal(err)
	}
	if !slices.Equal(*struck, []int{64, 48}) {
		t.Errorf("the tune's first chord struck %v", *struck)
	}
	tt.Advance(time.Second)
	if len(*struck) < 4 || p.song.Peek() == nil {
		t.Errorf("a second in, struck %v", *struck)
	}
	if err := tt.Click("Stop"); err != nil {
		t.Fatal(err)
	}
	n := len(*struck)
	tt.Advance(10 * time.Second)
	if len(*struck) != n || len(p.sources) != 0 {
		t.Errorf("stopped, it struck %v, holds %v", (*struck)[n:], p.sources)
	}
}
func TestKeys(t *testing.T) {
	if n := whites(); n != 22 {
		t.Errorf("%d white keys, want 22", n)
	}
	// The left half of C♯3's black key, then C3 below it, then D3.
	if got := keyAt(whiteWidth-2, 10); got != 49 {
		t.Errorf("keyAt over C#3 = %d", got)
	}
	if got := keyAt(whiteWidth-2, blackHeight+10); got != 48 {
		t.Errorf("keyAt below C#3 = %d", got)
	}
	if got := keyAt(whiteWidth+blackWidth, 10); got != 50 {
		t.Errorf("keyAt right of C#3 = %d", got)
	}
	if got := keyAt(keyboardWidth+5, 10); got != -1 {
		t.Errorf("keyAt past the keyboard = %d", got)
	}
}

func TestSongs(t *testing.T) {
	for _, s := range songs {
		for _, ev := range s.events() {
			for _, n := range ev.notes {
				if n < lowest || n > highest {
					t.Errorf("%s plays %d, off the keyboard", s.name, n)
				}
			}
		}
	}
	if noteNumber("A4") != 69 || noteNumber("C#4") != 61 {
		t.Error("noteNumber")
	}
}

// A4 sounds at 440 Hz, after its hammer.
func TestSynth(t *testing.T) {
	s := synthSamples(69)
	if d := float64(len(s)) / synthRate; d < 1.4 || d > 4 {
		t.Errorf("A4 lasts %v s", d)
	}
	// The period is the lag the sound best correlates with itself at,
	// between 300 and 600 Hz.
	best, lag := 0.0, 0
	for l := synthRate / 600; l <= synthRate/300; l++ {
		c := 0.0
		for i := synthRate / 10; i < synthRate*6/10; i++ {
			c += float64(s[i]) * float64(s[i+l])
		}
		if c > best {
			best, lag = c, l
		}
	}
	if f := float64(synthRate) / float64(lag); f < 430 || f > 450 {
		t.Errorf("A4 at %v Hz", f)
	}
}
