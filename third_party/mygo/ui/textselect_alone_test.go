package ui

import (
	"slices"
	"testing"

	"github.com/egoist/mygo/style"
)

// TestSelectableTextSelecting checks Selecting on a Selectable text
// alone: true while the pointer selects, false once it lets go with the
// selection made, and an effect follows it (a container's is
// TestSelectableSelectedTextsAndCopyData).
func TestSelectableTextSelecting(t *testing.T) {
	const s = "Alpha beta\nGamma delta"
	var text Element
	var seen []bool
	tt := NewTester(func() {
		text = Text(s).Selectable()
		Effect(func() { seen = append(seen, text.Selecting()) })
	}, 300, 150)
	from, to := textAt(t, tt, s, 2), textAt(t, tt, s, 14)
	if text.Selecting() {
		t.Fatal("selecting before a press")
	}
	tt.PressButton(from, 0, 1)
	tt.MoveTo(to)
	if !text.Selecting() {
		t.Error("not selecting while dragging")
	}
	tt.ReleaseButton(to, 0)
	if text.Selecting() {
		t.Error("still selecting after the release")
	}
	if got, want := copied(tt), "pha beta\nGam"; got != want {
		t.Errorf("copied %q, want %q", got, want)
	}
	if !slices.Equal(seen, []bool{false, true, false}) {
		t.Errorf("the effect saw %v", seen)
	}
}

// TestSelectableInlineParagraphRebuild keeps the selection of a
// Selectable RichText alone as a run of it changes font, which lays its
// runs out again: its words are the same.
func TestSelectableInlineParagraphRebuild(t *testing.T) {
	bold := NewSignal(false)
	tt := NewTester(func() {
		RichText(func() {
			Text("First ")
			Text("second").Style(style.Dynamic(func() style.Attr {
				if bold.Get() {
					return style.FontWeight(style.Bold)
				}
				return style.Attr{}
			}))
		}).Selectable()
	}, 300, 100)
	selectBetween(t, tt, "First second", 0, "First second", 5)
	bold.Set(true)
	tt.Frame()
	if got := copied(tt); got != "First" {
		t.Fatalf("laying its runs out again lost the selection: %q", got)
	}
}
