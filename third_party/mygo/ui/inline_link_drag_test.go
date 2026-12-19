package ui

import (
	"strings"
	"testing"
)

// linkPoint returns a point on rune i of the RichText labeled label.
func linkPoint(t *testing.T, tt *Tester, label string, i int) Point {
	t.Helper()
	r := box(t, tt, label)
	tn := tt.e.ext[tt.find(label)].widget.(*textNode)
	lay, l, top := tn.layout()
	x, y, h := lay.Caret(i)
	return Point{r.X + l + x + 2, r.Y + top + y + h/2}
}

// TestDragSelectionStartingInsideInlineLink checks that a drag from a link
// in a Selectable container selects, as in NSTextView, and that a click
// on it still opens it.
func TestDragSelectionStartingInsideInlineLink(t *testing.T) {
	const url = "https://example.com/guide"
	tt := NewTester(func() {
		Column().Selectable().Children(func() {
			RichText(func() {
				Text("Read ")
				Link("the guide", url)
			}).Label("paragraph")
			Text("Next paragraph.")
		})
	}, 320, 180)
	start := linkPoint(t, tt, "paragraph", 7)
	tt.ClickAt(start)
	if got := tt.OpenedURLs(); len(got) != 1 || got[0] != url {
		t.Fatalf("click opened %v", got)
	}
	// A press that moves less than the slop is still a click.
	tt.Drag(start, Point{start.X + 1, start.Y + 1})
	if got := tt.OpenedURLs(); len(got) != 2 {
		t.Fatalf("a press jittering on the link opened %v", got)
	}
	tt.Drag(start, textAt(t, tt, "Next paragraph.", 8))
	if got := copied(tt); !strings.Contains(got, "guide\nNext par") {
		t.Fatalf("drag across a link copied %q", got)
	}
	if got := tt.OpenedURLs(); len(got) != 2 {
		t.Fatalf("drag also opened %v", got)
	}
}

// TestDragFromLinkInSelectableRichText checks that a drag from a link in
// a RichText selectable on its own selects in it.
func TestDragFromLinkInSelectableRichText(t *testing.T) {
	tt := NewTester(func() {
		RichText(func() {
			Text("Read ")
			Link("the guide", "https://example.com/guide")
			Text(" today")
		}).Selectable().Label("paragraph")
	}, 320, 100)
	tt.Drag(linkPoint(t, tt, "paragraph", 9), linkPoint(t, tt, "paragraph", 19))
	if got := tt.OpenedURLs(); len(got) != 0 {
		t.Fatalf("the drag opened %v", got)
	}
	if got := copied(tt); got != "guide toda" {
		t.Fatalf("the drag selected %q", got)
	}
}

// TestDragOnLinkInTextThatSelectsNothing checks that a press on a link in
// a text that selects nothing stays the link's however far it moves: a
// release on the link opens it.
func TestDragOnLinkInTextThatSelectsNothing(t *testing.T) {
	const url = "https://example.com/guide"
	tt := NewTester(func() {
		RichText(func() {
			Text("Read ")
			Link("the guide", url)
		}).Label("paragraph")
	}, 320, 100)
	tt.Drag(linkPoint(t, tt, "paragraph", 5), linkPoint(t, tt, "paragraph", 12))
	if got := tt.OpenedURLs(); len(got) != 1 || got[0] != url {
		t.Fatalf("a press moving on the link opened %v", got)
	}
}
