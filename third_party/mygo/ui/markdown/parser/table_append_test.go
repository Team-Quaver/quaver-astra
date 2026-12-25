package parser

import (
	"math/rand/v2"
	"reflect"
	"strings"
	"testing"
)

func checkTableAppend(t *testing.T, d *Document) {
	t.Helper()
	want := New(d.ext)
	want.SetStreaming(d.Streaming())
	want.Set(d.Source())
	if d.HTML() != want.HTML() {
		t.Fatalf("different HTML at suffix %q", d.src[max(0, len(d.src)-100):])
	}
	if d.cut != want.cut || d.restart != want.restart || d.restartAt != want.restartAt || d.tail != want.tail {
		t.Fatalf("different parser boundaries at suffix %q: cut %d/%d, restart %d/%d, at %d/%d, tail %d/%d, end %d/%d", d.src[max(0, len(d.src)-100):], d.cut, want.cut, d.restart, want.restart, d.restartAt, want.restartAt, d.tail, want.tail, d.blocks[0].End, want.blocks[0].End)
	}
	if a, b := zzDump(d), zzDump(want); a != b {
		x, y := strings.Split(a, "\n"), strings.Split(b, "\n")
		for i := 0; i < min(len(x), len(y)); i++ {
			if x[i] != y[i] {
				t.Fatalf("different block at suffix %q:\n%q\n%q", d.src[max(0, len(d.src)-100):], x[i], y[i])
			}
		}
		t.Fatalf("different block dump lengths at suffix %q", d.src[max(0, len(d.src)-100):])
	}
	for i := 1; i < d.Len(); i++ {
		if !reflect.DeepEqual(d.Inlines(i), want.Inlines(i)) {
			t.Fatalf("different inlines for block %d", i)
		}
	}
	checkInvariants(t, d, "table append")
}

func TestTableAppendKeepsFinishedRows(t *testing.T) {
	d := New(Default)
	d.SetStreaming(true)
	d.Set("| a | b |\n| --- | --- |\n" + strings.Repeat("| **old** | x |\n", 400))
	// Cache inlines for an old cell and the provisional last cell.
	old := d.Inlines(6)
	_ = d.Inlines(d.tail)
	before := d.steps
	d.Append("| **new** | x |\n")
	if delta := d.steps - before; delta > 1000 {
		t.Fatalf("appending one row scanned finished rows: %d steps", delta)
	}
	if got := d.Inlines(6); len(old) == 0 || &got[0] != &old[0] {
		t.Fatal("finished cell's inlines were not retained")
	}
	checkTableAppend(t, d)
}

func TestTableAppendTransitions(t *testing.T) {
	const table = "| a | b |\n| --- | --- |\n"
	const row = "| [ref] | É\\|**x** |\n"
	for _, eol := range []string{"\n", "\r\n", "\r"} {
		src := table + strings.Repeat(row, 40)
		for _, tail := range []string{
			"| a | ~é |\n| short |\n| many | extra | cells |\n\n[ref]: /target\n",
			"| *a | b |\n\n| second | table |\n|---|---|\n| z | w |\n",
			"| a | b |\n> quote\n\n- item\n",
			"    | looks indented | row |\n| a | b |\n",
			"|  |  |\n\n## heading\n\nparagraph\n",
		} {
			prefix := strings.ReplaceAll(src, "\n", eol)
			tail = strings.ReplaceAll(tail, "\n", eol)
			d := New(Default)
			d.SetStreaming(true)
			d.Append(prefix)
			for i := range len(tail) {
				// Exercise both public append entry points, including split UTF-8.
				piece := tail[i : i+1]
				if i%2 == 0 {
					d.Append(piece)
				} else {
					d.Set(d.Source() + piece)
				}
				checkTableAppend(t, d)
			}
			d.SetStreaming(false)
			checkTableAppend(t, d)
		}
	}
}

func TestTableAppendChunkBoundaries(t *testing.T) {
	rng := rand.New(rand.NewPCG(371, 819))
	lines := []string{"| a | b |\n", "  | ✨ | `a` |\n", "| [ref] | |\r\n", "| ~* | á |\r", "| \\| | **b |\n", "| x | z\n"}
	for range 24 {
		d := New(Default)
		d.SetStreaming(true)
		d.Append("| a | b |\n|---|---|\n" + strings.Repeat(lines[0], 35))
		var b strings.Builder
		for range 12 {
			b.WriteString(lines[rng.IntN(len(lines))])
		}
		s := b.String()
		for i := 0; i < len(s); {
			j := min(len(s), i+1+rng.IntN(15))
			d.Append(s[i:j])
			i = j
			checkTableAppend(t, d)
		}
	}
}

func TestFinishStreamedTable(t *testing.T) {
	for _, tc := range []struct {
		name, prefix, last string
		keep               bool
	}{
		{"lf", "", "| [ref] | *unfinished |\n", true},
		{"crlf", "", "| [ref] | `unfinished |\r\n", true},
		{"cr", "", "| [ref] | *unfinished |\r", true},
		{"no-newline", "", "| [ref] | [half](/example", true},
		{"hidden-pipe", "", "|", false},
		{"hidden-utf8", "", "| x | é"[:len("| x | é")-1], false},
		{"frontmatter", "---\nmetadata: true\n---\n\n", "| [ref] | *unfinished |", true},
		{"pending-frontmatter", "---\nmetadata: true\n\n", "---", false},
		{"definition", "", "\n[ref]: /new\n", false},
		{"footnote", "", "\n[^note]: A note\n", false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			d := New(Default | ExtFrontmatter | ExtFootnotes)
			d.SetStreaming(true)
			d.Append(tc.prefix + "[ref]: /old\n\n| a | b |\n|---|---|\n" + strings.Repeat("| [ref] | [^note] |\n", 100))
			d.Append(tc.last)
			// Cache the inlines before switching modes, as a renderer does.
			_ = d.HTML()
			tail := d.tail
			if tc.keep && (tail < 0 || !d.blocks[tail].Healed()) {
				t.Fatal("fixture did not heal the last cell")
			}
			mark := d.steps
			d.SetStreaming(false)
			if tc.keep && d.steps != mark {
				t.Fatalf("finalization reparsed %d bytes", d.steps-mark)
			}
			if tc.keep && d.blocks[tail].Healed() {
				t.Fatal("final cell still healed after the stream ended")
			}
			checkTableAppend(t, d)

			// Reopening a stream and changing the boundary must still work.
			d.SetStreaming(true)
			checkTableAppend(t, d)
			d.Append("\n| another | row |\n\nAfter.\n")
			d.SetStreaming(false)
			checkTableAppend(t, d)
		})
	}
}

func TestFinishedTableKeepsRowsBeforeNextBlock(t *testing.T) {
	for _, suffix := range []string{
		"\nA paragraph.\n",
		"\r\nA paragraph.\r\n",
		"\n> a quote\n\n- a list\n",
		"> no blank line\n",
		"# Heading after the table\n",
		"a noncanonical | row\n",
		"\n[ref]: /example\n\n[^note]: New note\n",
		"\n| new | table |\r\n|--|--|\r\n| z | w |",
	} {
		d := New(Default | ExtFootnotes)
		d.SetStreaming(true)
		d.Append("| a | b |\n|---|---|\n" + strings.Repeat("| [ref] | [^note] |\n", 100))
		d.SetStreaming(false)
		_ = d.HTML()
		before := d.steps
		d.Append(suffix)
		if delta := d.steps - before; delta > 600 {
			t.Fatalf("a new block reparsed previous table rows: %d steps", delta)
		}
		checkTableAppend(t, d)
		d.Append("\n\nAnother paragraph.\n")
		checkTableAppend(t, d)
	}
}

func TestFinishedTableNextBlockChunks(t *testing.T) {
	rng := rand.New(rand.NewPCG(519, 409))
	for _, tail := range []string{
		"| x | `unfinished",
		"| x | **unfinished |\r",
		"| x | 😀 |\r\n",
		"| x | e |\n",
	} {
		for _, suffix := range []string{
			"\n> [!NOTE]\n> Here is a quote.\n",
			"\n\\[\n x^2\n\\]\n\n# Heading\n",
			"\n- [ ] Task\n  - nested list\n\n```go\nx := 1\n```\n",
			"\n\n[ref]: /from-tail\n\n[^note]: A note\n",
			"\n| row | while active |\n\nAfter.\r\n",
		} {
			d := New(Default | ExtFootnotes)
			d.SetStreaming(true)
			d.Append("| a | b |\n|---|---|\n" + strings.Repeat("| [ref] | [^note] |\n", 45))
			d.Append(tail)
			_ = d.HTML()
			d.SetStreaming(false)
			for i := 0; i < len(suffix); {
				j := min(len(suffix), i+rng.IntN(9)+1)
				d.Append(suffix[i:j])
				checkTableAppend(t, d)
				i = j
			}
		}
	}
}

func TestFinishTableCellUTF8(t *testing.T) {
	const head = "| A | B | C |\n|----|---|---|\n"
	for _, line := range []struct {
		text string
		fast bool
	}{
		{"| a | b | `先", true},
		{"| a | [ref] | escaped \\| pipe", true},
		{"| a | b | x", true},
		{"| a | b |", true},
		{"| a | b |  ", true},
		{"| a | x", true},
		{"| a | ", true},
		{"| a | b | c   ", true},
		{"| a | b | c |   ", true},
		{"| a | b | c | discarded", true},
		{"| a | b | c\n", false},
	} {
		for _, ch := range []string{"é", "京", "😀"} {
			for n := 1; n < len(ch); n++ {
				d := New(Default)
				d.SetStreaming(true)
				d.Append("[ref]: /target\n\n" + head + strings.Repeat("| a | b | old |\n", 80))
				d.Append(line.text + ch[:n])
				_ = d.HTML()
				before := d.steps
				d.SetStreaming(false)
				if line.fast && d.steps != before {
					t.Fatalf("reparsed table with visible final cell: %q + %x", line.text, ch[:n])
				}
				checkTableAppend(t, d)
				d.Append(ch[n:] + "\n\n> After.\n")
				checkTableAppend(t, d)
			}
		}
	}
}

// A partial rune may land in a previously missing column in a table
// wider than the number of fields received up to that point.
func TestFinishWideTableCellUTF8(t *testing.T) {
	for _, cols := range []int{1, 2, 8, 48} {
		h := "|" + strings.Repeat(" h |", cols) + "\n|" + strings.Repeat("---|", cols) + "\n"
		body := "|" + strings.Repeat(" x |", cols) + "\n"
		for _, fields := range []int{0, cols / 2, cols - 1, cols + 1} {
			d := New(Default)
			d.SetStreaming(true)
			d.Append(h + strings.Repeat(body, 80))
			d.Append("|" + strings.Repeat(" x |", fields) + " 東"[:2])
			_ = d.HTML()
			d.SetStreaming(false)
			checkTableAppend(t, d)
			d.Append("東"[1:] + "\n" + body + "\nAfter.\n")
			checkTableAppend(t, d)
		}
	}
}

func TestTableAppendHiddenNextLine(t *testing.T) {
	for _, suffix := range []string{"京"[:2], "|", "###"} {
		d := New(Default)
		d.SetStreaming(true)
		d.Append("| a | b |\n|---|---|\n" + strings.Repeat("| a | *b |\n", 80))
		_ = d.HTML()
		oldCut, oldSteps := d.cut, d.steps
		d.Append(suffix)
		if d.cut != oldCut || d.steps != oldSteps {
			t.Fatalf("hidden text %q reparsed the visible table", suffix)
		}
		checkTableAppend(t, d)
		d.SetStreaming(false)
		checkTableAppend(t, d)
	}
}

func TestTableAppendWithoutLeadingPipe(t *testing.T) {
	const head = "Target | Status\n--- | ---\n"
	d := New(Default | ExtFootnotes)
	d.SetStreaming(true)
	d.Append(head + strings.Repeat("[old](/old) | ✓\n", 80))
	old := d.Inlines(6)
	_ = d.HTML()
	for _, row := range []string{
		"[new](/new) | ✓\n",
		"symbol | ?\n",
		"   [indented](/dest) | *processing\n",
	} {
		start := d.steps
		d.Append(row)
		if d.steps-start > 200 {
			t.Fatal("ordinary table row reparsed the prefix")
		}
		live := d.Inlines(6)
		if len(old) == 0 || &live[0] != &old[0] {
			t.Fatal("did not retain the parsed inlines")
		}
		checkTableAppend(t, d)
	}

	// Prefixes that could start another block still use the full parser,
	// even when the line itself contains a pipe.
	for _, text := range []string{
		"[^n]: body | extra\n",
		"> a quote | b\n",
		"1. a list | b\n",
		"```\nx | y\n```\n",
		"    indented code | b\n",
		"\n| new | header |\n|---|---|\n| x | y |\n",
	} {
		f := New(Default | ExtFootnotes)
		f.SetStreaming(true)
		f.Append(d.Source())
		for pos := 0; pos < len(text); pos++ {
			f.Append(text[pos : pos+1])
			checkTableAppend(t, f)
		}
		f.SetStreaming(false)
		checkTableAppend(t, f)
	}
}
