package markdown

import (
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/transfer"
	"github.com/egoist/mygo/ui"
	"github.com/egoist/mygo/ui/markdown/parser"
)

func TestInlineHTMLAnchorRender(t *testing.T) {
	const src = "# 1. 背景与目标<a id=\"goals\"></a>\n\n" +
		"## 2. Scope <a name='scope'></a>\n\n" +
		"Paragraph with <a id=\"inline\"></a>anchor, <a name=bare/>self-closing, " +
		"<a ID=\"upper\" NAME=\"alt\">wrapped</a>, " +
		"<a hidden id=\"bool-attr\"></a>bool, " +
		"<a title=\"a>b\" id=\"gt-attr\"></a>gt, and " +
		"<a id=\"a&amp;b\"></a>entity.\n\n" +
		"Keep link: <a href=\"https://example.com\">docs</a> and " +
		"<a id=\"with-href\" href=\"https://example.com\">both</a> and " +
		"<a>plain</a> and <a data-id=\"not-anchor\">data</a> and stray </a>.\n\n" +
		"| Col |\n| --- |\n| Cell <a id=\"cell\"></a>text |\n"

	tt := ui.NewTester(func() { View(src, &Options{}) }, 1200, 800)
	tt.Frame()
	got := tt.Texts()

	for _, want := range []string{
		"1. 背景与目标",
		"2. Scope ",
		"Paragraph with anchor, self-closing, wrapped, bool, gt, and entity.",
		"Keep link: <a href=\"https://example.com\">docs</a> and <a id=\"with-href\" href=\"https://example.com\">both</a> and <a>plain</a> and <a data-id=\"not-anchor\">data</a> and stray </a>.",
		"Cell text",
	} {
		if !slices.Contains(got, want) {
			t.Errorf("no %q in %q", want, got)
		}
	}
	for _, s := range got {
		for _, forbidden := range []string{`id="goals"`, `name='scope'`, `id="inline"`, `name=bare`, `ID="upper"`, `id="bool-attr"`, `id="gt-attr"`, `id="a&amp;b"`, `id="cell"`} {
			if strings.Contains(s, forbidden) {
				t.Errorf("rendered text %q still contains raw anchor tag %q", s, forbidden)
			}
		}
	}
}

func TestHTMLAnchorBlockHiddenByDefault(t *testing.T) {
	const src = "<a id=\"top\"></a>\n\n" +
		"## Top\n\n" +
		"<a name=\"mid\"/>\n\n" +
		"<a id=\"split\">\n</a>\n\n" +
		"<a id=\"multi-1\"></a>\n<a name=\"multi-2\"></a>\n\n" +
		"After.\n\n" +
		"<a id=\"inline-body\">inline kept</a>\n\n" +
		"<a id=\"visible-block\">\nkept block\n</a>\n"

	tt := ui.NewTester(func() { View(src, &Options{}) }, 800, 600)
	tt.Frame()
	got := tt.Texts()

	for _, want := range []string{"Top", "After.", "inline kept", "<a id=\"visible-block\">\nkept block\n</a>"} {
		if !slices.Contains(got, want) {
			t.Errorf("no %q in %q", want, got)
		}
	}
	for _, s := range got {
		for _, hidden := range []string{`id="top"`, `name="mid"`, `id="split"`, `id="multi-1"`, `name="multi-2"`, `id="inline-body"`} {
			if strings.Contains(s, hidden) {
				t.Errorf("anchor tag %q should be hidden, got %q", hidden, got)
			}
		}
	}

	// Custom Options.HTML still receives true HTMLBlock anchors (CommonMark type 7).
	var custom []string
	tt2 := ui.NewTester(func() {
		View(src, &Options{
			HTML: func(raw string) {
				custom = append(custom, raw)
				ui.Text("custom:" + raw)
			},
		})
	}, 800, 600)
	tt2.Frame()
	for _, want := range []string{`<a name="mid"/>`, "<a id=\"split\">\n</a>"} {
		if !slices.Contains(custom, want) {
			t.Errorf("Options.HTML did not receive %q; got %q", want, custom)
		}
	}
}

func TestHTMLAnchorBlockHiddenWithBlockHook(t *testing.T) {
	const src = "<a id=\"top\"></a>\n\n<a name=\"block\"/>\n\n## Top\n"
	tt := ui.NewTester(func() {
		View(src, &Options{
			Block: func(d *parser.Document, i int) bool { return false },
		})
	}, 800, 400)
	tt.Frame()
	for _, s := range tt.Texts() {
		if strings.Contains(s, `id="top"`) || strings.Contains(s, `name="block"`) {
			t.Fatalf("empty anchor block shown when Options.Block is set: %q", tt.Texts())
		}
	}
}

func TestHeadingsStripConsumedHTMLTags(t *testing.T) {
	const src = "# 1. 背景与目标<a id=\"goals\"></a>\n\n" +
		"## 2. Scope <a name=\"scope\"></a>\n\n" +
		"## Use <code>go test</code> and <b>bold</b>\n\n" +
		"## Slice<T>\n"

	var md *ViewElement
	tt := ui.NewTester(func() { md = View(src, &Options{}) }, 800, 600)
	tt.Frame()

	got := md.Headings()
	want := []Heading{
		{Level: 1, Text: "1. 背景与目标", Anchor: "1-背景与目标"},
		{Level: 2, Text: "2. Scope", Anchor: "2-scope"},
		{Level: 2, Text: "Use go test and bold", Anchor: "use-go-test-and-bold"},
		{Level: 2, Text: "Slice<T>", Anchor: "slicet"},
	}
	if !slices.Equal(got, want) {
		t.Fatalf("headings = %+v, want %+v", got, want)
	}
}

func TestHTMLAnchorNavigation(t *testing.T) {
	filler := strings.Repeat("Filler paragraph.\n\n", 20)
	src := "# Intro\n\n" +
		"[To goals](#goals) [To scope](#SCOPE) [To para](#mid-para) [To block](#above-section) [To table](#cell-id)\n\n" +
		"<!-- <a id=\"commented\"></a> -->\n\n" +
		filler +
		"## 1. 背景与目标<a id=\"goals\" name=\"目标\"></a>\n\n" +
		filler +
		"## 2. Scope<a name=\"scope\"></a>\n\n" +
		filler +
		"Middle <a id=\"mid-para\"></a>paragraph target.\n\n" +
		filler +
		"<a id=\"above-section\"></a>\n\n" +
		"## Above Section Target\n\n" +
		filler +
		"<a name=\"self-close\"/>\n\n" +
		"## Self Close Target\n\n" +
		filler +
		"> <a id=\"in-quote\"></a>\n>\n> Quoted target.\n\n" +
		filler +
		"| Name | Note |\n| --- | --- |\n| Row1 | <a id=\"cell-id\"></a>Table target |\n\n" +
		filler +
		"Last visible paragraph.\n\n" +
		"<a id=\"at-end\"></a>\n"

	tt, v, shows, top := anchorView(t, src, &Options{})

	for _, tc := range []struct {
		anchor string
		shows  string
	}{
		{"goals", "1. 背景与目标"},
		{"#GOALS", "1. 背景与目标"},
		{"目标", "1. 背景与目标"},
		{"1-背景与目标", "1. 背景与目标"},
		{"scope", "2. Scope"},
		{"mid-para", "Middle paragraph target."},
		{"above-section", "Above Section Target"},
		{"self-close", "Self Close Target"},
		{"in-quote", "Quoted target."},
		{"cell-id", "Table target"},
		{"at-end", "Last visible paragraph."},
	} {
		top()
		if !(*v).ScrollToAnchor(tc.anchor) {
			t.Errorf("ScrollToAnchor(%q) = false, want true", tc.anchor)
			continue
		}
		tt.Advance(time.Second)
		if !shows(tc.shows) {
			t.Errorf("ScrollToAnchor(%q) did not reveal %q", tc.anchor, tc.shows)
		}
	}

	// Clicking an in-document #goals link scrolls to the HTML anchor.
	top()
	clickText(t, tt, "To goals To scope To para To block To table", "To goals")
	tt.Advance(time.Second)
	if !shows("1. 背景与目标") {
		t.Error("clicking [To goals](#goals) did not scroll to heading")
	}

	// HTML comments and unknown anchors must not match.
	for _, unknown := range []string{"commented", "not-there"} {
		if (*v).ScrollToAnchor(unknown) {
			t.Errorf("ScrollToAnchor(%q) = true, want false", unknown)
		}
	}
}

func TestHTMLAnchorBlockPrecedence(t *testing.T) {
	filler := strings.Repeat("Filler paragraph.\n\n", 20)
	src := "# Intro\n\n" +
		"Override target.\n\n" +
		filler +
		"## Heading<a id=\"custom\"></a>\n"

	var v *ViewElement
	scroll := ui.NewScrollState()
	tt := ui.NewTester(func() {
		ui.ScrollView().TrackScroll(scroll).Style(style.Width(style.Fill), style.Height(style.Fill)).Children(func() {
			v = View(src, &Options{
				AnchorBlock: func(d *parser.Document, name string) int {
					if name == "custom" {
						for i := 1; i < d.Len(); i++ {
							if d.Block(i).Kind == parser.Paragraph && strings.Contains(d.Lines(i), "Override target.") {
								return i
							}
						}
					}
					return -1
				},
			})
		})
	}, 400, 160)
	tt.Advance(time.Second)
	scroll.ScrollTo(0, 10000)
	tt.Advance(time.Second)
	if !v.ScrollToAnchor("custom") {
		t.Fatal("ScrollToAnchor(custom) returned false")
	}
	tt.Advance(time.Second)
	r, ok := tt.Find("Override target.")
	if !ok || r.Y < -0.01 || r.Y+r.H > 160.01 {
		t.Fatalf("AnchorBlock did not take precedence over HTML anchor: rect=%+v ok=%v", r, ok)
	}
}

func TestHTMLAnchorStreaming(t *testing.T) {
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
		t.Fatal("ScrollToAnchor found anchor before it streamed in")
	}
	// First only the standalone anchor arrives; wait for the block after it.
	text.Set(text.Peek() + "<a id=\"later\"></a>\n\n")
	tt.Advance(time.Second)
	// Now the following heading arrives and should be scrolled into view.
	text.Set(text.Peek() + "## Arrived Heading\n\nBody.\n")
	tt.Advance(time.Second)
	r, ok := tt.Find("Arrived Heading")
	if !ok || r.Y < -0.01 || r.Y+r.H > 160.01 {
		t.Fatalf("streaming HTML anchor did not scroll to following heading: rect=%+v ok=%v", r, ok)
	}
}

func TestHTMLAnchorCopy(t *testing.T) {
	const src = "## 1. 背景与目标<a id=\"goals\"></a>\n\nBody <a id=\"mid\"></a>text.\n"
	tt := ui.NewTester(func() { View(src, &Options{}) }, 800, 400)
	tt.Frame()
	r, ok := tt.Find("1. 背景与目标")
	if !ok {
		t.Fatalf("heading not found in %q", tt.Texts())
	}
	tt.ClickAt(ui.Point{X: r.X + 2, Y: r.Y + r.H/2})
	tt.Command("selectAll")
	tt.Command("copy")
	wantText := "1. 背景与目标\n\nBody text."
	if got := tt.Clipboard(); got != wantText {
		t.Errorf("copied text = %q, want %q", got, wantText)
	}
	d := tt.ClipboardData()
	if htmlBytes, err := d.Read(transfer.HTML); err != nil || !strings.Contains(string(htmlBytes), "1. 背景与目标") {
		t.Errorf("copied HTML = %q (%v)", htmlBytes, err)
	}
}
