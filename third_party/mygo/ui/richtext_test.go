package ui

import (
	"strings"
	"testing"

	"github.com/egoist/mygo/style"
)

func isBlue(r, g, b uint8) bool { return b > 200 && r < 80 && g < 80 }

func TestRichText(t *testing.T) {
	red, blue := style.RGB(255, 0, 0), style.RGB(0, 0, 255)
	tt := NewTester(func() {
		Column().Style(style.Padding(10), style.Gap(10), style.Align(style.Start)).Children(func() {
			RichText(func() {
				Text("plain ")
				Text("RED").Style(style.TextColor(red), style.FontSize(30), style.FontWeight(style.Bold))
			}).Label("rich")
			Spans([]Span{{Text: "under", Style: style.Of(style.Underline(true), style.TextColor(blue))}, {Text: " over"}}).Label("lined")
			Text("plain RED").Label("text")
		})
	}, 400, 200)
	rich, lined, plain := box(t, tt, "rich"), box(t, tt, "lined"), box(t, tt, "text")
	if rich.H < plain.H*1.5 {
		t.Errorf("a span of size 30 leaves the text %v high, plain text %v", rich.H, plain.H)
	}
	if !tt.HasText("plain RED") {
		t.Errorf("texts %q", shownTexts(tt))
	}
	img := tt.Image()
	if n, _ := countPixels(img, rich, 1, isRed); n < 30 {
		t.Errorf("%d red pixels in the red span", n)
	}
	if n, _ := countPixels(img, plain, 1, isRed); n != 0 {
		t.Errorf("%d red pixels in plain text", n)
	}
	// The underline is a row of blue under the first word alone.
	_, widest := countPixels(img, lined, 1, isBlue)
	if float32(widest) < lined.W*0.4 || float32(widest) > lined.W*0.8 {
		t.Errorf("the widest row of blue is %d pixels of %v", widest, lined.W)
	}
}

// TestRichTextFollowsSpans changes the style of a run of a RichText
// through a signal: the text shapes anew.
func TestRichTextFollowsSpans(t *testing.T) {
	big := NewSignal(false)
	tt := NewTester(func() {
		RichText(func() {
			Text("a ")
			Text("word").Style(style.Dynamic(func() style.Attr {
				if big.Get() {
					return style.FontSize(40)
				}
				return style.Attr{}
			}))
		}).Label("text")
	}, 400, 200)
	h := box(t, tt, "text").H
	big.Set(true)
	tt.Frame()
	if h2 := box(t, tt, "text").H; h2 < h*2 {
		t.Errorf("a span of size 40 leaves the text %v high, from %v", h2, h)
	}
}

func TestRichTextLinks(t *testing.T) {
	clicked := 0
	tt := NewTester(func() {
		Column().Style(style.Padding(10), style.Align(style.Start)).Children(func() {
			RichText(func() {
				Text("Read ")
				Link("the guide", "https://example.com/guide")
				Text(" or ")
				Text("this").OnClick(func() { clicked++ })
			}).Label("para")
		})
	}, 400, 100)
	id := tt.find("para")
	tn := tt.e.ext[id].widget.(*textNode)
	lay, l, top := tn.layout()
	r := box(t, tt, "para")
	at := func(i int) Point {
		x, y, h := lay.Caret(i)
		return Point{r.X + l + x + 2, r.Y + top + y + h/2}
	}
	// Plain text clicked opens nothing.
	tt.ClickAt(at(1))
	if len(tt.OpenedURLs()) != 0 || clicked != 0 {
		t.Errorf("a click on plain text opened %v, clicked %d", tt.OpenedURLs(), clicked)
	}
	tt.MoveTo(at(7))
	if tn.hover != 1 || tt.h.cursor != style.CursorPointer {
		t.Errorf("over the link: hover %d, cursor %v", tn.hover, tt.h.cursor)
	}
	tt.ClickAt(at(7))
	if got := tt.OpenedURLs(); len(got) != 1 || got[0] != "https://example.com/guide" {
		t.Errorf("the link opened %v", got)
	}
	tt.ClickAt(at(len("Read the guide or ") + 1))
	if clicked != 1 {
		t.Errorf("the run with OnClick ran %d times", clicked)
	}
	tt.MoveTo(at(1))
	if tn.hover != -1 || tt.h.cursor == style.CursorPointer {
		t.Errorf("off the link: hover %d, cursor %v", tn.hover, tt.h.cursor)
	}
	// A press on the link and a release off it opens nothing.
	tt.Drag(at(7), at(1))
	if len(tt.OpenedURLs()) != 1 {
		t.Errorf("a drag off the link opened %v", tt.OpenedURLs())
	}
}

// TestRichTextHoverRepaintsOnly checks that the pointer moving over a link
// repaints the text, and lays out nothing.
func TestRichTextHoverRepaintsOnly(t *testing.T) {
	tt := NewTester(func() {
		Column().Style(style.Align(style.Start)).Children(func() {
			RichText(func() {
				Text("a ")
				Link("link", "https://example.com")
			}).Label("para")
		})
	}, 400, 100)
	r := box(t, tt, "para")
	before := tt.Stats()
	tt.MoveTo(Point{r.X + r.W - 4, r.Y + r.H/2})
	d := diff(tt.Stats(), before)
	if d.Measured != 0 || d.Shaped != 0 || d.Painted > 3 {
		t.Errorf("hovering a link: %+v", d)
	}
}

func TestTextColorRepaints(t *testing.T) {
	red := NewSignal(false)
	tt := NewTester(func() {
		Text("hello").Style(style.Dynamic(func() style.Attr {
			if red.Get() {
				return style.TextColor(style.RGB(255, 0, 0))
			}
			return style.TextColor(style.RGB(0, 0, 255))
		}))
	}, 100, 40)
	red.Set(true)
	before := tt.Stats()
	tt.Frame()
	if g := tt.scene().Glyphs[0].Color; g.R != 255 || g.B != 0 {
		t.Errorf("the text is %v after its color changed to red", g)
	}
	if d := diff(tt.Stats(), before); d.Shaped != 0 || d.Measured != 0 {
		t.Errorf("a new color shaped %d and measured %d", d.Shaped, d.Measured)
	}
}

func TestLink(t *testing.T) {
	clicked := false
	tt := NewTester(func() {
		Column().Style(style.Align(style.Start), style.Gap(8)).Children(func() {
			Link("Docs", "https://example.com/docs")
			Link("Undo", "").OnClick(func() { clicked = true })
		})
	}, 300, 100)
	tt.Click("Docs")
	if got := tt.OpenedURLs(); len(got) != 1 || got[0] != "https://example.com/docs" {
		t.Errorf("opened %v", got)
	}
	tt.Focus("Undo")
	tt.Key(0, KeyEnter)
	if !clicked {
		t.Error("Enter on a link with OnClick did nothing")
	}
	// Underlined while hovered.
	tt.SetScale(2)
	tt.MoveTo(Point{290, 90})
	r := box(t, tt, "Docs")
	accent := tt.e.theme.Accent
	isAccent := func(r, g, b uint8) bool {
		return absDiff(r, accent.R) < 40 && absDiff(g, accent.G) < 40 && absDiff(b, accent.B) < 40
	}
	_, before := countPixels(tt.Image(), r, 2, isAccent)
	tt.Hover("Docs")
	_, after := countPixels(tt.Image(), r, 2, isAccent)
	if float32(after) < r.W*2*0.9 || after <= before {
		t.Errorf("the widest row of the accent is %d pixels hovered, %d not, of %v", after, before, r.W*2)
	}
}

func TestSelectableText(t *testing.T) {
	const first = "The first paragraph is long enough to wrap onto lines of its own.\n"
	const s = first + "Second.\nThird one."
	tt := NewTester(func() {
		Column().Style(style.Width(160)).Children(func() {
			Text(s).Selectable()
			TextInput(NewSignal("")).Label("other")
		})
	}, 300, 400)
	id := tt.find(s)
	tn := tt.e.ext[id].widget.(*textNode)
	lay, l, top := tn.layout()
	r := box(t, tt, s)
	at := func(i int) Point {
		x, y, h := lay.Caret(i)
		return Point{r.X + l + x + 1, r.Y + top + y + h/2}
	}
	i := strings.Index(first, "lines")
	if lay.LineAt(i) == 0 {
		t.Fatalf("%q did not wrap before %d", first, i)
	}
	tt.ClickCount(at(i), 3)
	tt.Key(Cmd, KeyC)
	if tt.Clipboard() != first {
		t.Errorf("a triple click copied %q, want %q", tt.Clipboard(), first)
	}
	tt.ClickCount(at(i+1), 2)
	tt.Key(Cmd, KeyC)
	if tt.Clipboard() != "lines" {
		t.Errorf("a double click copied %q", tt.Clipboard())
	}
	tt.Drag(at(len(first)), at(len(first)+6))
	tt.Key(Cmd, KeyC)
	if tt.Clipboard() != "Second" {
		t.Errorf("a drag copied %q", tt.Clipboard())
	}
	tt.Key(Shift, KeyRight)
	tt.Key(Cmd, KeyC)
	if tt.Clipboard() != "Second." {
		t.Errorf("Shift+Right made %q", tt.Clipboard())
	}
	tt.Key(Cmd, KeyA)
	tt.Key(Cmd, KeyC)
	if tt.Clipboard() != s {
		t.Errorf("Cmd+A copied %q", tt.Clipboard())
	}
	// It shows the selection until another element takes the focus.
	if tn.caret == tn.anchor {
		t.Error("no selection")
	}
	tt.Click("other")
	if tn.caret != tn.anchor {
		t.Error("the selection stays as another element takes the focus")
	}
	if c := tt.e.style(id).Cursor; c != style.CursorText {
		t.Errorf("cursor %v over selectable text", c)
	}
}
