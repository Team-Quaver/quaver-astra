package richtext

import (
	"testing"

	"github.com/egoist/mygo/internal/text"
	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

func TestCaretRepaintsOnIMEAndWrapAffinity(t *testing.T) {
	t.Run("moving caret inside IME composition repaints paragraph", func(t *testing.T) {
		doc := NewDocument(NewText("ab"))
		tt, _ := richTester(t, doc)
		defer tt.Close()

		doc.SetSelection(1, 1)
		tt.Frame()
		ed := doc.shown
		c := client(t, tt)

		c.SetMarkedText(nil, "nihao", ui.TextInputRange{Start: 5, End: 5})
		tt.Frame()
		caretAt5 := tt.TextInputState().Caret
		paintedBefore := ed.stats.painted

		// User presses Left inside IME composition: text is still "nihao", caret moves 5 -> 2.
		c.SetMarkedText(nil, "nihao", ui.TextInputRange{Start: 2, End: 2})
		tt.Frame()
		caretAt2 := tt.TextInputState().Caret

		if caretAt2.X >= caretAt5.X {
			t.Fatalf("IME caret X did not move left: at5=%+v at2=%+v", caretAt5, caretAt2)
		}
		if ed.stats.painted <= paintedBefore {
			t.Fatalf("paragraph was not repainted after moving composeCaret 5 -> 2 (painted=%d, before=%d)",
				ed.stats.painted, paintedBefore)
		}
	})

	t.Run("moving caret inside IME while blinked off restores visible caret and repaints", func(t *testing.T) {
		doc := NewDocument(NewText("ab"))
		tt, _ := richTester(t, doc)
		defer tt.Close()

		doc.SetSelection(1, 1)
		tt.Frame()
		ed := doc.shown
		c := client(t, tt)

		c.SetMarkedText(nil, "nihao", ui.TextInputRange{Start: 5, End: 5})
		tt.Frame()
		tt.Advance(blinkInterval)
		tt.Frame()
		if ed.blinkOn {
			t.Fatal("setup: expected caret to blink off after blinkInterval")
		}
		paintedBefore := ed.stats.painted

		c.SetMarkedText(nil, "nihao", ui.TextInputRange{Start: 2, End: 2})
		tt.Frame()

		if !ed.blinkOn {
			t.Fatal("SetMarkedText did not restart caret blink while blinked off")
		}
		if ed.stats.painted <= paintedBefore {
			t.Fatalf("paragraph was not repainted after IME move from blinked-off state (painted=%d, before=%d)",
				ed.stats.painted, paintedBefore)
		}
	})

	t.Run("flipping affinity at soft-wrap boundary repaints paragraph", func(t *testing.T) {
		wrapped := "abcdefghijklmnopqrstuvwxyz"
		doc := NewDocument(NewText(wrapped))
		tt := ui.NewTester(func() {
			Editor(doc).Style(style.Width(110), style.Height(160))
		}, 140, 180)
		defer tt.Close()

		tt.ClickAt(ui.Point{X: 10, Y: 10})
		tt.Frame()
		ed := doc.shown

		line0, _, _ := ed.BoundsForRange(ui.TextInputRange{Start: 0, End: 0})
		wrapAt := -1
		for i := 1; i <= len(wrapped); i++ {
			if c, _, _ := ed.BoundsForRange(ui.TextInputRange{Start: i, End: i}); c.Y > line0.Y {
				wrapAt = i
				break
			}
		}
		if wrapAt <= 0 {
			t.Fatal("setup: text did not soft-wrap")
		}

		// Start on visual line 1 at wrapAt with Downstream affinity.
		ed.setSel(wrapAt, wrapAt, text.Downstream)
		tt.Frame()
		downRect := tt.TextInputState().Caret
		if float32(downRect.Y) <= line0.Y {
			t.Fatalf("setup: Downstream caret at wrapAt=%d should be on line 1 (Y=%v, line0Y=%v)", wrapAt, downRect.Y, line0.Y)
		}
		paintedBefore := ed.stats.painted

		// Click past the end of visual line 0: same rune offset wrapAt, Upstream affinity.
		tt.ClickAt(ui.Point{X: 105, Y: line0.Y + line0.H/2})
		tt.Frame()
		upRect := tt.TextInputState().Caret

		if ed.caret != wrapAt || ed.affinity != text.Upstream {
			t.Fatalf("click past end of line 0 left caret=%d affinity=%v, want %d Upstream", ed.caret, ed.affinity, wrapAt)
		}
		if float32(upRect.Y) != line0.Y {
			t.Fatalf("Upstream caret rect Y=%v, want line0Y=%v", upRect.Y, line0.Y)
		}
		if ed.stats.painted <= paintedBefore {
			t.Fatalf("paragraph was not repainted when affinity flipped Downstream -> Upstream at wrapAt=%d (painted=%d, before=%d)",
				wrapAt, ed.stats.painted, paintedBefore)
		}

		// Flip back to visual line 1 start: same rune offset wrapAt, Downstream affinity.
		paintedAfterUp := ed.stats.painted
		tt.ClickAt(ui.Point{X: 2, Y: float32(downRect.Y + downRect.H/2)})
		tt.Frame()

		if ed.caret != wrapAt || ed.affinity != text.Downstream {
			t.Fatalf("click at start of line 1 left caret=%d affinity=%v, want %d Downstream", ed.caret, ed.affinity, wrapAt)
		}
		if ed.stats.painted <= paintedAfterUp {
			t.Fatalf("paragraph was not repainted when affinity flipped Upstream -> Downstream at wrapAt=%d (painted=%d, before=%d)",
				wrapAt, ed.stats.painted, paintedAfterUp)
		}

		// Calling setSel with identical (caret, affinity) while caret is visible should not repaint needlessly.
		paintedSteady := ed.stats.painted
		ed.setSel(wrapAt, wrapAt, text.Downstream)
		tt.Frame()
		if ed.stats.painted != paintedSteady {
			t.Fatalf("unchanged caret/affinity triggered redundant repaint (painted=%d, want %d)", ed.stats.painted, paintedSteady)
		}
	})
}
