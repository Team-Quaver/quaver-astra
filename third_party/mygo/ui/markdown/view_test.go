package markdown

import (
	"fmt"
	"image"
	"math"
	"os"
	"slices"
	"strings"
	"testing"
	"time"
	"unicode/utf8"

	"github.com/egoist/mygo/internal/platform"
	"github.com/egoist/mygo/internal/uihook"
	"github.com/egoist/mygo/internal/wait"
	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"github.com/egoist/mygo/ui/markdown/parser"
)

const sample = "# Title\n\nSome **bold** and a [link](https://go.dev), `code`.\n\n" +
	"- one\n- two\n\n| a | b |\n|---|---|\n| 1 | 2 |\n\n```go\nfunc main() {}\n```\n\nLast [bad](javascript:alert(1)) one.\n"

func TestViewShows(t *testing.T) {
	tt := ui.NewTester(func() { View(sample, nil) }, 600, 800)
	for _, s := range []string{"Title", "Some bold and a link, code.", "one", "two", "a", "b", "1", "2", "func main() {}", "Copy", "go"} {
		if !tt.HasText(s) {
			t.Errorf("no %q in %q", s, tt.Texts())
		}
	}
}

// clickText clicks the text s inside the text named whole, as a link in a
// paragraph, measuring where it starts with the theme's font.
func clickText(t *testing.T, tt *ui.Tester, whole, s string) {
	t.Helper()
	r, ok := tt.Find(whole)
	if !ok {
		t.Fatalf("no %q in %q", whole, tt.Texts())
	}
	i := strings.Index(whole, s)
	var x float32
	ui.NewTester(func() {
		c := ui.Current()
		x = c.ShapeText(whole[:i], style.Attr{}, 0).Width + c.ShapeText(s, style.Attr{}, 0).Width/2
	}, 10, 10)
	tt.ClickAt(ui.Point{X: r.X + x, Y: r.Y + r.H/2})
	tt.Frame()
}

func TestViewLinks(t *testing.T) {
	const src = "a [link](https://go.dev) b\n\nc [bad](javascript:x) d\n"
	tt := ui.NewTester(func() { View(src, nil) }, 600, 300)
	clickText(t, tt, "a link b", "link")
	clickText(t, tt, "c bad d", "bad")
	if got := tt.OpenedURLs(); !slices.Equal(got, []string{"https://go.dev"}) {
		t.Errorf("opened %q", got)
	}
	var clicked []string
	o := &Options{OnLink: func(url string) bool {
		clicked = append(clicked, url)
		return url == "https://example.com"
	}}
	tt = ui.NewTester(func() { View(src+"\n[custom](https://example.com)", o) }, 600, 300)
	clickText(t, tt, "a link b", "link")
	clickText(t, tt, "c bad d", "bad")
	clickText(t, tt, "custom", "custom")
	if !slices.Equal(clicked, []string{"https://go.dev", "javascript:x", "https://example.com"}) ||
		!slices.Equal(tt.OpenedURLs(), []string{"https://go.dev"}) {
		t.Errorf("OnLink got %q, opened %q", clicked, tt.OpenedURLs())
	}
}

// TestViewFootnoteDefinedTwice shows a footnote defined twice once, as
// its first definition has it, which is the one its reference reaches.
func TestViewFootnoteDefinedTwice(t *testing.T) {
	const src = "A claim.[^1]\n\n[^1]: First.\n\n[^1]: Second.\n"
	tt := ui.NewTester(func() { View(src, nil) }, 600, 400)
	if got, want := tt.Texts(), []string{"A claim.[1]", "1.", "First."}; !slices.Equal(got, want) {
		t.Errorf("texts %q, want %q", got, want)
	}
}

// accessNamed returns the node of the tree of role named name.
func accessNamed(tt *ui.Tester, role platform.AccessRole, name string) (platform.AccessNode, bool) {
	for _, n := range uihook.AccessTree(tt).Nodes {
		if n.Role == role && n.Label == name {
			return n, true
		}
	}
	return platform.AccessNode{}, false
}

// TestViewTable names a table's header cells, and lays its columns out
// as wide as their widest cells.
func TestViewTable(t *testing.T) {
	src := "| [Name](https://go.dev) | Size |\n|---|---:|\n| a.txt | 1 KB |\n| a much longer name.txt | 12 KB |\n"
	tt := ui.NewTester(func() { View(src, nil) }, 600, 400)
	for _, name := range []string{"Name", "Size"} {
		if _, ok := accessNamed(tt, ui.RoleColumnHeader, name); !ok {
			t.Errorf("no column header named %q", name)
		}
	}
	// The cells, named by their text.
	a, _ := tt.Find("a.txt")
	long, _ := tt.Find("a much longer name.txt")
	small, _ := tt.Find("1 KB")
	big, _ := tt.Find("12 KB")
	if a.X != long.X || a.W != long.W || small.W != big.W || small.X != long.X+long.W {
		t.Errorf("the cells are at %v %v %v %v, not in columns", a, long, small, big)
	}
	if long.W < 100 {
		t.Errorf("the first column is %v wide, narrower than its longest cell", long.W)
	}
}

func TestViewCopyButton(t *testing.T) {
	tt := ui.NewTester(func() { View(sample, nil) }, 600, 800)
	if err := tt.Click("Copy code"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if got := tt.Clipboard(); got != "func main() {}\n" {
		t.Errorf("copied %q", got)
	}
	if !tt.HasText("Copied") {
		t.Errorf("no Copied in %q", tt.Texts())
	}
	tt.Advance(2 * time.Second)
	if tt.HasText("Copied") || !tt.HasText("Copy") {
		t.Errorf("two seconds later: %q", tt.Texts())
	}
}

// testdata returns a document of the parser's tests.
func testdata(t testing.TB, name string) string {
	b, err := os.ReadFile("parser/testdata/" + name)
	if err != nil {
		t.Fatal(err)
	}
	return string(b)
}

// TestStreamMatchesView streams a document a few characters at a time
// into Stream and checks it shows as View shows it whole.
func TestStreamMatchesView(t *testing.T) {
	src := testdata(t, "extras.md")
	o := &Options{Reveal: &Reveal{Unit: AtOnce}}
	text, done := ui.NewSignal(""), ui.NewSignal(false)
	tt := ui.NewTester(func() { Stream(text, done, o) }, 700, 3000)
	for i := 0; i < len(src); {
		_, n := utf8.DecodeRuneInString(src[i:])
		i += n
		text.Set(src[:i])
		if i%7 == 0 {
			tt.Frame()
		}
	}
	done.Set(true)
	tt.Frame()
	whole := ui.NewTester(func() { View(src, o) }, 700, 3000)
	if got, want := tt.Texts(), whole.Texts(); !slices.Equal(got, want) {
		t.Errorf("streamed shows\n%q\nwhole shows\n%q", got, want)
	}
}

// TestStreamChangesTheLastBlock streams a reply after fifty paragraphs: a
// token runs the view's binding and the last paragraph's, shapes that
// paragraph alone, and makes no element; the blocks before it are copied
// from the last frame.
func TestStreamChangesTheLastBlock(t *testing.T) {
	var b strings.Builder
	for i := range 50 {
		fmt.Fprintf(&b, "Paragraph %d of the reply, with **bold** and `code`.\n\n", i)
	}
	b.WriteString("The last one")
	text := ui.NewSignal(b.String())
	o := &Options{Reveal: &Reveal{Unit: AtOnce}}
	tt := ui.NewTester(func() {
		ui.Column().Style(style.Width(style.Fill), style.Height(style.Fill), style.Overflow(style.Scroll)).Children(func() {
			Stream(text, false, o)
		})
	}, 600, 4000)
	tt.Frame()
	over := 0
	for i, tok := range []string{" is", " being", " **written", "**", " now", "."} {
		before := tt.Stats()
		text.Update(func(s string) string { return s + tok })
		tt.Frame()
		d := tt.Stats()
		if n := d.Bindings - before.Bindings; n > 2 {
			t.Errorf("token %d ran %d bindings", i, n)
		}
		if n := d.Shaped - before.Shaped; n > 1 {
			t.Errorf("token %d shaped %d texts", i, n)
		}
		if n := d.Made - before.Made; n != 0 {
			t.Errorf("token %d made %d nodes", i, n)
		}
		// A frame in which the glyph atlas the windows share makes room
		// paints everything anew, as new glyphs come: allow one.
		if p, r := d.Painted-before.Painted, d.Reused-before.Reused; p > 10 || p > 0 && r < 49 {
			if over++; over > 1 {
				t.Errorf("token %d painted %d nodes anew and reused %d subtrees", i, p, r)
			}
		}
	}
	if !tt.HasText("The last one is being written now.") {
		t.Errorf("the last paragraph shows %q", tt.Texts()[len(tt.Texts())-1])
	}
}

// TestStreamNewBlockMakesItsOwn streams a new paragraph after others: the
// block makes its own elements, and those before it are kept.
func TestStreamNewBlockMakesItsOwn(t *testing.T) {
	text := ui.NewSignal("First.\n\nSecond.")
	o := &Options{Reveal: &Reveal{Unit: AtOnce}}
	tt := ui.NewTester(func() { Stream(text, false, o) }, 600, 400)
	first, _ := tt.Find("First.")
	before := tt.Stats()
	text.Set("First.\n\nSecond.\n\nThird")
	tt.Frame()
	d := tt.Stats()
	if n := d.Shaped - before.Shaped; n != 1 {
		t.Errorf("a new paragraph shaped %d texts", n)
	}
	// Its row's group, its box, its RichText, the group of its pieces
	// and the run of its words.
	if n := d.Made - before.Made; n > 5 {
		t.Errorf("a new paragraph made %d nodes", n)
	}
	if again, _ := tt.Find("First."); again != first || !tt.HasText("Third") {
		t.Errorf("the first paragraph moved from %v to %v, texts %q", first, again, tt.Texts())
	}
}

// TestSelectionSurvivesStreaming selects text of a reply as more of it
// streams in: the paragraphs are kept, and the selection across them.
func TestSelectionSurvivesStreaming(t *testing.T) {
	text := ui.NewSignal("First paragraph here.\n\nSecond one is being")
	o := &Options{Reveal: &Reveal{Unit: AtOnce}}
	tt := ui.NewTester(func() { Stream(text, false, o) }, 600, 400)
	r, _ := tt.Find("First paragraph here.")
	tt.ClickAt(ui.Point{X: r.X + 2, Y: r.Y + r.H/2})
	tt.Key(ui.Cmd, ui.KeyA)
	text.Update(func(s string) string { return s + " written, word by word." })
	tt.Frame()
	tt.Key(ui.Cmd, ui.KeyC)
	if got := tt.Clipboard(); !strings.HasPrefix(got, "First paragraph here.\n\nSecond one is being") {
		t.Errorf("copied %q after streaming", got)
	}
}

// TestRevealPaces checks that text streamed in a burst comes in over
// frames, and all of it once the stream is done.
func TestRevealPaces(t *testing.T) {
	text, done := ui.NewSignal(""), ui.NewSignal(false)
	tt := ui.NewTester(func() { Stream(text, done, &Options{}) }, 600, 400)
	text.Set(strings.Repeat("word ", 200))
	tt.Frame()
	first := strings.Join(tt.Texts(), "")
	if len(first) >= len(text.Peek())-1 {
		t.Fatalf("a burst showed at once: %d of %d bytes", len(first), len(text.Peek()))
	}
	tt.Advance(60 * time.Millisecond)
	if second := strings.Join(tt.Texts(), ""); len(second) <= len(first) {
		t.Fatalf("no more text after a while: %d then %d bytes", len(first), len(second))
	}
	done.Set(true)
	// Within two seconds of the clock.
	for range 100 {
		tt.Advance(20 * time.Millisecond)
		if strings.Join(tt.Texts(), "") == strings.TrimSpace(text.Peek()) {
			return
		}
	}
	t.Errorf("not all text showed: %d of %d bytes", len(strings.Join(tt.Texts(), "")), len(text.Peek()))
}

// TestRevealFades checks that text revealed fades in, and is opaque once
// done fading.
func TestRevealFades(t *testing.T) {
	text := ui.NewSignal("")
	tt := ui.NewTester(func() { Stream(text, false, &Options{}) }, 600, 400)
	text.Set("Some words come in.")
	faded := false
	for range 10 {
		tt.Advance(16 * time.Millisecond)
		faded = faded || lightestText(tt.Image()) > 60
	}
	if !faded {
		t.Error("text did not fade in")
	}
	tt.Advance(time.Second)
	if l := lightestText(tt.Image()); l > 60 {
		t.Errorf("faded in, the text's darkest pixel is %d", l)
	}
}

// lightestText returns the value of the darkest pixel of an image: text
// fading in is lighter.
func lightestText(img *image.RGBA) int {
	darkest := 255
	for i := 0; i < len(img.Pix); i += 4 {
		darkest = min(darkest, int(img.Pix[i]))
	}
	return darkest
}

func TestThemeOverrides(t *testing.T) {
	th := &Theme{Link: style.RGB(255, 0, 0), FontSize: 20}
	def := DefaultTheme(ui.LightTheme())
	got := resolve(th, def)
	if got.Link != th.Link || got.FontSize != 20 || got.Text != def.Text || got.Headings[0].Size != def.Headings[0].Size {
		t.Errorf("resolved %+v", got)
	}
}

// linkedSpan is a span of a paragraph, with the destination of the link
// it is in, "" for none.
type linkedSpan struct {
	ui.Span
	Link string
}

// spansOf returns the spans of the paragraphs of a view of src.
func spansOf(t *testing.T, src string, o *Options) []linkedSpan {
	t.Helper()
	var spans []linkedSpan
	st := &viewState{o: o}
	if o == nil {
		st.o = &defaultOptions
	}
	st.th = resolve(st.o.Theme, DefaultTheme(ui.LightTheme()))
	st.doc = parser.New(parser.Default)
	st.doc.Set(src)
	for i := 1; i < st.doc.Len(); i++ {
		if k := st.doc.Block(i).Kind; k == parser.Paragraph || k == parser.Heading {
			r := newRow(st.keyOf(i))
			base := spanStyle{}
			if k == parser.Heading {
				base.size = st.th.em(st.th.Headings[st.doc.Block(i).Level-1].Size)
			}
			st.syncPara(r, i, base)
			from := 0
			for _, pc := range r.para.pieces {
				dest := ""
				if pc.link != 0 {
					dest = r.para.links[pc.link-1].dest
				}
				for _, sp := range r.para.spans[from:pc.end] {
					spans = append(spans, linkedSpan{sp, dest})
				}
				from = pc.end
			}
		}
	}
	return spans
}

// TestThemeLinkSpans checks that Theme.LinkWeight lifts link text, code
// in a link too, which keeps the code face and wash, and leaves text
// outside links alone.
func TestThemeLinkSpans(t *testing.T) {
	o := &Options{Theme: &Theme{LinkWeight: 500}}
	th := resolve(o.Theme, DefaultTheme(ui.LightTheme()))
	var link, linkCode, code *linkedSpan
	spans := spansOf(t, "Read [the `x.go` docs](https://example.com) and `y.go`.", o)
	for k := range spans {
		switch s := &spans[k]; s.Text {
		case "the ":
			link = s
		case "x.go":
			linkCode = s
		case "y.go":
			code = s
		}
	}
	if link == nil || linkCode == nil || code == nil {
		t.Fatalf("link or code span missing in %+v", spans)
	}
	if style.Resolve(link.Style).FontWeight() != th.LinkWeight || link.Link != "https://example.com" || style.Resolve(link.Style).TextColor() != th.Link {
		t.Errorf("link text shows %+v", *link)
	}
	if style.Resolve(linkCode.Style).Font() != th.CodeFont || style.Resolve(linkCode.Style).Background() != th.CodeBackground || style.Resolve(linkCode.Style).FontWeight() != th.LinkWeight {
		t.Errorf("code in a link shows %+v, want the code face and wash at %d", linkCode.Style, th.LinkWeight)
	}
	if style.Resolve(code.Style).Font() != th.CodeFont || style.Resolve(code.Style).Background() != th.CodeBackground || style.Resolve(code.Style).FontWeight() == th.LinkWeight || code.Link != "" {
		t.Errorf("code outside a link shows %+v, want the code face and wash at its own weight", code.Style)
	}
}

// TestInlineCodeFollowsSurroundingSize sizes code spans by the text
// around them: a heading's code is larger.
func TestInlineCodeFollowsSurroundingSize(t *testing.T) {
	o := &Options{Theme: &Theme{FontSize: 14, CodeSize: 12.0 / 14, InlineCodeSize: 1}}
	th := resolve(o.Theme, DefaultTheme(ui.LightTheme()))
	found := 0
	for _, sp := range spansOf(t, "已改成：**`安全设备统计.xlsx`** → `01-危险源`\n\n# 标题 `heading`\n", o) {
		want := float32(14)
		switch sp.Text {
		case "安全设备统计.xlsx", "01-危险源":
		case "heading":
			want = th.em(th.Headings[0].Size)
		default:
			continue
		}
		found++
		if style.Resolve(sp.Style).FontSize() != want || style.Resolve(sp.Style).Font() != th.CodeFont || style.Resolve(sp.Style).Background() != th.CodeBackground {
			t.Errorf("%q: %+v, want size %v", sp.Text, sp.Style, want)
		}
		if sp.Text == "安全设备统计.xlsx" && style.Resolve(sp.Style).FontWeight() != th.StrongWeight {
			t.Error("bold code lost weight")
		}
	}
	if found != 3 {
		t.Fatalf("found %d inline code spans", found)
	}
}

// TestThemeLink checks that links draw in Theme.Link, not the window
// theme's accent.
func TestThemeLink(t *testing.T) {
	o := &Options{Theme: &Theme{Link: style.RGB(255, 0, 0)}}
	tt := ui.NewTester(func() { View("plain [a link](https://example.com)", o) }, 300, 80)
	img := tt.Image()
	acc := ui.LightTheme().Accent
	reds, accent := 0, 0
	for i := 0; i < len(img.Pix); i += 4 {
		r, g, b := img.Pix[i], img.Pix[i+1], img.Pix[i+2]
		if r > 200 && g < 60 && b < 60 {
			reds++
		}
		if r == acc.R && g == acc.G && b == acc.B {
			accent++
		}
	}
	if reds == 0 || accent > 0 {
		t.Errorf("%d pixels in Theme.Link, %d in the window theme's accent", reds, accent)
	}
}

// TestDarkTheme shows code and alerts in their dark colors once the
// window is dark, without making the view again.
func TestDarkTheme(t *testing.T) {
	dark := ui.NewSignal(false)
	tt := ui.NewTester(func() {
		c := ui.Current()
		ui.Effect(func() {
			if dark.Get() {
				c.SetTheme(ui.DarkTheme())
			} else {
				c.SetTheme(ui.LightTheme())
			}
		})
		View("```go\nfunc f() {}\n```\n", nil)
	}, 400, 200)
	count := func(r, g, b uint8) int {
		img := tt.Image()
		n := 0
		for i := 0; i < len(img.Pix); i += 4 {
			if absDiff(img.Pix[i], r)+absDiff(img.Pix[i+1], g)+absDiff(img.Pix[i+2], b) < 40 {
				n++
			}
		}
		return n
	}
	// GitHub's keyword red, light then dark.
	if count(0xcf, 0x22, 0x2e) == 0 {
		t.Error("the keyword is not in the light red")
	}
	before := tt.Stats()
	dark.Set(true)
	tt.Frame()
	if count(0xff, 0x7b, 0x72) == 0 {
		t.Error("the keyword is not in the dark red")
	}
	if d := tt.Stats(); d.Made != before.Made || d.Shaped != before.Shaped {
		t.Errorf("the theme made %d nodes and shaped %d texts", d.Made-before.Made, d.Shaped-before.Shaped)
	}
}

func absDiff(a, b uint8) int {
	if a > b {
		return int(a - b)
	}
	return int(b - a)
}

func TestSlug(t *testing.T) {
	for in, want := range map[string]string{"Hello, World!": "hello-world", "API v2 — notes": "api-v2--notes", "foo_bar-baz": "foo_bar-baz"} {
		if got := Slug(in); got != want {
			t.Errorf("Slug(%q) = %q, want %q", in, got, want)
		}
	}
}

// TestFadeOrder checks that text revealed later is more transparent.
func TestFadeOrder(t *testing.T) {
	now := time.Now()
	rs := revealState{marks: []revealMark{{0, now.Add(-250 * time.Millisecond)}, {5, now.Add(-150 * time.Millisecond)}, {8, now.Add(-20 * time.Millisecond)}}}
	f := rs.fadeAt(now, false, nil)
	a, b, c := f(1), f(6), f(9)
	if !(a > b && b > c) {
		t.Errorf("opacities %v %v %v, want decreasing", a, b, c)
	}
	if f(100) != c {
		t.Errorf("text after the last mark: %v", f(100))
	}
}

func TestSentenceEnds(t *testing.T) {
	for _, c := range []struct {
		src  string
		want int
	}{
		{"Pi is 3.14 today. Next", len("Pi is 3.14 today. ")},
		{`He said "go." Then`, len(`He said "go." `)},
		{"Really? Yes", len("Really? ")},
		{"一句话。下一句", len("一句话。")},
		{"- an item\n- next", len("- an item\n")},
		{"Not done yet", -1},
		{"Ends here.", -1}, // the space after it has not come
	} {
		if got := unitEnd(c.src, 0, len(c.src), BySentence); got != c.want {
			t.Errorf("%q: sentence ends at %d, want %d", c.src, got, c.want)
		}
	}
}

func TestSnapByWordCJK(t *testing.T) {
	src := "Go语言 is 今日は。"
	for _, c := range []struct{ i, want int }{
		{0, 2},  // "Go", up to 语
		{1, 2},  // in "Go"
		{2, 5},  // 语
		{3, 5},  // inside 语
		{5, 9},  // 言 and the space after it
		{9, 12}, // "is "
		{12, 15},
		{15, 18},
		{18, 21},
		{21, 24}, // 。
	} {
		if got := snap(src, c.i, len(src), ByWord); got != c.want {
			t.Errorf("snap(%d) = %d, want %d", c.i, got, c.want)
		}
	}
}

// TestRevealCJKByWord streams Chinese in bursts, as a model's replies
// come over a network: ByWord shows it a character or two at a time, not
// each burst at once, as it shows English a word at a time.
func TestRevealCJKByWord(t *testing.T) {
	zh := []rune(strings.Repeat("今天天气很好，我们去公园散步，看到了很多鸟在树上唱歌。", 4))
	const burst = 30
	text := ui.NewSignal("")
	tt := ui.NewTester(func() { Stream(text, false, &Options{}) }, 600, 400)
	shown, steps, biggest := 0, 0, 0
	for fed, frame := 0, 0; shown < len(zh) && frame < 600; frame++ {
		if frame%12 == 0 && fed < len(zh) { // a burst every 12 frames
			fed = min(fed+burst, len(zh))
			text.Set(string(zh[:fed]))
		}
		tt.Frame() // 16 ms on the Tester's clock

		if n := utf8.RuneCountInString(strings.Join(tt.Texts(), "")); n != shown {
			steps, biggest, shown = steps+1, max(biggest, n-shown), n
		}
	}
	if shown != len(zh) {
		t.Fatalf("showed %d of %d runes", shown, len(zh))
	}
	if biggest > 4 || steps < len(zh)/4 {
		t.Errorf("%d visible changes, the largest %d runes: CJK came in bursts", steps, biggest)
	}
}

func TestRevealBySentence(t *testing.T) {
	text, done := ui.NewSignal(""), ui.NewSignal(false)
	o := &Options{Reveal: &Reveal{Unit: BySentence, CatchUp: time.Millisecond, Fade: -1}}
	tt := ui.NewTester(func() { Stream(text, done, o) }, 600, 400)
	text.Set("First sentence here. Second one is still")
	tt.Frame()
	tt.Advance(100 * time.Millisecond)
	if got := strings.Join(tt.Texts(), ""); got != "First sentence here." {
		t.Errorf("streaming shows %q", got)
	}
	done.Set(true)
	tt.Frame()
	tt.Advance(100 * time.Millisecond)
	if got := strings.Join(tt.Texts(), ""); got != text.Peek() {
		t.Errorf("done, shows %q", got)
	}
}

// TestRevealed streams a reply in bursts, as a model's come, and checks
// that its time shows only once all of the reply shows and has faded in,
// after the stream is done.
func TestRevealed(t *testing.T) {
	const fade = 300 * time.Millisecond
	src := strings.Repeat("Some words of a reply, and **more** of them. ", 12) + "\n\n- an item\n- another"
	text, done := ui.NewSignal(""), ui.NewSignal(false)
	var ctx *ui.Context
	tt := ui.NewTester(func() {
		c := ui.Current()
		ctx = c
		ui.Column().Children(func() {
			md := Stream(text, done, &Options{})
			ui.Show(func() bool { return done.Get() && md.Revealed().Get() }, func() { ui.Text("12:04") })
		})
	}, 600, 800)
	for i := 0; i < len(src); {
		i = min(i+40, len(src))
		text.Set(src[:i])
		tt.Frame()
		if tt.HasText("12:04") {
			t.Fatal("the time shows while the reply streams")
		}
		tt.Advance(16 * time.Millisecond)
	}
	done.Set(true)
	tt.Frame()
	if tt.HasText("12:04") {
		t.Fatal("revealed as the stream completes")
	}
	whole := ui.NewTester(func() { View(src, nil) }, 600, 800)
	want := strings.Join(whole.Texts(), "")
	shows := func() string { return strings.TrimSuffix(strings.Join(tt.Texts(), ""), "12:04") }
	var allAt, timeAt time.Time
	for range 300 {
		tt.Advance(10 * time.Millisecond)
		if shows() == want && allAt.IsZero() {
			allAt = ctx.Now()
		}
		if tt.HasText("12:04") {
			timeAt = ctx.Now()
			break
		}
	}
	if timeAt.IsZero() {
		t.Fatalf("the time never showed: %d of %d bytes show", len(shows()), len(want))
	}
	// The last unit faded in before the time showed.
	if d := timeAt.Sub(allAt); d < fade-30*time.Millisecond || d > fade+60*time.Millisecond {
		t.Errorf("the time showed %v after the whole reply did, want about the fade's %v", d, fade)
	}
	// Once revealed, the view asks for no more ticks: a minute passes
	// without a binding.
	before := tt.Stats()
	tt.Advance(time.Minute)
	if d := tt.Stats().Bindings - before.Bindings; d != 0 {
		t.Errorf("revealed, the view ran %d bindings in a minute", d)
	}
}

// TestRevealedAtOnce checks that a View is revealed as it shows.
func TestRevealedAtOnce(t *testing.T) {
	var md *ViewElement
	ui.NewTester(func() { md = View("Some *text*.", nil) }, 400, 100)
	if !md.Revealed().Peek() {
		t.Error("a View is not revealed")
	}
}

func checkBoxes(tt *ui.Tester) []platform.AccessNode {
	var boxes []platform.AccessNode
	for _, n := range uihook.AccessTree(tt).Nodes {
		if n.Role == ui.RoleCheckBox {
			boxes = append(boxes, n)
		}
	}
	return boxes
}

// TestTasks clicks the check boxes of a note's tasks: OnTask hears their
// lines and the state asked for, and the boxes show what the source says.
func TestTasks(t *testing.T) {
	src := ui.NewSignal("# Tasks\n\n- [ ] write\n- [x] test\n\n1. [ ] ship\n")
	var got []string
	o := &Options{OnTask: func(line int, checked bool) {
		got = append(got, fmt.Sprintf("%d %v", line, checked))
		lines := strings.Split(src.Peek(), "\n")
		if checked {
			lines[line-1] = strings.Replace(lines[line-1], "[ ]", "[x]", 1)
		} else {
			lines[line-1] = strings.Replace(lines[line-1], "[x]", "[ ]", 1)
		}
		src.Set(strings.Join(lines, "\n"))
	}}
	tt := ui.NewTester(func() { View(src, o) }, 400, 300)
	boxes := checkBoxes(tt)
	if len(boxes) != 3 {
		t.Fatalf("%d check boxes", len(boxes))
	}
	for _, name := range []string{"write", "test", "ship"} {
		if err := tt.Click(name); err != nil {
			t.Fatal(err)
		}
		tt.Frame()
	}
	if want := []string{"3 true", "4 false", "6 true"}; !slices.Equal(got, want) {
		t.Errorf("OnTask heard %q, want %q", got, want)
	}
	if !strings.Contains(src.Peek(), "- [x] write") || !strings.Contains(src.Peek(), "- [ ] test") {
		t.Errorf("the source is %q", src.Peek())
	}
	n := 0
	for _, b := range checkBoxes(tt) {
		if b.States&platform.AccessChecked != 0 {
			n++
		}
	}
	if n != 2 {
		t.Errorf("%d boxes show checked, want 2", n)
	}
}

func TestLineAt(t *testing.T) {
	for _, c := range []struct {
		src  string
		off  int
		want int
	}{
		{"a\nb\nc", 0, 1}, {"a\nb\nc", 2, 2}, {"a\r\nb", 3, 2}, {"a\rb", 2, 2}, {"a\r\nb", 1, 1},
	} {
		if got := lineAt(c.src, c.off); got != c.want {
			t.Errorf("lineAt(%q, %d) = %d, want %d", c.src, c.off, got, c.want)
		}
	}
}

func TestViewAlert(t *testing.T) {
	tt := ui.NewTester(func() { View("> [!TIP]\n> Use `go vet`.\n", nil) }, 400, 200)
	if !tt.HasText("Tip") || !tt.HasText("Use go vet.") {
		t.Errorf("texts %q", tt.Texts())
	}
}

func TestViewMentions(t *testing.T) {
	o := &Options{Resolve: func(in parser.Inline) (string, bool) {
		if in.Text == "@octocat" {
			return "https://github.com/octocat", true
		}
		return "", false
	}}
	spans := spansOf(t, "Thanks @octocat and @nobody for #12.", o)
	var mention, other *linkedSpan
	for k := range spans {
		switch spans[k].Text {
		case "@octocat":
			mention = &spans[k]
		case "@nobody":
			other = &spans[k]
		}
	}
	if mention == nil || mention.Link != "https://github.com/octocat" {
		t.Errorf("the mention is %+v", mention)
	}
	if other != nil && other.Link != "" {
		t.Errorf("an unknown mention links to %q", other.Link)
	}
}

func TestViewCodeLink(t *testing.T) {
	var opened []string
	o := &Options{
		CodeLink: func(code string) (string, bool) {
			if strings.HasSuffix(code, ".go") {
				return "file://" + code, true
			}
			return "", false
		},
		OnLink: func(url string) bool {
			opened = append(opened, url)
			return true
		},
	}
	tt := ui.NewTester(func() { View("See `main.go` and `x`.", o) }, 500, 100)
	clickText(t, tt, "See main.go and x.", "main.go")
	if !slices.Equal(opened, []string{"file://main.go"}) {
		t.Errorf("opened %q", opened)
	}
}

func TestLinkColor(t *testing.T) {
	gray := style.RGB(120, 120, 120)
	o := &Options{LinkColor: func(dest string) (Color, bool) { return gray, strings.Contains(dest, "cite") }}
	spans := spansOf(t, "A [claim](https://example.com/cite) and [a link](https://example.com).", o)
	for _, sp := range spans {
		switch sp.Text {
		case "claim":
			if style.Resolve(sp.Style).TextColor() != gray {
				t.Errorf("the citation is %v", style.Resolve(sp.Style).TextColor())
			}
		case "a link":
			if style.Resolve(sp.Style).TextColor() != style.Palette.Accent {
				t.Errorf("the link is %v", style.Resolve(sp.Style).TextColor())
			}
		}
	}
}

func TestCodeBlockHooks(t *testing.T) {
	var code []string
	src := ui.NewSignal("```mermaid\ngraph TD\n")
	o := &Options{Reveal: &Reveal{Unit: AtOnce}, Code: map[string]func(b *CodeBlockView){
		"mermaid": func(b *CodeBlockView) {
			ui.Text(func() string {
				if b.Open() {
					return "drawing…"
				}
				code = append(code, b.Code())
				return "diagram"
			})
		},
	}}
	tt := ui.NewTester(func() { Stream(src, false, o) }, 400, 200)
	tt.Frame()
	if !tt.HasText("drawing…") {
		t.Errorf("an open block shows %q", tt.Texts())
	}
	src.Set("```mermaid\ngraph TD\nA-->B\n```\n")
	tt.Advance(time.Second)
	if !tt.HasText("diagram") || !slices.Equal(code, []string{"graph TD\nA-->B\n"}) {
		t.Errorf("a closed block shows %q, code %q", tt.Texts(), code)
	}
}

// The hook of the guide (docs/ui/markdown.md) follows a block as it is
// written, closed and edited, and reads no signal outside a binding (#4401).
func TestCodeBlockHookInDynamic(t *testing.T) {
	src := ui.NewSignal("```mermaid\ngra")
	runs := 0
	o := &Options{Reveal: &Reveal{Unit: AtOnce}, Code: map[string]func(b *CodeBlockView){
		"mermaid": func(b *CodeBlockView) {
			ui.Dynamic(func() {
				runs++
				if b.Open() {
					DefaultCodeBlock(b)
					return
				}
				ui.Text("diagram of " + b.Code())
			})
		},
	}}
	tt := ui.NewTester(func() { Stream(src, false, o) }, 400, 200)
	tt.Frame()
	src.Set("```mermaid\ngraph TD\n")
	tt.Frame()
	if !tt.HasText("graph TD") || runs != 1 {
		t.Errorf("a block being written shows %q, made %d times, want once", tt.Texts(), runs)
	}
	for _, code := range []string{"graph TD\n", "graph LR\n"} {
		src.Set("```mermaid\n" + code + "```\n")
		tt.Frame()
		if !tt.HasText("diagram of " + code) {
			t.Errorf("closed with %q, it shows %q", code, tt.Texts())
		}
	}
	if u := tt.Untracked(); len(u) > 0 {
		t.Errorf("signals read outside any binding at %v", u)
	}
}

func TestImages(t *testing.T) {
	bmp := ui.NewBitmap(image.NewRGBA(image.Rect(0, 0, 20, 10)))
	release := make(chan struct{})
	o := &Options{LoadImage: func(url string) (ui.ImageSource, error) {
		<-release
		return bmp, nil
	}}
	tt := ui.NewTester(func() { View("![a cat](cat.png)\n", o) }, 400, 200)
	if !tt.HasText("a cat") {
		t.Errorf("before it loads: %q", tt.Texts())
	}
	close(release)
	wait.Until(t, "the image to load", func() bool {
		tt.Frame()
		_, ok := accessNamed(tt, ui.RoleImage, "a cat")
		return ok
	})
	// Loaded already, it shows as the view is made: writing no signal
	// there, and reading none untracked.
	tt2 := ui.NewTester(func() { View("![a cat](cat.png)\n", o) }, 400, 200)
	if _, ok := accessNamed(tt2, ui.RoleImage, "a cat"); !ok {
		t.Error("an image loaded already does not show at once")
	}
	if w, r := tt2.OwnedWrites(), tt2.Untracked(); len(w) > 0 || len(r) > 0 {
		t.Errorf("an image loaded already wrote %q and read %q untracked", w, r)
	}
}

// An image wider than the view shrinks to its width, keeping its aspect
// ratio; one narrower keeps its size.
func TestImagesKeepTheirAspectRatio(t *testing.T) {
	wide := ui.NewBitmap(image.NewRGBA(image.Rect(0, 0, 800, 400)))
	small := ui.NewBitmap(image.NewRGBA(image.Rect(0, 0, 40, 30)))
	o := &Options{LoadImage: func(url string) (ui.ImageSource, error) {
		if url == "wide.png" {
			return wide, nil
		}
		return small, nil
	}}
	tt := ui.NewTester(func() { View("![wide](wide.png)\n\n![small](small.png)\n", o) }, 300, 600)
	// Each shows its alt text until its picture loads, on another
	// goroutine: wait for both pictures, the small one at its size.
	wait.Until(t, "the images to load", func() bool {
		tt.Frame()
		w, wok := accessNamed(tt, ui.RoleImage, "wide")
		s, sok := accessNamed(tt, ui.RoleImage, "small")
		return wok && sok && w.Bounds.W > 100 && s.Bounds.W == 40
	})
	w, ok := accessNamed(tt, ui.RoleImage, "wide")
	if !ok || w.Bounds.W > 300 || w.Bounds.W < 200 || math.Abs(float64(w.Bounds.H-w.Bounds.W/2)) > 0.5 {
		t.Errorf("the wide image is %+v (%v), want as wide as the view and half as high", w.Bounds, ok)
	}
	s, ok := accessNamed(tt, ui.RoleImage, "small")
	if !ok || s.Bounds.W != 40 || s.Bounds.H != 30 {
		t.Errorf("the small image is %+v (%v), want 40×30", s.Bounds, ok)
	}
}

func TestStreamTableCellEdit(t *testing.T) {
	// The cell keys stay the same across a replacement of the same length.
	const head = "| Name | Status |\n| --- | --- |\n"
	text := ui.NewSignal(head + "| api | slow |\n")
	tt := ui.NewTester(func() { Stream(text, false, &Options{Reveal: &Reveal{Unit: AtOnce}}) }, 600, 240)
	tt.Frame()
	text.Set(head + "| api | fast |\n")
	tt.Frame()
	if !tt.HasText("fast") || tt.HasText("slow") {
		t.Fatalf("after editing the cell: %q", tt.Texts())
	}
	if _, ok := accessNamed(tt, ui.RoleCell, "fast"); !ok {
		t.Error("updated cell missing from the accessibility tree")
	}
}

func TestStreamTableOffscreenRows(t *testing.T) {
	// Widening a column resizes all the rows. Rows outside the scroll
	// view still paint their horizontal rules, but their cells and text
	// should not all paint. Allow a row and its group per row, plus
	// one more per row as headroom for the visible cells and view.
	const rows = 300
	src := "| Name | Status |\n| --- | --- |\n" + strings.Repeat("| api | up |\n", rows)
	text := ui.NewSignal(src)
	opts := &Options{Reveal: &Reveal{Unit: AtOnce}}
	tt := ui.NewTester(func() {
		ui.Column().Style(scroller).Children(func() { Stream(text, false, opts) })
	}, 600, 240)
	tt.Frame()
	before := tt.Stats()
	text.Set(src + "| new service with a longer name | ready |\n")
	tt.Frame()
	if got := tt.Stats().Painted - before.Painted; got >= 3*rows {
		t.Errorf("painted %d nodes for %d rows in a short viewport", got, rows)
	}
	tt.Scroll(ui.Point{X: 100, Y: 100}, 0, 30000)
	tt.Frame()
	if r, ok := tt.Find("ready"); !ok || r.Y < 0 || r.Y >= 240 {
		t.Errorf("last cell after scrolling: %v, found %v", r, ok)
	}
}
