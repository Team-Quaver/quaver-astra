package terminal

import (
	"fmt"
	"math"
	"testing"
	"time"

	"github.com/egoist/mygo/transfer"
	"github.com/egoist/mygo/ui"
)

func TestSelectionSnapshotAndClear(t *testing.T) {
	loadLib(t)
	var term *Terminal
	var updates []SelectionState
	copies := 0
	var err error
	term, err = New(Options{
		Conn: newPipe(),
		OnSelectionChange: func(s SelectionState) {
			// Calling back into the terminal must not deadlock.
			if got := term.Selection().SelectionState; got != s {
				t.Errorf("callback = %+v; snapshot = %+v", s, got)
			}
			updates = append(updates, s)
		},
		OnCopy: func(string, CopySource) { copies++ },
	})
	if err != nil {
		t.Fatal(err)
	}
	defer term.Close()
	term.Feed([]byte("hello world\r\nsecond line"))
	tt := newTester(func() { show(term) }, 400, 200)
	defer tt.Close()
	tt.SetScale(2)
	tt.SetClipboardData(transfer.New(transfer.NewItem(
		transfer.Bytes(transfer.Text, []byte("leave me alone")),
		transfer.Bytes(transfer.PNG, []byte("image")))))

	x, y := cellCenter(term, 0, 0)
	tt.Press(x-2, y)
	if s := term.Selection(); !s.Selecting || s.Text != "" {
		t.Fatalf("press = %+v", s)
	}
	x, y = cellCenter(term, 4, 0)
	tt.Move(x+2, y)
	if s := term.Selection(); !s.Selecting || !s.FromPointer || s.Text != "hello" {
		t.Fatalf("drag = %+v", s)
	}
	tt.Release(x+2, y)
	got := term.Selection()
	assertSelectionEnd(t, got.End, x, y)
	if got.Text != "hello" || got.Selecting || !got.FromPointer {
		t.Fatalf("completed = %+v", got)
	}
	if n := len(updates); n < 3 || updates[n-1] != got.SelectionState {
		t.Fatalf("missing completed notification: %+v", updates)
	}
	before := len(updates)
	tt.Frame()
	if len(updates) != before {
		t.Fatalf("unchanged frames repeated selection callback: %+v", updates)
	}
	if clipboard := tt.Clipboard(); clipboard != "leave me alone" || copies != 0 {
		t.Fatalf("read selection changed clipboard (%q) or invoked OnCopy (%d)", clipboard, copies)
	}

	// Simulate a toolbar action from outside the terminal's UI goroutine.
	done := make(chan struct{})
	go func() {
		term.ClearSelection()
		close(done)
	}()
	<-done
	if s := term.Selection(); s != (Selection{}) {
		t.Fatalf("clear = %+v", s)
	}
	tt.Frame()
	if updates[len(updates)-1] != (SelectionState{}) || tt.Clipboard() != "leave me alone" || copies != 0 {
		t.Fatalf("clear changes: %+v; clipboard %q; copies %d", updates, tt.Clipboard(), copies)
	}
	tt.Command("copy")
	if png, err := tt.ClipboardData().Read(transfer.PNG); err != nil || string(png) != "image" {
		t.Fatalf("the clipboard's image was lost: %q, %v", png, err)
	}
	if tt.Clipboard() != "leave me alone" {
		t.Fatal("Copy still sees the cleared selection")
	}
}

func TestSelectionProvenanceAndReverseEnd(t *testing.T) {
	loadLib(t)
	term, err := New(Options{Conn: newPipe()})
	if err != nil {
		t.Fatal(err)
	}
	defer term.Close()
	term.Feed([]byte("hello world\r\nsecond line"))
	tt := newTester(func() { show(term) }, 400, 200)
	defer tt.Close()

	// A drag from the second row ends on the first, not at the bottom
	// or right edge of the selected cells.
	x, y := cellCenter(term, 4, 1)
	tt.Press(x+2, y)
	x, y = cellCenter(term, 3, 0)
	tt.Move(x-2, y)
	tt.Release(x-2, y)
	s := term.Selection()
	if !s.FromPointer || s.Selecting || s.Text != "lo world\nsecon" {
		t.Fatalf("reverse selection = %+v", s)
	}
	assertSelectionEnd(t, s.End, x, y)

	tt.Command("selectAll")
	s = term.Selection()
	if s.FromPointer || s.Selecting || s.Text != "hello world\nsecond line" {
		t.Fatalf("Select All = %+v", s)
	}

	x, y = cellCenter(term, 4, 1)
	tt.Press(x+2, y)
	x, y = cellCenter(term, 2, 0)
	tt.Move(x-2, y)
	term.v.input(ptrEvent{kind: ui.PointerCancel})
	if s := term.Selection(); s.FromPointer || s.Selecting {
		t.Fatalf("cancellation is not a completed pointer selection: %+v", s)
	}
	tt.Release(x-2, y)

	// A program owning the mouse gets the drag, not an app overlay.
	term.ClearSelection()
	term.Feed([]byte("\x1b[?1000h\x1b[?1006h"))
	x, y = cellCenter(term, 0, 0)
	tt.Press(x-2, y)
	x, y = cellCenter(term, 4, 0)
	tt.Move(x+2, y)
	tt.Release(x+2, y)
	if s := term.Selection(); s != (Selection{}) {
		t.Fatalf("mouse tracking made a selection: %+v", s)
	}
}

func TestSelectionEndOffscreenAndClearDuringDrag(t *testing.T) {
	loadLib(t)
	term, err := New(Options{Conn: newPipe()})
	if err != nil {
		t.Fatal(err)
	}
	defer term.Close()
	for i := range 60 {
		term.Feed(fmt.Appendf(nil, "row%02d\r\n", i))
	}
	tt := newTester(func() { show(term) }, 400, 200)
	defer tt.Close()
	term.mu.Lock()
	term.term.ScrollToTop()
	term.mu.Unlock()
	term.redraw()
	tt.Frame()

	x, y := cellCenter(term, 0, 0)
	tt.Press(x-2, y)
	x, y = cellCenter(term, 4, 0)
	tt.Move(x+2, y)
	tt.Release(x+2, y)
	if s := term.Selection(); s.Text != "row00" || s.End == (ui.Rect{}) {
		t.Fatalf("top = %+v", s)
	}

	term.mu.Lock()
	term.term.ScrollToBottom()
	term.mu.Unlock()
	term.redraw()
	tt.Frame()
	if s := term.Selection(); s.Text != "row00" || s.End != (ui.Rect{}) {
		t.Fatalf("offscreen selection = %+v", s)
	}

	term.mu.Lock()
	term.term.ScrollToTop()
	term.mu.Unlock()
	term.redraw()
	tt.Frame()
	tt.Advance(time.Second) // past double-click
	x, y = cellCenter(term, 0, 1)
	tt.Press(x-2, y)
	x, y = cellCenter(term, 4, 1)
	tt.Move(x+2, y)
	if s := term.Selection(); !s.Selecting || s.Text != "row01" {
		t.Fatalf("second drag = %+v", s)
	}
	term.ClearSelection()
	tt.Move(x+2, y+20)
	tt.Release(x+2, y+20)
	if s := term.Selection(); s != (Selection{}) {
		t.Fatalf("released drag revived the selection: %+v", s)
	}
	term.mu.Lock()
	at := term.term.Scrollbar().Offset
	term.mu.Unlock()
	if at != 0 {
		t.Fatalf("ClearSelection scrolled the view to offset %d", at)
	}
}

func assertSelectionEnd(t *testing.T, rect ui.Rect, x, y float32) {
	t.Helper()
	if rect.W <= 0 || rect.H <= 0 ||
		math.Abs(float64(rect.X+rect.W/2-x)) > 0.01 || math.Abs(float64(rect.Y+rect.H/2-y)) > 0.01 {
		t.Errorf("selection end %+v does not match cell center %v,%v", rect, x, y)
	}
}

func TestSelectionWithNoMountedView(t *testing.T) {
	loadLib(t)
	term, err := New(Options{Conn: newPipe()})
	if err != nil {
		t.Fatal(err)
	}
	defer term.Close()
	term.Feed([]byte("hello world"))
	shown := ui.NewSignal(true)
	tt := newTester(func() {
		ui.DynamicOn(shown.Get, func(visible bool) {
			if visible {
				show(term)
			}
		})
	}, 400, 200)
	defer tt.Close()
	x, y := cellCenter(term, 0, 0)
	tt.Press(x-2, y)
	x, y = cellCenter(term, 4, 0)
	tt.Move(x+2, y)
	tt.Release(x+2, y)

	shown.Set(false)
	tt.Frame()
	s := term.Selection()
	if s.Text != "hello" || s.End != (ui.Rect{}) || s.FromPointer || s.Selecting {
		t.Errorf("unmounted selection = %+v", s)
	}
	shown.Set(true)
	tt.Frame()
	s = term.Selection()
	if s.Text != "hello" || s.End == (ui.Rect{}) || s.FromPointer || s.Selecting {
		t.Errorf("remounted selection = %+v", s)
	}
}
