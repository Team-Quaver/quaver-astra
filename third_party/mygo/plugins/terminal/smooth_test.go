package terminal

import (
	"fmt"
	"math"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

// scrolled returns a terminal with 100 lines of history in a Tester, at
// the bottom, and how to read where its viewport is: its top row, and how
// far the content is pulled down past it, in DIPs.
func scrolled(t *testing.T) (*Terminal, *tester, func() (uint64, float32), float32) {
	t.Helper()
	loadLib(t)
	term, err := New(Options{Conn: newPipe()})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { term.Close() })
	tt := newTester(func() { show(term) }, 400, 200)
	var b strings.Builder
	for i := range 100 {
		b.WriteString("line " + itoa(i) + "\r\n")
	}
	term.Feed([]byte(b.String()))
	tt.Frame()
	at := func() (uint64, float32) {
		term.mu.Lock()
		defer term.mu.Unlock()
		return term.term.Scrollbar().Offset, term.v.pull
	}
	return term, tt, at, float32(term.v.cellH) / term.v.scale
}

// TestTouchpadScrollsByPixels: a touchpad's moves scroll the scrollback
// by pixels: half a row pulls the content down half a row, showing the
// row above, and the viewport moves by whole rows only.
func TestTouchpadScrollsByPixels(t *testing.T) {
	_, tt, at, ch := scrolled(t)
	bottom, _ := at()
	tt.Scroll(100, 100, 0, -ch/2)
	tt.Advance(100 * time.Millisecond)
	if off, pull := at(); off != bottom || pull != ch/2 {
		t.Errorf("half a row up: offset %d, pull %v; want %d, %v", off, pull, bottom, ch/2)
	}
	// A paint for something else, as the cursor's blink, leaves the
	// content where it is, at the bottom too.
	tt.Advance(2 * blinkPeriod)
	if off, pull := at(); off != bottom || pull != ch/2 {
		t.Errorf("half a row up, past a blink: offset %d, pull %v; want %d, %v", off, pull, bottom, ch/2)
	}
	tt.Scroll(100, 100, 0, -ch)
	tt.Advance(100 * time.Millisecond)
	if off, pull := at(); off != bottom-1 || pull != ch/2 {
		t.Errorf("a row and a half up: offset %d, pull %v; want %d, %v", off, pull, bottom-1, ch/2)
	}
	tt.Scroll(100, 100, 0, 3*ch)
	tt.Advance(100 * time.Millisecond)
	if off, pull := at(); off != bottom || pull != 0 {
		t.Errorf("back down past the bottom: offset %d, pull %v; want %d, 0", off, pull, bottom)
	}
}

// TestTouchpadMovesEveryFrame: moves that come once a frame scroll every
// frame by about as much, though each lands just before or after a frame.
func TestTouchpadMovesEveryFrame(t *testing.T) {
	_, tt, at, ch := scrolled(t)
	pos := func() float32 {
		off, pull := at()
		return float32(off)*ch - pull
	}
	last := pos()
	var moves []float32
	for i := range 30 {
		// A move every 8 ms, 2 DIPs each; frames come at 60 Hz.
		tt.Scroll(100, 100, 0, -2)
		tt.Advance(8 * time.Millisecond)
		if i%2 == 1 {
			p := pos()
			moves = append(moves, last-p)
			last = p
		}
	}
	for i, m := range moves[2:] {
		if m < 2 || m > 6 {
			t.Errorf("frame %d moved %v DIPs, want about 4: %v", i+2, m, moves)
			break
		}
	}
}

// TestNotchGlides: a wheel's notch glides its three rows, rather than
// jumping them, and lands on a row.
func TestNotchGlides(t *testing.T) {
	_, tt, at, _ := scrolled(t)
	bottom, _ := at()
	tt.Wheel(100, 100, 0, -hostNotch())
	tt.Advance(notchGlide / 4)
	if off, pull := at(); off == bottom-3 && pull == 0 || off == bottom && pull == 0 {
		t.Errorf("a quarter of the way through the glide: offset %d, pull %v, not on the way", off, pull)
	}
	tt.Advance(notchGlide)
	if off, pull := at(); off != bottom-3 || pull != 0 {
		t.Errorf("after the glide: offset %d, pull %v; want %d, 0", off, pull, bottom-3)
	}
}

// TestNotchWhileAFrameWaits: a notch that comes while a frame waits for the
// display is later than the frame's time, which must not take the content the
// other way: at an end that would drop the notch.
func TestNotchWhileAFrameWaits(t *testing.T) {
	term, _, at, ch := scrolled(t)
	bottom, _ := at()
	step := func(dy float32, frame, notch time.Time) {
		term.mu.Lock()
		defer term.mu.Unlock()
		v := term.v
		v.smooth.notch(notch, float64(dy), false)
		v.stepScroll(term.term, frame)
		if !v.smooth.moving() {
			t.Fatal("the frame before the notch ended its glide")
		}
		v.stepScroll(term.term, frame.Add(notchGlide))
	}
	now := time.Now()
	step(-3*ch, now, now.Add(8*time.Millisecond))
	if off, _ := at(); off != bottom-3 {
		t.Errorf("up from the bottom: offset %d, want %d", off, bottom-3)
	}
	term.ScrollToRow(0)
	now = now.Add(time.Second)
	step(3*ch, now, now.Add(8*time.Millisecond))
	if off, _ := at(); off != 3 {
		t.Errorf("down from the top: offset %d, want 3", off)
	}
}

// TestFastNotchesKeepTheirWay: notches that come as fast as the frames, or
// faster, take the content as far as they say, and never back, whether the
// frames are stamped as they draw or before the notches they show.
func TestFastNotchesKeepTheirWay(t *testing.T) {
	const ms = time.Millisecond
	for _, late := range []time.Duration{0, 4 * ms, 12 * ms} {
		for _, every := range []time.Duration{8 * ms, 16 * ms, 30 * ms} {
			var s smoothScroll
			start := time.Now()
			var sent, moved, during float64
			var next time.Duration
			for at := time.Duration(0); at < 1500*ms; at += 16 * ms {
				for ; next <= at && next < 1000*ms; next += every {
					s.notch(start.Add(next), 60, false)
					sent += 60
				}
				d := s.advance(start.Add(at - late))
				if d < 0 {
					t.Fatalf("a notch every %v, frames %v late: a frame moves back by %v", every, late, -d)
				}
				moved += d
				if at < 1000*ms {
					during = moved
				}
			}
			if math.Abs(moved-sent) > 0.1 || during < sent/2 {
				t.Errorf("a notch every %v, frames %v late: moved %v, %v of it meanwhile; want %v", every, late, moved, during, sent)
			}
		}
	}
}

// TestPulledPaintStaysInside: rows pulled down part of the way show in the
// view only, not over what is above and below it: the row above the first,
// the backgrounds that extend into the padding, and a painter's cursor.
func TestPulledPaintStaysInside(t *testing.T) {
	loadLib(t)
	term, err := New(Options{
		Conn: newPipe(), PaddingColor: PaddingExtendAlways,
		CursorPainter: func(p *ui.Painter, c CursorPaint) {
			if c.Layer == CursorUnder {
				p.Fill(c.Cell, style.Hex("#ff0000"), 0)
			}
		},
	})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { term.Close() })
	const w, h, edge = 400, 200, 50
	tt := newTester(func() {
		ui.Column().Style(fill).Children(func() {
			ui.Box().Style(style.Height(edge), style.Background(style.Hex("#00ff00")))
			View(term).Style(style.Grow(1), style.MinHeight(0)).Focus()
			ui.Box().Style(style.Height(edge), style.Background(style.Hex("#00ff00")))
		})
	}, w, h)
	term.Feed([]byte("\x1b[44m" + strings.Repeat(strings.Repeat("M", 200)+"\r\n", 20)))
	tt.Frame()
	ch := float32(term.v.cellH) / term.v.scale
	tt.Scroll(100, 100, 0, -ch/2)
	tt.Advance(100 * time.Millisecond)
	term.mu.Lock()
	pull, above := term.v.pull, term.v.aboveOK
	term.mu.Unlock()
	if pull <= 0 || !above {
		t.Fatalf("pull %v, row above %v: nothing is pulled", pull, above)
	}
	img, s := tt.Image(), term.v.scale
	for y := range int(h * s) {
		if y >= int(edge*s) && y < int((h-edge)*s) {
			continue
		}
		for x := range int(w * s) {
			if c := img.RGBAAt(x, y); c.R != 0 || c.G != 255 || c.B != 0 {
				t.Fatalf("the terminal paints outside its view, at %d, %d: %v", x, y, c)
			}
		}
	}
}

// TestTypingStopsTheScroll: a key typed while the scrollback moves goes
// back to the bottom and stays there.
func TestTypingStopsTheScroll(t *testing.T) {
	_, tt, at, _ := scrolled(t)
	bottom, _ := at()
	for range 10 {
		tt.Scroll(100, 100, 0, -16)
		tt.Advance(8 * time.Millisecond)
	}
	tt.Wheel(100, 100, 0, -hostNotch()) // and a notch, still gliding
	tt.Advance(notchGlide / 4)
	tt.Type("x")
	tt.Advance(time.Second)
	if off, pull := at(); off != bottom || pull != 0 {
		t.Errorf("after typing: offset %d, pull %v; want %d, 0", off, pull, bottom)
	}
}

// TestPressWhilePulled: a press lands on the row drawn under it while the
// content is pulled down part of a row, also in the lower part of a row,
// which the pull moves over the top of the next row's cell.
func TestPressWhilePulled(t *testing.T) {
	term, tt, at, ch := scrolled(t)
	bottom, _ := at()
	tt.Scroll(100, 100, 0, -ch/2)
	tt.Advance(100 * time.Millisecond)
	if off, pull := at(); off != bottom || pull != ch/2 {
		t.Fatalf("half a row up: offset %d, pull %v; want %d, %v", off, pull, bottom, ch/2)
	}
	// Row 2 is drawn half a row lower: the lower part of it is where row
	// 3's cell is without the pull.
	x0, y := cellCenter(term, 0, 2)
	y += ch * 0.8 // 0.8 of the way down row 2 as drawn
	x1, _ := cellCenter(term, 7, 2)
	tt.Press(x0-2, y)
	// The press settles the content on its rows, half a row up: the drag
	// follows row 2 there.
	if off, pull := at(); off != bottom || pull != 0 {
		t.Errorf("after the press: offset %d, pull %v; want %d, 0", off, pull, bottom)
	}
	y -= ch / 2
	tt.Move(x1+2, y)
	tt.Release(x1+2, y)
	tt.Command("copy")
	// The viewport's top row is line bottom (its offset), row 2 two past.
	wantLine := "line " + itoa(int(bottom)+2)
	if got := strings.TrimSpace(tt.Clipboard()); got != wantLine {
		t.Errorf("pressed in the lower part of row 2 while pulled half a row: copied %q, want %q", got, wantLine)
	}
}

// TestPulledPaintKeepsRows: a paint while the content is pulled and at
// rest rebuilds no row, though each paint copies the row above the
// viewport by moving the viewport a row up and back: above the bottom,
// and at it, where the cursor shows.
func TestPulledPaintKeepsRows(t *testing.T) {
	for _, rows := range []float32{0.5, 2.5} {
		t.Run(fmt.Sprint(rows), func(t *testing.T) { pulledPaint(t, rows) })
	}
}

func pulledPaint(t *testing.T, rows float32) {
	term, tt, at, ch := scrolled(t)
	tt.Scroll(100, 100, 0, -ch*rows)
	tt.Advance(100 * time.Millisecond)
	if _, pull := at(); pull != ch/2 {
		t.Fatalf("pull %v, want %v", pull, ch/2)
	}
	built := func() (int, int) {
		term.mu.Lock()
		defer term.mu.Unlock()
		return term.v.built, term.v.painted
	}
	for i := range 3 {
		rows, paints := built()
		tt.Advance(blinkPeriod) // the cursor blinks: its row paints, nothing else
		r, p := built()
		if n := p - paints; n >= len(term.v.lines) {
			t.Errorf("blink %d at rest while pulled painted %d rows: every row again", i, n)
		}
		term.mu.Lock()
		pulled, above := term.v.pull, term.v.aboveOK
		term.mu.Unlock()
		if pulled != ch/2 || !above {
			t.Errorf("blink %d: pull %v, row above drawn %v; want %v, true", i, pulled, above, ch/2)
		}
		if n := r - rows; n != 0 {
			t.Errorf("blink %d at rest while pulled rebuilt %d rows in %d paints, want 0", i, n, p-paints)
		}
	}
}

// TestRowAboveShowsAll: the part of the row above the viewport that shows
// while the content is pulled is drawn as the rows of the viewport are,
// selected, matched by a search, with images, in the theme and the font of
// now: half a row up shows what a whole row up shows, half a row higher.
func TestRowAboveShowsAll(t *testing.T) {
	const holder = "\U0010EEEE"
	for _, c := range []struct {
		name   string
		opts   Options
		out    func(v *view) string     // written after 40 lines, before 40 more
		pulled func(*Terminal, *tester) // done half a row up
		first  func(*Terminal, *tester) // done at the bottom
	}{
		{name: "text"},
		{name: "selection", first: func(_ *Terminal, tt *tester) { tt.Command("selectAll") }},
		{name: "selected while pulled", pulled: func(_ *Terminal, tt *tester) { tt.Command("selectAll") }},
		{name: "search", first: func(term *Terminal, _ *tester) { term.Search("line") }},
		{name: "searched while pulled", pulled: func(term *Terminal, _ *tester) { term.Search("line") }},
		{name: "theme", pulled: func(_ *Terminal, tt *tester) { tt.SetDark(!tt.c.Theme().Dark) }},
		{name: "font", pulled: func(term *Terminal, _ *tester) { term.SetFont(Font{Weight: 700}) }},
		{name: "image", out: func(v *view) string {
			return kittyImage(1, 3*v.cellW, 3*v.cellH, style.RGB(255, 0, 0), "") + "\r\n" +
				kittyImage(2, 3*v.cellW, v.cellH/2, style.RGB(0, 0, 255), ",z=-1") + "over\r\n"
		}},
		{name: "placeholders", out: func(v *view) string {
			return halves(7, 4*v.cellW, 2*v.cellH, ",U=1,c=4,r=2") + "\x1b[38;5;7m" + holder + "\u0305\u0305" + strings.Repeat(holder, 3) +
				"\r\n" + holder + "\u030d" + strings.Repeat(holder, 3) + "\x1b[0m\r\n"
		}},
		{name: "extended padding", opts: Options{PaddingColor: PaddingExtendAlways, Padding: Padding{X: 6, Y: 6}}, out: func(*view) string {
			return "\x1b[41m\x1b[Kred\r\n\x1b[44m\x1b[Kblue\r\n\x1b[0m\x1b[K"
		}},
	} {
		t.Run(c.name, func(t *testing.T) {
			loadLib(t)
			c.opts.Conn = newPipe()
			term, err := New(c.opts)
			if err != nil {
				t.Fatal(err)
			}
			defer term.Close()
			tt := newTester(func() { show(term) }, 300, 160)
			lines := func(from int) {
				for i := range 12 {
					term.Feed(fmt.Appendf(nil, "\x1b[3%dmline\x1b[0m %d\r\n", i%7+1, from+i))
				}
			}
			term.Feed([]byte("\x1b[?25l"))
			lines(0)
			if c.out != nil {
				term.Feed([]byte(c.out(term.v)))
			}
			lines(20)
			if c.first != nil {
				c.first(term, tt)
			}
			tt.Frame()
			up := func() {
				tt.Scroll(100, 100, 0, -float32(term.v.cellH)/term.v.scale/2)
				tt.Advance(100 * time.Millisecond)
				tt.Frame()
			}
			for n := range 8 {
				up()
				if c.pulled != nil {
					c.pulled(term, tt)
					tt.Frame()
				}
				half := clone(tt.Image())
				if term.v.pull == 0 {
					t.Fatalf("row %d: nothing is pulled down", n)
				}
				up()
				whole := tt.Image()
				if term.v.pull != 0 {
					t.Fatalf("row %d: still pulled down by %v", n, term.v.pull)
				}
				// Neither the scroll bar nor the last rows, which half a
				// row up does not show whole.
				w, h, by := 280*half.Rect.Dx()/300, half.Rect.Dy()-3*term.v.cellH, term.v.cellH/2
				for y := range h {
					a, b := half.Pix[half.PixOffset(0, y):][:4*w], whole.Pix[whole.PixOffset(0, y+by):][:4*w]
					if string(a) != string(b) {
						t.Fatalf("row %d: line %d of the pixels differs from the one %d lower a whole row up", n, y, by)
					}
				}
			}
		})
	}
}

// TestSyncedRowsShowWhilePulled: the rows a program changes in a
// synchronized update show once it ends, also when a frame was drawn
// during it with the content pulled down.
func TestSyncedRowsShowWhilePulled(t *testing.T) {
	term, tt, at, ch := scrolled(t)
	tt.Scroll(100, 100, 0, -ch/2)
	tt.Advance(100 * time.Millisecond)
	if _, pull := at(); pull != ch/2 {
		t.Fatalf("pull %v, want %v", pull, ch/2)
	}
	before := clone(tt.Image())
	term.Feed([]byte("\x1b7\x1b[?2026h\x1b[3;1Hwritten in the update\x1b8"))
	term.redraw()
	tt.Frame()
	if !slices.Equal(before.Pix, tt.Image().Pix) {
		t.Error("the update shows before it ends")
	}
	term.Feed([]byte("\x1b[?2026l"))
	tt.Frame()
	if slices.Equal(before.Pix, tt.Image().Pix) {
		t.Error("the update does not show once it ended")
	}
}
