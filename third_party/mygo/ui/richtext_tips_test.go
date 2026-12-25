package ui

import (
	"testing"
	"time"

	"github.com/egoist/mygo/style"
)

// TestLinkTooltip: a link of a RichText shows its own tip by its line,
// the next link's at once, the text beside them none; TooltipBase's look
// fills a link's tip; the keyboard's focus on a link shows its tip; the
// tip describes the link to assistive technology.
func TestLinkTooltip(t *testing.T) {
	var text Element
	tt := NewTester(func() {
		Column().Style(style.Padding(60, 10)).Children(func() {
			text = RichText(func() {
				Text("see ")
				Link("here", "https://a.example").Tooltip("Goes to https://a.example")
				Text(" and ")
				TooltipBase(Link("there", "https://b.example"), "Goes to https://b.example", func(tip Element) {
					tip.Children(func() { Text("A preview of b") })
				})
				Text(" or ")
				Link("nowhere", "https://c.example")
			})
		})
	}, 400, 200)
	runAt := func(s string) (Point, Rect) {
		e := tt.e
		tn := e.textNode(text.node())
		lay, l, top := tn.layout()
		start := 0
		for k, sp := range tn.spans {
			if sp.Text == s {
				r := lay.Selection(start, tn.ends[k])[0]
				box := e.absRect(text.node())
				b := Rect{box.X + l + r.X, box.Y + top + r.Y, r.W, r.H}
				return Point{b.X + b.W/2, b.Y + b.H/2}, b
			}
			start = tn.ends[k]
		}
		t.Fatalf("no run %q", s)
		return Point{}, Rect{}
	}
	here, hereBox := runAt("here")
	tt.MoveTo(here)
	tt.Advance(300 * time.Millisecond)
	if tt.HasText("Goes to https://a.example") {
		t.Fatal("the tip shows before the delay")
	}
	tt.Advance(400 * time.Millisecond)
	if !tt.HasText("Goes to https://a.example") {
		t.Fatalf("no tip after the delay: %q", tt.Texts())
	}
	tip := box(t, tt, "Goes to https://a.example")
	if tip.Y+tip.H > hereBox.Y || tip.X+tip.W < hereBox.X || tip.X > hereBox.X+hereBox.W {
		t.Errorf("tip at %v, not above the link at %v", tip, hereBox)
	}
	// To the next link, its tip at once, in its look.
	there, _ := runAt("there")
	tt.MoveTo(there)
	if tt.HasText("Goes to https://a.example") || !tt.HasText("A preview of b") {
		t.Errorf("on the next link: %q", tt.Texts())
	}
	// Beside the links, and on a link without one, no tip.
	and, _ := runAt(" and ")
	tt.MoveTo(and)
	tt.Advance(time.Second)
	if tt.HasText("A preview of b") || tt.HasText("Goes to https://a.example") {
		t.Errorf("beside the links: %q", tt.Texts())
	}
	nowhere, _ := runAt("nowhere")
	tt.MoveTo(nowhere)
	tt.Advance(time.Second)
	if tt.HasText("Goes to https://c.example") {
		t.Errorf("a link without a tip shows %q", tt.Texts())
	}
	// Assistive technology reads the tip as the link's description.
	found := false
	for _, n := range tt.accessTree().Nodes {
		if n.Label == "here" && n.Description == "Goes to https://a.example" {
			found = true
		}
	}
	if !found {
		t.Error("the link is not described by its tip")
	}
	// The keyboard's focus on a link shows its tip at once.
	tt.MoveTo(Point{390, 190})
	tt.Advance(time.Second)
	tt.Key(0, KeyTab)
	if !tt.HasText("Goes to https://a.example") {
		t.Errorf("the keyboard's focus on the first link shows %q", tt.Texts())
	}
}
