package terminal

import (
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"
)

// The view's work follows what changed: output changing a row makes and
// paints that row alone, lays nothing out and runs no binding; the
// cursor's blink paints its row; a line scrolling in makes one row, the
// others moving up.
func TestBudget(t *testing.T) {
	loadLib(t)
	term, err := New(Options{Conn: newPipe()})
	if err != nil {
		t.Fatal(err)
	}
	defer term.Close()
	tt := newTester(func() { show(term) }, 400, 300)
	var b strings.Builder
	for i := range 10 {
		b.WriteString("line " + itoa(i) + "\r\n")
	}
	term.Feed([]byte(b.String()))
	tt.Frame()
	v := term.v
	if len(v.lines) < 12 {
		t.Fatalf("%d rows", len(v.lines))
	}
	type counts struct{ built, painted, measured, bindings, made int }
	step := func(what string, fn func()) counts {
		t.Helper()
		s0, b0, p0 := tt.Stats(), v.built, v.painted
		fn()
		s := tt.Stats()
		return counts{v.built - b0, v.painted - p0, s.Measured - s0.Measured, s.Bindings - s0.Bindings, s.Made - s0.Made}
	}
	// The cursor hidden, a row written over.
	term.Feed([]byte("\x1b[?25l"))
	tt.Frame()
	got := step("a row written", func() {
		term.Feed([]byte("\x1b[4;1Hchanged"))
		tt.Frame()
	})
	if got != (counts{built: 1, painted: 1}) {
		t.Errorf("writing a row: %+v, want 1 row made and painted, nothing else", got)
	}
	// The cursor shown and blinking, its phase changing.
	term.Feed([]byte("\x1b[?25h\x1b[1 q"))
	tt.Frame()
	got = step("a blink", func() { tt.Advance(blinkPeriod) })
	if got.built != 0 || got.painted != 1 || got.measured != 0 || got.bindings != 0 {
		t.Errorf("the cursor blinking: %+v, want its row painted alone", got)
	}
	// A line scrolling in: one row made, the others moved.
	term.Feed([]byte("\x1b[?25l\x1b[" + itoa(len(v.lines)) + ";1H"))
	tt.Frame()
	got = step("a line", func() {
		term.Feed([]byte("\r\nnew line"))
		tt.Frame()
	})
	if got.built != 1 || got.measured != 0 || got.bindings != 0 || got.made != 0 {
		t.Errorf("a line scrolling in: %+v, want 1 row made, nothing laid out", got)
	}
	// Idle: nothing.
	got = step("idle", func() { tt.Advance(time.Second) })
	if got != (counts{}) {
		t.Errorf("idle: %+v", got)
	}
}

// A terminal whose view left the window, as a tab switched away from,
// asks for no frames as its program writes: its screen takes the output,
// and its view shows it once it is back (#2800).
func TestHiddenViewAsksNoFrames(t *testing.T) {
	loadLib(t)
	a, err := New(Options{Conn: newPipe()})
	if err != nil {
		t.Fatal(err)
	}
	defer a.Close()
	b, err := New(Options{Conn: newPipe()})
	if err != nil {
		t.Fatal(err)
	}
	defer b.Close()
	tab := ui.NewSignal(0)
	tt := newTester(func() {
		ui.Show(func() bool { return tab.Get() == 0 }, func() { show(a) }, func() { show(b) })
	}, 400, 300)
	a.Feed([]byte("first\r\n"))
	tt.Frame()
	hidden := a.v
	tab.Set(1)
	tt.Frame()
	for i := range 50 {
		a.Feed([]byte("line " + itoa(i) + "\r\n"))
	}
	// Its view posts a refresh to the window as it is invalidated, which
	// wakes the window for a frame.
	if hidden.queued.Load() {
		t.Error("the view that left the window asked for a frame as its terminal took output")
	}
	tt.Frame()
	last := "line " + itoa(49)
	if !strings.Contains(a.Text(), last) {
		t.Errorf("the terminal not shown did not take its output: %q", a.Text())
	}
	built := a.v.built
	tab.Set(0)
	tt.Frame()
	if a.v.built == built {
		t.Error("the terminal shown again made no rows from its screen")
	}
}

// OnHoverLink follows the link Command is held over, and its end.
func TestOnHoverLink(t *testing.T) {
	loadLib(t)
	var links []string
	term, err := New(Options{Conn: newPipe(), OnHoverLink: func(link string, path bool, at ui.Rect) {
		links = append(links, link)
	}})
	if err != nil {
		t.Fatal(err)
	}
	defer term.Close()
	term.Feed([]byte("see https://example.com/page here"))
	tt := newTester(func() { show(term) }, 600, 200)
	x, y := cellCenter(term, 8, 0)
	tt.Move(x, y)
	tt.HoldModifiers(ui.Cmd)
	tt.HoldModifiers(0)
	if want := []string{"https://example.com/page", ""}; !slices.Equal(links, want) {
		t.Errorf("OnHoverLink saw %q, want %q", links, want)
	}
}

// The same cells can open a different link after the program redraws them.
func TestHoverLinkReplacedInPlace(t *testing.T) {
	loadLib(t)
	var links []string
	var term *Terminal
	onHover := func(link string, path bool, at ui.Rect) {
		if l, p, r := term.HoveredLink(); l != link || p != path || r != at {
			t.Errorf("HoveredLink = %q, %v, %+v in callback for %q, %v, %+v", l, p, r, link, path, at)
		}
		links = append(links, link)
	}
	term, err := New(Options{Conn: newPipe(), OnHoverLink: onHover})
	if err != nil {
		t.Fatal(err)
	}
	defer term.Close()
	write := func(url string) {
		term.Feed([]byte("\r\x1b]8;;" + url + "\x1b\\edit\x1b]8;;\x1b\\"))
	}
	const a, b = "https://example.com/a", "https://example.com/b"
	write(a)
	shown := ui.NewSignal(true)
	tt := newTester(func() {
		ui.DynamicOn(shown.Get, func(on bool) {
			if on {
				show(term)
			}
		})
	}, 400, 200)
	defer tt.Close()
	tt.Move(cellCenter(term, 1, 0))
	tt.HoldModifiers(ui.Cmd)
	write(b)
	tt.Frame()
	write(b)
	tt.Frame()
	if link, _, _ := term.HoveredLink(); link != b || !slices.Equal(links, []string{a, b}) {
		t.Errorf("HoveredLink = %q, OnHoverLink saw %q", link, links)
	}
	// The link stays under the pointer, but its preview moves with the font.
	_, _, before := term.HoveredLink()
	term.SetFont(Font{Size: 24})
	tt.Frame()
	if _, _, after := term.HoveredLink(); after == before || !slices.Equal(links, []string{a, b, b}) {
		t.Errorf("after zoom: bounds %+v to %+v, links %q", before, after, links)
	}
	shown.Set(false)
	tt.Frame()
	if link, path, at := term.HoveredLink(); link != "" || path || at != (ui.Rect{}) {
		t.Errorf("after unmount HoveredLink = %q, %v, %+v", link, path, at)
	}
	if !slices.Equal(links, []string{a, b, b, ""}) {
		t.Errorf("after unmount OnHoverLink saw %q", links)
	}
	shown.Set(true)
	tt.Frame()
	tt.Move(cellCenter(term, 1, 0))
	if !slices.Equal(links, []string{a, b, b, "", b}) {
		t.Errorf("after remount OnHoverLink saw %q", links)
	}
}

// A view made again while a link is hovered, as its place in the layout
// changes, tells the app nothing as its body runs: OnHoverLink may write
// a signal, which a component's body must not.
func TestHoverLinkViewMadeAgain(t *testing.T) {
	loadLib(t)
	preview := ui.NewSignal("")
	term, err := New(Options{Conn: newPipe(), OnHoverLink: func(link string, _ bool, _ ui.Rect) { preview.Set(link) }})
	if err != nil {
		t.Fatal(err)
	}
	defer term.Close()
	const a = "https://example.com/a"
	term.Feed([]byte("\r\x1b]8;;" + a + "\x1b\\edit\x1b]8;;\x1b\\"))
	boxed := ui.NewSignal(false)
	tt := newTester(func() {
		ui.DynamicOn(boxed.Get, func(on bool) {
			if on {
				ui.Box().Style(fill).Children(func() { show(term) })
			} else {
				show(term)
			}
		})
	}, 400, 200)
	defer tt.Close()
	tt.Move(cellCenter(term, 1, 0))
	tt.HoldModifiers(ui.Cmd)
	tt.Frame()
	if preview.Peek() != a {
		t.Fatalf("preview %q, want %q", preview.Peek(), a)
	}
	boxed.Set(true)
	tt.Frame()
	if w := tt.OwnedWrites(); len(w) > 0 {
		t.Errorf("OnHoverLink wrote in a component's body: %q", w)
	}
}
