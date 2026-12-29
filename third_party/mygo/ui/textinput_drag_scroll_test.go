package ui

import (
	"strings"
	"testing"
	"time"
	"unicode/utf8"

	"github.com/egoist/mygo/style"
)

func TestTextInputDragScroll(t *testing.T) {
	t.Run("drags past right edge to select to end of long text", func(t *testing.T) {
		long := "https://example.com/very/long/path/to/some/resource/index.html"
		val := NewSignal(long)
		var in *TextInputElement
		tt := NewTester(func() {
			in = TextInput(val)
			in.Label("URL").Style(style.Width(150))
		}, 400, 120)
		defer tt.Close()

		r := box(t, tt, "URL")
		tt.PressButton(Point{r.X + 20, r.Y + r.H/2}, 0, 1)
		out := Point{r.X + r.W + 15, r.Y + r.H/2}
		tt.MoveTo(out)
		tt.Frame()

		start, firstEnd := in.TextSelection()
		firstScroll := in.ed.scrollX
		if firstEnd >= utf8.RuneCountInString(long) {
			t.Fatalf("setup: initial drag already reached end (%d/%d)", firstEnd, utf8.RuneCountInString(long))
		}

		// Hold pointer outside right edge; input must continue scrolling to the end.
		for range 40 {
			tt.Advance(16 * time.Millisecond)
		}
		tt.ReleaseButton(out, 0)
		tt.Frame()

		gotStart, gotEnd := in.TextSelection()
		if in.ed.scrollX <= firstScroll {
			t.Fatalf("TextInput did not auto-scroll right while dragging past edge: scrollX stayed at %v", in.ed.scrollX)
		}
		if gotStart != start || gotEnd != utf8.RuneCountInString(long) {
			t.Fatalf("selection = [%d,%d], want [%d,%d]", gotStart, gotEnd, start, utf8.RuneCountInString(long))
		}
		if in.ed.drag != nil {
			t.Fatal("drag timer stayed active after PointerRelease")
		}
	})

	t.Run("drags past left edge to select back to start", func(t *testing.T) {
		long := "https://example.com/very/long/path/to/some/resource/index.html"
		val := NewSignal(long)
		var in *TextInputElement
		tt := NewTester(func() {
			in = TextInput(val)
			in.Label("URL").Style(style.Width(150))
		}, 400, 120)
		defer tt.Close()

		r := box(t, tt, "URL")
		tt.Click("URL")
		tt.Key(0, KeyEnd)
		tt.Frame()
		if in.ed.scrollX <= 0 {
			t.Fatalf("setup: input did not scroll to end: scrollX=%v", in.ed.scrollX)
		}

		tt.PressButton(Point{r.X + r.W - 20, r.Y + r.H/2}, 0, 1)
		out := Point{r.X - 15, r.Y + r.H/2}
		tt.MoveTo(out)
		tt.Frame()
		firstStart, end := in.TextSelection()
		firstScroll := in.ed.scrollX
		if firstStart == 0 {
			t.Fatalf("setup: initial left drag already reached start")
		}

		for range 40 {
			tt.Advance(16 * time.Millisecond)
		}
		tt.ReleaseButton(out, 0)
		tt.Frame()

		gotStart, gotEnd := in.TextSelection()
		if in.ed.scrollX >= firstScroll || in.ed.scrollX != 0 {
			t.Fatalf("TextInput did not auto-scroll left to 0: first=%v got=%v", firstScroll, in.ed.scrollX)
		}
		if gotStart != 0 || gotEnd != end {
			t.Fatalf("selection = [%d,%d], want [0,%d]", gotStart, gotEnd, end)
		}
		if in.ed.drag != nil {
			t.Fatal("drag timer stayed active after PointerRelease")
		}
	})

	t.Run("RTL drags past left edge to select to logical end", func(t *testing.T) {
		long := strings.TrimSpace(strings.Repeat("שלום עולם ", 12))
		val := NewSignal(long)
		var in *TextInputElement
		tt := NewTester(func() {
			in = TextInput(val)
			in.Label("RTL").Style(style.Width(150))
		}, 400, 120)
		defer tt.Close()
		tt.SetDirection(RightToLeft)
		tt.Frame()

		r := box(t, tt, "RTL")
		if in.ed.scrollX <= 0 {
			t.Fatalf("setup: RTL input should start at right end, scrollX=%v", in.ed.scrollX)
		}
		tt.PressButton(Point{r.X + r.W - 20, r.Y + r.H/2}, 0, 1)
		out := Point{r.X - 15, r.Y + r.H/2}
		tt.MoveTo(out)
		tt.Frame()
		start, firstEnd := in.TextSelection()
		firstScroll := in.ed.scrollX
		if firstEnd >= utf8.RuneCountInString(long) {
			t.Fatalf("setup: initial RTL drag already reached end (%d/%d)", firstEnd, utf8.RuneCountInString(long))
		}

		for range 50 {
			tt.Advance(16 * time.Millisecond)
		}
		tt.ReleaseButton(out, 0)
		tt.Frame()

		gotStart, gotEnd := in.TextSelection()
		if in.ed.scrollX >= firstScroll || in.ed.scrollX != 0 {
			t.Fatalf("RTL TextInput did not auto-scroll left to 0: first=%v got=%v", firstScroll, in.ed.scrollX)
		}
		if gotStart != start || gotEnd != utf8.RuneCountInString(long) {
			t.Fatalf("RTL selection = [%d,%d], want [%d,%d]", gotStart, gotEnd, start, utf8.RuneCountInString(long))
		}
	})

	t.Run("double-click drag across wide word scrolls past edge to previous word", func(t *testing.T) {
		long := "alpha supercalifragilisticexpialidocioussupercalifragilistic"
		val := NewSignal(long)
		var in *TextInputElement
		tt := NewTester(func() {
			in = TextInput(val)
			in.Label("Word").Style(style.Width(140))
		}, 400, 120)
		defer tt.Close()

		r := box(t, tt, "Word")
		tt.Click("Word")
		tt.Key(0, KeyEnd)
		tt.Frame()

		// Double-click near the end of the long second word, then drag left past edge.
		pt := Point{r.X + r.W - 20, r.Y + r.H/2}
		tt.PressButton(pt, 0, 2)
		out := Point{r.X - 12, r.Y + r.H/2}
		tt.MoveTo(out)
		tt.Frame()
		for range 60 {
			tt.Advance(16 * time.Millisecond)
		}
		tt.ReleaseButton(out, 0)
		tt.Frame()

		gotStart, gotEnd := in.TextSelection()
		if gotStart != 0 || gotEnd != utf8.RuneCountInString(long) {
			t.Fatalf("double-click drag across wide word = [%d,%d], want [0,%d] (scrollX=%v)",
				gotStart, gotEnd, utf8.RuneCountInString(long), in.ed.scrollX)
		}
	})

	t.Run("moving pointer back inside stops drag timer immediately", func(t *testing.T) {
		long := "https://example.com/very/long/path/to/some/resource/index.html"
		val := NewSignal(long)
		var in *TextInputElement
		tt := NewTester(func() {
			in = TextInput(val)
			in.Label("URL").Style(style.Width(150))
		}, 400, 120)
		defer tt.Close()

		r := box(t, tt, "URL")
		tt.PressButton(Point{r.X + 20, r.Y + r.H/2}, 0, 1)
		tt.MoveTo(Point{r.X + r.W + 15, r.Y + r.H/2})
		if in.ed.drag == nil {
			t.Fatal("expected drag timer to start while pointer is outside right edge")
		}
		// Move pointer back inside the field before releasing.
		tt.MoveTo(Point{r.X + 60, r.Y + r.H/2})
		if in.ed.drag != nil {
			t.Fatal("drag timer should stop as soon as pointer moves back inside")
		}
		scrolled := in.ed.scrollX
		tt.Advance(100 * time.Millisecond)
		if in.ed.scrollX != scrolled {
			t.Fatalf("scrollX changed after returning inside: %v -> %v", scrolled, in.ed.scrollX)
		}
		tt.ReleaseButton(Point{r.X + 60, r.Y + r.H/2}, 0)
	})

	t.Run("pointer cancel stops drag timer immediately", func(t *testing.T) {
		long := "https://example.com/very/long/path/to/some/resource/index.html"
		val := NewSignal(long)
		var in *TextInputElement
		tt := NewTester(func() {
			in = TextInput(val)
			in.Label("URL").Style(style.Width(150))
		}, 400, 120)
		defer tt.Close()

		r := box(t, tt, "URL")
		tt.PressButton(Point{r.X + 20, r.Y + r.H/2}, 0, 1)
		tt.MoveTo(Point{r.X + r.W + 15, r.Y + r.H/2})
		if in.ed.drag == nil {
			t.Fatal("expected drag timer to start while pointer is outside right edge")
		}
		tt.CancelPress()
		if in.ed.drag != nil {
			t.Fatal("drag timer should stop on PointerCancel")
		}
		scrolled := in.ed.scrollX
		tt.Advance(100 * time.Millisecond)
		if in.ed.scrollX != scrolled {
			t.Fatalf("scrollX changed after PointerCancel: %v -> %v", scrolled, in.ed.scrollX)
		}
	})

	t.Run("short centered text does not shift alignment scrollX or start timer", func(t *testing.T) {
		val := NewSignal("short")
		var in *TextInputElement
		tt := NewTester(func() {
			in = TextInput(val)
			in.Label("Short").Style(style.Width(180), style.TextAlign(style.Center))
		}, 400, 120)
		defer tt.Close()

		r := box(t, tt, "Short")
		tt.Click("Short")
		tt.Frame()
		wantScroll := in.ed.scrollX
		if wantScroll >= 0 {
			t.Fatalf("setup: expected negative centered scrollX, got %v", wantScroll)
		}

		tt.PressButton(Point{r.X + r.W/2, r.Y + r.H/2}, 0, 1)
		out := Point{r.X + r.W + 20, r.Y + r.H/2}
		tt.MoveTo(out)
		if in.ed.drag != nil {
			t.Fatal("short TextInput should not schedule a drag-scroll timer")
		}
		if in.ed.scrollX != wantScroll {
			t.Fatalf("short centered TextInput scrollX = %v, want %v", in.ed.scrollX, wantScroll)
		}
		tt.ReleaseButton(out, 0)
	})

	t.Run("NoWrap TextArea Shift+drag past bottom scrolls vertically not sideways", func(t *testing.T) {
		text := strings.Repeat("a very long line of text that overflows the horizontal viewport\n", 40)
		tt, _, ed := noWrapArea(t, text, true)
		r := box(t, tt, "area")

		tt.PressButton(Point{r.X + 150, r.Y + 10}, 0, 1)
		tt.HoldModifiers(Shift)
		out := Point{r.X + 150, r.Y + r.H + 20}
		tt.MoveTo(out)
		firstY := ed.scrollY
		for range 15 {
			tt.Advance(16 * time.Millisecond)
		}
		tt.ReleaseButton(out, 0)
		tt.HoldModifiers(0)

		if ed.scrollY <= firstY {
			t.Fatalf("NoWrap TextArea Shift+drag past bottom did not keep scrolling vertically: firstY=%v scrollY=%v scrollX=%v", firstY, ed.scrollY, ed.scrollX)
		}
		if ed.scrollX != 0 {
			t.Fatalf("NoWrap TextArea Shift+drag past bottom scrolled sideways: scrollX=%v", ed.scrollX)
		}
	})
}
