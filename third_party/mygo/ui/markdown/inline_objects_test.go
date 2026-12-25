package markdown

import (
	"slices"
	"strings"
	"testing"

	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"github.com/egoist/mygo/ui/markdown/parser"
)

// linkIcons makes an object for links but those to anchors, painted in
// green, and notes the box the last one drew in.
func linkIcons(drawn *ui.Rect) *Options {
	return &Options{LinkIcon: func(dest string, size float32) (InlineObject, bool) {
		if strings.HasPrefix(dest, "#") {
			return InlineObject{}, false
		}
		return InlineObject{Width: size, Height: size * 0.8, Depth: size * 0.2, Draw: func(p *ui.Painter, r ui.Rect) {
			if drawn != nil {
				*drawn = r
			}
			p.Fill(r, style.RGB(0, 200, 0), 0)
		}}, true
	}}
}

// TestLinkIconCopy copies a link's icon, and the joiner after it, as
// nothing, as text and as Markdown, wherever the selection ends.
func TestLinkIconCopy(t *testing.T) {
	src := "See [docs](a.md) now\n"
	tt, st := rvView(t, src, linkIcons(nil))
	text := "See ￼⁠docs now"
	if !tt.HasText(text) {
		t.Fatalf("no %q in %q", text, tt.Texts())
	}
	k := rvElemOf(t, st, 1)
	for _, c := range []struct {
		from, to int
		text, md string
	}{
		{0, 14, "See docs now", "See [docs](a.md) now"},
		{4, 10, "docs", "[docs](a.md)"}, // from the icon
		{5, 10, "docs", "[docs](a.md)"}, // from the joiner
		{6, 8, "do", "[do](a.md)"},      // within the text
		{0, 5, "See ", "See "},          // to the icon
		{4, 6, "", ""},                  // the icon alone
		{8, 14, "cs now", "[cs](a.md) now"},
	} {
		parts := []ui.SelectedText{rvPart(k, text, c.from, c.to)}
		if got := st.copyText(parts); got != c.text {
			t.Errorf("[%d,%d) as text %q, want %q", c.from, c.to, got, c.text)
		}
		if got := st.copyMarkdown(parts); got != c.md {
			t.Errorf("[%d,%d) as Markdown %q, want %q", c.from, c.to, got, c.md)
		}
	}
	if got := st.copyMarkdown(nil); got != src {
		t.Errorf("the document as Markdown %q, want %q", got, src)
	}
}

// TestLinkIconSelectAll copies the whole view without its icons.
func TestLinkIconSelectAll(t *testing.T) {
	src := "See [docs](a.md) now\n"
	tt, _ := rvView(t, src, linkIcons(nil))
	r, ok := tt.Find("See ￼⁠docs now")
	if !ok {
		t.Fatalf("no text in %q", tt.Texts())
	}
	tt.ClickAt(ui.Point{X: r.X + 2, Y: r.Y + r.H/2})
	tt.Command("selectAll")
	tt.Command("copy")
	if got, want := tt.Clipboard(), "See docs now"; got != want {
		t.Errorf("copied %q, want %q", got, want)
	}
}

// TestLinkIconWraps keeps an icon on the line of the link's first word
// wherever the line ends, painted where it lays out, and inside the link:
// a click on it opens the link.
func TestLinkIconWraps(t *testing.T) {
	for n := range 40 {
		src := strings.Repeat("i", 2*n) + " aaaa bbbb cccc dddd [Supercali](x.md)\n"
		var icon ui.Rect
		var clicked string
		o := linkIcons(&icon)
		o.OnLink = func(url string) bool {
			clicked = url
			return true
		}
		tt := ui.NewTester(func() {
			ui.Column().Style(style.Width(260)).Children(func() { View(src, o) })
		}, 300, 200)
		text := tt.Texts()[0]
		if !strings.Contains(text, "￼⁠Supercali") {
			t.Fatalf("no link in %q", text)
		}
		r, _ := tt.Find(text)
		lh := icon.H * 1.4
		if icon.W == 0 || icon.Y < r.Y-1 || icon.Y+icon.H > r.Y+r.H+1 {
			t.Fatalf("n=%d: icon at %+v outside the text at %+v", n, icon, r)
		}
		// The link's first word is on the icon's line: the green pixels
		// are followed on their line by the word's ink.
		img := tt.Image()
		y := int(icon.Y + icon.H/2)
		if c := img.RGBAAt(int(icon.X+icon.W/2), y); c.G < 150 || c.R > 80 {
			t.Fatalf("n=%d: no icon painted at %+v: %v", n, icon, c)
		}
		ink := false
		for x := int(icon.X + icon.W + 2); x < int(icon.X+icon.W+30) && x < img.Bounds().Dx(); x++ {
			if c := img.RGBAAt(x, y); c.R < 200 && c.G < 200 {
				ink = true
			}
		}
		if !ink {
			t.Fatalf("n=%d: nothing after the icon on its line (line %.0f DIPs)", n, lh)
		}
		tt.ClickAt(ui.Point{X: icon.X + icon.W/2, Y: icon.Y + icon.H/2})
		if clicked != "x.md" {
			t.Fatalf("n=%d: a click on the icon opened %q", n, clicked)
		}
	}
}

// TestLinkIconAccess gives a link's node to assistive technology the
// box of its words and its icon: the icon draws inside the link, which
// the node's box then covers, and the icon's joiner is no node of its
// own.
func TestLinkIconAccess(t *testing.T) {
	var icon ui.Rect
	tt, _ := rvView(t, "See [docs](a.md) now\n", linkIcons(&icon))
	if icon.W == 0 {
		t.Fatalf("no icon drawn")
	}
	var links []ui.AccessInfo
	for _, a := range tt.AccessAll() {
		if a.Role == ui.RoleLink {
			links = append(links, a)
		}
	}
	if len(links) != 1 {
		t.Fatalf("%d link nodes, want 1: %v", len(links), links)
	}
	b := links[0].Bounds
	if b.W == 0 || b.X > icon.X || b.X+b.W < icon.X+icon.W {
		t.Errorf("the link's box %v leaves out its icon at %v", b, icon)
	}
	if links[0].Name != "docs" {
		t.Errorf("the link is named %q, want %q", links[0].Name, "docs")
	}
}

// TestLinkSpansOneNode makes a link of several runs, as one with a
// strong word, one node to assistive technology, named by all its
// words, and one stop of Tab.
func TestLinkSpansOneNode(t *testing.T) {
	tt, _ := rvView(t, "See [**bold** words](a.md) and [docs](b.md)\n", nil)
	var names []string
	for _, a := range tt.AccessAll() {
		if a.Role == ui.RoleLink {
			names = append(names, a.Name)
		}
	}
	if want := []string{"bold words", "docs"}; !slices.Equal(names, want) {
		t.Fatalf("link nodes %q, want %q", names, want)
	}
	var stops []string
	for range 3 {
		tt.Key(0, ui.KeyTab)
		for _, a := range tt.AccessAll() {
			if a.Focused && a.Role == ui.RoleLink {
				stops = append(stops, a.Name)
			}
		}
	}
	if want := []string{"bold words", "docs", "bold words"}; !slices.Equal(stops, want) {
		t.Fatalf("Tab stops at %q, want %q", stops, want)
	}
}

// TestLinkIconNone leaves out icons where LinkIcon makes none, in code,
// and in links still being written.
func TestLinkIconNone(t *testing.T) {
	src := "[up](#top) and `[x](x.md)` and https://go.dev\n"
	tt, _ := rvView(t, src, linkIcons(nil))
	text := tt.Texts()[0]
	if !strings.Contains(text, "up and") || !strings.Contains(text, "￼⁠https://go.dev") {
		t.Errorf("anchors or autolinks wrong in %q", text)
	}
	if strings.Contains(text, "￼⁠[x]") {
		t.Errorf("code has an icon in %q", text)
	}
	o := linkIcons(nil)
	tt = ui.NewTester(func() { Stream("See [do", false, o) }, 700, 300)
	tt.Frame()
	for _, s := range tt.Texts() {
		if strings.ContainsRune(s, '￼') {
			t.Errorf("a pending link has an icon in %q", s)
		}
	}
}

// TestLinkIconNil keeps links as they are without LinkIcon.
func TestLinkIconNil(t *testing.T) {
	tt, _ := rvView(t, "See [docs](a.md) now\n", &Options{})
	if !tt.HasText("See docs now") {
		t.Errorf("text in %q", tt.Texts())
	}
}

// mathRecorder makes inline math objects of every TeX but "bad", and
// notes the TeX and sizes asked for and the boxes drawn.
type mathRecorder struct {
	asked []string
	sizes []float32
	drawn map[string]ui.Rect
}

func (m *mathRecorder) options() *Options {
	return &Options{
		Extensions: parser.Default | parser.ExtDollarMath,
		InlineMath: func(tex string, size float32) (InlineObject, bool) {
			m.asked = append(m.asked, tex)
			m.sizes = append(m.sizes, size)
			if tex == "bad" {
				return InlineObject{}, false
			}
			return InlineObject{Width: 20, Height: 10, Depth: 6, Draw: func(p *ui.Painter, r ui.Rect) {
				if m.drawn == nil {
					m.drawn = map[string]ui.Rect{}
				}
				m.drawn[tex] = r
				p.Fill(r, style.RGB(0, 0, 200), 0)
			}}, true
		},
	}
}

// TestInlineMath shows math within text as the objects InlineMath makes,
// in links and strong text too, and as TeX where it makes none.
func TestInlineMath(t *testing.T) {
	var m mathRecorder
	src := "Let $x_i$ be **big $y$**, [see $z$](https://go.dev) and $bad$ or \\(w\\).\n\n# Head $h$\n"
	tt, st := rvView(t, src, m.options())
	if got, want := rvParaText(t, st, 1), "Let ￼ be big ￼, see ￼ and bad or ￼."; got != want {
		t.Errorf("text %q, want %q", got, want)
	}
	for _, tex := range []string{"x_i", "y", "z", "w", "h"} {
		r, ok := m.drawn[tex]
		if !ok || r.W != 20 || r.H != 16 {
			t.Errorf("%s drawn in %+v (%v)", tex, r, ok)
		}
	}
	if _, ok := m.drawn["bad"]; ok || !strings.Contains(tt.Texts()[0], "bad") {
		t.Errorf("bad drawn, or not shown as TeX in %q", tt.Texts())
	}
	// The size of the text around: the heading's is larger.
	for k, tex := range m.asked {
		if want := st.th.FontSize; tex != "h" && m.sizes[k] != want || tex == "h" && m.sizes[k] <= want {
			t.Errorf("%s asked at %v DIPs, text of %v", tex, m.sizes[k], want)
		}
	}
	// Each on the baseline of its line: x_i's box holds its descent.
	if x, y := m.drawn["x_i"], m.drawn["y"]; x.Y != y.Y {
		t.Errorf("x_i at %+v, y at %+v: not on one baseline", x, y)
	}
	// Painted where it laid out.
	x := m.drawn["x_i"]
	if c := tt.Image().RGBAAt(int(x.X+x.W/2), int(x.Y+x.H/2)); c.B < 150 || c.R > 60 {
		t.Errorf("x_i not painted at %+v: %v", x, c)
	}
}

// TestInlineMathCopy copies math drawn as objects as its source, with
// its delimiters, amid the text selected.
func TestInlineMathCopy(t *testing.T) {
	var m mathRecorder
	src := "Let $x_i$ be **big $y$** or \\(w\\) — café.\n"
	tt, st := rvView(t, src, m.options())
	r, ok := tt.Find("Let ￼ be big ￼ or ￼ — café.")
	if !ok {
		t.Fatalf("no text in %q", tt.Texts())
	}
	tt.ClickAt(ui.Point{X: r.X + 2, Y: r.Y + r.H/2})
	tt.Command("selectAll")
	tt.Command("copy")
	if got, want := tt.Clipboard(), "Let $x_i$ be big $y$ or \\(w\\) — café."; got != want {
		t.Errorf("copied %q, want %q", got, want)
	}
	text := rvParaText(t, st, 1)
	k := rvElemOf(t, st, 1)
	for _, c := range []struct {
		from, to int
		text, md string
	}{
		{4, 7, "$x_i$ b", "$x_i$ b"},
		{2, 5, "t $x_i$", "t $x_i$"},
		{4, 5, "$x_i$", "$x_i$"},
		{9, 19, "big $y$ or \\(w\\)", "**big $y$** or \\(w\\)"},
	} {
		part := []ui.SelectedText{rvPart(k, text, c.from, c.to)}
		if got := st.copyText(part); got != c.text {
			t.Errorf("runes %d to %d copied %q, want %q", c.from, c.to, got, c.text)
		}
		if got := st.copyMarkdown(part); got != c.md {
			t.Errorf("runes %d to %d copied as Markdown %q, want %q", c.from, c.to, got, c.md)
		}
	}
}

// TestInlineMathStreaming asks for math a single dollar leaves open as
// it streams in, healed, and leaves money as text.
func TestInlineMathStreaming(t *testing.T) {
	var m mathRecorder
	o := m.options()
	o.Reveal = &Reveal{Unit: AtOnce, Fade: -1}
	tt := ui.NewTester(func() { Stream("Costs $5, so $x_i", false, o) }, 600, 400)
	tt.Frame()
	if len(m.asked) == 0 || m.asked[len(m.asked)-1] != "x_i" || strings.Contains(strings.Join(m.asked, " "), "5") {
		t.Errorf("asked for %q", m.asked)
	}
	if !tt.HasText("Costs $5, so ￼") {
		t.Errorf("shows %q", tt.Texts())
	}
}

// TestInlineMathNil keeps math as TeX without InlineMath.
func TestInlineMathNil(t *testing.T) {
	_, st := rvView(t, "Let $x_i$ be.\n", &Options{Extensions: parser.Default | parser.ExtDollarMath})
	if got := rvParaText(t, st, 1); got != "Let x_i be." {
		t.Errorf("text %q", got)
	}
}

// Math within text, shown as its TeX, copies as Markdown what is selected
// of it, between its delimiters, as code does.
func TestInlineMathTeXCopy(t *testing.T) {
	for _, c := range []struct{ src, selected, want string }{
		{`a \(m+n\) b`, "m+n b", `\(m+n\) b`},
		{`a \(m+n\) b`, "+n b", `\(+n\) b`},
		{`a \(m+n\) b`, "a m", `a \(m\)`},
		{`a \(m+n\) b`, "a m+n", `a \(m+n\)`},
		{`a \(m+n\) b`, "+", `\(+\)`},
		{`a \(m+n\) b`, "a m+n b", `a \(m+n\) b`},
		{`a $$m+n$$ b`, "+n b", `$$+n$$ b`},
		{`a \[m+n\] b`, "a m", `a \[m\]`},
		{`a $m+n$ b`, "+n b", `$+n$ b`},
		{`a $m +n$ b`, " +n b", ` $+n$ b`},
		{`a $(m)$ b`, "(m) b", `$(m)$ b`},
		{`a $\pi r$ b`, "a \\pi", `a $\pi$`},
		{`a **b \(m+n\)** c`, "+n c", `**\(+n\)** c`},
	} {
		_, st := rvView(t, c.src, &Options{Extensions: parser.Default | parser.ExtDollarMath})
		text := rvParaText(t, st, 1)
		at := strings.Index(text, c.selected)
		if at < 0 {
			t.Fatalf("%q shows %q", c.src, text)
		}
		part := []ui.SelectedText{rvPart(rvElemOf(t, st, 1), text, at, at+len(c.selected))}
		if got := st.copyMarkdown(part); got != c.want {
			t.Errorf("%q of %q copied as Markdown %q, want %q", c.selected, c.src, got, c.want)
		}
	}
}
