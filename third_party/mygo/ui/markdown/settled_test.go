package markdown

import (
	"bytes"
	"strings"
	"testing"

	"github.com/egoist/mygo/ui"
	"github.com/egoist/mygo/ui/markdown/parser"
)

const settledDoc = "# Title\n\nSome `code` and a [link](https://example.com \"Example\").\n\n- one\n- two\n- three\n\n1. first\n2. second\n\n```go\nx := 1\n```\n\n> A quote.\n"

// walkRows calls fn with the rows of the blocks under r, depth first.
func walkRows(r *blockRow, fn func(*blockRow)) {
	for _, k := range r.kidRows() {
		fn(k)
		walkRows(k, fn)
	}
}

// A finished view's blocks keep no state for what can't change (#4083):
// no fade for blocks that don't fade, no list of blocks inside those that
// hold none, and fixed words; while text streams in, blocks keep it.
func TestFinishedViewIsFixed(t *testing.T) {
	var v *ViewElement
	tt := ui.NewTester(func() { v = View(settledDoc, nil) }, 600, 800)
	tt.Frame()
	n := 0
	walkRows(v.st.root, func(r *blockRow) {
		n++
		if r.lookSig != nil {
			t.Errorf("block %d (%v) of a finished view has a signal for its fade", r.i, r.key.kind)
		}
		switch r.key.kind {
		case parser.Paragraph, parser.Heading, parser.CodeBlock:
			if r.kids != nil || r.kidMap != nil {
				t.Errorf("block %d (%v), which holds no blocks, has a list of them", r.i, r.key.kind)
			}
		}
		if r.key.kind == parser.List && !r.key.ordered && r.width != nil {
			t.Errorf("unordered list %d has a signal for its markers' width", r.i)
		}
		if r.number != nil {
			t.Errorf("item %d of a finished view has signals for its marker", r.i)
		}
		if r.pieces != nil {
			for _, pc := range r.pieces.Peek() {
				if pc.spans != nil || pc.tip != nil || pc.size != nil {
					t.Errorf("a piece of block %d of a finished view has signals", r.i)
				}
			}
		}
	})
	if n < 10 {
		t.Fatalf("only %d rows", n)
	}

	// Streaming, its blocks come in fading.
	text := ui.NewSignal(settledDoc[:len(settledDoc)/2])
	tt = ui.NewTester(func() { v = Stream(text, false, nil) }, 600, 800)
	tt.Frame()
	text.Set(settledDoc)
	tt.Frame()
	live := 0
	walkRows(v.st.root, func(r *blockRow) {
		if r.lookSig != nil {
			live++
		}
	})
	if live == 0 {
		t.Error("no block of a streaming view can fade")
	}
}

// A finished view edited in place shows what a view of the edited text
// shows, where the edit changes what its fixed blocks show: the room
// between items, a number, a task, a link's tip and a block's kind.
func TestFixedBlocksFollowEdits(t *testing.T) {
	src := ui.NewSignal(settledDoc)
	edited := ui.NewTester(func() { View(src, &Options{OnTask: func(int, bool) {}}) }, 600, 800)
	edited.Frame()
	for _, e := range [][2]string{
		{"- two\n- three", "- two\n\n- three"},
		{"1. first\n2.", "7. first\n8."},
		{"- one\n- two\n\n- three", "- [ ] one\n- [x] two\n- three"},
		{"\"Example\"", "\"Another\""},
		{"`code` and", "`cod` and!"},
		{"# Title", "## Title"},
		{"- [ ] one\n- [x] two\n- three", "- one\n- two\n- three"},
	} {
		next := strings.Replace(src.Peek(), e[0], e[1], 1)
		src.Set(next)
		edited.Frame()
		edited.Frame()
		fresh := ui.NewTester(func() { View(next, &Options{OnTask: func(int, bool) {}}) }, 600, 800)
		fresh.Frame()
		fresh.Frame()
		if !bytes.Equal(edited.Image().Pix, fresh.Image().Pix) {
			t.Errorf("after %q → %q, the edited view draws otherwise than a view of its text", e[0], e[1])
		}
	}
}
