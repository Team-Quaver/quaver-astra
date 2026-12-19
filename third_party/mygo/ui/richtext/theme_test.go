package richtext

import (
	"bytes"
	"testing"

	"github.com/egoist/mygo/internal/text"
	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

// TestThemeResolve checks that what a theme leaves zero takes the
// default, and the colors that follow others follow the theme's.
func TestThemeResolve(t *testing.T) {
	def := DefaultTheme()
	red := style.RGB(200, 0, 0)
	th := resolve(&Theme{Text: red, CodeSize: 0.8, Headings: [6]HeadingStyle{{Size: 2.5}}}, def)
	if th.Headings[0].Size != 2.5 || th.Headings[0].Weight != 700 || th.Headings[1].Size != def.Headings[1].Size {
		t.Errorf("headings %+v", th.Headings[:2])
	}
	if th.Headings[0].Color != red || th.Marker != red || th.Code != red || th.Caret != red {
		t.Errorf("heading %v and marker %v don't follow the text %v", th.Headings[0].Color, th.Marker, red)
	}
	if th.CodeSize != 0.8 || th.Indent != def.Indent || th.Link != def.Link || th.QuoteText != def.Muted || th.TableHeaderWeight != 700 ||
		th.TableSpacing != 0.6 || th.TableCellPadding != [2]float32{0.6, 0.4} || th.TableBorder != def.TableBorder {
		t.Errorf("resolved %+v", th)
	}
	green := style.RGB(0, 120, 0)
	if th := resolve(&Theme{CodeBlockBackground: green}, def); th.TableHeaderBackground != green {
		t.Errorf("a table's header %v doesn't follow the code blocks' %v", th.TableHeaderBackground, green)
	}
	if th := resolve(&Theme{CodeBlockBackground: green, TableHeaderBackground: red}, def); th.TableHeaderBackground != red {
		t.Errorf("a table's header %v, not its own %v", th.TableHeaderBackground, red)
	}
	if def.TableHeaderBackground != def.CodeBlockBackground || def.TableBorder != style.Palette.Border {
		t.Errorf("the default table %v %v", def.TableHeaderBackground, def.TableBorder)
	}
	if got := resolve(nil, def); got != *def {
		t.Errorf("nil theme %+v", got)
	}
}

// TestThemeLook checks that the theme reaches the runs, fonts and room
// of paragraphs.
func TestThemeLook(t *testing.T) {
	link, code, heading := style.RGB(124, 58, 237), style.RGB(0, 120, 0), style.RGB(0, 0, 200)
	th := &Theme{Link: link, CodeBackground: code, Code: code, CodeFont: "Menlo", CodeSize: 0.8, Indent: 2,
		CodeBlockPadding: [2]float32{1, 2}, TableHeaderWeight: 650, Headings: [6]HeadingStyle{{Size: 3, Weight: 800, Color: heading, Top: 1, Bottom: 0.5}}}
	def := defaultTheme()
	lk := &look{Theme: resolve(th, &def), family: "", size: 10, indent: 20}
	if r, _ := lk.runLookOf(Attributes{Link: "https://x"}, ParagraphStyle{}); r.color != link || !r.under {
		t.Errorf("link %+v", r)
	}
	if r, sp := lk.runLookOf(Attributes{Code: true}, ParagraphStyle{}); r.bg != code || sp.Family != "Menlo" || sp.Size != 8 {
		t.Errorf("code %+v %+v", r, sp)
	}
	if r, _ := lk.runLookOf(Attributes{}, ParagraphStyle{CodeBlock: true}); r.color != code {
		t.Errorf("code block text %v", r.color)
	}
	if r, _ := lk.runLookOf(Attributes{}, ParagraphStyle{Heading: 1}); r.color != heading {
		t.Errorf("heading color %v", r.color)
	}
	if _, sp := lk.runLookOf(Attributes{}, ParagraphStyle{Row: HeaderRow}); sp.Weight != 650 {
		t.Errorf("a table's header weighs %v, not the theme's 650", sp.Weight)
	}
	if _, sp := lk.runLookOf(Attributes{Weight: 300}, ParagraphStyle{Row: HeaderRow}); sp.Weight != 300 {
		t.Errorf("a header's light text weighs %v", sp.Weight)
	}
	if f := lk.paraStyle(ParagraphStyle{Heading: 1}); f.Size != 30 || f.Weight != 800 {
		t.Errorf("heading font %+v", f)
	}
	if f := lk.paraStyle(ParagraphStyle{CodeBlock: true}); f != (text.Style{Family: "Menlo", Size: 8}) {
		t.Errorf("code block font %+v", f)
	}
	if left, right := lk.insets(ParagraphStyle{CodeBlock: true, Indent: 1}); left != 30 || right != 10 {
		t.Errorf("code block insets %v %v", left, right)
	}
}

// TestThemeChangeShows changes the window's theme: the text shows in its
// colors, and in its font's size, laid out anew.
func TestThemeChangeShows(t *testing.T) {
	doc := NewDocument(ParseMarkdown("# Title\n\nSome `code` and a [link](https://x)."))
	var ctx *ui.Context
	tt := ui.NewTester(func() {
		c := ui.Current()
		ctx = c
		ui.Column().Style(style.Width(style.Fill), style.Height(style.Fill)).Children(func() { Editor(doc) })
	}, 400, 200)
	shot := func() []byte {
		tt.Frame()
		return bytes.Clone(tt.Image().Pix)
	}
	before := shot()
	ctx.SetTheme(ui.DarkTheme())
	if bytes.Equal(shot(), before) {
		t.Error("the theme went dark, the text did not")
	}
	big := ui.LightTheme()
	big.FontSize = 20
	ctx.SetTheme(big)
	tt.Frame()
	boxes := doc.VisibleParagraphs()
	if len(boxes) < 2 || boxes[1].Height < 20 {
		t.Errorf("a theme of 20 DIPs lays the text out at %+v", boxes)
	}
	ctx.SetTheme(ui.LightTheme())
	if !bytes.Equal(shot(), before) {
		t.Error("back to the light theme, the text shows otherwise")
	}
}
