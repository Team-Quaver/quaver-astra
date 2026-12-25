package ui

import (
	"slices"
	"strings"
	"testing"

	"github.com/egoist/mygo/internal/platform"
	"github.com/egoist/mygo/style"
)

// A RichText is one paragraph of the words of the texts and links inside
// it, which follow their signals by themselves.
func TestRichTextComposes(t *testing.T) {
	n := NewSignal(2)
	tt := NewTester(func() {
		RichText(func() {
			Text("Read ")
			Link("the guide", "https://example.com/guide")
			Text(", then ")
			Textf("%d drafts", n).Style(style.FontWeight(style.Bold))
			Text(".")
		}).Label("para")
	}, 400, 200)
	if want := []string{"Read the guide, then 2 drafts."}; !slices.Equal(shownTexts(tt), want) {
		t.Fatalf("texts %q, want %q", shownTexts(tt), want)
	}
	n.Set(3)
	tt.Frame()
	if want := []string{"Read the guide, then 3 drafts."}; !slices.Equal(shownTexts(tt), want) {
		t.Fatalf("texts %q after the signal changed, want %q", shownTexts(tt), want)
	}
	// The bold run lays out in its own font.
	id := tt.find("para")
	if tn := tt.e.textNode(id); tn.enc == "" {
		t.Error("the bold run did not give the paragraph a run of its own font")
	}
	// The link is clicked by its words, which are in the paragraph's box.
	link, para := box(t, tt, "the guide"), box(t, tt, "para")
	if link.W <= 0 || link.X <= para.X || link.X+link.W > para.X+para.W {
		t.Errorf("the link's words at %v in the paragraph at %v", link, para)
	}
	if err := tt.Click("the guide"); err != nil {
		t.Fatal(err)
	}
	if got := tt.OpenedURLs(); !slices.Equal(got, []string{"https://example.com/guide"}) {
		t.Errorf("opened %q", got)
	}
}

// Show, For and Hidden add and take away runs and elements in their
// place; a text's style changing restyles its run.
func TestRichTextFollows(t *testing.T) {
	shown, hidden := NewSignal(false), NewSignal(false)
	items := NewSignalFunc([]string{"a", "b"}, slices.Equal)
	color := NewSignal(style.RGB(255, 0, 0))
	tt := NewTester(func() {
		RichText(func() {
			Text("x")
			Show(shown, func() { Text("[shown]") })
			For(items, func(s string) string { return s }, func(s string) { Text(s) })
			Text("!").Hidden(hidden).Style(style.Dynamic(func() style.Attr { return style.TextColor(color.Get()) }))
		}).Label("para")
	}, 400, 200)
	want := func(s string) {
		t.Helper()
		if got := shownTexts(tt); !slices.Equal(got, []string{s}) {
			t.Fatalf("texts %q, want %q", got, s)
		}
	}
	want("xab!")
	shown.Set(true)
	tt.Frame()
	want("x[shown]ab!")
	items.Set([]string{"c"})
	tt.Frame()
	want("x[shown]c!")
	hidden.Set(true)
	tt.Frame()
	want("x[shown]c")
	hidden.Set(false)
	tt.Frame()
	tn := tt.e.textNode(tt.find("para"))
	last := len(tn.spans) - 1
	color.Set(style.RGB(0, 0, 255))
	tt.Frame()
	if c := tn.looks[last].TextColor; c != style.RGB(0, 0, 255) {
		t.Errorf("the run's color is %v after its style changed", c)
	}
}

// An element other than a text stands in the lines as a box, in its
// place among the words, and takes clicks there.
func TestRichTextElements(t *testing.T) {
	clicks := 0
	tt := NewTester(func() {
		Column().Style(style.Padding(10), style.Align(style.Start)).Children(func() {
			RichText(func() {
				Text("Press ")
				Button("Save").Label("save").OnClick(func() { clicks++ })
				Text(" to save.")
			}).Label("para").Style(style.Width(300))
		})
	}, 400, 200)
	p, save := box(t, tt, "para"), box(t, tt, "save")
	press := box(t, tt, "Press ")
	if save.X < press.X+press.W-1 || save.Y < p.Y || save.X+save.W > p.X+p.W {
		t.Errorf("the button at %v after %v in the paragraph at %v", save, press, p)
	}
	if err := tt.Click("save"); err != nil || clicks != 1 {
		t.Fatalf("clicked the button: %v, %d clicks", err, clicks)
	}
	tt.UseScreenReader()
	tree := tt.accessTree()
	text := accessNode(t, tree, RoleText, "para")
	btn := accessNode(t, tree, RoleButton, "save")
	if btn.Parent < 0 || tree.Nodes[btn.Parent].ID != text.ID {
		t.Errorf("the button's node %+v is not inside the text's %+v", btn, text)
	}
}

// A run with OnClick is a link: Tab reaches it, Enter activates it, its
// Tooltip and ContextMenu are its own, and assistive technology reads it
// as a link inside the text.
func TestRichTextLinkRuns(t *testing.T) {
	var did []string
	tt := NewTester(func() {
		Column().Style(style.Padding(10), style.Align(style.Start)).Children(func() {
			RichText(func() {
				Text("See ")
				Text("the docs").OnClick(func() { did = append(did, "docs") }).Tooltip("Open the docs").
					ContextMenu(func(m *Menu) { m.Item("Copy Link") })
				Text(" or ")
				Link("help", "").OnClick(func() { did = append(did, "help") })
			}).Label("para")
		})
	}, 400, 200)
	tt.Key(0, KeyTab)
	if !tt.Focused("the docs") {
		t.Fatal("Tab did not reach the first link")
	}
	tt.Key(0, KeyEnter)
	tt.Key(0, KeyTab)
	if !tt.Focused("help") {
		t.Fatal("Tab did not reach the second link")
	}
	tt.Key(0, KeySpace)
	if want := []string{"docs", "help"}; !slices.Equal(did, want) {
		t.Errorf("activated %q, want %q", did, want)
	}
	if err := tt.RightClick("the docs"); err != nil {
		t.Fatal(err)
	}
	if got := tt.Menu(); !slices.Equal(got, []string{"Copy Link"}) {
		t.Errorf("the link's menu has %q", got)
	}
	tt.CloseMenu()
	tt.UseScreenReader()
	tree := tt.accessTree()
	var link *platform.AccessNode
	for i := range tree.Nodes {
		if tree.Nodes[i].Role == platform.RoleLink && tree.Nodes[i].Label == "the docs" {
			link = &tree.Nodes[i]
		}
	}
	if link == nil || link.Description != "Open the docs" {
		t.Errorf("the link reads %+v", link)
	}
}

// A run's tooltip shows while the pointer rests on its words.
func TestRichTextRunTooltip(t *testing.T) {
	tt := NewTester(func() {
		Column().Style(style.Padding(10), style.Align(style.Start)).Children(func() {
			RichText(func() {
				Text("An ")
				Text("abbr").Tooltip("abbreviation")
				Text(" here")
			})
		})
	}, 400, 200)
	if err := tt.Hover("abbr"); err != nil {
		t.Fatal(err)
	}
	tt.Advance(tooltipDelay * 2)
	if !tt.HasText("abbreviation") {
		t.Errorf("no tip over the run: texts %q", shownTexts(tt))
	}
}

// Spans puts runs from data in a RichText, under the Spans element's
// style; alone, it is a paragraph of its own.
func TestRichTextSpans(t *testing.T) {
	tokens := NewSignalFunc([]Span{{Text: "func", Style: style.TextColor(style.RGB(255, 0, 0))}, {Text: " main"}}, func(a, b []Span) bool { return false })
	tt := NewTester(func() {
		Column().Children(func() {
			RichText(func() {
				Text("Run ")
				Spans(tokens).Style(style.Font("monospace"))
			}).Label("para")
			Spans([]Span{{Text: "alone"}, {Text: " too", Style: style.Italic(true)}})
		})
	}, 400, 200)
	if want := []string{"Run func main", "alone too"}; !slices.Equal(shownTexts(tt), want) {
		t.Fatalf("texts %q, want %q", shownTexts(tt), want)
	}
	tn := tt.e.textNode(tt.find("para"))
	if st := tn.looks[1]; st.Font != "monospace" || st.TextColor != style.RGB(255, 0, 0) {
		t.Errorf("the token's style is %+v", st)
	}
	tokens.Set([]Span{{Text: "var"}})
	tt.Frame()
	if want := []string{"Run var", "alone too"}; !slices.Equal(shownTexts(tt), want) {
		t.Fatalf("texts %q after the runs changed, want %q", shownTexts(tt), want)
	}
}

// Elements go inside a RichText, not a Text.
func TestTextHasNoChildren(t *testing.T) {
	defer func() {
		if r := recover(); r == nil || !strings.Contains(r.(string), "RichText") {
			t.Errorf("Children on a Text: %v", r)
		}
	}()
	NewTester(func() {
		RichText(func() { Text("x") })
		Text("y").Children(func() { Button("z") })
	}, 200, 100)
}

// A RichText in a RichText continues its paragraph with the runs inside
// it, its Style under theirs, and follows them as they change.
func TestRichTextNested(t *testing.T) {
	inner, shown := NewSignal("c"), NewSignal(false)
	red := style.RGB(255, 0, 0)
	tt := NewTester(func() {
		RichText(func() {
			Text("a ")
			RichText(func() {
				Text("b ")
				Text(inner).Style(style.FontWeight(style.Bold))
				Show(shown, func() { Text(" e") })
			}).Style(style.TextColor(red))
			Text(" d")
		}).Label("para").Selectable()
	}, 300, 100)
	for k, want := range []string{"cx", "cxx", "cxx e"} {
		if k == 2 {
			shown.Set(true)
		} else {
			inner.Set(inner.Peek() + "x")
		}
		tt.Frame()
		if want := []string{"a b " + want + " d"}; !slices.Equal(shownTexts(tt), want) {
			t.Fatalf("change %d: texts %q, want %q", k, shownTexts(tt), want)
		}
	}
	tn := tt.e.textNode(tt.find("para"))
	for k, sp := range tn.spans {
		in := sp.Text != "a " && sp.Text != " d"
		look := tn.looks[k]
		if (look.TextColor == red) != in {
			t.Errorf("run %q colored %v", sp.Text, look.TextColor)
		}
		if bold := look.FontWeight == style.Bold; bold != strings.HasPrefix(sp.Text, "c") {
			t.Errorf("run %q of weight %v", sp.Text, look.FontWeight)
		}
	}
}
