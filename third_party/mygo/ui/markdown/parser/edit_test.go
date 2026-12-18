package parser

import (
	"fmt"
	"math/rand/v2"
	"runtime"
	"strings"
	"testing"
	"unicode/utf8"
)

// TestEditKeepsTailInlines checks that incremental edits that resync a
// later block keep the inlines and offsets a parse of the whole source
// gives, including when a reference definition comes or goes.
func TestEditKeepsTailInlines(t *testing.T) {
	src := "first [docs] **bold**\n\n" +
		"[docs]: /one\n\n" +
		"# middle\n\n" +
		"tail [docs] *emphasis*\n\n" +
		"last line\n"
	const tail = "tail [docs] *emphasis*"
	for _, c := range []struct {
		name, from, text string
		length           int
		preserve         bool
	}{
		{"insert", "middle", "X", 0, true},
		{"replace", "middle", "middles", len("middle"), true},
		{"delete", "m", "", 1, true},
		{"same length", "middle", "Middle", len("middle"), true},
		{"add definition", "last line", "[docs]: /two\n\nlast line", len("last line"), false},
		{"change definition", "/one", "/changed", len("/one"), false},
	} {
		t.Run(c.name, func(t *testing.T) {
			from := strings.Index(src, c.from)
			if from < 0 {
				t.Fatalf("%q is not in the source", c.from)
			}
			to := from + c.length
			next := src[:from] + c.text + src[to:]
			d := New(Default)
			d.Set(src)
			inlinesAll(d)
			rev := uint32(0)
			if c.preserve {
				rev = d.Block(blockWithText(d, tail)).Revision()
			}
			d.Edit(from, to, c.text)
			if d.Source() != next {
				t.Fatalf("source = %q, want %q", d.Source(), next)
			}
			fresh := Parse(next)
			if c.preserve {
				if got := d.Block(blockWithText(d, tail)).Revision(); got != rev {
					t.Errorf("resynced tail was parsed again: revision %d, want %d", got, rev)
				}
			}
			got, want := dumpEditedDocument(d), dumpEditedDocument(fresh)
			if got != want {
				t.Errorf("edited document:\n%s\nwhole parse:\n%s", got, want)
			}
		})
	}
}

func blockWithText(d *Document, text string) int {
	for i := range d.Children(0) {
		if d.LineCount(i) > 0 {
			line, _ := d.Line(i, 0)
			if line == text {
				return i
			}
		}
	}
	return -1
}

// TestEditWorkScalesWithTail checks that editing near the end does not
// copy all the segments and inlines of the document before the edit.
func TestEditWorkScalesWithTail(t *testing.T) {
	editBytes := func(src string) uint64 {
		var before, after runtime.MemStats
		d := New(Default)
		d.Set(src)
		inlinesAll(d)
		at := strings.Index(src, "two")
		runtime.ReadMemStats(&before)
		d.Edit(at, at, "x")
		inlinesAll(d)
		runtime.ReadMemStats(&after)
		return after.TotalAlloc - before.TotalAlloc
	}
	many, few := editSources(2000)
	if len(many) != len(few) {
		t.Fatalf("sources differ in length: %d and %d", len(many), len(few))
	}
	withManySegs, withFewSegs := editBytes(many), editBytes(few)
	if withManySegs > withFewSegs*2 {
		t.Errorf("prefix of many segments: %d B, of few segments: %d B", withManySegs, withFewSegs)
	}
}

// editSources gives two sources of the same length: the first has many
// segments before the edit, the second has one long line instead.
func editSources(n int) (string, string) {
	tail := "one\n\ntwo\n\ntail [docs]\n\n[docs]: /u\n"
	return strings.Repeat("a\n", n) + "\n" + tail,
		strings.Repeat("a", 2*n-1) + "\n\n" + tail
}

func dumpEditedDocument(d *Document) string {
	var out strings.Builder
	for i := 1; i < d.Len(); i++ {
		b := d.Block(i)
		fmt.Fprintf(&out, "%d %v [%d,%d) parent %d next %d\n", i, b.Kind, b.Start, b.End, b.Parent, b.Next)
		for k := 0; k < d.LineCount(i); k++ {
			line, at := d.Line(i, k)
			if got := d.Source()[at : at+len(line)]; got != line {
				fmt.Fprintf(&out, "  line %d %q at %d is %q\n", k, line, at, got)
			} else {
				fmt.Fprintf(&out, "  line %d %q at %d\n", k, line, at)
			}
		}
		for _, in := range d.Inlines(i) {
			fmt.Fprintf(&out, "  %v %q %q [%d,%d) next %d\n", in.Kind, in.Text, in.Dest, in.Start, in.End, in.Next)
		}
	}
	return out.String()
}

// A table reparses as a whole. Looking up cells in reverse order must
// still reuse unchanged cells and reparse the edited one.
func TestEditTableInlineReuse(t *testing.T) {
	const header = "| Label | Value |\n| --- | --- |\n"
	const row = "| **键** | [item](url) |\n"
	src := header + strings.Repeat(row, 60)
	d := Parse(src)
	inlinesAll(d)
	revs := make([]uint32, d.Len())
	for i := range revs {
		revs[i] = d.Block(i).Revision()
	}
	at := len(header) + 30*len(row) + strings.Index(row, "item")
	d.Edit(at, at+4, "next")
	for k := 1; k < len(d.oldInl); k++ {
		if d.oldInl[k-1].at > d.oldInl[k].at {
			t.Fatal("saved inlines are not in source order")
		}
	}
	if d.Len() != len(revs) {
		t.Fatal("cell edit changed block count")
	}
	reused := 0
	for i := d.Len() - 1; i > 0; i-- {
		b := d.Block(i)
		if b.Kind != TableCell {
			continue
		}
		d.Inlines(i)
		if b.Start <= at && at < b.End {
			if b.Revision() == revs[i] {
				t.Fatal("reused edited cell")
			}
		} else if b.Revision() == revs[i] {
			reused++
		}
	}
	if reused < 119 {
		t.Errorf("reused only %d cells", reused)
	}
	if dumpEditedDocument(d) != dumpEditedDocument(Parse(src[:at]+"next"+src[at+4:])) {
		t.Fatal("cell edit differs from full parse")
	}
}

func TestEditTableRowFastPathAndFallback(t *testing.T) {
	base := "intro [ref]\n\n" +
		"| A | B | C |\n" +
		"| --- | :---: | ---: |\n" +
		"| r1a | **r1b** | r1c |\n" +
		"| r2a | a\\|b | r2c |\n" +
		"| r3a | | r3c |\n\n" +
		"after [ref] *ok*\n\n" +
		"[ref]: https://example.com\n"

	cases := []struct {
		name string
		find string
		repl string
	}{
		{"grow middle cell", "r2a", "row2alpha"},
		{"shrink middle cell", "r1b", "b"},
		{"same length last row", "r3c", "R3C"},
		{"grow last row", "r3a", "row3alpha"},
		{"edit escaped pipe", "a\\|b", "x\\|y"},
		{"unescape pipe", "a\\|b", "a|b"},
		{"empty a cell", "r2c", ""},
		{"fill empty cell", "| | r3c", "| filled | r3c"},
		{"turn row into heading", "| r2a", "# r2a"},
		{"turn row into quote", "| r2a", "> r2a"},
		{"turn row into fence", "| r2a", "``` r2a"},
		{"turn row into list", "| r2a", "- r2a"},
		{"turn row into thematic break", "| r2a | a\\|b | r2c |", "---"},
		{"blank out row", "| r2a | a\\|b | r2c |", "   "},
		{"indent row 4 spaces", "| r2a", "    | r2a"},
		{"insert newline in row", "r2a", "r2\na"},
		{"edit header row", "| A |", "| Alpha |"},
		{"edit delimiter row", ":---:", "---"},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			from := strings.Index(base, tc.find)
			if from < 0 {
				t.Fatalf("%q not found", tc.find)
			}
			to := from + len(tc.find)
			next := base[:from] + tc.repl + base[to:]

			d := Parse(base)
			inlinesAll(d)
			d.Edit(from, to, tc.repl)

			fresh := Parse(next)
			if got, want := dumpEditedDocument(d), dumpEditedDocument(fresh); got != want {
				t.Fatalf("mismatch after %s:\ngot:\n%s\nwant:\n%s", tc.name, got, want)
			}
		})
	}
}

func TestEditTableRowDifferentialRandomized(t *testing.T) {
	src := "before [x]\n\n" +
		"| H1 | H2 | H3 |\n" +
		"| --- | --- | --- |\n" +
		"| a1 | **b1** | c1 |\n" +
		"| a2 | b2 | [x] |\n" +
		"| a3 | b3 | c3 |\n\n" +
		"tail [x]\n\n" +
		"[x]: /url\n"

	d := Parse(src)
	inlinesAll(d)
	rng := rand.New(rand.NewPCG(20261214, 9999))
	tokens := []string{"x", "yy", "", " ", "|", "\\|", "*", "#", ">", "-", "`", "\n", "a|b", "[x]"}

	for step := range 300 {
		cur := d.Source()
		if len(cur) == 0 {
			break
		}
		from := rng.IntN(len(cur) + 1)
		to := from + rng.IntN(min(4, len(cur)-from)+1)
		ins := tokens[rng.IntN(len(tokens))]

		d.Edit(from, to, ins)
		fresh := Parse(d.Source())
		if got, want := dumpEditedDocument(d), dumpEditedDocument(fresh); got != want {
			t.Fatalf("step %d edit [%d,%d)->%q mismatch:\ngot:\n%s\nwant:\n%s", step, from, to, ins, got, want)
		}
	}
}

// dumpTableEdit describes every block, its fields, lines and inlines, and
// the HTML, to compare an edited document with one parsed whole.
func dumpTableEdit(d *Document) string {
	var sb strings.Builder
	for i := 1; i < d.Len(); i++ {
		b := d.Block(i)
		fmt.Fprintf(&sb, "%d %v p%d n%d [%d,%d) open=%v L%d %v%d%c t%v task%d f%v h%v %v %q\n", i, b.Kind, b.Parent, b.Next, b.Start, b.End, b.Open, b.Level, b.Ordered, b.Number, b.Marker, b.Tight, b.Task, b.Fenced, b.Header, b.Align, b.info)
		for k := 0; k < d.LineCount(i); k++ {
			l, o := d.Line(i, k)
			fmt.Fprintf(&sb, "  line %q @%d\n", l, o)
		}
		for _, in := range d.Inlines(i) {
			fmt.Fprintf(&sb, "  %+v\n", in)
		}
	}
	sb.WriteString(d.HTML())
	return sb.String()
}

// Random edits of random tables, with text around them, the extensions
// that change cells, and text appended after edits, match a parse of the
// whole source, whether the row's edit takes the fast path or not.
func TestEditTableRowsMatchWhole(t *testing.T) {
	cells := []string{"a", "**b**", "`c|d`", "[x]", "[^1]", "$m$", "<b>", "x\\|y", "", " ", "*e", "_f_", "<http://a.b>", "www.x.com", "~~s~~", "@u", "#12", "é日本", "[l](/u)", "![i](/p)", "\\", "&amp;"}
	pieces := []string{"", "x", " ", "|", "\\|", "\\", "*", "**", "`", "[", "]", "(", ")", "#", ">", "-", "1.", "$", "<", "\t", "    ", "[x]", "[^1]", "~", "=", ":", "!", "&", "é", "\r", "\n", "a|b"}
	before := []string{"", "intro [x]\n\n", "[x]: /u\n\n", "> q\n\n", "- li\n\n", "para\n", "# h\n"}
	after := []string{"", "\n", "\nafter [x] *ok*\n\n[x]: /v\n", "tail line\n", "> q\n", "[^1]: note\n", "- li\n", "\n\n\n"}
	aligns := []string{"---", ":--", "--:", ":-:"}
	exts := []Extensions{Default, Default | ExtDollarMath, Default | ExtFrontmatter, ExtTables, Default | ExtMentions | ExtReferences}
	r := rand.New(rand.NewPCG(20261214, 3733))
	for iter := range 300 {
		var sb strings.Builder
		sb.WriteString(before[r.IntN(len(before))])
		cols := 1 + r.IntN(4)
		for k := range cols {
			fmt.Fprintf(&sb, "| H%d ", k)
		}
		sb.WriteString("|\n")
		for range cols {
			sb.WriteString("|" + aligns[r.IntN(len(aligns))])
		}
		sb.WriteString("|\n")
		for range 1 + r.IntN(6) {
			if r.IntN(3) == 0 {
				sb.WriteString("  ")
			}
			lead := r.IntN(4) != 0
			if lead {
				sb.WriteString("|")
			}
			for k := range cols + r.IntN(3) - 1 {
				if k > 0 || lead {
					sb.WriteString(" ")
				}
				sb.WriteString(cells[r.IntN(len(cells))] + " |")
			}
			sb.WriteString("\n")
		}
		sb.WriteString(after[r.IntN(len(after))])
		ext := exts[r.IntN(len(exts))]
		d := New(ext)
		d.Set(sb.String())
		if r.IntN(2) == 0 {
			inlinesAll(d)
		}
		for e := range 25 {
			cur := d.Source()
			from := r.IntN(len(cur) + 1)
			to := min(len(cur), from+r.IntN(5))
			if r.IntN(3) == 0 {
				to = from
			}
			text := pieces[r.IntN(len(pieces))]
			if r.IntN(5) == 0 {
				text = cells[r.IntN(len(cells))]
			}
			next := cur[:from] + text + cur[to:]
			if !utf8.ValidString(next) {
				continue
			}
			d.Edit(from, to, text)
			if r.IntN(8) == 0 {
				more := pieces[r.IntN(len(pieces))] + "| z |\n"
				d.Append(more)
				next += more
			}
			if r.IntN(3) == 0 {
				continue // checked later, once more edits pile up
			}
			whole := New(ext)
			whole.Set(next)
			if got, want := dumpTableEdit(d), dumpTableEdit(whole); got != want {
				t.Fatalf("iter %d edit %d [%d,%d)->%q ext %b\nprev %q\ngot:\n%s\nwant:\n%s", iter, e, from, to, text, ext, cur, got, want)
			}
		}
	}
}
