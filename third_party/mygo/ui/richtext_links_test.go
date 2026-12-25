package ui

import (
	"slices"
	"testing"

	"github.com/egoist/mygo/internal/platform"
	"github.com/egoist/mygo/style"
)

// TestRichTextLinksKeyboard reaches the links of a RichText with Tab and
// Shift+Tab, one at a time, and opens them with Enter and Space.
func TestRichTextLinksKeyboard(t *testing.T) {
	var undone int
	tt := NewTester(func() {
		Column().Style(style.Padding(10), style.Gap(8)).Children(func() {
			Button("before")
			RichText(func() {
				Text("Read ")
				Link("the guide", "https://example.com/guide")
				Text(" or ")
				Text("undo").OnClick(func() { undone++ })
				Text(".")
			}).Label("para")
			Button("after")
		})
	}, 300, 200)
	tt.Focus("before")
	tt.Key(0, KeyTab)
	tn := tt.e.ext[tt.find("para")].widget.(*textNode)
	if !tt.Focused("para") || tn.fl != 1 {
		t.Fatalf("Tab focused link %d", tn.fl)
	}
	tt.Key(0, KeyEnter)
	if !slices.Equal(tt.OpenedURLs(), []string{"https://example.com/guide"}) {
		t.Fatalf("Enter opened %q", tt.OpenedURLs())
	}
	tt.Key(0, KeyTab)
	if !tt.Focused("para") || tn.fl != 3 {
		t.Fatalf("Tab moved to link %d", tn.fl)
	}
	tt.Key(0, KeySpace)
	if undone != 1 {
		t.Fatal("Space did not run the link's OnClick")
	}
	tt.Key(0, KeyTab)
	if !tt.Focused("after") {
		t.Fatal("Tab past the last link did not leave the text")
	}
	tt.Key(Shift, KeyTab)
	if !tt.Focused("para") || tn.fl != 3 {
		t.Fatalf("Shift+Tab came back to link %d", tn.fl)
	}
	tt.Key(Shift, KeyTab)
	if tn.fl != 1 {
		t.Fatalf("Shift+Tab moved to link %d", tn.fl)
	}
	tt.Key(Shift, KeyTab)
	if !tt.Focused("before") {
		t.Fatal("Shift+Tab before the first link did not leave the text")
	}

	// The ring goes around the link's words, not the paragraph.
	tt.Key(0, KeyTab)
	img := tt.Image()
	r := box(t, tt, "para")
	// The theme's focus color, blue, over white.
	ringAt := func(x, y int) bool {
		c := img.RGBAAt(x, y)
		return int(c.B) > int(c.R)+40
	}
	lay, l, top := tn.layout()
	sel := lay.Selection(5, 14)[0]
	if !ringAt(int(r.X+l+sel.X+sel.W/2), int(r.Y+top+sel.Y-2)) {
		t.Error("no ring above the focused link")
	}
	if ringAt(int(r.X+l+2), int(r.Y+top-2)) {
		t.Error("a ring above the text before the link")
	}
}

// TestRichTextLinksAccess tells assistive technology of each link of a
// RichText, under the text, and does what it asks of them.
func TestRichTextLinksAccess(t *testing.T) {
	var undone int
	tt := NewTester(func() {
		RichText(func() {
			Text("Read ")
			Link("the guide", "https://example.com/guide")
			Text(" or ")
			Text("undo").OnClick(func() { undone++ })
		})
	}, 300, 100)
	tree := tt.accessTree()
	text := accessNode(t, tree, platform.RoleText, "Read the guide or undo")
	guide := accessNode(t, tree, platform.RoleLink, "the guide")
	undo := accessNode(t, tree, platform.RoleLink, "undo")
	if guide.Value != "https://example.com/guide" || guide.States&platform.AccessFocusable == 0 ||
		tree.Nodes[guide.Parent].ID != text.ID || tree.Nodes[undo.Parent].ID != text.ID {
		t.Fatalf("links %+v %+v under %+v", guide, undo, text)
	}
	if guide.Bounds.W <= 0 || undo.Bounds.X <= guide.Bounds.X {
		t.Fatalf("link bounds %v %v", guide.Bounds, undo.Bounds)
	}
	tt.send(platform.SurfaceEvent{Kind: platform.AccessAction, ID: undo.ID, Action: platform.AccessPress})
	if undone != 1 {
		t.Fatal("pressing the link did not run its OnClick")
	}
	tt.send(platform.SurfaceEvent{Kind: platform.AccessAction, ID: guide.ID, Action: platform.AccessFocus})
	if tree := tt.accessTree(); tree.Focus != guide.ID {
		t.Fatalf("focus %x, want the link %x", tree.Focus, guide.ID)
	}
	tt.Key(0, KeyEnter)
	if !slices.Equal(tt.OpenedURLs(), []string{"https://example.com/guide"}) {
		t.Fatalf("opened %q", tt.OpenedURLs())
	}
}

// TestRichTextLinkRole: a link of a RichText told it is a button reads as
// one, as an action among the words that a screen reader should call a
// button; the others read as links, one given a role with states of its
// own too, which a link's node does not tell.
func TestRichTextLinkRole(t *testing.T) {
	checks := 0
	tt := NewTester(func() {
		RichText(func() {
			Text("Not verified. ")
			Link("Check again", "").Role(RoleButton).Label("Check again: the claim").OnClick(func() { checks++ })
			Text(" Read ")
			Link("the guide", "https://example.com/guide")
			Text(" ")
			Link("Wrap", "").Role(RoleCheckBox).OnClick(func() {})
		})
	}, 400, 100)
	tree := tt.accessTree()
	again := accessNode(t, tree, platform.RoleButton, "Check again: the claim")
	accessNode(t, tree, platform.RoleLink, "the guide")
	accessNode(t, tree, platform.RoleLink, "Wrap")
	tt.send(platform.SurfaceEvent{Kind: platform.AccessAction, ID: again.ID, Action: platform.AccessPress})
	if checks != 1 {
		t.Fatalf("pressing the button ran its OnClick %d times", checks)
	}
}

// A press beside the links of a text that selects nothing goes to what holds
// it, and one on a link to the link: the text took every press in its box,
// so a song's row that named its artist in a link couldn't be clicked beside
// the name.
func TestRichTextLinksLetPressesThrough(t *testing.T) {
	rows, artists := 0, 0
	tt := NewTester(func() {
		ButtonBase().Label("row").OnClick(func() { rows++ }).Style(style.Width(300), style.Padding(10)).Children(func() {
			RichText(func() {
				Text("by ")
				Text("Artist").OnClick(func() { artists++ })
			}).Label("artists").Style(style.Width(style.Fill))
		})
	}, 400, 100)
	r, _ := tt.Find("artists")
	tt.ClickAt(Point{r.X + r.W - 10, r.Y + r.H/2})
	if rows != 1 || artists != 0 {
		t.Fatalf("beside the link: the row took %d, the link %d", rows, artists)
	}
	tt.ClickAt(Point{r.X + 30, r.Y + r.H/2})
	if rows != 1 || artists != 1 {
		t.Fatalf("on the link: the row took %d, the link %d", rows, artists)
	}
}

// TestRichTextLinkKeepsTheFocus: the link of a RichText with the
// keyboard's focus keeps it as the paragraph makes its runs again, as a
// Dynamic among them runs again, the words before it change or a Spans
// before it gives more runs; the second span of a Spans keeps it too, and
// a link disabled gives it up.
func TestRichTextLinkKeepsTheFocus(t *testing.T) {
	again, count, tokens, off := NewSignal(0), NewSignal(1), NewSignal(1), NewSignal(false)
	tt := NewTester(func() {
		Column().Children(func() {
			Button("before")
			RichText(func() {
				Spans(func() []Span { return make([]Span, tokens.Get()) })
				Textf("%d drafts, ", count)
				Link("the guide", "https://example.com/guide")
				DynamicOn(again.Get, func(int) {})
				Text(" or ")
				Spans([]Span{{Text: "one"}, {Text: "two"}}).OnClick(func() {}).Disabled(off)
			}).Label("para")
			Button("after")
		})
	}, 400, 200)
	tn := tt.e.ext[tt.find("para")].widget.(*textNode)
	link := func() string {
		if !tt.Focused("para") || tn.fl < 0 || tn.fl >= len(tn.spans) {
			return ""
		}
		return tn.spans[tn.fl].Text
	}
	tt.Focus("before")
	tt.Key(0, KeyTab)
	if got := link(); got != "the guide" {
		t.Fatalf("Tab focused %q", got)
	}
	for _, c := range []struct {
		what   string
		change func()
	}{
		{"the Dynamic ran again", func() { again.Set(1) }},
		{"the words before it changed", func() { count.Set(2) }},
		{"the Spans before it gave more runs", func() { tokens.Set(2) }},
	} {
		c.change()
		tt.Frame()
		if got := link(); got != "the guide" {
			t.Errorf("after %s: the focus is on %q, want the guide", c.what, got)
		}
	}
	two := slices.IndexFunc(tn.spans, func(sp Span) bool { return sp.Text == "two" })
	r := runBoxes(t, tt, "para", two)[0]
	tt.ClickAt(Point{r.X + r.W/2, r.Y + r.H/2})
	if got := link(); got != "two" {
		t.Fatalf("a click on the Spans' second run focused %q", got)
	}
	again.Set(2)
	tt.Frame()
	if got := link(); got != "two" {
		t.Errorf("after the Dynamic ran again: the focus is on %q, want two", got)
	}
	off.Set(true)
	tt.Frame()
	if got := link(); got != "" {
		t.Errorf("the link with the focus disabled: the focus is on %q, want no link", got)
	}
	tt.Key(0, KeyTab)
	if !tt.Focused("after") {
		t.Error("Tab from the text did not leave it")
	}
}

// TestRichTextLinkFocusAndScroll focuses and scrolls to an inline link run
// inside a RichText via Element.Focus and Element.ScrollIntoView.
func TestRichTextLinkFocusAndScroll(t *testing.T) {
	var link Element
	clicked := 0
	tt := NewTester(func() {
		ScrollView().Style(style.Width(style.Fill), style.Height(style.Fill)).Children(func() {
			Column().Style(style.Gap(20)).Children(func() {
				RichText(func() {
					Text("Start ")
					link = Text("target").OnClick(func() { clicked++ })
				})
				Box().Style(style.Height(400))
				Button("bottom").OnClick(func() {
					link.Focus(FocusOptions{PreventScroll: true})
					link.ScrollIntoView(ScrollIntoViewOptions{})
				})
			})
		})
	}, 300, 120)
	tt.Key(0, KeyTab)
	tt.Key(0, KeyTab) // focuses "bottom" and scrolls down past "target"
	if !tt.Focused("bottom") {
		t.Fatal("Tab did not reach bottom button")
	}
	if r, ok := tt.Find("target"); !ok || r.Y >= 0 {
		t.Fatalf("target should be scrolled off the top, got %v (ok=%v)", r, ok)
	}
	tt.Key(0, KeyEnter)
	if !tt.Focused("target") {
		t.Fatal("Element.Focus on RichText link run did not focus it")
	}
	if r, ok := tt.Find("target"); !ok || r.Y < -0.01 || r.Y+r.H > 120.01 {
		t.Fatalf("ScrollIntoView did not reveal target run: %v (ok=%v)", r, ok)
	}
	tt.Key(0, KeyEnter)
	if clicked != 1 {
		t.Fatalf("Enter on focused RichText link run clicked %d times, want 1", clicked)
	}
}
