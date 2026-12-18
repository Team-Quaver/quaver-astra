package editor

import (
	"fmt"
	"testing"

	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

// A keyed block keeps its mounted element across SetBlocks calls, so a
// focused input inside it keeps its keyboard focus and caret while other
// blocks are added, updated or removed.
func TestBlockKeyKeepsFocusedInputAcrossSetBlocks(t *testing.T) {
	st := &State{Buffer: NewBuffer("zero\none\ntwo\nthree\nfour\n")}
	draft := ui.NewSignal("")
	made := 0
	makeInputBlock := func(line int) Block {
		return Block{
			Line:        line,
			Key:         "card-1",
			Interactive: true,
			Label:       "Card 1",
			Content: func(e ui.Element, _ Block) {
				made++
				e.Children(func() {
					ui.TextInput(draft).Label("Card Input").Style(style.Width(200), style.Height(30))
				})
			},
		}
	}
	st.SetBlocks([]Block{makeInputBlock(1)})
	tt := newTester(func() {
		View(st).Style(fillStyle)
	}, 600, 400)
	tt.Frame()
	tt.Frame()
	if err := tt.Click("Card Input"); err != nil {
		t.Fatal(err)
	}
	tt.Type("abc")
	tt.Key(0, ui.KeyHome)
	tt.Type("X")
	if got := draft.Peek(); got != "Xabc" {
		t.Fatalf("before SetBlocks: draft %q, want %q", got, "Xabc")
	}

	// Re-set the same keyed block alone: geometry stays valid and element is kept.
	st.SetBlocks([]Block{makeInputBlock(1)})
	if st.ed.view.blocksStale {
		t.Error("unchanged keyed block invalidated block heights")
	}
	tt.Frame()
	tt.Type("Y")
	if got := draft.Peek(); got != "XYabc" {
		t.Fatalf("after unchanged SetBlocks: draft %q, want %q", got, "XYabc")
	}
	if made != 1 {
		t.Fatalf("Content ran %d times, want 1", made)
	}

	// Add an unkeyed sibling block in another SetBlocks call: keyed block still keeps focus/caret.
	st.SetBlocks([]Block{
		makeInputBlock(1),
		tall(3, false, 30, "Sibling A"),
	})
	tt.Frame()
	tt.Frame()
	if _, ok := tt.Find("Sibling A"); !ok {
		t.Fatal("sibling block was not rendered")
	}
	tt.Type("Z")
	if got := draft.Peek(); got != "XYZabc" {
		t.Fatalf("after adding sibling block: draft %q, want %q", got, "XYZabc")
	}
	if made != 1 {
		t.Fatalf("Content ran %d times after adding sibling, want 1", made)
	}

	// Update the unkeyed sibling block: sibling rebuilds while keyed block stays mounted.
	st.SetBlocks([]Block{
		makeInputBlock(1),
		tall(3, false, 30, "Sibling B"),
	})
	tt.Frame()
	tt.Frame()
	if _, ok := tt.Find("Sibling A"); ok {
		t.Error("old unkeyed sibling label still present")
	}
	if _, ok := tt.Find("Sibling B"); !ok {
		t.Error("updated unkeyed sibling label not rendered")
	}
	if made != 1 {
		t.Fatalf("Content ran %d times after updating unkeyed sibling, want 1", made)
	}
}

// A keyed block keeps its mounted element, measured height, focus and caret
// when it moves to another line across SetBlocks.
func TestBlockKeyKeepsFocusedInputAcrossLineMove(t *testing.T) {
	st := &State{Buffer: NewBuffer("zero\none\ntwo\nthree\nfour\nfive\n")}
	draft := ui.NewSignal("")
	made := 0
	makeBlock := func(line int) Block {
		return Block{
			Line:        line,
			Key:         "movable",
			Interactive: true,
			Label:       "Movable",
			Content: func(e ui.Element, _ Block) {
				made++
				e.Children(func() {
					ui.TextInput(draft).Label("Movable Input").Style(style.Width(200), style.Height(36))
				})
			},
		}
	}
	st.SetBlocks([]Block{makeBlock(1)})
	tt := newTester(func() {
		View(st).Style(fillStyle)
	}, 600, 400)
	tt.Frame()
	tt.Frame()
	before, ok := tt.Find("Movable Input")
	if !ok {
		t.Fatal("Movable Input not found")
	}
	if err := tt.Click("Movable Input"); err != nil {
		t.Fatal(err)
	}
	tt.Type("abc")
	tt.Key(0, ui.KeyHome)
	tt.Type("X")

	st.SetBlocks([]Block{makeBlock(3)})
	tt.Frame()
	tt.Frame()
	after, ok := tt.Find("Movable Input")
	if !ok {
		t.Fatal("Movable Input not found after move")
	}
	if after.Y <= before.Y {
		t.Fatalf("moved block did not shift down: before Y=%.1f after Y=%.1f", before.Y, after.Y)
	}
	tt.Type("Y")
	if got := draft.Peek(); got != "XYabc" {
		t.Fatalf("after moving block: draft %q, want %q", got, "XYabc")
	}
	if made != 1 {
		t.Fatalf("Content ran %d times across line move, want 1", made)
	}
}

// Changing a block's Key or removing it disposes the old element and runs
// its cleanups.
func TestBlockKeyChangeAndRemovalDisposeElement(t *testing.T) {
	st := &State{Buffer: NewBuffer("a\nb\nc\n")}
	cleanups := 0
	makeBlock := func(key, text string) Block {
		return Block{
			Line: 1,
			Key:  key,
			Content: func(e ui.Element, _ Block) {
				e.Children(func() {
					ui.Text(text)
					ui.OnCleanup(func() { cleanups++ })
				})
			},
		}
	}
	st.SetBlocks([]Block{makeBlock("k1", "first")})
	tt := newTester(func() {
		View(st).Style(fillStyle)
	}, 600, 400)
	tt.Frame()
	if !tt.HasText("first") {
		t.Fatalf("initial keyed block not rendered: %q", tt.Texts())
	}

	// Same key: stays mounted, no cleanup.
	st.SetBlocks([]Block{makeBlock("k1", "ignored")})
	tt.Frame()
	if cleanups != 0 || !tt.HasText("first") {
		t.Fatalf("same key rebuilt element: cleanups=%d texts=%q", cleanups, tt.Texts())
	}

	// Different key: disposes old element and builds new one.
	st.SetBlocks([]Block{makeBlock("k2", "second")})
	tt.Frame()
	if cleanups != 1 || !tt.HasText("second") || tt.HasText("first") {
		t.Fatalf("changed key did not replace element cleanly: cleanups=%d texts=%q", cleanups, tt.Texts())
	}

	// Removing the block disposes it.
	st.SetBlocks(nil)
	tt.Frame()
	if cleanups != 2 || tt.HasText("second") {
		t.Fatalf("removing keyed block did not dispose it: cleanups=%d texts=%q", cleanups, tt.Texts())
	}
}

// Two blocks given the same Key both show, the second keyed by its
// positional id as one without a key.
func TestBlockSameKeyTwice(t *testing.T) {
	st := &State{Buffer: NewBuffer("zero\none\ntwo\nthree\n")}
	st.SetBlocks([]Block{
		{Line: 0, Key: "dup", Content: func(e ui.Element, b Block) {
			e.Children(func() { ui.Text(fmt.Sprintf("block on %d", b.Line)) })
		}},
		{Line: 2, Key: "dup", Content: func(e ui.Element, b Block) {
			e.Children(func() { ui.Text(fmt.Sprintf("block on %d", b.Line)) })
		}},
	})
	tt := newTester(func() {
		View(st).Style(fillStyle)
	}, 600, 400)
	tt.Frame()
	tt.Frame()
	if !tt.HasText("block on 0") || !tt.HasText("block on 2") {
		t.Fatalf("both blocks with duplicate key must render: %q", tt.Texts())
	}
}

// Setting keyed blocks again, as an app does in every frame, allocates
// nothing once their elements are made.
func TestBlockKeySetAgainAllocatesNothing(t *testing.T) {
	st := &State{Buffer: NewBuffer("zero\none\ntwo\nthree\nfour\n")}
	content := func(e ui.Element, b Block) {
		e.Children(func() { ui.Text(b.Label) })
	}
	bs := []Block{
		{Line: 0, Key: "a", Label: "a", Content: content},
		{Line: 1, Key: 2, Label: "two", Content: content},
		{Line: 2, Label: "unkeyed", Content: content},
		{Line: 3, Key: "a", Label: "a again", Content: content},
	}
	st.SetBlocks(bs)
	tt := newTester(func() {
		View(st).Style(fillStyle)
	}, 600, 400)
	tt.Frame()
	tt.Frame()
	st.SetBlocks(bs)
	tt.Frame()
	allocs := testing.AllocsPerRun(20, func() { st.SetBlocks(bs) })
	if allocs != 0 {
		t.Fatalf("setting keyed blocks again: %v allocations, want 0", allocs)
	}
	tt.Frame()
	for _, label := range []string{"a", "two", "unkeyed", "a again"} {
		if !tt.HasText(label) {
			t.Fatalf("block %q not shown: %q", label, tt.Texts())
		}
	}
}

// Of the blocks given the same Key, the first keeps its element across
// SetBlocks, whichever is placed first, and the others are made anew as
// blocks without a Key.
func TestBlockSameKeyFirstKeepsElement(t *testing.T) {
	st := &State{Buffer: NewBuffer("zero\none\ntwo\nthree\n")}
	made := map[int]int{}
	block := func(line int) Block {
		return Block{Line: line, Key: "dup", Content: func(e ui.Element, b Block) {
			made[line]++
			e.Children(func() { ui.Text(fmt.Sprintf("block on %d", line)) })
		}}
	}
	st.SetBlocks([]Block{block(2), block(0)})
	tt := newTester(func() {
		View(st).Style(fillStyle)
	}, 600, 400)
	tt.Frame()
	for range 3 {
		st.SetBlocks([]Block{block(2), block(0)})
		tt.Frame()
	}
	if made[0] != 1 || made[2] != 4 {
		t.Fatalf("made %v, want the first by line (0) once and the other (2) each time", made)
	}
	if !tt.HasText("block on 0") || !tt.HasText("block on 2") {
		t.Fatalf("both blocks must show: %q", tt.Texts())
	}
}
