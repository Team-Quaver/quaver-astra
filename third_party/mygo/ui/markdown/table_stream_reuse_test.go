package markdown

import (
	"strings"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"
)

func TestStreamedTableKeepsSelectionOnOldRows(t *testing.T) {
	const head = "| first | second |\n|---|---|\n"
	src := head + strings.Repeat("| **one** | two |\n", 148)
	text := ui.NewSignal(src)
	done := ui.NewSignal(false)
	var view *ViewElement
	tt := ui.NewTester(func() { view = Stream(text, done, &Options{Reveal: &Reveal{Unit: AtOnce}}) }, 800, 650)
	tt.Frame()
	st := view.st
	// The first body row's first two cells.
	a, b := rvElemOf(t, st, 6), rvElemOf(t, st, 7)
	keep := st.rowOfBlock(st.root, 6)
	parts := []ui.SelectedText{rvPart(a, "one", 0, 3), rvPart(b, "two", 0, 3)}
	if got := st.copyText(parts); got != "one\ttwo" {
		t.Fatalf("initial copy: %q", got)
	}
	for _, tail := range []string{"| provisional", "| provisional | with a much wider value |\n", "| provisional | with a much wider value |\n| |\n"} {
		text.Set(src + tail)
		tt.Frame()
		if got := st.copyText(parts); got != "one\ttwo" {
			t.Fatalf("copy after append: %q", got)
		}
		if st.rowOfBlock(st.root, 6) != keep {
			t.Fatal("anchor lost the completed cell")
		}
	}
	// Changing the source before the tail must synchronize old rows again.
	text.Set(strings.Replace(src, "**one**", "changed", 1))
	tt.Frame()
	if got := rvParaText(t, st, 6); got != "changed" {
		t.Fatalf("edit did not reach retained cell: %q", got)
	}
	done.Set(true)
	tt.Frame()
	if got := rvParaText(t, st, 6); got != "changed" {
		t.Fatalf("closing the stream restored stale row: %q", got)
	}
}

func TestStreamedTableRetainedRowsRunFade(t *testing.T) {
	const head = "| a | b |\n|---|---|\n"
	src := head + strings.Repeat("| a | b |\n", 140)
	text, done := ui.NewSignal(src), ui.NewSignal(true)
	var view *ViewElement
	tt := ui.NewTester(func() {
		view = Stream(text, done, &Options{Reveal: &Reveal{Unit: ByLine, Fade: 100 * time.Millisecond}})
	}, 700, 400)
	tt.Frame()
	st := view.st
	old := st.rowOfBlock(st.root, 6)
	done.Set(false)
	for i := range 3 {
		text.Set(src + strings.Repeat("| final | row |\n", i+1))
		tt.Advance(150 * time.Millisecond)
		tt.Frame()
	}
	done.Set(true)
	tt.Advance(time.Second)
	tt.Frame()
	if st.rowOfBlock(st.root, 6) != old {
		t.Fatal("stream replaced a settled cell")
	}
	table := st.root.kids.Peek()[0]
	if got := len(table.kids.Peek()); got != 144 {
		t.Fatalf("shown rows %d, want 144", got)
	}
	for _, row := range table.kids.Peek() {
		for _, cell := range row.kids.Peek() {
			if cell.para.fading {
				t.Fatal("cell retained a stale fade")
			}
		}
	}
}
