package editor

import (
	"strings"
	"testing"

	"github.com/egoist/mygo/internal/platform"
	"github.com/egoist/mygo/internal/uihook"
	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

// accessOf returns the node of the window's accessibility tree with the
// role and, unless empty, the label.
func accessOf(tt *tester, role ui.AccessRole, label string) (platform.AccessNode, bool) {
	for _, n := range uihook.AccessTree(tt.Tester).Nodes {
		if n.Role == role && (label == "" || n.Label == label) {
			return n, true
		}
	}
	return platform.AccessNode{}, false
}

// openButton is a button that leaves the focus where it is, as an app's
// control on a block or a replacement does: as large as w×h, or its
// parent when w is 0.
func openButton(label string, w, h float32, clicked func()) ui.Element {
	st := fillStyle
	if w > 0 {
		st = style.Of(style.Width(w), style.Height(h))
	}
	return ui.Box().Role(ui.RoleButton).Label(label).Style(st).OnClick(clicked)
}

// A block takes its room between its line and the next, above or below,
// as high as its element lays out, and the lines around it stay text.
func TestBlocksBetweenLines(t *testing.T) {
	src := "one\ntwo\nthree"
	ct := newEditorTest(t, "", src)
	ct.st.SetBlocks([]Block{tall(0, false, 50, "Under"), tall(2, true, 30, "Over")})
	ct.settle()
	ed := &ct.st.ed
	lh := float64(ed.view.lineHeight)
	if got, want := ed.rowTop(1), lh+50; got != want {
		t.Fatalf("the second line is at %v, want %v", got, want)
	}
	if got, want := ed.rowTop(2), 2*lh+50+30; got != want {
		t.Fatalf("the third line is at %v, want %v", got, want)
	}
	if got, want := ed.view.heights.total(), 3*lh+80; got != want {
		t.Fatalf("the text is %v high, want %v", got, want)
	}
	under, ok := ct.tt.Find("Under")
	if !ok {
		t.Fatal("the block isn't made")
	}
	if want := ed.r.Y + float32(lh); under.Y != want || under.H != 50 {
		t.Fatalf("the block is at %v, %v high, want at %v", under.Y, under.H, want)
	}
	if want := ed.r.X + ed.textX; under.X != want {
		t.Fatalf("the block starts at %v, want %v, with the text", under.X, want)
	}
	if want := ed.r.W - ed.textX - ed.trackWidth() - 4; under.W != want {
		t.Fatalf("the block is %v wide, want %v", under.W, want)
	}
	over, _ := ct.tt.Find("Over")
	if want := ed.r.Y + float32(2*lh+50); over.Y != want {
		t.Fatalf("the block above is at %v, want %v", over.Y, want)
	}
	if got := ct.st.Buffer.String(); got != src {
		t.Fatalf("the buffer holds %q", got)
	}
	if _, ok := accessOf(ct.tt, ui.RoleImage, "Under"); !ok {
		t.Fatal("assistive technology doesn't see the block's label")
	}
	if n, _ := accessOf(ct.tt, ui.RoleTextField, ""); n.Value != src {
		t.Fatalf("assistive technology reads %q", n.Value)
	}
	// A press on it puts the caret in the line next to it.
	ct.tt.ClickAt(under.X+1, under.Y+under.H/2)
	if got := ct.st.Buffer.Pos(ct.st.Cursor()).Line; got != 0 {
		t.Fatalf("a press on the block went to line %d", got)
	}
	// Carets go past blocks as if they were not there.
	ct.caretTo(0)
	ct.run(MoveDown)
	if got := ct.st.Buffer.Pos(ct.st.Cursor()).Line; got != 1 {
		t.Fatalf("the caret went down to line %d", got)
	}
}

// A block on a line a replacement hides stands in for the lines it
// covers: the caret stops on it once each way, and deleting next to it
// deletes all of it.
func TestBlocksStandIn(t *testing.T) {
	ct, r := standing(t, 60)
	ed := &ct.st.ed
	lh := float64(ed.view.lineHeight)
	if got, want := ed.view.heights.total(), 2*lh+60; got != want {
		t.Fatalf("the text is %v high, want %v", got, want)
	}
	if got, want := ed.rowTop(3), lh+60; got != want {
		t.Fatalf("the line after is at %v, want %v", got, want)
	}
	room, ok := ct.tt.Find("Table")
	if !ok {
		t.Fatal("the block isn't made")
	}
	if want := ed.r.Y + float32(lh); room.Y != want || room.H != 60 {
		t.Fatalf("the block is at %v, %v high, want at %v", room.Y, room.H, want)
	}
	if got := ed.view.heights.lineAt(lh + 30); got != 1 {
		t.Fatalf("the height of the block is line %d's", got)
	}
	// The table's text reads as the cells it shows.
	if n, _ := accessOf(ct.tt, ui.RoleTextField, ""); !strings.Contains(n.Value, ": a :") {
		t.Fatalf("assistive technology reads %q", n.Value)
	}

	// A press on it puts the caret at its start, for the app to show the
	// source there.
	ct.tt.ClickAt(room.X+10, room.Y+room.H/2)
	ct.wantCursor(r.Start)

	// Carets stop on it once, each way, and step over it.
	ct.caretTo(3)
	ct.run(MoveRight)
	ct.wantCursor(r.Start)
	ct.run(MoveRight)
	ct.wantCursor(r.End)
	ct.run(MoveLeft)
	ct.wantCursor(r.Start)
	ct.run(MoveLeft)
	ct.wantCursor(3)
	ct.caretTo(1)
	ct.run(MoveDown)
	ct.wantCursor(r.Start)
	ct.run(MoveDown)
	if got := ct.st.Buffer.Pos(ct.st.Cursor()).Line; got != 3 {
		t.Fatalf("down from the block went to line %d", got)
	}
	ct.run(MoveUp)
	ct.wantCursor(r.Start)
	ct.run(MoveUp)
	if got := ct.st.Buffer.Pos(ct.st.Cursor()).Line; got != 0 {
		t.Fatalf("up from the block went to line %d", got)
	}
	if cr, ok := ed.caretRect(r.Start); !ok || float64(cr.Y) != lh {
		t.Fatalf("the caret on it is at %+v, %v", cr, ok)
	}

	// Deleting next to it deletes all of it, as any replacement.
	ct.caretTo(r.End)
	ct.run(Backspace)
	if got := ct.st.Buffer.String(); got != "top\nend" {
		t.Fatalf("deleted to %q", got)
	}
}

// An interactive block takes its presses, leaving the editor the
// keyboard, and the wheel over it scrolls the text.
func TestBlocksInteractive(t *testing.T) {
	ct := newEditorTest(t, "", "one\n"+strings.Repeat("more\n", 200))
	clicks := 0
	ct.st.SetBlocks([]Block{{Line: 0, Interactive: true, Content: func(e ui.Element, b Block) {
		e.Children(func() { openButton("Open", 80, 24, func() { clicks++ }) })
	}}})
	ct.settle()
	if err := ct.tt.Click("Open"); err != nil {
		t.Fatal(err)
	}
	ct.settle()
	if clicks != 1 {
		t.Fatalf("clicked %d times", clicks)
	}
	if !ct.st.Focused() {
		t.Fatal("the click took the keyboard from the editor")
	}
	r, ok := ct.tt.Find("Open")
	if !ok {
		t.Fatal("the button isn't made")
	}
	ct.tt.Wheel(r.X+r.W/2, r.Y+r.H/2, 0, 60)
	ct.settle()
	if ct.st.ScrollY() == 0 {
		t.Fatal("the wheel over the block didn't scroll")
	}
}

// Blocks follow the scroll, and a block measured anew above the view
// leaves what shows where it is.
func TestBlocksScroll(t *testing.T) {
	ct := newEditorTest(t, "", strings.Repeat("x\n", 400))
	ct.st.SetBlocks([]Block{tall(5, false, 100, "Under")})
	ct.settle()
	ed := &ct.st.ed
	room, _ := ct.tt.Find("Under")
	ct.tt.Wheel(room.X+1, room.Y+1, 0, 40)
	ct.settle()
	moved, ok := ct.tt.Find("Under")
	if !ok {
		t.Fatal("the block went")
	}
	if got, want := moved.Y, room.Y-float32(ed.scrollY); got != want {
		t.Fatalf("the block is at %v, want %v", got, want)
	}
	// Placed where they go, they ask for no more frames.
	if ct.tt.FramePending() {
		t.Fatal("placed blocks keep asking for frames")
	}

	// A block partly in view, above a line already showing, grows: the
	// line stays where it shows, for either placement.
	for _, above := range []bool{false, true} {
		t.Run(map[bool]string{false: "below", true: "above"}[above], func(t *testing.T) {
			ct := newEditorTest(t, "", strings.Repeat("x\n", 400))
			ed := &ct.st.ed
			height := ui.NewSignal(float32(80))
			line := 2
			if above {
				line++
			}
			ct.st.SetBlocks([]Block{{Line: line, Above: above, Label: "High", Content: func(e ui.Element, b Block) {
				e.Children(func() {
					ui.Box().Style(style.Dynamic(func() style.Attr { return style.Of(style.Width(style.Fill), style.Height(height.Get())) }))
				})
			}}})
			ct.st.LineBackgrounds = []LineBackground{{First: 3, Last: 3, Color: style.RGB(0, 255, 0)}}
			ct.settle()
			ct.st.SetScrollY(ed.rowTop(3) - float64(ed.view.lineHeight)/2)
			ct.settle()
			room, ok := ct.tt.Find("High")
			// Only the bottom of the block shows, at the view's top.
			if !ok || room.Y >= ed.r.Y || room.Y+room.H <= ed.r.Y {
				t.Fatalf("the block is not made, partly in view at the view's top: %+v (%v)", room, ok)
			}
			// The pixels, not the scroll's own sums.
			screenY := func() int {
				img := ct.tt.Image()
				x := img.Bounds().Dx() / 2
				for y := 0; y < img.Bounds().Dy(); y++ {
					c := img.RGBAAt(x, y)
					if c.R == 0 && c.G == 255 && c.B == 0 {
						return y
					}
				}
				t.Fatal("the marked line does not show")
				return -1
			}
			beforeY, beforeScroll := screenY(), ed.scrollY
			beforeHeight := ed.view.blocks[0].height
			if !ed.view.blocks[0].measured || beforeHeight != 80 {
				t.Fatalf("the block's first height was not measured: %+v", ed.view.blocks[0])
			}
			height.Set(140)
			ct.settle()
			b := &ed.view.blocks[0]
			if !b.measured || b.height != 140 {
				t.Fatalf("the block's growth was not measured: %+v", b)
			}
			if got, want := ed.scrollY, beforeScroll+float64(b.height-beforeHeight); got != want {
				t.Errorf("the growth scrolled to %v, want %v", got, want)
			}
			if afterY := screenY(); afterY != beforeY {
				t.Errorf("the line in view moved from y %d to %d", beforeY, afterY)
			}
		})
	}
}

// Blocks set again with other content show it, in the rows they had.
func TestBlocksSetUpdatesContent(t *testing.T) {
	ct := newEditorTest(t, "", "one\ntwo")
	ct.st.SetBlocks([]Block{tall(0, false, 40, "Original")})
	ct.settle()
	rows := ct.st.ed.blockRows()
	id := rows[0].from
	clicks := 0
	updated := tall(0, false, 40, "Updated")
	updated.Interactive = true
	updated.Content = func(e ui.Element, b Block) {
		e.Children(func() { openButton("New content", 80, 40, func() { clicks++ }) })
	}
	ct.st.SetBlocks([]Block{updated})
	if ct.st.ed.view.blocksStale {
		t.Error("an update of the content alone made the rows' heights stale")
	}
	ct.settle()
	if _, ok := ct.tt.Find("Original"); ok {
		t.Error("the original label is still there")
	}
	if _, ok := ct.tt.Find("Updated"); !ok {
		t.Error("the updated label is not")
	}
	if err := ct.tt.Click("New content"); err != nil {
		t.Fatal(err)
	}
	ct.settle()
	if clicks != 1 {
		t.Errorf("the updated content took %d clicks", clicks)
	}
	if next := ct.st.ed.blockRows(); &next[0] != &rows[0] || next[0].from != id {
		t.Error("an update of the content alone replaced the row or its id")
	}
}

// The elements placed name their replacement by its start and their
// block by its index, never one by the other's.
func TestPlacedElementIdentities(t *testing.T) {
	ct := newEditorTest(t, "", "head\nobject\ntail")
	r := Replacement{Start: ct.st.Buffer.Offset(Pos{Line: 1}), End: ct.st.Buffer.Offset(Pos{Line: 2}), Content: func(e ui.Element, r Replacement) {
		e.Children(func() { ui.Box().Style(fillStyle) })
	}}
	ct.st.SetReplacements([]Replacement{r})
	ct.st.SetBlocks([]Block{tall(0, false, 20, "First"), tall(2, true, 30, "Second")})
	ct.settle()
	ed := &ct.st.ed
	y0, y1 := ed.scrollY, ed.scrollY+float64(ed.r.H)
	ps := ed.placeBlocks(y0, y1, ed.placeReplacements(y0, y1, nil))
	if len(ps) != 3 {
		t.Fatalf("placed %d elements, want 1 replacement and 2 blocks", len(ps))
	}
	if ps[0].block || ps[0].start != r.Start || ps[0].blockIndex != 0 {
		t.Fatalf("the replacement lost its offset: %+v", ps[0])
	}
	for i, p := range ps[1:] {
		if !p.block || p.blockIndex != i || p.start != 0 {
			t.Fatalf("block %d takes a text offset: %+v", i, p)
		}
	}
	for _, label := range []string{"First", "Second"} {
		if _, ok := ct.tt.Find(label); !ok {
			t.Fatalf("no element %q", label)
		}
	}
}
