package richtext

import (
	"image/color"
	"image/png"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/transfer"
	"github.com/egoist/mygo/ui"
)

// shots is where the tests leave their pictures, when set.
var shots = os.Getenv("TABLE_SHOTS")

func shoot(t *testing.T, tt *ui.Tester, name string) {
	if shots == "" {
		return
	}
	f, err := os.Create(filepath.Join(shots, name+".png"))
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	if err := png.Encode(f, tt.Image()); err != nil {
		t.Fatal(err)
	}
}

const scheduleMD = "## Schedule\n\nBefore the table.\n\n" +
	"| Time | Talk | Notes |\n| ---: | --- | --- |\n" +
	"| 9:00 | Welcome & coffee | Badges at the **front desk**<br>Wi-Fi on the back |\n" +
	"| 9:30 | Keynote | Slides ![slides.pdf](app:file/slides.pdf) |\n\n" +
	"![Map](app:embed/map)\n\nAfter the table."

// sized gives the attachments sizes, as an app would: an embed a box as
// wide as the text, a file a chip.
func sized(t Text) Text {
	var paras []Paragraph
	for _, p := range t.Paragraphs() {
		for k, r := range p.Runs {
			if at := r.Attributes.Attachment; at != nil {
				a := *at
				if strings.HasPrefix(a.URL, "app:embed/") {
					a.Width, a.Height = 4000, 56
				} else {
					a.Width, a.Height = 92, 20
				}
				p.Runs[k].Attributes.Attachment = &a
			}
		}
		paras = append(paras, p)
	}
	return TextOf(paras...)
}

// tableCells returns the cells of each row, as the text says them.
func tableCells(t Text) [][]string {
	var out [][]string
	for _, p := range t.Paragraphs() {
		if p.Style.Row != NoRow {
			out = append(out, strings.Split(plainOf(p), "\t"))
		}
	}
	return out
}

func TestATableIsEditedAsCells(t *testing.T) {
	doc := NewDocument(sized(ParseMarkdown(scheduleMD)))
	tt := tableTester(t, doc, 900, 560)
	tt.Frame()
	shoot(t, tt, "table-light")

	// The rows' boxes, to click in their cells.
	var boxes []ParagraphBox
	for _, b := range doc.VisibleParagraphs() {
		if p := seqAt(doc.Text().seq(), b.Index); p.style.Row != NoRow {
			boxes = append(boxes, b)
		}
	}
	if len(boxes) != 3 {
		t.Fatalf("rows in view: %d, want 3", len(boxes))
	}
	// A click in the first body row's middle cell, right of its text in
	// its padding: the caret at the end of "Welcome & coffee".
	at := doc.Text().paraStart(boxes[1].Index) + len([]rune("9:00\tWelcome & coffee"))
	doc.SetSelection(at, at)
	tt.Frame()
	r, _ := doc.CaretRect()
	doc.SetSelection(0, 0)
	tt.Frame()
	tt.ClickAt(ui.Point{X: r.X + 4, Y: r.Y + r.H/2})
	tt.Type("!")
	if got := tableCells(doc.Text())[1][1]; got != "Welcome & coffee!" {
		t.Fatalf("typed in the cell clicked: %q", got)
	}

	// Tab: the end of the next cell.
	tt.Key(0, ui.KeyTab)
	tt.Type(" (ask)")
	if got := tableCells(doc.Text())[1][2]; !strings.HasSuffix(got, "Wi-Fi on the back (ask)") {
		t.Fatalf("Tab to the next cell: %q", got)
	}
	// Shift-Tab twice: the first cell.
	tt.Key(ui.Shift, ui.KeyTab)
	tt.Key(ui.Shift, ui.KeyTab)
	tt.Type("~")
	if got := tableCells(doc.Text())[1][0]; got != "9:00~" {
		t.Fatalf("Shift-Tab back: %q", got)
	}

	// Backspace at a cell's start and Delete at its end do nothing: the
	// cells never merge.
	before := doc.Text().Markdown()
	ps := doc.Text().paraStart(boxes[1].Index)
	start := ps + len([]rune("9:00~")) + 1 // after the first tab
	doc.SetSelection(start, start)
	tt.Frame()
	tt.Key(0, ui.KeyBackspace)
	if got := doc.Text().Markdown(); got != before {
		t.Fatalf("Backspace at a cell's start changed the table:\n%s", got)
	}
	if a, z := doc.Selection(); a != start || z != start {
		t.Fatalf("Backspace at a cell's start moved the caret to %d-%d, from %d", a, z, start)
	}
	doc.SetSelection(start-1, start-1)
	tt.Frame()
	tt.Key(0, ui.KeyDelete)
	if got := doc.Text().Markdown(); got != before {
		t.Fatalf("Delete at a cell's end changed the table:\n%s", got)
	}

	// Down from the header's first cell: the first body row's.
	hs := doc.Text().paraStart(boxes[0].Index)
	doc.SetSelection(hs+2, hs+2)
	tt.Frame()
	tt.Key(0, ui.KeyDown)
	tt.Type("^")
	if got := tableCells(doc.Text())[1][0]; !strings.Contains(got, "^") {
		t.Fatalf("Down from the header: %q", got)
	}
	// Down from a cell of one line in a row two lines tall (its Notes
	// cell breaks a line): the row below, not the room under the cell's
	// text; Up comes back.
	ts := doc.Text().paraStart(boxes[1].Index) + len([]rune("9:00^\tWel"))
	doc.SetSelection(ts, ts)
	tt.Frame()
	tt.Key(0, ui.KeyDown)
	tt.Type("~")
	if got := tableCells(doc.Text())[2][1]; !strings.Contains(got, "~") {
		t.Fatalf("Down from a short cell in a tall row: %q", tableCells(doc.Text()))
	}
	tt.Key(0, ui.KeyBackspace)
	tt.Key(0, ui.KeyUp)
	tt.Type("@")
	if got := tableCells(doc.Text())[1][1]; !strings.Contains(got, "@") {
		t.Fatalf("Up back to the tall row: %q", tableCells(doc.Text()))
	}
	tt.Key(0, ui.KeyBackspace)

	// A selection across cells, deleted: their text goes, the cells stay.
	rs := doc.Text().paraStart(boxes[2].Index)
	doc.SetSelection(rs+2, rs+len([]rune("9:30\tKey")))
	tt.Frame()
	tt.Key(0, ui.KeyBackspace)
	cells := tableCells(doc.Text())
	if len(cells[2]) != 3 || cells[2][0] != "9:" || cells[2][1] != "note" {
		t.Fatalf("deleted across cells: %q", cells[2])
	}

	// Tab in the last cell adds a row; Enter another; Enter on an empty
	// last row leaves the table.
	end := doc.Text().paraStart(boxes[2].Index) + seqAt(doc.Text().seq(), boxes[2].Index).n
	doc.SetSelection(end, end)
	tt.Frame()
	tt.Key(0, ui.KeyTab)
	tt.Type("10:30")
	tt.Key(0, ui.KeyEnter)
	tt.Key(0, ui.KeyEnter)
	tt.Type("Notes under the table")
	cells = tableCells(doc.Text())
	if len(cells) != 4 || cells[3][0] != "10:30" || len(cells[3]) != 3 {
		t.Fatalf("rows after Tab and Enter: %q", cells)
	}

	// An input method composing in a cell.
	doc.SetSelection(doc.Text().paraStart(boxes[2].Index)+2, doc.Text().paraStart(boxes[2].Index)+2)
	tt.Frame()
	tt.Compose("会", 1)
	tt.Frame()
	shoot(t, tt, "table-composing")
	tt.Compose("", 0)
	tt.Type("会议")
	if got := tableCells(doc.Text())[2][0]; got != "9:会议" {
		t.Fatalf("composed in a cell: %q", got)
	}
	tt.Frame()
	shoot(t, tt, "table-edited")
	md := doc.Text().Markdown()
	t.Logf("Markdown after the edits:\n%s", md)
	if !strings.Contains(md, "| 10:30 |  |  |\n\nNotes under the table") {
		t.Fatalf("written:\n%s", md)
	}

	// Undo takes each step back, to the table read.
	for doc.CanUndo() {
		doc.Undo()
	}
	if got := doc.Text().Markdown(); got != sized(ParseMarkdown(scheduleMD)).Markdown() {
		t.Fatalf("undone:\n%s", got)
	}
	shoot(t, tt, "table-undone")
}

// TestATableKeepsItsShape pastes into a table and deletes the empty
// paragraphs around it: the rows stay rows, as many cells as they were.
func TestATableKeepsItsShape(t *testing.T) {
	row := func(r TableRow, s string) Paragraph {
		return Paragraph{Style: ParagraphStyle{Row: r, Columns: "--"}, Runs: []Run{{Text: s}}}
	}
	empty := Paragraph{}
	doc := NewDocument(TextOf(empty, row(HeaderRow, "a\tb"), row(BodyRow, "1\t2"), empty))
	tt := tableTester(t, doc, 600, 300)
	tt.Frame()
	styles := func() (out []TableRow) {
		for _, p := range doc.Text().Paragraphs() {
			out = append(out, p.Style.Row)
		}
		return out
	}

	// Rich text pasted in a cell is its text: its paragraphs the cell's
	// lines, its tabs spaces, its formats kept.
	end := doc.Text().paraStart(2) + 1 // after "1"
	doc.SetSelection(end, end)
	tt.Frame()
	tt.SetClipboardData(transfer.New(transfer.NewItem(transfer.Bytes(transfer.HTML, []byte("<p><b>x</b></p><p>y\tz</p>")), transfer.Bytes(transfer.Text, []byte("x\ny\tz")))))
	tt.Key(ui.Cmd, ui.KeyV)
	if got := tableCells(doc.Text())[1]; len(got) != 2 || got[0] != "1x\u2028y z" || got[1] != "2" {
		t.Fatalf("pasted in a cell: %q", got)
	}
	if a := doc.Text().AttributesAt(end); a.Weight != 700 {
		t.Fatalf("the paste's bold: %+v", a)
	}
	// At a row's start, the row keeps its style.
	start := doc.Text().paraStart(2)
	doc.SetSelection(start, start)
	tt.Frame()
	tt.Key(ui.Cmd, ui.KeyV)
	if got := styles(); len(got) != 4 || got[2] != BodyRow {
		t.Fatalf("pasted at a row's start: %v", got)
	}

	// Backspace in the empty paragraph after the table takes it away.
	n := doc.Text().Len()
	doc.SetSelection(n, n)
	tt.Frame()
	tt.Key(0, ui.KeyBackspace)
	if got := styles(); len(got) != 3 || got[1] != HeaderRow || got[2] != BodyRow {
		t.Fatalf("Backspace after the table: %v", got)
	}
	// Backspace at the header's start takes the empty paragraph above.
	doc.SetSelection(1, 1)
	tt.Frame()
	tt.Key(0, ui.KeyBackspace)
	if got := styles(); len(got) != 2 || got[0] != HeaderRow || got[1] != BodyRow {
		t.Fatalf("Backspace at the header's start: %v", got)
	}
	if got := tableCells(doc.Text()); len(got[0]) != 2 || len(got[1]) != 2 {
		t.Fatalf("cells: %q", got)
	}
}

// A table looks as the theme says: the room above and below it, its
// cells' padding, its grid and its header's fill.
func TestATableLooksAsTheThemeSays(t *testing.T) {
	text := ParseMarkdown("Before.\n\n| a | b |\n| --- | --- |\n| 1 | 2 |\n\nAfter.")
	type drawn struct {
		above, rows, below, header float32
		fill, grid                 color.RGBA
	}
	draw := func(th *Theme) drawn {
		doc := NewDocument(text)
		tt := ui.NewTester(func() {
			ui.Column().Style(style.Width(style.Fill), style.Height(style.Fill)).Children(func() {
				EditorBase(doc, EditorOptions{FontSize: 10, Theme: th})
			})
		}, 300, 300)
		boxes := doc.VisibleParagraphs()
		if len(boxes) != 4 {
			t.Fatalf("%d paragraphs in view: %+v", len(boxes), boxes)
		}
		gap := func(i int) float32 { return boxes[i+1].Top - (boxes[i].Top + boxes[i].Height) }
		img := tt.Image()
		at := func(x, y float32) color.RGBA {
			s := float32(img.Bounds().Dx()) / 300
			return color.RGBAModel.Convert(img.At(int(x*s), int(y*s))).(color.RGBA)
		}
		h := boxes[1]
		return drawn{gap(0), gap(1), gap(2), h.Height, at(4, h.Top+h.Height/2), at(0.5, h.Top+h.Height/2)}
	}
	def := draw(nil)
	red, blue := style.RGB(220, 0, 0), style.RGB(0, 0, 220)
	got := draw(&Theme{TableSpacing: 2, TableCellPadding: [2]float32{0.6, 1.4}, TableHeaderBackground: red, TableBorder: blue})
	if !near(got.above-def.above, 14) || !near(got.below-def.below, 14) {
		t.Errorf("a TableSpacing of 2 ems against 0.6 at 10 DIPs: the room above went from %v to %v, below from %v to %v, want 14 more", def.above, got.above, def.below, got.below)
	}
	if got.rows != def.rows {
		t.Errorf("the room between the rows went from %v to %v", def.rows, got.rows)
	}
	if !near(got.header-def.header, 20) {
		t.Errorf("1.4 ems of padding down against 0.4: the header went from %v to %v tall, want 20 more", def.header, got.header)
	}
	if want := (color.RGBA{220, 0, 0, 255}); got.fill != want {
		t.Errorf("the header's fill is %v, want the theme's %v", got.fill, want)
	}
	if want := (color.RGBA{0, 0, 220, 255}); got.grid != want {
		t.Errorf("the grid is %v, want the theme's %v", got.grid, want)
	}
}

// tableDoc returns a document of a paragraph, a table of a header and two
// rows, and a paragraph, in an editor; the table's rows are paragraphs 1
// to 3.
func tableDoc(t *testing.T) (*Document, *ui.Tester) {
	t.Helper()
	doc := NewDocument(ParseMarkdown("Before.\n\n| a | b |\n| --- | --- |\n| 1 | 2 |\n| 3 | 4 |\n\nAfter."))
	tt := tableTester(t, doc, 600, 400)
	tt.Frame()
	if got := len(tableCells(doc.Text())); got != 3 {
		t.Fatalf("%d rows", got)
	}
	tt.ClickAt(ui.Point{X: 300, Y: 380}) // the keyboard's, below the text
	return doc, tt
}

// noRows fails if the text holds a row.
func noRows(t *testing.T, what string, text Text) {
	t.Helper()
	for _, p := range text.Paragraphs() {
		if p.Style.Row != NoRow {
			t.Fatalf("%s: %q is still a row: %q", what, plainOf(p), text.String())
		}
	}
}

// A table goes from the keyboard: select all and Delete, or Cut, or typing
// over it; its rows selected whole and deleted; or a header left alone
// and empty, which Enter makes a paragraph again. A selection within the
// table still keeps its cells.
func TestATableGoesFromTheKeyboard(t *testing.T) {
	for _, c := range []struct {
		name string
		keys func(tt *ui.Tester)
		want string
	}{
		{"select all, Delete", func(tt *ui.Tester) { tt.Key(ui.Cmd, ui.KeyA); tt.Key(0, ui.KeyBackspace) }, ""},
		{"select all, Cut", func(tt *ui.Tester) { tt.Key(ui.Cmd, ui.KeyA); tt.Key(ui.Cmd, ui.KeyX) }, ""},
		{"select all, type", func(tt *ui.Tester) { tt.Key(ui.Cmd, ui.KeyA); tt.Type("x") }, "x"},
	} {
		t.Run(c.name, func(t *testing.T) {
			doc, tt := tableDoc(t)
			c.keys(tt)
			if got := doc.Text().String(); got != c.want {
				t.Fatalf("left %q, want %q", got, c.want)
			}
			noRows(t, c.name, doc.Text())
		})
	}
	t.Run("a table alone, select all, Delete", func(t *testing.T) {
		doc := NewDocument(ParseMarkdown("| a | b |\n| --- | --- |\n| 1 | 2 |"))
		tt := tableTester(t, doc, 600, 400)
		tt.Frame()
		tt.ClickAt(ui.Point{X: 300, Y: 380})
		tt.Key(ui.Cmd, ui.KeyA)
		tt.Key(0, ui.KeyBackspace)
		if got := doc.Text().String(); got != "" {
			t.Fatalf("left %q", got)
		}
		noRows(t, "deleted", doc.Text())
	})
	t.Run("its rows selected whole, Delete", func(t *testing.T) {
		doc, tt := tableDoc(t)
		text := doc.Text()
		doc.SetSelection(text.paraStart(1), text.paraStart(4)) // the header's start to After's
		tt.Frame()
		tt.Key(0, ui.KeyBackspace)
		if got := doc.Text().String(); got != "Before.\nAfter." {
			t.Fatalf("left %q", got)
		}
		noRows(t, "deleted", doc.Text())
		doc.Undo()
		if got := len(tableCells(doc.Text())); got != 3 {
			t.Fatalf("undone: %d rows", got)
		}
	})
	t.Run("from within Before to within After, typing", func(t *testing.T) {
		doc, tt := tableDoc(t)
		text := doc.Text()
		doc.SetSelection(3, text.paraStart(4)+3)
		tt.Frame()
		tt.Type("x")
		if got := doc.Text().String(); got != "Befxer." {
			t.Fatalf("left %q", got)
		}
		noRows(t, "typed over", doc.Text())
	})
	t.Run("within it, Delete keeps the cells", func(t *testing.T) {
		doc, tt := tableDoc(t)
		text := doc.Text()
		doc.SetSelection(text.paraStart(2), text.paraStart(3)+1) // "1\t2\n3"
		tt.Frame()
		tt.Key(0, ui.KeyBackspace)
		if got := tableCells(doc.Text()); len(got) != 3 || strings.Join(got[1], "|") != "|" || strings.Join(got[2], "|") != "|4" {
			t.Fatalf("rows %q", got)
		}
	})
	t.Run("an empty header alone, Enter", func(t *testing.T) {
		doc := NewDocument(TextOf(para("Before."), rowPara(ParagraphStyle{Row: HeaderRow, Columns: "--"}, Run{Text: "\t"}), para("After.")))
		tt := tableTester(t, doc, 600, 400)
		tt.Frame()
		tt.ClickAt(ui.Point{X: 300, Y: 380})
		at := doc.Text().paraStart(1)
		doc.SetSelection(at, at)
		tt.Frame()
		tt.Key(0, ui.KeyEnter)
		if got := doc.Text().String(); got != "Before.\n\nAfter." {
			t.Fatalf("left %q", got)
		}
		noRows(t, "left", doc.Text())
	})
}

// A table that fits is as wide as its cells, not the editor: typing in a
// cell widens its column, not the others. Its columns are worked out once
// until a change touches the table, not at each keystroke elsewhere, and
// a long table's from its first rows only.
func TestATablesColumns(t *testing.T) {
	doc, tt := tableDoc(t)
	v := doc.shown
	if len(v.tables) != 1 {
		t.Fatalf("tables laid out: %+v", v.tables)
	}
	widths := v.tables[0].widths
	if sum := widths[0] + widths[1]; sum >= 500 {
		t.Errorf("a table of one-letter cells is %v wide", sum)
	}
	// Typing outside it keeps its columns, as worked out.
	at := doc.Text().Len()
	doc.SetSelection(at, at)
	tt.Frame()
	tt.Type(" More.")
	if len(v.tables) != 1 || &v.tables[0].widths[0] != &widths[0] {
		t.Errorf("typing after the table worked its columns out again")
	}
	// Typing in its first column widens that one.
	at = doc.Text().paraStart(2) + 1 // after "1"
	doc.SetSelection(at, at)
	tt.Frame()
	tt.Type(" and a longer cell")
	now := v.tables[0].widths
	if now[0] <= widths[0] || now[1] != widths[1] {
		t.Errorf("typing in the first column: widths %v, then %v", widths, now)
	}

	// The paragraph after it made a row joins it, and its columns are
	// worked out again with it.
	doc.Edit(func(e *Edit) {
		at := e.Text().paraStart(4)
		e.FormatParagraphs(at, at, func(s *ParagraphStyle) { s.Row, s.Columns = BodyRow, "--" })
	})
	tt.Frame()
	if len(v.tables) != 1 || v.tables[0].a != 1 || v.tables[0].z != 4 {
		t.Errorf("after a paragraph joined it: tables %+v, want rows 1-4", v.tables)
	}

	// Rows at another depth of quotation are another table.
	quoted := ParseMarkdown("| a | b |\n| --- | --- |\n| 1 | 2 |\n\n> | c |\n> | --- |\n> | 3 |")
	doc = NewDocument(quoted)
	tt = tableTester(t, doc, 600, 400)
	tt.Frame()
	if v := doc.shown; len(v.tables) != 2 || v.tables[0].z != 1 || v.tables[1].a != 2 {
		t.Errorf("tables %+v, want rows 0-1 and 2-3", v.tables)
	}
	// Each row finds its table's columns, asked for in any order.
	v = doc.shown
	for _, p := range []int{3, 0, 2, 1, 3} {
		ts := v.tableWidths(doc.Text(), p, v.width)
		if ts == nil || ts.a > p || p > ts.z {
			t.Errorf("row %d found the columns of %+v", p, ts)
		}
	}

	// A long table measures its first measuredRows rows.
	var md strings.Builder
	md.WriteString("| n | name |\n| --- | --- |\n")
	for i := range 300 {
		md.WriteString("| " + strings.Repeat("9", i%7+1) + " | row |\n")
	}
	doc = NewDocument(ParseMarkdown(md.String()))
	tt = tableTester(t, doc, 600, 400)
	tt.Frame()
	if v := doc.shown; len(v.natural) != measuredRows {
		t.Errorf("a table of 301 rows measured %d of them, want %d", len(v.natural), measuredRows)
	}
}

// tableTester shows an editor of doc in a window of w×h, with the focus.
func tableTester(t *testing.T, doc *Document, w, h float32) *ui.Tester {
	t.Helper()
	tt, _ := editorTester(t, doc, w, h)
	focusEditor(t, tt)
	return tt
}

// Pressing Enter with a selection touching a table keeps the table's
// cells and rows intact: inside a kept row it deletes the selected text
// and runs table Enter in one undo step; across a whole table it clears
// the row style instead of leaving empty header rows; across a paragraph
// into a table it splits the paragraph while preserving the table.
func TestTableEnterWithSelection(t *testing.T) {
	allParas := func(txt Text) []Paragraph {
		var out []Paragraph
		for _, p := range txt.Paragraphs() {
			out = append(out, p)
		}
		return out
	}

	t.Run("inside a body cell deletes selection and adds a row", func(t *testing.T) {
		doc := NewDocument(ParseMarkdown("| Time | Talk | Notes |\n| --- | --- | --- |\n| 9:00 | Welcome & coffee | Desk |"))
		tt := tableTester(t, doc, 600, 300)
		defer tt.Close()
		before := doc.Text().Markdown()
		p1 := doc.Text().paraStart(1)
		// Select "Welcome" in the middle cell.
		start := p1 + len("9:00\t")
		doc.SetSelection(start, start+len("Welcome"))
		tt.Frame()
		tt.Key(0, ui.KeyEnter)

		cells := tableCells(doc.Text())
		if len(cells) != 3 {
			t.Fatalf("rows after Enter in cell: %d (%q), want 3", len(cells), cells)
		}
		if len(cells[1]) != 3 || cells[1][0] != "9:00" || cells[1][1] != " & coffee" || cells[1][2] != "Desk" {
			t.Fatalf("edited row: %q", cells[1])
		}
		if len(cells[2]) != 3 || cells[2][0] != "" || cells[2][1] != "" || cells[2][2] != "" {
			t.Fatalf("added row: %q", cells[2])
		}
		if ps := allParas(doc.Text()); ps[0].Style.Row != HeaderRow || ps[1].Style.Row != BodyRow || ps[2].Style.Row != BodyRow {
			t.Fatalf("row styles: %v %v %v", ps[0].Style.Row, ps[1].Style.Row, ps[2].Style.Row)
		}
		// Caret is in the new row's first cell, and one Undo restores everything.
		tt.Type("10:00")
		if got := tableCells(doc.Text())[2][0]; got != "10:00" {
			t.Fatalf("typed in new row: %q", got)
		}
		doc.Undo()
		doc.Undo()
		if got := doc.Text().Markdown(); got != before {
			t.Fatalf("after single Undo of Enter:\n%s\nwant:\n%s", got, before)
		}
	})

	t.Run("inside header cell does not duplicate HeaderRow", func(t *testing.T) {
		doc := NewDocument(ParseMarkdown("| Time | Talk | Notes |\n| --- | --- | --- |\n| 9:00 | Keynote | Desk |"))
		tt := tableTester(t, doc, 600, 300)
		defer tt.Close()
		start := len("Time\t")
		doc.SetSelection(start, start+len("Talk"))
		tt.Frame()
		tt.Key(0, ui.KeyEnter)

		ps := allParas(doc.Text())
		if len(ps) != 3 {
			t.Fatalf("paragraphs: %d, want 3", len(ps))
		}
		if ps[0].Style.Row != HeaderRow || ps[1].Style.Row != BodyRow || ps[2].Style.Row != BodyRow {
			t.Fatalf("row styles: %v %v %v, want HeaderRow BodyRow BodyRow", ps[0].Style.Row, ps[1].Style.Row, ps[2].Style.Row)
		}
		cells := tableCells(doc.Text())
		if len(cells[0]) != 3 || cells[0][0] != "Time" || cells[0][1] != "" || cells[0][2] != "Notes" {
			t.Fatalf("header cells: %q", cells[0])
		}
		if len(cells[1]) != 3 || cells[1][0] != "" || cells[1][1] != "" || cells[1][2] != "" {
			t.Fatalf("inserted body row: %q", cells[1])
		}
	})

	t.Run("across cells keeps tabs and adds a row", func(t *testing.T) {
		doc := NewDocument(ParseMarkdown("| a | b | c |\n| --- | --- | --- |\n| 1 | 2 | 3 |"))
		tt := tableTester(t, doc, 600, 300)
		defer tt.Close()
		p1 := doc.Text().paraStart(1)
		doc.SetSelection(p1, p1+len("1\t2"))
		tt.Frame()
		tt.Key(0, ui.KeyEnter)

		cells := tableCells(doc.Text())
		if len(cells) != 3 {
			t.Fatalf("rows: %d (%q), want 3", len(cells), cells)
		}
		if len(cells[1]) != 3 || cells[1][0] != "" || cells[1][1] != "" || cells[1][2] != "3" {
			t.Fatalf("row 1 after cross-cell Enter: %q", cells[1])
		}
		if len(cells[2]) != 3 {
			t.Fatalf("added row: %q", cells[2])
		}
	})

	t.Run("all text of last row exits the table", func(t *testing.T) {
		doc := NewDocument(ParseMarkdown("| a | b |\n| --- | --- |\n| 1 | 2 |"))
		tt := tableTester(t, doc, 600, 300)
		defer tt.Close()
		p1 := doc.Text().paraStart(1)
		doc.SetSelection(p1, doc.Text().Len())
		tt.Frame()
		tt.Key(0, ui.KeyEnter)

		ps := allParas(doc.Text())
		if len(ps) != 2 || ps[0].Style.Row != HeaderRow || ps[1].Style.Row != NoRow {
			t.Fatalf("paragraphs after clearing last row with Enter: %+v", ps)
		}
		if got := plainOf(ps[1]); got != "" {
			t.Fatalf("exited paragraph text: %q, want empty", got)
		}
	})

	t.Run("select all on table alone leaves plain paragraphs", func(t *testing.T) {
		doc := NewDocument(ParseMarkdown("| a | b |\n| --- | --- |\n| 1 | 2 |"))
		tt := tableTester(t, doc, 600, 300)
		defer tt.Close()
		before := doc.Text().Markdown()
		tt.Key(ui.Cmd, ui.KeyA)
		tt.Key(0, ui.KeyEnter)

		if got := doc.Text().String(); got != "\n" {
			t.Fatalf("text after Cmd+A Enter: %q, want %q", got, "\n")
		}
		noRows(t, "Cmd+A Enter", doc.Text())
		doc.Undo()
		if got := doc.Text().Markdown(); got != before {
			t.Fatalf("after Undo:\n%s\nwant:\n%s", got, before)
		}
	})

	t.Run("whole table selected inside document leaves no rows", func(t *testing.T) {
		doc, tt := tableDoc(t)
		defer tt.Close()
		text := doc.Text()
		doc.SetSelection(text.paraStart(1), text.paraStart(4))
		tt.Frame()
		tt.Key(0, ui.KeyEnter)

		if got := doc.Text().String(); got != "Before.\n\nAfter." {
			t.Fatalf("left %q, want %q", got, "Before.\n\nAfter.")
		}
		noRows(t, "whole table Enter", doc.Text())
	})

	t.Run("from paragraph before into table splits paragraph and keeps table", func(t *testing.T) {
		doc, tt := tableDoc(t)
		defer tt.Close()
		text := doc.Text()
		// Select from "ore." in Before. through "a\tb" in header row.
		doc.SetSelection(3, text.paraStart(1)+len("a\tb"))
		tt.Frame()
		tt.Key(0, ui.KeyEnter)

		ps := allParas(doc.Text())
		if len(ps) != 6 {
			t.Fatalf("paragraphs: %d (%q), want 6", len(ps), doc.Text().String())
		}
		if ps[0].Style.Row != NoRow || plainOf(ps[0]) != "Bef" || ps[1].Style.Row != NoRow || plainOf(ps[1]) != "" {
			t.Fatalf("paragraphs before table: %q (%v), %q (%v)", plainOf(ps[0]), ps[0].Style.Row, plainOf(ps[1]), ps[1].Style.Row)
		}
		if cells := tableCells(doc.Text()); len(cells) != 3 || len(cells[0]) != 2 || cells[0][0] != "" || cells[0][1] != "" {
			t.Fatalf("table cells after cross-boundary Enter: %q", cells)
		}
	})

	t.Run("reversed selection from After into table keeps table intact", func(t *testing.T) {
		doc, tt := tableDoc(t)
		defer tt.Close()
		text := doc.Text()
		// Reversed: anchor in "After.", caret in "4" of last body row.
		doc.SetSelection(text.paraStart(4)+2, text.paraStart(3)+len("3\t"))
		tt.Frame()
		tt.Key(0, ui.KeyEnter)

		cells := tableCells(doc.Text())
		if len(cells) != 4 || len(cells[2]) != 2 || cells[2][0] != "3" || cells[2][1] != "" || len(cells[3]) != 2 {
			t.Fatalf("table cells: %q", cells)
		}
		ps := allParas(doc.Text())
		last := ps[len(ps)-1]
		if last.Style.Row != NoRow || plainOf(last) != "ter." {
			t.Fatalf("After paragraph: %q (row=%v), want %q (NoRow)", plainOf(last), last.Style.Row, "ter.")
		}
	})

	t.Run("bold selection in cell does not carry bold typing into new row", func(t *testing.T) {
		doc := NewDocument(ParseMarkdown("| a | b |\n| --- | --- |\n| **bold** | ok |"))
		tt := tableTester(t, doc, 600, 300)
		defer tt.Close()
		p1 := doc.Text().paraStart(1)
		doc.SetSelection(p1, p1+len("bold"))
		tt.Frame()
		tt.Key(0, ui.KeyEnter)
		tt.Type("plain")

		p2 := doc.Text().paraStart(2)
		if w := doc.Text().AttributesAt(p2).Weight; w != 0 {
			t.Fatalf("new row typing weight = %d, want 0", w)
		}
	})

	t.Run("selecting only cell separator still adds a row", func(t *testing.T) {
		doc := NewDocument(ParseMarkdown("| a | b |\n| --- | --- |\n| 1 | 2 |"))
		tt := tableTester(t, doc, 600, 300)
		defer tt.Close()
		doc.SetSelection(1, 2) // the tab in "a\tb"
		tt.Frame()
		tt.Key(0, ui.KeyEnter)

		cells := tableCells(doc.Text())
		if len(cells) != 3 || cells[0][0] != "a" || cells[0][1] != "b" || len(cells[1]) != 2 || cells[2][0] != "1" {
			t.Fatalf("cells after Enter on tab: %q", cells)
		}
	})

	t.Run("from empty paragraph above table into header does not split header", func(t *testing.T) {
		doc := NewDocument(TextOf(
			Paragraph{},
			rowPara(ParagraphStyle{Row: HeaderRow, Columns: "--"}, Run{Text: "a\tb"}),
			rowPara(ParagraphStyle{Row: BodyRow, Columns: "--"}, Run{Text: "1\t2"}),
		))
		tt := tableTester(t, doc, 600, 300)
		defer tt.Close()
		doc.SetSelection(0, 2) // "\na"
		tt.Frame()
		tt.Key(0, ui.KeyEnter)

		ps := allParas(doc.Text())
		if len(ps) != 3 || ps[0].Style.Row != HeaderRow || ps[1].Style.Row != BodyRow || ps[2].Style.Row != BodyRow {
			t.Fatalf("row styles after empty+header Enter: %v", []TableRow{ps[0].Style.Row, ps[1].Style.Row, ps[2].Style.Row})
		}
		if cells := tableCells(doc.Text()); len(cells) != 3 || len(cells[0]) != 2 || cells[0][1] != "b" || len(cells[1]) != 2 {
			t.Fatalf("table cells: %q", cells)
		}
	})

	t.Run("select all on paragraph followed by table leaves plain paragraphs", func(t *testing.T) {
		doc := NewDocument(ParseMarkdown("Before.\n\n| a | b |\n| --- | --- |\n| 1 | 2 |"))
		tt := tableTester(t, doc, 600, 300)
		defer tt.Close()
		tt.Key(ui.Cmd, ui.KeyA)
		tt.Key(0, ui.KeyEnter)

		if got := doc.Text().String(); got != "\n" {
			t.Fatalf("text after Cmd+A Enter: %q, want %q", got, "\n")
		}
		noRows(t, "Cmd+A Enter", doc.Text())
	})

	t.Run("select all on paragraph followed by table and Backspace leaves no rows", func(t *testing.T) {
		doc := NewDocument(ParseMarkdown("Before.\n\n| a | b |\n| --- | --- |\n| 1 | 2 |"))
		tt := tableTester(t, doc, 600, 300)
		defer tt.Close()
		tt.Key(ui.Cmd, ui.KeyA)
		tt.Key(0, ui.KeyBackspace)

		if got := doc.Text().String(); got != "" {
			t.Fatalf("text after Cmd+A Backspace: %q, want empty", got)
		}
		noRows(t, "Cmd+A Backspace", doc.Text())
	})

	t.Run("from paragraph start through whole table leaves plain paragraphs before After", func(t *testing.T) {
		doc, tt := tableDoc(t)
		defer tt.Close()
		text := doc.Text()
		endOfTable := text.paraStart(3) + len("3\t4")
		doc.SetSelection(0, endOfTable)
		tt.Frame()
		tt.Key(0, ui.KeyEnter)

		if got := doc.Text().String(); got != "\n\nAfter." {
			t.Fatalf("left %q, want %q", got, "\n\nAfter.")
		}
		noRows(t, "0..endOfTable Enter", doc.Text())
	})
}

// Editing across an empty paragraph adjacent to a table must never merge
// surrounding text or another table into a kept row, and typing or pasting
// over a leading empty paragraph into a kept row must sanitize cell text
// instead of injecting raw tabs/newlines or overwriting the row's style.
func TestTableEmptyParagraphBoundaryEdits(t *testing.T) {
	row := func(r TableRow, s string) Paragraph {
		return Paragraph{Style: ParagraphStyle{Row: r, Columns: "--"}, Runs: []Run{{Text: s}}}
	}
	allParas := func(txt Text) []Paragraph {
		var out []Paragraph
		for _, p := range txt.Paragraphs() {
			out = append(out, p)
		}
		return out
	}

	t.Run("delete from paragraph before empty line into header keeps table", func(t *testing.T) {
		doc := NewDocument(TextOf(
			para("Before."),
			Paragraph{},
			row(HeaderRow, "a\tb"),
			row(BodyRow, "1\t2"),
		))
		tt := tableTester(t, doc, 600, 300)
		defer tt.Close()
		// Select "ore.\n\na" from Before. across the empty paragraph into header cell "a".
		doc.SetSelection(3, doc.Text().paraStart(2)+1)
		tt.Frame()
		tt.Key(0, ui.KeyBackspace)

		ps := allParas(doc.Text())
		if len(ps) != 3 {
			t.Fatalf("paragraphs: %d (%q), want 3", len(ps), doc.Text().String())
		}
		if ps[0].Style.Row != NoRow || plainOf(ps[0]) != "Bef" {
			t.Fatalf("p0 = %q (row=%v), want %q (NoRow)", plainOf(ps[0]), ps[0].Style.Row, "Bef")
		}
		if ps[1].Style.Row != HeaderRow || ps[2].Style.Row != BodyRow {
			t.Fatalf("table row styles = [%v, %v], want [HeaderRow, BodyRow]", ps[1].Style.Row, ps[2].Style.Row)
		}
		if cells := tableCells(doc.Text()); len(cells) != 2 || len(cells[0]) != 2 || cells[0][0] != "" || cells[0][1] != "b" {
			t.Fatalf("cells = %q, want [[ b] [1 2]]", cells)
		}
	})

	t.Run("delete from end of Before across empty line to header start keeps header", func(t *testing.T) {
		doc := NewDocument(TextOf(
			para("Before."),
			Paragraph{},
			row(HeaderRow, "a\tb"),
			row(BodyRow, "1\t2"),
		))
		tt := tableTester(t, doc, 600, 300)
		defer tt.Close()
		// Select "\n\n" between "Before." and "a\tb".
		doc.SetSelection(len("Before."), doc.Text().paraStart(2))
		tt.Frame()
		tt.Key(0, ui.KeyBackspace)

		ps := allParas(doc.Text())
		if len(ps) != 3 {
			t.Fatalf("paragraphs: %d (%q), want 3", len(ps), doc.Text().String())
		}
		if ps[0].Style.Row != NoRow || plainOf(ps[0]) != "Before." {
			t.Fatalf("p0 = %q (row=%v), want %q (NoRow)", plainOf(ps[0]), ps[0].Style.Row, "Before.")
		}
		if ps[1].Style.Row != HeaderRow || plainOf(ps[1]) != "a\tb" {
			t.Fatalf("p1 = %q (row=%v), want %q (HeaderRow)", plainOf(ps[1]), ps[1].Style.Row, "a\tb")
		}
	})

	t.Run("delete from table across empty line into After keeps After outside table", func(t *testing.T) {
		doc := NewDocument(TextOf(
			row(HeaderRow, "a\tb"),
			row(BodyRow, "1\t2"),
			Paragraph{},
			para("After."),
		))
		tt := tableTester(t, doc, 600, 300)
		defer tt.Close()
		// Select "2\n\nAf" from BodyRow across the empty paragraph into "After.".
		start := doc.Text().paraStart(1) + len("1\t")
		end := doc.Text().paraStart(3) + 2
		doc.SetSelection(start, end)
		tt.Frame()
		tt.Key(0, ui.KeyBackspace)

		ps := allParas(doc.Text())
		if len(ps) != 3 {
			t.Fatalf("paragraphs: %d (%q), want 3", len(ps), doc.Text().String())
		}
		if ps[0].Style.Row != HeaderRow || ps[1].Style.Row != BodyRow {
			t.Fatalf("table row styles = [%v, %v], want [HeaderRow, BodyRow]", ps[0].Style.Row, ps[1].Style.Row)
		}
		if cells := tableCells(doc.Text()); len(cells) != 2 || len(cells[1]) != 2 || cells[1][0] != "1" || cells[1][1] != "" {
			t.Fatalf("cells = %q, want [[a b] [1 ]]", cells)
		}
		if ps[2].Style.Row != NoRow || plainOf(ps[2]) != "ter." {
			t.Fatalf("p2 = %q (row=%v), want %q (NoRow)", plainOf(ps[2]), ps[2].Style.Row, "ter.")
		}
	})

	t.Run("delete from table across empty line to start of After keeps After outside table", func(t *testing.T) {
		doc := NewDocument(TextOf(
			row(HeaderRow, "a\tb"),
			row(BodyRow, "1\t2"),
			Paragraph{},
			para("After."),
		))
		tt := tableTester(t, doc, 600, 300)
		defer tt.Close()
		// Select "2\n\n" up to the start of "After.".
		start := doc.Text().paraStart(1) + len("1\t")
		end := doc.Text().paraStart(3)
		doc.SetSelection(start, end)
		tt.Frame()
		tt.Key(0, ui.KeyBackspace)

		ps := allParas(doc.Text())
		if len(ps) != 3 {
			t.Fatalf("paragraphs: %d (%q), want 3", len(ps), doc.Text().String())
		}
		if cells := tableCells(doc.Text()); len(cells) != 2 || cells[1][1] != "" {
			t.Fatalf("cells = %q, want [[a b] [1 ]]", cells)
		}
		if ps[2].Style.Row != NoRow || plainOf(ps[2]) != "After." {
			t.Fatalf("p2 = %q (row=%v), want %q (NoRow)", plainOf(ps[2]), ps[2].Style.Row, "After.")
		}
	})

	t.Run("delete across empty line between two tables keeps both tables separate", func(t *testing.T) {
		doc := NewDocument(TextOf(
			row(HeaderRow, "a\tb"),
			row(BodyRow, "1\t2"),
			Paragraph{},
			row(HeaderRow, "x\ty"),
			row(BodyRow, "3\t4"),
		))
		tt := tableTester(t, doc, 600, 300)
		defer tt.Close()
		// Select from "2" in table 1 across the empty paragraph through "x" in table 2.
		start := doc.Text().paraStart(1) + len("1\t")
		end := doc.Text().paraStart(3) + 1
		doc.SetSelection(start, end)
		tt.Frame()
		tt.Key(0, ui.KeyBackspace)

		ps := allParas(doc.Text())
		if len(ps) != 5 {
			t.Fatalf("paragraphs: %d (%q), want 5", len(ps), doc.Text().String())
		}
		if ps[0].Style.Row != HeaderRow || ps[1].Style.Row != BodyRow ||
			ps[2].Style.Row != NoRow || plainOf(ps[2]) != "" ||
			ps[3].Style.Row != HeaderRow || ps[4].Style.Row != BodyRow {
			t.Fatalf("styles = [%v %v %v %v %v], text=%q",
				ps[0].Style.Row, ps[1].Style.Row, ps[2].Style.Row, ps[3].Style.Row, ps[4].Style.Row, doc.Text().String())
		}
		cells := tableCells(doc.Text())
		if len(cells) != 4 || len(cells[1]) != 2 || cells[1][1] != "" || len(cells[2]) != 2 || cells[2][0] != "" || cells[2][1] != "y" {
			t.Fatalf("cells = %q", cells)
		}
	})

	t.Run("delete across multiple empty lines before and after table keeps structure", func(t *testing.T) {
		doc := NewDocument(TextOf(
			para("Before."),
			Paragraph{},
			Paragraph{},
			row(HeaderRow, "a\tb"),
			row(BodyRow, "1\t2"),
			Paragraph{},
			Paragraph{},
			para("After."),
		))
		tt := tableTester(t, doc, 600, 300)
		defer tt.Close()

		// Bridge before table across two empty lines.
		doc.SetSelection(3, doc.Text().paraStart(3)+1)
		tt.Frame()
		tt.Key(0, ui.KeyBackspace)
		ps := allParas(doc.Text())
		if len(ps) != 6 || ps[0].Style.Row != NoRow || plainOf(ps[0]) != "Bef" || ps[1].Style.Row != HeaderRow {
			t.Fatalf("after before-bridge: len=%d text=%q", len(ps), doc.Text().String())
		}

		// Bridge after table across two empty lines.
		start := doc.Text().paraStart(2) + len("1\t")
		end := doc.Text().paraStart(5) + 2
		doc.SetSelection(start, end)
		tt.Frame()
		tt.Key(0, ui.KeyBackspace)
		ps = allParas(doc.Text())
		if len(ps) != 4 || ps[1].Style.Row != HeaderRow || ps[2].Style.Row != BodyRow || ps[3].Style.Row != NoRow || plainOf(ps[3]) != "ter." {
			t.Fatalf("after after-bridge: len=%d text=%q", len(ps), doc.Text().String())
		}
	})

	t.Run("paste plain text with tabs and newlines over leading empty para into header stays in cell", func(t *testing.T) {
		doc := NewDocument(TextOf(
			Paragraph{},
			row(HeaderRow, "a\tb"),
			row(BodyRow, "1\t2"),
		))
		tt := tableTester(t, doc, 600, 300)
		defer tt.Close()
		doc.SetSelection(0, 2) // "\na"
		tt.Frame()
		tt.SetClipboardData(transfer.New(transfer.NewItem(transfer.Bytes(transfer.Text, []byte("x\ty\nz")))))
		tt.Key(ui.Cmd, ui.KeyV)

		ps := allParas(doc.Text())
		if len(ps) != 2 || ps[0].Style.Row != HeaderRow || ps[1].Style.Row != BodyRow {
			t.Fatalf("paragraphs after plain paste: len=%d styles=[%v,%v] text=%q", len(ps), ps[0].Style.Row, ps[len(ps)-1].Style.Row, doc.Text().String())
		}
		if cells := tableCells(doc.Text()); len(cells) != 2 || len(cells[0]) != 2 || cells[0][0] != "x y\u2028z" || cells[0][1] != "b" {
			t.Fatalf("cells after plain paste = %q, want [[x y\\u2028z b] [1 2]]", cells)
		}
	})

	t.Run("paste rich HTML over leading empty para into header keeps header row style", func(t *testing.T) {
		doc := NewDocument(TextOf(
			Paragraph{},
			row(HeaderRow, "a\tb"),
			row(BodyRow, "1\t2"),
		))
		tt := tableTester(t, doc, 600, 300)
		defer tt.Close()
		doc.SetSelection(0, 2) // "\na"
		tt.Frame()
		tt.SetClipboardData(transfer.New(transfer.NewItem(
			transfer.Bytes(transfer.HTML, []byte("<p><b>x</b></p><p>y\tz</p>")),
			transfer.Bytes(transfer.Text, []byte("x\ny\tz")),
		)))
		tt.Key(ui.Cmd, ui.KeyV)

		ps := allParas(doc.Text())
		if len(ps) != 2 || ps[0].Style.Row != HeaderRow || ps[1].Style.Row != BodyRow {
			t.Fatalf("paragraphs after HTML paste: len=%d text=%q", len(ps), doc.Text().String())
		}
		if cells := tableCells(doc.Text()); len(cells) != 2 || len(cells[0]) != 2 || cells[0][0] != "x\u2028y z" || cells[0][1] != "b" {
			t.Fatalf("cells after HTML paste = %q, want [[x\\u2028y z b] [1 2]]", cells)
		}
		if a := doc.Text().AttributesAt(0); a.Weight != 700 {
			t.Fatalf("pasted bold attribute lost: %+v", a)
		}
	})

	t.Run("paste single-paragraph rich HTML over leading empty para into header keeps header style", func(t *testing.T) {
		doc := NewDocument(TextOf(
			Paragraph{},
			row(HeaderRow, "a\tb"),
			row(BodyRow, "1\t2"),
		))
		tt := tableTester(t, doc, 600, 300)
		defer tt.Close()
		doc.SetSelection(0, 2) // "\na"
		tt.Frame()
		tt.SetClipboardData(transfer.New(transfer.NewItem(
			transfer.Bytes(transfer.HTML, []byte("<p><b>hello</b></p>")),
			transfer.Bytes(transfer.Text, []byte("hello")),
		)))
		tt.Key(ui.Cmd, ui.KeyV)

		ps := allParas(doc.Text())
		if len(ps) != 2 || ps[0].Style.Row != HeaderRow || ps[1].Style.Row != BodyRow {
			t.Fatalf("paragraphs after single-para HTML paste: len=%d styles=[%v,%v] text=%q", len(ps), ps[0].Style.Row, ps[len(ps)-1].Style.Row, doc.Text().String())
		}
		if cells := tableCells(doc.Text()); len(cells) != 2 || len(cells[0]) != 2 || cells[0][0] != "hello" || cells[0][1] != "b" {
			t.Fatalf("cells after single-para HTML paste = %q, want [[hello b] [1 2]]", cells)
		}
	})

	t.Run("standalone Backspace still deletes empty paragraphs adjacent to table", func(t *testing.T) {
		doc := NewDocument(TextOf(
			para("Before."),
			Paragraph{},
			row(HeaderRow, "a\tb"),
			row(BodyRow, "1\t2"),
			Paragraph{},
			para("After."),
		))
		tt := tableTester(t, doc, 600, 300)
		defer tt.Close()

		// Backspace in empty paragraph after table (between BodyRow and After.).
		afterEmpty := doc.Text().paraStart(4)
		doc.SetSelection(afterEmpty, afterEmpty)
		tt.Frame()
		tt.Key(0, ui.KeyBackspace)
		ps := allParas(doc.Text())
		if len(ps) != 5 || ps[3].Style.Row != BodyRow || ps[4].Style.Row != NoRow || plainOf(ps[4]) != "After." {
			t.Fatalf("after Backspace below table: len=%d text=%q", len(ps), doc.Text().String())
		}

		// Backspace at HeaderRow start deletes the empty paragraph between Before. and table.
		headerStart := doc.Text().paraStart(2)
		doc.SetSelection(headerStart, headerStart)
		tt.Frame()
		tt.Key(0, ui.KeyBackspace)
		ps = allParas(doc.Text())
		if len(ps) != 4 || ps[0].Style.Row != NoRow || plainOf(ps[0]) != "Before." || ps[1].Style.Row != HeaderRow || ps[2].Style.Row != BodyRow || ps[3].Style.Row != NoRow {
			t.Fatalf("after Backspace above table: len=%d text=%q", len(ps), doc.Text().String())
		}
	})
}
