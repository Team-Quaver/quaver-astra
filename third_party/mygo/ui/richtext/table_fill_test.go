package richtext

import "testing"

// With TableFill, a table of short cells spans the editor's width, its
// columns sharing the room in proportion to their widths; without it, it
// stays as wide as its cells.
func TestATableFillsTheWidthWithTableFill(t *testing.T) {
	md := "| a | longer header |\n| --- | --- |\n| 1 | 2 |"
	widths := func(width float32, fill bool) [2]float32 {
		t.Helper()
		doc := NewDocument(ParseMarkdown(md))
		tt, _ := editorTester(t, doc, width, 400, EditorOptions{Theme: &Theme{TableFill: fill}})
		defer tt.Close()
		tt.Frame()
		v := doc.shown
		if len(v.tables) != 1 || len(v.tables[0].widths) != 2 {
			t.Fatalf("tables laid out: %+v", v.tables)
		}
		w := v.tables[0].widths
		sum := w[0] + w[1]
		avail := v.width - 1
		if fill && (sum < avail-0.5 || sum > avail+0.5) {
			t.Errorf("columns span %v, want %v", sum, avail)
		}
		return [2]float32(w)
	}
	plain, filled := widths(600, false), widths(600, true)
	if plain[0] >= filled[0] || plain[1] >= filled[1] {
		t.Errorf("columns did not grow: %v to %v", plain, filled)
	}
	want := (filled[0] + filled[1]) * plain[0] / (plain[0] + plain[1])
	if filled[0] < want-0.5 || filled[0] > want+0.5 {
		t.Errorf("first column is %v wide, want %v", filled[0], want)
	}
	if a, b := widths(90, false), widths(90, true); a != b {
		t.Errorf("TableFill changed a wrapping table from %v to %v", a, b)
	}
}

// A table in a list's item or a quotation fits in the room its rows are
// laid out in, past the indentation and the bar, and TableFill spans that
// room, not the editor's.
func TestAnIndentedTableFitsItsRoom(t *testing.T) {
	for _, md := range []string{
		"- item\n\n  | a | b |\n  | --- | --- |\n  | this cell is long enough to wrap in a narrow editor, it goes on | 2 |",
		"> | a | b |\n> | --- | --- |\n> | this cell is long enough to wrap in a narrow editor, it goes on | 2 |",
	} {
		for _, fill := range []bool{false, true} {
			for _, width := range []float32{600, 240} {
				doc := NewDocument(ParseMarkdown(md))
				tt, _ := editorTester(t, doc, width, 400, EditorOptions{Theme: &Theme{TableFill: fill}})
				tt.Frame()
				v := doc.shown
				p := v.text.ParagraphCount() - 1
				st := seqAt(v.text.seq(), p).style
				if st.Row == NoRow {
					t.Fatalf("%q: paragraph %d is not a row: %+v", md, p, st)
				}
				left, right := v.look.insets(st)
				if left == 0 {
					t.Fatalf("%q: the table is not indented: %+v", md, st)
				}
				room := v.width - left - right - 1
				ts := v.tableWidths(v.text, p, v.width)
				var sum float32
				for _, w := range ts.widths {
					sum += w
				}
				if sum > room+0.5 {
					t.Errorf("%q, fill %v, %v wide: columns span %v, past the room of %v", md, fill, width, sum, room)
				}
				if (fill || width < 300) && sum < room-0.5 {
					t.Errorf("%q, fill %v, %v wide: columns span %v, want the room of %v", md, fill, width, sum, room)
				}
				tt.Close()
			}
		}
	}
}
