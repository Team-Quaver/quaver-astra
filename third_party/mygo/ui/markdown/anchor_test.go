package markdown

import (
	"fmt"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"github.com/egoist/mygo/ui/markdown/parser"
)

// anchorView shows src in a view of 400 by 160 that scrolls, following
// o.Anchor, and returns the Tester, whether it shows text s whole, and
// a function that scrolls back to the top, where it shows none of the
// anchors' blocks. The view is v's.
func anchorView[V ui.StringValue](t *testing.T, src V, o *Options) (tt *ui.Tester, v **ViewElement, shows func(s string) bool, top func()) {
	t.Helper()
	scroll := ui.NewScrollState()
	var view *ViewElement
	tt = ui.NewTester(func() {
		ui.ScrollView().TrackScroll(scroll).Style(style.Width(style.Fill), style.Height(style.Fill)).Children(func() {
			view = View(src, o)
		})
	}, 400, 160)
	tt.Advance(time.Second)
	shows = func(s string) bool {
		// Within float32's error of the edges.
		r, ok := tt.Find(s)
		return ok && r.Y >= -0.01 && r.Y+r.H <= 160.01
	}
	return tt, &view, shows, func() {
		t.Helper()
		scroll.ScrollTo(0, 0)
		tt.Advance(time.Second)
		if scroll.Y() != 0 {
			t.Fatalf("the view did not scroll back to the top: %v", scroll.Y())
		}
	}
}

func TestViewAnchorInitialAndRepeated(t *testing.T) {
	anchor := ui.NewSignal("#target")
	src := ui.NewSignal("# Intro\n\n" + strings.Repeat("A paragraph before the destination.\n\n", 30) + "# Target\n\nDestination.\n")
	tt, v, shows, top := anchorView(t, src, &Options{Anchor: anchor.Get})
	if !shows("Target") {
		t.Fatal("the first anchor did not reveal the heading")
	}
	// The same anchor does not keep scrolling.
	top()
	tt.Advance(time.Second)
	if shows("Target") {
		t.Fatal("an unchanged anchor kept scrolling")
	}
	// ScrollToAnchor goes again, with or without its "#".
	for _, name := range []string{"target", "#target"} {
		top()
		if !(*v).ScrollToAnchor(name) {
			t.Fatalf("ScrollToAnchor(%q) found nothing", name)
		}
		tt.Advance(time.Second)
		if !shows("Target") {
			t.Fatalf("ScrollToAnchor(%q) did not reveal the heading", name)
		}
	}
	if (*v).ScrollToAnchor("nowhere") {
		t.Error("ScrollToAnchor found an anchor the document lacks")
	}
	// Another anchor, and another document with the same anchor.
	top()
	anchor.Set("intro")
	tt.Advance(time.Second)
	if !shows("Intro") {
		t.Fatal("a new anchor did not scroll")
	}
	anchor.Set("#target")
	tt.Advance(time.Second)
	top()
	src.Set("# Another document\n\n" + strings.Repeat("Different text before the target.\n\n", 20) + "# Target\n\nNew destination.\n")
	tt.Advance(time.Second)
	if !shows("New destination.") {
		t.Fatal("a replacement document did not apply the same anchor")
	}
}

// TestViewAnchorStreaming scrolls to a heading still to come as it shows.
func TestViewAnchorStreaming(t *testing.T) {
	text := ui.NewSignal("# Intro\n\n" + strings.Repeat("Before.\n\n", 30))
	scroll := ui.NewScrollState()
	var v *ViewElement
	tt := ui.NewTester(func() {
		ui.ScrollView().TrackScroll(scroll).Style(style.Width(style.Fill), style.Height(style.Fill)).Children(func() {
			v = Stream(text, false, &Options{Reveal: &Reveal{Unit: AtOnce, Fade: -1}})
		})
	}, 400, 160)
	tt.Advance(time.Second)
	if v.ScrollToAnchor("later") {
		t.Error("ScrollToAnchor found a heading still to come")
	}
	tt.Advance(time.Second)
	if scroll.Y() != 0 {
		t.Fatalf("scrolled to %v before the heading came", scroll.Y())
	}
	text.Set(text.Peek() + "# Later\n\nDestination.\n")
	tt.Advance(time.Second)
	if r, ok := tt.Find("Later"); !ok || r.Y < 0 || r.Y+r.H > 160 {
		t.Errorf("the heading that came is at %+v (%v), scrolled to %v", r, ok, scroll.Y())
	}
}

func TestViewLinksToAnchors(t *testing.T) {
	src := "[Jump](#target) [Pass](#skip)\n\n" + strings.Repeat("Before.\n\n", 30) + "# Target\n\n# Skip\n"
	tt, _, shows, _ := anchorView(t, src, &Options{})
	clickText(t, tt, "Jump Pass", "Jump")
	tt.Advance(time.Second)
	if !shows("Target") {
		t.Error("a link to an anchor did not reveal its heading")
	}
	if len(tt.OpenedURLs()) != 0 {
		t.Errorf("a link to an anchor escaped to the system opener: %q", tt.OpenedURLs())
	}

	// Two views share the same options and headings. Only the one
	// clicked should scroll, and only for links OnLink leaves to it.
	var clicked []string
	o := &Options{OnLink: func(dest string) bool {
		clicked = append(clicked, dest)
		return dest == "#skip"
	}}
	tt, _, shows, _ = anchorView(t, src, o)
	other, _, otherShows, _ := anchorView(t, src, o)
	clickText(t, tt, "Jump Pass", "Pass")
	tt.Advance(time.Second)
	if shows("Skip") {
		t.Fatal("a link handled by OnLink still scrolled")
	}
	clickText(t, tt, "Jump Pass", "Jump")
	tt.Advance(time.Second)
	other.Advance(time.Second)
	if !slices.Equal(clicked, []string{"#skip", "#target"}) {
		t.Fatalf("OnLink got %q, want #skip and #target", clicked)
	}
	if !shows("Target") || otherShows("Target") {
		t.Fatalf("target visible in clicked view: %v, other view: %v", shows("Target"), otherShows("Target"))
	}
	if len(tt.OpenedURLs()) != 0 {
		t.Fatalf("links escaped to the system opener: %q", tt.OpenedURLs())
	}
}

// footnoteRefX returns the x of the middle of a footnote reference ref
// (drawn at 0.75× the paragraph's size) after prefix, in the default
// theme's font.
func footnoteRefX(prefix, ref string) float32 {
	var x float32
	ui.NewTester(func() {
		c := ui.Current()
		th := DefaultTheme(c.Theme())
		base := style.Of(style.Font(th.Font), style.FontSize(th.FontSize))
		before := c.ShapeRichText([]ui.Span{{Text: prefix}}, base, 0).Width
		after := c.ShapeRichText([]ui.Span{
			{Text: prefix},
			{Text: ref, Style: style.FontSize(th.FontSize * 0.75)},
		}, base, 0).Width
		x = (before + after) / 2
	}, 10, 10)
	return x
}

// TestViewFootnoteLinks scrolls to a footnote as its reference is clicked.
func TestViewFootnoteLinks(t *testing.T) {
	src := "Claim.[^1]\n\n" + strings.Repeat("Between.\n\n", 30) + "[^1]: The source.\n"
	tt, _, shows, _ := anchorView(t, src, &Options{OnLink: func(dest string) bool {
		t.Errorf("OnLink got a footnote reference %q", dest)
		return true
	}})
	if shows("The source.") {
		t.Fatal("the note shows at first")
	}
	r, _ := tt.Find("Claim.[1]")
	tt.ClickAt(ui.Point{X: r.X + footnoteRefX("Claim.", "[1]"), Y: r.Y + r.H/2})
	tt.Advance(time.Second)
	if !shows("The source.") {
		t.Errorf("a click on the reference did not reveal the note: %q", tt.Texts())
	}
}

// blockIDs is an Options.AnchorBlock that finds what an anchor of
// Obsidian's names, ^block-id: the paragraph ending in it, or, for one
// ending in "-item", that paragraph's list item, and a table's cell
// ending in it. It notes the names it is asked for, and returns -1 for
// others.
func blockIDs(asked *[]string) func(d *parser.Document, name string) int {
	return func(d *parser.Document, name string) int {
		*asked = append(*asked, name)
		if !strings.HasPrefix(name, "^") {
			return -1
		}
		for i := 1; i < d.Len(); i++ {
			b := d.Block(i)
			if (b.Kind == parser.Paragraph || b.Kind == parser.TableCell) && strings.HasSuffix(parser.PlainText(d.Inlines(i)), " "+name) {
				if strings.HasSuffix(name, "-item") {
					return b.Parent
				}
				return i
			}
		}
		return -1
	}
}

// TestAnchorBlockScrollsToABlock checks that Anchor scrolls to the
// paragraph AnchorBlock finds, given the anchor without its "#", to the
// list item and to the table of a cell it finds, and to the heading of the
// slug when it finds nothing or answers a block the document does not have.
func TestAnchorBlockScrollsToABlock(t *testing.T) {
	var asked []string
	anchor := ui.NewSignal("#^para")
	o := &Options{Anchor: anchor.Get, AnchorBlock: blockIDs(&asked)}
	src := "Before.\n\n" + strings.Repeat("Before.\n\n", 30) + "Destination. ^para\n\n" +
		strings.Repeat("Between.\n\n", 30) + "- first\n- far away ^far-item\n\n" +
		strings.Repeat("Between.\n\n", 30) + "| a | b |\n|---|---|\n| 1 | cell ^cell |\n\n" +
		strings.Repeat("Between.\n\n", 30) + "# Target\n\n" + strings.Repeat("After.\n\n", 30)
	tt, v, shows, top := anchorView(t, src, o)
	if !shows("Destination. ^para") {
		t.Error("Anchor did not scroll to the paragraph AnchorBlock found")
	}
	if len(asked) != 1 || asked[0] != "^para" {
		t.Errorf("AnchorBlock was asked for %q, want ^para", asked)
	}
	for _, a := range []struct{ name, text string }{
		{"^far-item", "far away ^far-item"},
		{"^cell", "cell ^cell"},
		{"#target", "Target"},
		{"^para", "Destination. ^para"},
	} {
		top()
		anchor.Set(a.name)
		tt.Advance(time.Second)
		if !shows(a.text) {
			t.Errorf("Anchor %q did not scroll to %q", a.name, a.text)
		}
	}
	// Blocks the document does not have, the root among them, leave the
	// heading of the slug.
	for _, i := range []int{0, -2, 1} {
		o.AnchorBlock = func(d *parser.Document, name string) int {
			if i > 0 {
				return d.Len() + i - 1
			}
			return i
		}
		top()
		if !(*v).ScrollToAnchor("target") {
			t.Errorf("AnchorBlock answering %d: no heading found", i)
		}
		tt.Advance(time.Second)
		if !shows("Target") {
			t.Errorf("AnchorBlock answering %d did not leave the heading", i)
		}
	}
}

// TestAnchorBlockFollowsLinks checks that links to #an-anchor the view
// follows itself go where AnchorBlock says, or to a heading.
func TestAnchorBlockFollowsLinks(t *testing.T) {
	var asked []string
	o := &Options{AnchorBlock: blockIDs(&asked)}
	src := "[Block](#^para) and [Heading](#target)\n\nBefore.\n\n" + strings.Repeat("Before.\n\n", 30) +
		"Destination. ^para\n\n" + strings.Repeat("Between.\n\n", 30) + "# Target\n\n" + strings.Repeat("After.\n\n", 30)
	for _, link := range []struct{ text, name, shows string }{
		{"Block", "^para", "Destination. ^para"},
		{"Heading", "target", "Target"},
	} {
		asked = nil
		tt, _, shows, _ := anchorView(t, src, o)
		r, ok := tt.Find("Block and Heading")
		if !ok {
			t.Fatalf("no links in %q", tt.Texts())
		}
		x := r.X + textX("Block and H")
		if link.text == "Block" {
			x = r.X + textX("Bl")
		}
		tt.ClickAt(ui.Point{X: x, Y: r.Y + r.H/2})
		tt.Advance(time.Second)
		if !shows(link.shows) || len(asked) != 1 || asked[0] != link.name {
			t.Errorf("%s: AnchorBlock asked for %q, shows %q: %v", link.text, asked, link.shows, shows(link.shows))
		}
		if len(tt.OpenedURLs()) != 0 {
			t.Errorf("%s: links escaped to the system opener: %q", link.text, tt.OpenedURLs())
		}
	}
}

// TestViewAnchorDuplicateHeadings checks that headings of the same text
// take numbered anchors in document order, as GitHub's: the second
// "Install" is #install-1, and a slug a heading already has is skipped.
func TestViewAnchorDuplicateHeadings(t *testing.T) {
	spacer := strings.Repeat("Spacer paragraph.\n\n", 30)
	source := spacer + "## Install\n\n" + spacer + "## Install 1\n\n" + spacer + "## Install\n\n" + spacer + "## Install\n\n" + spacer
	scrollFor := func(anchor string) float32 {
		scroll := ui.NewScrollState()
		o := Options{Anchor: func() string { return anchor }}
		tt := ui.NewTester(func() {
			ui.ScrollView().TrackScroll(scroll).Style(style.Width(style.Fill), style.Height(style.Fill)).Children(func() {
				View(source, &o)
			})
		}, 400, 160)
		tt.Advance(time.Second)
		return scroll.Y()
	}
	// GitHub's: install, install-1 (the heading "Install 1"), then the
	// second "Install" skips install-1 and takes install-2, the third
	// install-3.
	var last float32
	for _, a := range []string{"#install", "#install-1", "#install-2", "#install-3"} {
		y := scrollFor(a)
		if y <= last {
			t.Fatalf("%s scrolls to %g, want past %g", a, y, last)
		}
		last = y
	}
	if y := scrollFor("#install-4"); y != 0 {
		t.Errorf("#install-4 scrolls to %g, want no heading", y)
	}
}

// TestHeadingAnchorsAsGitHub checks each heading's anchor against the
// ones GitHub gives the same headings in a repository's file: a slug an
// earlier heading took, even as its own text ("foo-1"), takes the next
// free number.
func TestHeadingAnchorsAsGitHub(t *testing.T) {
	heads := []string{"foo", "foo", "foo-1", "foo", "Install", "Install 1", "Install", "Install", "bar-1", "bar", "bar", "baz", "baz", "baz-1"}
	github := []string{"foo", "foo-1", "foo-1-1", "foo-2", "install", "install-1", "install-2", "install-3", "bar-1", "bar", "bar-2", "baz", "baz-1", "baz-1-1"}
	var src strings.Builder
	for _, h := range heads {
		src.WriteString("# " + h + "\n\npara\n\n")
	}
	st := &viewState{doc: parser.Parse(src.String())}
	var blocks []int
	for i := 1; i < st.doc.Len(); i++ {
		if st.doc.Block(i).Kind == parser.Heading {
			blocks = append(blocks, i)
		}
	}
	if len(blocks) != len(heads) {
		t.Fatalf("%d headings, want %d", len(blocks), len(heads))
	}
	for k, a := range github {
		if got := st.headingNamed(a); got != blocks[k] {
			t.Errorf("#%s is block %d, want %d (heading %d, %q)", a, got, blocks[k], k, heads[k])
		}
	}
	for _, a := range []string{"foo-3", "bar-1-1", "install-4", "baz-2"} {
		if got := st.headingNamed(a); got != -1 {
			t.Errorf("#%s is block %d, want none", a, got)
		}
	}
}

// TestViewLinkMenu checks that Options.LinkMenu gives each link with a
// destination a context menu of its own, told which link it is, in View
// and in Stream, while the text around it, links to #a-heading, footnote
// references and a link still being written keep the menu of the
// Selectable container around the view.
func TestViewLinkMenu(t *testing.T) {
	const src = "# Top\n\nIntro text.\n\nSee [plan.md](file:///proj/plan.md), [notes](notes.md) and [up](#top).[^1]\n\n[^1]: A note.\n\nNow [half](file:///pr"
	linkMenu := []string{"Copy Path", "Reveal in Finder", "-", "Copy", "-", "Select All"}
	outer := []string{"Quote", "-", "Copy", "-", "Select All"}
	for _, stream := range []bool{false, true} {
		var asked, copied []string
		o := &Options{
			ShareSelection: true,
			Reveal:         &Reveal{Unit: AtOnce},
			LinkMenu: func(m *ui.Menu, url string) {
				asked = append(asked, url)
				m.Item("Copy Path").OnClick(func() { copied = append(copied, url) })
				m.Item("Reveal in Finder")
				m.Separator()
				m.EditItems()
			},
		}
		tt := ui.NewTester(func() {
			ui.Column().Style(style.Width(style.Fill), style.Height(style.Fill), style.Padding(10)).Selectable().ContextMenu(func(m *ui.Menu) {
				m.Item("Quote")
				m.Separator()
				m.EditItems()
			}).Children(func() {
				if stream {
					Stream(src, false, o)
				} else {
					View(src, o)
				}
			})
		}, 600, 400)
		tt.Advance(time.Second)
		r, ok := tt.Find("See ⁠plan.md, notes and up.[1]")
		if !ok {
			r, ok = tt.Find("See plan.md, notes and up.[1]")
		}
		if !ok {
			t.Fatalf("no links in %q", tt.Texts())
		}
		at := func(prefix string) ui.Point { return ui.Point{X: r.X + textX(prefix), Y: r.Y + r.H/2} }
		for _, s := range []struct{ name, prefix string }{{"plan.md", "See pl"}, {"notes", "See plan.md, no"}} {
			tt.RightClickAt(at(s.prefix))
			if !slices.Equal(tt.Menu(), linkMenu) {
				t.Errorf("stream %v: menu of %q %q, want %q", stream, s.name, tt.Menu(), linkMenu)
			}
			if err := tt.ChooseMenuItem("Copy Path"); err != nil {
				t.Fatal(err)
			}
		}
		if want := []string{"file:///proj/plan.md", "notes.md"}; !slices.Equal(copied, want) {
			t.Errorf("stream %v: Copy Path got %q, want %q", stream, copied, want)
		}
		points := map[string]ui.Point{
			"up":  at("See plan.md, notes and u"),
			"[1]": {X: r.X + footnoteRefX("See plan.md, notes and up.", "[1]"), Y: r.Y + r.H/2},
		}
		if ir, ok := tt.Find("Intro text."); ok {
			points["Intro text."] = ui.Point{X: ir.X + 5, Y: ir.Y + ir.H/2}
		}
		if stream {
			hr, ok := tt.Find("Now half")
			if !ok {
				t.Fatalf("stream: no pending link in %q", tt.Texts())
			}
			points["half"] = ui.Point{X: hr.X + textX("Now ha"), Y: hr.Y + hr.H/2}
		}
		for s, p := range points {
			tt.RightClickAt(p)
			if !slices.Equal(tt.Menu(), outer) {
				t.Errorf("stream %v: menu of %q %q, want %q", stream, s, tt.Menu(), outer)
			}
			tt.CloseMenu()
		}
		for _, url := range asked {
			if url != "file:///proj/plan.md" && url != "notes.md" {
				t.Errorf("stream %v: LinkMenu asked for %q", stream, url)
			}
		}
	}
}

// TestCodeBlockSourceLine checks the line each code block starts on:
// fences at the start, after a paragraph, of tildes, in a list item and
// in a quote, indented code, and a fence still open, with each line ending.
// The lines of their code follow it.
func TestCodeBlockSourceLine(t *testing.T) {
	doc := []string{
		"```a",         // 1
		"first",        // 2
		"```",          // 3
		"",             // 4
		"Text.",        // 5
		"```b",         // 6
		"second",       // 7
		"```",          // 8
		"~~~c",         // 9
		"third",        // 10
		"~~~",          // 11
		"",             // 12
		"- item",       // 13
		"",             // 14
		"  ```d",       // 15
		"  in a list",  // 16
		"  ```",        // 17
		"",             // 18
		"> ```e",       // 19
		"> quoted",     // 20
		"> ```",        // 21
		"",             // 22
		"    indented", // 23
		"",             // 24
		"```f",         // 25
		"open",         // 26
	}
	want := map[string]int{"a": 1, "b": 6, "c": 9, "d": 15, "e": 19, "": 23, "f": 25}
	for _, sep := range []string{"\n", "\r\n", "\r"} {
		got := map[string]int{}
		o := &Options{CodeBlock: func(b *CodeBlockView) {
			line := b.SourceLine()
			got[b.Info] = line
			// The code's first line is on the line after a fence, and on
			// the block's own for indented code.
			first := line
			if b.Info != "" {
				first++
			}
			if code, _, _ := strings.Cut(ui.Untrack(b.Code), "\n"); !strings.HasSuffix(doc[first-1], code) {
				t.Errorf("%q: the code of %q starts with %q, not line %d, %q", sep, b.Info, code, first, doc[first-1])
			}
			DefaultCodeBlock(b)
		}}
		src := strings.Join(doc, sep)
		ui.NewTester(func() { View(src, o) }, 500, 900).Frame()
		for info, line := range want {
			if got[info] != line {
				t.Errorf("%q: block %q starts on line %d, want %d", sep, info, got[info], line)
			}
		}
	}
}

// TestNestedViewTasksMapToTheSource builds a code block as a view of the
// Markdown in it, whose OnTask adds the block's SourceLine to its lines.
func TestNestedViewTasksMapToTheSource(t *testing.T) {
	src := strings.Join([]string{"# Plan", "", "```tasks", "- [ ] write", "- [x] test", "```", "", "- [ ] ship"}, "\n")
	var got []string
	o := &Options{
		OnTask: func(line int, checked bool) { got = append(got, fmt.Sprint(line, checked)) },
		Code: map[string]func(*CodeBlockView){"tasks": func(b *CodeBlockView) {
			start := b.SourceLine()
			View(b.Code, &Options{OnTask: func(line int, checked bool) { got = append(got, fmt.Sprint(start+line, checked)) }})
		}},
	}
	tt := ui.NewTester(func() { View(src, o) }, 400, 400)
	tt.Frame()
	for _, name := range []string{"write", "test", "ship"} {
		if err := tt.Click(name); err != nil {
			t.Fatal(err)
		}
	}
	if want := []string{"4 true", "5 false", "8 true"}; !slices.Equal(got, want) {
		t.Errorf("OnTask got %q, want %q", got, want)
	}
}

// TestRevealReduceMotion checks that with the desktop's Reduce Motion,
// text streaming in shows without fading, revealed once its last word
// shows, and the view asks for no frames after.
func TestRevealReduceMotion(t *testing.T) {
	text := ui.NewSignal("")
	var md *ViewElement
	tt := ui.NewTester(func() { md = Stream(text, false, &Options{}) }, 600, 400)
	tt.SetReduceMotion(true)
	text.Set(strings.Repeat("word ", 60))
	for range 200 {
		tt.Advance(16 * time.Millisecond)
		// No text half faded: its ink is as dark as text gets.
		if l := lightestText(tt.Image()); len(tt.Texts()) > 0 && l > 60 {
			t.Fatalf("text faded in with Reduce Motion: darkest pixel %d", l)
		}
		all := strings.Join(tt.Texts(), "") == strings.TrimSpace(text.Peek())
		if md.Revealed().Peek() != all {
			t.Fatalf("Revealed is %v with all shown %v", md.Revealed().Peek(), all)
		}
		if all {
			break
		}
	}
	if !md.Revealed().Peek() {
		t.Fatal("never revealed")
	}
	before := tt.Stats()
	tt.Advance(time.Minute)
	if d := tt.Stats().Bindings - before.Bindings; d != 0 {
		t.Errorf("revealed, the view ran %d bindings in a minute", d)
	}
}

// TestBlockHook makes quotes with Options.Block, asked again as a quote
// streaming in changes, and leaves other blocks to the view.
func TestBlockHook(t *testing.T) {
	text := ui.NewSignal("Intro.\n\n> first")
	var asked []string
	o := &Options{Reveal: &Reveal{Unit: AtOnce, Fade: -1}, Block: func(d *parser.Document, i int) bool {
		b := d.Block(i)
		if b.Kind != parser.Quote {
			return false
		}
		q := strings.TrimSpace(d.Source()[b.Start:b.End])
		asked = append(asked, q)
		ui.Text("Quoted: " + strings.TrimPrefix(q, "> "))
		return true
	}}
	tt := ui.NewTester(func() { Stream(text, false, o) }, 400, 300)
	tt.Advance(time.Second)
	if !tt.HasText("Intro.") || !tt.HasText("Quoted: first") {
		t.Fatalf("shows %q", tt.Texts())
	}
	text.Set(text.Peek() + " and more")
	tt.Advance(time.Second)
	if !tt.HasText("Quoted: first and more") || tt.HasExactText("Quoted: first") {
		t.Fatalf("after a change shows %q", tt.Texts())
	}
	if !slices.Equal(asked, []string{"> first", "> first and more"}) {
		t.Errorf("Block asked for %q", asked)
	}
	text.Set(text.Peek() + "\n\nOutro.")
	tt.Advance(time.Second)
	if len(asked) != 2 {
		t.Errorf("Block asked again for an unchanged quote: %q", asked)
	}
}
