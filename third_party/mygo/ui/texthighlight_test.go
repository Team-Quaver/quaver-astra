package ui

import (
	"testing"
	"time"

	"github.com/egoist/mygo/internal/scene"
	"github.com/egoist/mygo/style"
)

var (
	markRed  = style.RGBA(255, 0, 0, 1)
	markBlue = style.RGBA(0, 0, 255, 1)
)

// markFills returns the fills of the last frame in the marks' colors:
// red, the matches', and blue, the current one's.
func markFills(tt *Tester) (red, blue []scene.Rect) {
	for _, op := range tt.scene().Ops {
		if op.Kind != scene.OpFill || op.Color.A < 250 {
			continue
		}
		switch c := op.Color; {
		case c.R > 250 && c.G < 5 && c.B < 5:
			red = append(red, op.Rect)
		case c.B > 250 && c.R < 5 && c.G < 5:
			blue = append(blue, op.Rect)
		}
	}
	return red, blue
}

// TestHighlightText: the matches of the terms in every kind of text
// inside the element are counted and marked, the current one in its
// color, case-insensitively, but for hidden and Unselectable texts and
// text inputs'; they follow the terms, the current match and the texts.
func TestHighlightText(t *testing.T) {
	query, match := NewSignal("fox"), NewSignal(0)
	last := NewSignal("The last fox.")
	hidden := NewSignal(true)
	h := &TextHighlight{
		Terms:        func() []string { return []string{query.Get()} },
		Current:      match.Get,
		Color:        markRed,
		CurrentColor: markBlue,
	}
	count := 0
	tt := NewTester(func() {
		Text(func() string { return "count " + string(rune('0'+h.Count())) })
		Effect(func() { count = h.Count() })
		Column().Style(style.Gap(8)).Children(func() {
			Text("The quick brown Fox jumps over the lazy dog; the fox runs.")
			Spans([]Span{{Text: "A fox "}, {Text: "in spans", Style: style.FontWeight(style.Bold)}})
			RichText(func() {
				Text("Rich ")
				Text("fox").Style(style.Italic(true))
				Text(" text")
			})
			Text("Unselectable fox").Unselectable()
			Show(func() bool { return !hidden.Get() }, func() { Text("Shown fox") })
			TextInput(NewSignal("an input's fox"))
			Text(last)
		}).HighlightText(h)
		Text("Outside, a fox not marked")
	}, 500, 400)
	tt.Advance(16 * time.Millisecond)
	check := func(want, current int) {
		t.Helper()
		red, blue := markFills(tt)
		if count != want || len(red)+len(blue) != want {
			t.Errorf("count %d, %d marks, want %d", count, len(red)+len(blue), want)
		}
		if wb := min(max(want-current, 0), 1); len(blue) != wb {
			t.Errorf("%d current marks, want %d", len(blue), wb)
		}
	}
	// Two in the first text (Fox, fox), one each in spans, rich text and
	// the last.
	check(5, 0)
	red, blue := markFills(tt)
	first := blue[0]
	for _, r := range red {
		if r.Y < first.Y || r.Y == first.Y && r.X < first.X {
			t.Errorf("a match at %v before the current one, the first, at %v", r, first)
		}
	}
	// The current one moves along.
	match.Set(1)
	tt.Advance(16 * time.Millisecond)
	_, blue = markFills(tt)
	if len(blue) != 1 || blue[0].X <= first.X || blue[0].Y != first.Y {
		t.Errorf("the second match is marked at %v, not right of the first at %v", blue, first)
	}
	// Texts showing and changing.
	hidden.Set(false)
	last.Set("Two at the end: fox and fox.")
	tt.Advance(16 * time.Millisecond)
	tt.Advance(16 * time.Millisecond)
	check(7, 1)
	// Other terms, several at once, overlapping.
	query.Set("")
	tt.Advance(16 * time.Millisecond)
	tt.Advance(16 * time.Millisecond)
	check(0, 0)
	h.Terms = nil
	query.Set("x")
	tt.Advance(16 * time.Millisecond)
	if count != 0 {
		t.Errorf("count %d without terms", count)
	}
}

// TestHighlightTextTerms: several terms, overlapping ones marked once,
// the one starting first.
func TestHighlightTextTerms(t *testing.T) {
	h := &TextHighlight{
		Terms: func() []string { return []string{"brown fox", "fox jumps", "dog", ""} },
		Color: markRed,
	}
	tt := NewTester(func() {
		Text("The quick brown fox jumps over the lazy dog.").HighlightText(h)
	}, 600, 100)
	tt.Advance(16 * time.Millisecond)
	tt.Advance(16 * time.Millisecond)
	if red, blue := markFills(tt); len(red) != 2 || len(blue) != 0 || h.Count() != 2 {
		t.Errorf("%d marks, %d current, count %d; want 2 (brown fox, dog)", len(red), len(blue), h.Count())
	}
}

// TestHighlightTextReveals: the current match scrolls into view as it
// changes, as a find's next match does.
func TestHighlightTextReveals(t *testing.T) {
	match := NewSignal(-1)
	h := &TextHighlight{
		Terms:   func() []string { return []string{"needle"} },
		Current: match.Get,
	}
	tt := NewTester(func() {
		ScrollView().Style(style.Height(200), style.Width(300)).Children(func() {
			Column().Style(style.Gap(20)).Children(func() {
				Text("A needle at the top.")
				for range 40 {
					Text("Hay, hay and more hay.")
				}
				Text("A needle at the bottom.")
			}).HighlightText(h)
		})
	}, 300, 200)
	tt.Advance(16 * time.Millisecond)
	if h.Count() != 2 {
		t.Fatalf("count %d, want 2", h.Count())
	}
	if r := box(t, tt, "A needle at the top."); r.Y < 0 || r.Y > 200 {
		t.Fatalf("the top text is at %v before any current match", r)
	}
	match.Set(1)
	tt.Advance(16 * time.Millisecond)
	if r := box(t, tt, "A needle at the bottom."); r.Y < 0 || r.Y+r.H > 200 {
		t.Errorf("the current match's text is at %v, out of view", r)
	}
	match.Set(0)
	tt.Advance(16 * time.Millisecond)
	if r := box(t, tt, "A needle at the top."); r.Y < 0 || r.Y+r.H > 200 {
		t.Errorf("back to the first match, its text is at %v, out of view", r)
	}
}
