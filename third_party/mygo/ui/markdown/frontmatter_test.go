package markdown

import (
	"bytes"
	"fmt"
	"image"
	"image/color"
	"slices"
	"strings"
	"testing"
	"time"
	"unicode/utf8"

	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/transfer"
	"github.com/egoist/mygo/ui"
	"github.com/egoist/mygo/ui/markdown/parser"
	"github.com/egoist/mygo/ui/richtext"
)

const (
	fmBody = "# Title\n\nSome body text.\n\n- one\n- two\n"
	fmMeta = "title: Secret\ntags: [a, b]\n"
	fmDoc  = "---\n" + fmMeta + "---\n" + fmBody
)

func fmOptions() *Options {
	o := &Options{}
	o.EnableFrontmatter()
	return o
}

// fmShows reports whether some text shown contains s.
func fmShows(tt *ui.Tester, s string) bool {
	return slices.ContainsFunc(tt.Texts(), func(t string) bool { return strings.Contains(t, s) })
}

// fmView shows src in a view of 600 by h.
func fmView(src string, o *Options, h float32) *ui.Tester {
	tt := ui.NewTester(func() { View(src, o) }, 600, h)
	tt.Frame()
	return tt
}

func TestEnableFrontmatter(t *testing.T) {
	for _, ext := range []parser.Extensions{0, parser.ExtMath, parser.Default} {
		o := &Options{Extensions: ext}
		o.EnableFrontmatter()
		want := ext | parser.ExtFrontmatter
		if ext == 0 {
			want |= parser.Default
		}
		if o.Extensions != want || o.frontmatter == nil {
			t.Fatalf("extensions %v: got %v, want %v with a renderer", ext, o.Extensions, want)
		}
		o.EnableFrontmatter()
		if o.Extensions != want {
			t.Fatal("enabling twice changed the extensions")
		}
	}
}

func TestFrontmatterParserOnlyView(t *testing.T) {
	o := &Options{Extensions: parser.Default | parser.ExtFrontmatter}
	tt, st := rvView(t, fmDoc, o)
	if st.doc.Block(1).Kind != parser.Frontmatter || st.doc.Lines(1) != fmMeta {
		t.Fatal("metadata was not parsed")
	}
	if fmShows(tt, "Front matter") || fmShows(tt, "Secret") || !fmShows(tt, "Some body text.") {
		t.Errorf("parser-only view shows %q", tt.Texts())
	}
	o.Block = func(d *parser.Document, i int) bool {
		if d.Block(i).Kind != parser.Frontmatter {
			return false
		}
		ui.Text("Custom metadata")
		return true
	}
	tt = fmView(fmDoc, o, 400)
	if !fmShows(tt, "Custom metadata") {
		t.Fatal("parser-only view ignored Block")
	}
}

func TestViewFrontmatterCollapsed(t *testing.T) {
	tt := fmView(fmDoc, fmOptions(), 800)
	for _, s := range []string{"Front matter", "Title", "Some body text."} {
		if !fmShows(tt, s) {
			t.Errorf("no %q in %q", s, tt.Texts())
		}
	}
	for _, s := range []string{"Secret", "tags", "---", "Copy", "yaml"} {
		if fmShows(tt, s) {
			t.Errorf("shows %q in %q", s, tt.Texts())
		}
	}
	closed, _ := tt.Find("Front matter")
	// The header opens and closes it.
	toggleFrontmatter(t, tt)
	tt.Advance(time.Second) // it opens in a moment
	if !fmShows(tt, "title: Secret") || !fmShows(tt, "tags: [a, b]") {
		t.Errorf("no metadata once opened, in %q", tt.Texts())
	}
	open, _ := tt.Find("Front matter")
	if open.H <= closed.H {
		t.Errorf("the block is %v high open, %v closed", open.H, closed.H)
	}
	if a, ok := tt.AccessByRole(ui.RoleDisclosure, "Front matter"); !ok || !a.Expanded {
		t.Errorf("the header is not an expanded disclosure: %+v", a)
	}
	toggleFrontmatter(t, tt)
	tt.Advance(time.Second)
	if fmShows(tt, "Secret") {
		t.Errorf("shows the metadata once closed, in %q", tt.Texts())
	}
	if again, _ := tt.Find("Front matter"); again.H != closed.H {
		t.Errorf("the block is %v high closed again, %v at first", again.H, closed.H)
	}
}

// TestViewFrontmatterLooks checks the block wears the look of a code
// block, its background, and that its chevron points along the line
// closed, right or left, and turns down as the block opens.
func TestViewFrontmatterLooks(t *testing.T) {
	for _, rtl := range []bool{false, true} {
		tt := ui.NewTester(func() {
			col := ui.Column().Style(style.Padding(8))
			if rtl {
				col.Direction(ui.RightToLeft)
			}
			col.Children(func() { View(fmDoc, fmOptions()) })
		}, 300, 160)
		tt.Frame()
		r, _ := tt.Find("Front matter")
		// The background of a code block's.
		code := fmView("```\nx\n```\n", nil, 160)
		cr, _ := code.Find("x")
		bg := code.Image().RGBAAt(int(cr.X+200), int(cr.Y+cr.H/2))
		got := tt.Image().RGBAAt(int(r.X+r.W/2), int(r.Y+r.H-4))
		if d := colorDist(got.R, bg.R) + colorDist(got.G, bg.G) + colorDist(got.B, bg.B); d > 6 {
			t.Fatalf("rtl %v: the block's background %v, want %v", rtl, got, bg)
		}
		// The chevron is in its square at the header's start, darker than the
		// background (outside the corners is lighter).
		ink := func(c color.RGBA) bool {
			return int(bg.R)+int(bg.G)+int(bg.B)-int(c.R)-int(c.G)-int(c.B) > 90
		}
		th := DefaultTheme(ui.LightTheme())
		size := th.em(1)
		lead := r.X + 1 + th.em(th.CodeBlockPadding) - th.em(0.2)
		if rtl {
			lead = r.X + r.W - 1 - (th.em(th.CodeBlockPadding) - th.em(0.2)) - size
		}
		x0, x1 := int(lead)-1, int(lead+size)+1
		box := func(y0, y1 int) image.Rectangle {
			img := tt.Image()
			var b image.Rectangle
			for y := y0; y < y1; y++ {
				for x := x0; x < x1; x++ {
					if ink(img.RGBAAt(x, y)) {
						b = b.Union(image.Rect(x, y, x+1, y+1))
					}
				}
			}
			if b.Empty() {
				t.Fatalf("rtl %v: no chevron drawn", rtl)
			}
			return b
		}
		closed := box(int(r.Y)+2, int(r.Y)+28)
		if closed.Dx() >= closed.Dy() {
			t.Errorf("rtl %v: the closed chevron is %v, not pointing along the line", rtl, closed)
		}
		// Which way: its ends, the ink of its top rows, lie behind its tip.
		img := tt.Image()
		sum, n := 0, 0
		for y := closed.Min.Y; y < closed.Min.Y+2; y++ {
			for x := closed.Min.X; x < closed.Max.X; x++ {
				if ink(img.RGBAAt(x, y)) {
					sum, n = sum+x, n+1
				}
			}
		}
		if right := float32(sum)/float32(n) < float32(closed.Min.X+closed.Max.X)/2; right == rtl {
			t.Errorf("rtl %v: the chevron in %v points the wrong way", rtl, closed)
		}
		toggleFrontmatter(t, tt)
		tt.Advance(time.Second)
		// It turns about its center, within the square of its size.
		cy := (closed.Min.Y + closed.Max.Y) / 2
		half := int(size/2) + 1
		if open := box(cy-half, cy+half); open.Dx() <= open.Dy() {
			t.Errorf("rtl %v: the open chevron is %v, not pointing down", rtl, open)
		}
	}
}

// TestViewFrontmatterTurns checks that the chevron turns with the
// direction, as the app's language changes under the view: closed and
// open, it is drawn as in a view made right to left.
func TestViewFrontmatterTurns(t *testing.T) {
	view := func(turned bool) *ui.Tester {
		show := ui.NewSignal(turned)
		tt := ui.NewTester(func() { ui.Show(show, func() { View(fmDoc, fmOptions()) }) }, 600, 160)
		tt.SetDirection(ui.RightToLeft)
		show.Set(true)
		tt.Frame()
		tt.Advance(time.Second)
		return tt
	}
	turned, made := view(true), view(false)
	if !bytes.Equal(turned.Image().Pix, made.Image().Pix) {
		t.Error("closed: the view turned is not drawn as the one made right to left")
	}
	for _, tt := range []*ui.Tester{turned, made} {
		toggleFrontmatter(t, tt)
		tt.Advance(time.Second)
	}
	if !bytes.Equal(turned.Image().Pix, made.Image().Pix) {
		t.Error("open: the view turned is not drawn as the one made right to left")
	}
}

func colorDist(a, b uint8) int {
	if a > b {
		return int(a - b)
	}
	return int(b - a)
}

// TestViewFrontmatterHidden reads front matter without EnableFrontmatter,
// which hides it.
func TestViewFrontmatterHidden(t *testing.T) {
	o := &Options{Extensions: parser.Default | parser.ExtFrontmatter}
	tt := fmView(fmDoc, o, 800)
	body := fmView(fmBody, o, 800)
	for _, s := range []string{"Secret", "Front matter", "yaml", "---"} {
		if fmShows(tt, s) {
			t.Errorf("shows %q in %q", s, tt.Texts())
		}
	}
	if got, want := tt.Texts(), body.Texts(); !slices.Equal(got, want) {
		t.Errorf("shows\n%q\nwant\n%q", got, want)
	}
	// It leaves no room behind.
	a, _ := tt.Find("Title")
	b, _ := body.Find("Title")
	if a.Y != b.Y {
		t.Errorf("the title is at %v with front matter, %v without", a.Y, b.Y)
	}
}

func TestViewFrontmatterOff(t *testing.T) {
	// Without the extension, it reads as CommonMark does.
	tt := fmView(fmDoc, nil, 800)
	if !fmShows(tt, "title: Secret") || fmShows(tt, "Front matter") {
		t.Errorf("shows %q", tt.Texts())
	}
}

func TestViewFrontmatterTOML(t *testing.T) {
	tt := fmView("+++\ntitle = \"x\"\n+++\ntext\n", fmOptions(), 800)
	if !fmShows(tt, "Front matter") || fmShows(tt, "toml") || fmShows(tt, `title = "x"`) {
		t.Errorf("shows %q", tt.Texts())
	}
	toggleFrontmatter(t, tt)
	tt.Advance(time.Second)
	if !fmShows(tt, `title = "x"`) {
		t.Errorf("no metadata once opened, in %q", tt.Texts())
	}
}

func TestViewFrontmatterBlock(t *testing.T) {
	o := fmOptions()
	var formats, lines []string
	o.Block = func(d *parser.Document, i int) bool {
		b := d.Block(i)
		if b.Kind != parser.Frontmatter {
			return false
		}
		formats, lines = append(formats, b.Info()), append(lines, d.Lines(i))
		ui.Text("meta: " + strings.ReplaceAll(strings.TrimSpace(d.Lines(i)), "\n", "; "))
		return true
	}
	tt := fmView(fmDoc, o, 800)
	if !fmShows(tt, "meta: title: Secret; tags: [a, b]") || !fmShows(tt, "Title") || !fmShows(tt, "Some body text.") {
		t.Errorf("shows %q", tt.Texts())
	}
	if fmShows(tt, "Front matter") {
		t.Errorf("the default block shows too, in %q", tt.Texts())
	}
	if len(formats) == 0 || formats[0] != "yaml" || lines[0] != fmMeta {
		t.Errorf("Block got %q, %q", formats, lines)
	}

	// A Block that leaves it to the view gets the style's block, or none
	// and no room where it is hidden.
	o.Block = func(*parser.Document, int) bool { return false }
	tt = fmView(fmDoc, o, 800)
	if !fmShows(tt, "Front matter") {
		t.Errorf("shows %q", tt.Texts())
	}
	o = &Options{Extensions: parser.Default | parser.ExtFrontmatter, Block: o.Block}
	tt = fmView(fmDoc, o, 800)
	body := fmView(fmBody, o, 800)
	if fmShows(tt, "Front matter") || fmShows(tt, "Secret") {
		t.Errorf("shows %q", tt.Texts())
	}
	a, _ := tt.Find("Title")
	b, _ := body.Find("Title")
	if a.Y != b.Y {
		t.Errorf("the title is at %v with front matter, %v without", a.Y, b.Y)
	}
}

// TestStreamFrontmatter streams a document a character at a time, as
// Stream shows it, and checks it shows as View shows it whole.
func TestStreamFrontmatter(t *testing.T) {
	o := fmOptions()
	o.Reveal = &Reveal{Unit: AtOnce}
	text := ui.NewSignal("")
	done := ui.NewSignal(false)
	tt := ui.NewTester(func() { Stream(text, done, o) }, 600, 800)
	closed := len("---\n" + fmMeta + "---\n")
	for i := 0; i < len(fmDoc); {
		_, n := utf8.DecodeRuneInString(fmDoc[i:])
		i += n
		text.Set(fmDoc[:i])
		tt.Frame()
		// Once the closing fence has come, the metadata shows as such, not
		// as a thematic break and a heading.
		if i >= closed && !fmShows(tt, "Front matter") {
			t.Fatalf("after %q: shows %q", fmDoc[:i], tt.Texts())
		}
		if i < closed && fmShows(tt, "Front matter") {
			t.Fatalf("after %q: shows front matter before its closing fence, %q", fmDoc[:i], tt.Texts())
		}
	}
	done.Set(true)
	tt.Advance(time.Second)
	whole := fmView(fmDoc, o, 800)
	if got, want := tt.Texts(), whole.Texts(); !slices.Equal(got, want) {
		t.Errorf("streamed shows\n%q\nwhole shows\n%q", got, want)
	}
}

// TestViewFrontmatterCopy checks that Copy as Markdown, with nothing
// selected, copies the whole document, front matter included.
func TestViewFrontmatterCopy(t *testing.T) {
	tt := fmView(fmDoc, fmOptions(), 800)
	r, _ := tt.Find("Some body text.")
	tt.ClickAt(ui.Point{X: r.X + 2, Y: r.Y + r.H/2})
	tt.Key(ui.Cmd|ui.Shift, ui.KeyC)
	if got := tt.Clipboard(); got != fmDoc {
		t.Errorf("copied as Markdown %q, want %q", got, fmDoc)
	}
}

// toggleFrontmatter clicks the header of the block of front matter: the box
// is the first element named Front matter, and its top is the header.
func toggleFrontmatter(t *testing.T, tt *ui.Tester) {
	t.Helper()
	r, ok := tt.Find("Front matter")
	if !ok {
		t.Fatalf("no front matter in %q", tt.Texts())
	}
	tt.ClickAt(ui.Point{X: r.X + r.W/2, Y: r.Y + 12})
}

// copied returns the representations of what the tester copied last.
func copied(t *testing.T, tt *ui.Tester) (text, html, md string) {
	t.Helper()
	items := tt.ClipboardData().Items()
	if len(items) == 0 {
		t.Fatal("nothing copied")
	}
	read := func(f transfer.Format) string {
		b, err := items[0].Read(f)
		if err != nil {
			t.Fatal(err)
		}
		return string(b)
	}
	return read(transfer.Text), read(transfer.HTML), read(transfer.Markdown)
}

// selectLines drags the pointer over lines [from, to) of the code shown as
// the text of r, which has n lines, to its end.
func selectLines(tt *ui.Tester, r ui.Rect, n, from, to int) {
	lh := r.H / float32(n)
	p0 := ui.Point{X: r.X + 1, Y: r.Y + float32(from)*lh + lh/2}
	p1 := ui.Point{X: r.X + r.W - 1, Y: r.Y + float32(to)*lh - lh/2}
	tt.Press(p0, 0)
	tt.MoveTo(p1)
	tt.Release(p1)
}

// TestViewFrontmatterCopyMetadata checks that the metadata selected and
// copied pastes as what it is: its lines, in every representation, as a
// code block's lines selected in part do, not as front matter that the
// HTML of a selection leaves out.
func TestViewFrontmatterCopyMetadata(t *testing.T) {
	tt := fmView(fmDoc, fmOptions(), 400)
	toggleFrontmatter(t, tt)
	tt.Advance(time.Second)
	r, ok := tt.Find("title: Secret\ntags: [a, b]")
	if !ok {
		t.Fatalf("no metadata in %q", tt.Texts())
	}
	selectLines(tt, r, 2, 0, 2)
	tt.Command("copy")
	text, html, md := copied(t, tt)
	for name, got := range map[string]string{"text": text, "Markdown": md} {
		if got != "title: Secret\ntags: [a, b]" {
			t.Errorf("%s copied %q", name, got)
		}
	}
	if want := `<pre><code class="language-yaml">title: Secret` + "\n" + `tags: [a, b]` + "\n" + `</code></pre>`; !strings.Contains(html, want) {
		t.Errorf("HTML copied %q, want %q", html, want)
	}
}

// TestViewFrontmatterCopyLiteral checks that metadata copied alone pastes
// into a rich text editor as it is written: its lines are not Markdown,
// whose HTML would turn a comment into a heading, a dash into a list item
// and a tag into an element.
func TestViewFrontmatterCopyLiteral(t *testing.T) {
	for _, meta := range []string{
		"title: \"<!-- keep me -->\"",
		"# a note\ntags:\n  - a\n  - b",
		"name: \"<b>bold</b> & *more*\"",
	} {
		tt := fmView("---\n"+meta+"\n---\nbody\n", fmOptions(), 400)
		toggleFrontmatter(t, tt)
		tt.Advance(time.Second)
		r, ok := tt.Find(meta)
		if !ok {
			t.Fatalf("no %q in %q", meta, tt.Texts())
		}
		n := strings.Count(meta, "\n") + 1
		selectLines(tt, r, n, 0, n)
		tt.Command("copy")
		text, html, _ := copied(t, tt)
		if text != meta {
			t.Errorf("%q: copied text %q", meta, text)
		}
		if pasted := richtext.ParseHTML(html).String(); pasted != meta {
			t.Errorf("%q: pastes as %q, from HTML %q", meta, pasted, html)
		}
	}
}

// Metadata selected in a shared child belongs to that child's document,
// even when only the child enables front matter.
func TestSharedFrontmatterCopy(t *testing.T) {
	for _, tc := range []struct {
		depth         int
		fence, format string
	}{{1, "---", "yaml"}, {2, "---", "yaml"}, {1, "+++", "toml"}, {2, "+++", "toml"}} {
		depth := tc.depth
		t.Run(fmt.Sprintf("%s/%d", tc.format, depth), func(t *testing.T) {
			const meta = "# a note\nname: \"<b> & *text*\""
			var outer, inner *viewState
			var build func(level int) *ViewElement
			build = func(level int) *ViewElement {
				if level == depth {
					o := fmOptions()
					o.ShareSelection = true
					v := View(tc.fence+"\n"+meta+"\n"+tc.fence+"\nChild body", o)
					inner = v.st
					return v
				}
				o := &Options{ShareSelection: level > 0}
				o.Block = func(d *parser.Document, i int) bool {
					if d.Block(i).Kind != parser.Quote {
						return false
					}
					build(level + 1)
					return true
				}
				return View("Intro\n\n> child\n\nOutro", o)
			}
			tt := ui.NewTester(func() { outer = build(0).st }, 600, 600)
			tt.Frame()
			toggleFrontmatter(t, tt)
			tt.Advance(time.Second)
			r, ok := tt.Find(meta)
			if !ok {
				t.Fatalf("no child metadata in %q", tt.Texts())
			}
			selectLines(tt, r, 2, 0, 2)
			tt.Command("copy")
			text, html, md := copied(t, tt)
			if text != meta || md != meta || richtext.ParseHTML(html).String() != meta || !strings.Contains(html, `<code class="language-`+tc.format+`">`) {
				t.Errorf("metadata copied as text %q, Markdown %q, HTML %q", text, md, html)
			}
			parts := []ui.SelectedText{
				rvPart(rvElemOf(t, inner, 1), meta, 0, utf8.RuneCountInString(meta)),
				rvPart(rvElemOf(t, outer, 4), "Outro", 0, 5),
			}
			if got := outer.copyMarkdown(parts); got != meta+"\n\nOutro" {
				t.Errorf("mixed selection: %q", got)
			}
			data := outer.copyData(parts)
			htmlBytes, err := data.Items()[0].Read(transfer.HTML)
			if err != nil || !strings.Contains(string(htmlBytes), "<p>Outro</p>") {
				t.Errorf("mixed HTML: %s (%v)", htmlBytes, err)
			}
		})
	}
}

// TestViewFrontmatterCopyWithBody checks that a selection of the metadata
// and what follows it is still the HTML of its Markdown.
func TestViewFrontmatterCopyWithBody(t *testing.T) {
	tt := fmView(fmDoc, fmOptions(), 400)
	toggleFrontmatter(t, tt)
	tt.Advance(time.Second)
	r, _ := tt.Find("Some body text.")
	tt.ClickAt(ui.Point{X: r.X + 2, Y: r.Y + r.H/2})
	tt.Command("selectAll")
	tt.Command("copy")
	_, html, _ := copied(t, tt)
	if !strings.Contains(html, "<h1>Title</h1>") || !strings.Contains(html, "<li>one</li>") {
		t.Errorf("HTML copied %q: the body is not Markdown's", html)
	}
}

// TestViewCopyCodeOfRules checks that code selected in part, whose lines
// are fences of front matter, copies its HTML too: a selection is not a
// document, whose start the parser would read as front matter.
func TestViewCopyCodeOfRules(t *testing.T) {
	tt := fmView("```yaml\n---\na: b\n---\nc: d\n```\n", fmOptions(), 400)
	r, ok := tt.Find("---\na: b\n---\nc: d")
	if !ok {
		t.Fatalf("no code in %q", tt.Texts())
	}
	selectLines(tt, r, 4, 0, 3)
	tt.Command("copy")
	text, html, md := copied(t, tt)
	if text != "---\na: b\n---" || md != "---\na: b\n---" {
		t.Errorf("copied %q, as Markdown %q", text, md)
	}
	if !strings.Contains(html, "a: b") {
		t.Errorf("HTML copied %q: the code is gone", html)
	}
}
