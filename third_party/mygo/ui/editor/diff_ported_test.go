package editor

import (
	"math"
	"strconv"
	"strings"
	"testing"

	"github.com/egoist/mygo/internal/platform"
	"github.com/egoist/mygo/internal/uihook"
	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

// A press on the divider of a diff in a page focuses it without
// scrolling the page to show what it focused.
func TestDiffDividerPressKeepsThePageScroll(t *testing.T) {
	d := &DiffState{Old: NewBuffer("a\nb\nc\n"), New: NewBuffer("a\nx\nc\n"), Layout: DiffSplit}
	tt := newTester(func() {
		ui.ScrollView().Style(fillStyle).Children(func() {
			ui.Box().Style(style.Height(100), style.NoShrink(true))
			// 100 to 360 of a window 300 high.
			DiffView(d).Style(style.Width(style.Fill), style.Height(260), style.NoShrink(true))
			ui.Box().Style(style.Height(400), style.NoShrink(true))
		})
	}, 900, 300)
	tt.Frame()
	tt.Frame()
	div, ok := accessOf(tt, ui.RoleSplitter, "")
	if !ok {
		t.Fatal("the diff has no divider")
	}
	top := d.root.Bounds().Y
	x := float32(div.Bounds.X + div.Bounds.W/2)
	tt.Press(x, 200)
	tt.Frame()
	if uihook.AccessTree(tt.Tester).Focus != div.ID {
		t.Fatal("the press didn't focus the divider")
	}
	if got := d.root.Bounds().Y; got != top {
		t.Errorf("the press scrolled the page: the diff went from %v to %v", top, got)
	}
	tt.Release(x, 200)
}

// A finger dragging the divider of a diff across moves it, not a row
// around the diff that drags that way, and one going down it scrolls the
// page.
func TestDiffDividerFinger(t *testing.T) {
	d := &DiffState{Old: NewBuffer("a\nb\nc\n"), New: NewBuffer("a\nx\nc\n"), Layout: DiffSplit}
	off := ui.NewSignal(ui.Point{})
	tt := newTester(func() {
		ui.ScrollView().Style(fillStyle).Children(func() {
			ui.Box().Style(style.Height(100), style.NoShrink(true))
			// 100 to 360 of a window 300 high.
			ui.Box().Style(style.Width(style.Fill), style.Height(260), style.NoShrink(true)).
				Draggable(off, ui.DraggableOptions{Axis: style.Horizontal}).Children(func() {
				DiffView(d).Style(fillStyle)
			})
			ui.Box().Style(style.Height(400), style.NoShrink(true))
		})
	}, 900, 300)
	tt.Frame()
	tt.Frame()
	div, ok := accessOf(tt, ui.RoleSplitter, "")
	if !ok {
		t.Fatal("the diff has no divider")
	}
	x := float32(div.Bounds.X + div.Bounds.W/2)
	swipe := func(dx, dy float32) {
		p := ui.Point{X: x, Y: 250}
		tt.FingerDown(p)
		for i := float32(1); i <= 20; i++ {
			tt.FingerMove(ui.Point{X: p.X + dx*i, Y: p.Y + dy*i})
		}
		tt.FingerUp(ui.Point{X: p.X + dx*20, Y: p.Y + dy*20})
		tt.Frame()
		tt.Frame()
	}
	swipe(3, 0)
	moved, _ := accessOf(tt, ui.RoleSplitter, "")
	if got := float32(moved.Bounds.X + moved.Bounds.W/2); math.Abs(float64(got-x-60)) > 0.01 || off.Peek() != (ui.Point{}) {
		t.Errorf("the divider went from %v to %v and the row by %v, want %v and the row still", x, got, off.Peek(), x+60)
	}
	top := d.root.Bounds().Y
	x += 60
	swipe(0, -3)
	if got := d.root.Bounds().Y; got >= top {
		t.Errorf("a finger going up the divider left the page where it was: the diff at %v, was %v", got, top)
	}
}

// A side of one empty line, added or deleted, is a line high, as in a
// patch, after its header.
func TestDiffOneEmptyLine(t *testing.T) {
	added, err := ParsePatch("diff --git a/x b/x\nnew file mode 100644\n--- /dev/null\n+++ b/x\n@@ -0,0 +1 @@\n+\n")
	if err != nil {
		t.Fatal(err)
	}
	deleted, err := ParsePatch("diff --git a/x b/x\ndeleted file mode 100644\n--- a/x\n+++ /dev/null\n@@ -1 +0,0 @@\n-\n")
	if err != nil {
		t.Fatal(err)
	}
	for _, c := range []struct {
		name     string
		old, new string
		patch    []FilePatch
		role     ui.AccessRole
		number   [2]string // read in a split view, and in a unified one
	}{
		{"added", "", "\n", nil, ui.RoleInsertion, [2]string{"Line 1", "Line 1"}},
		{"added patch", "", "", added, ui.RoleInsertion, [2]string{"Line 1", "Line 1"}},
		{"deleted", "\n", "", nil, ui.RoleDeletion, [2]string{"Line 1", "Old line 1"}},
		{"deleted patch", "", "", deleted, ui.RoleDeletion, [2]string{"Line 1", "Old line 1"}},
	} {
		for _, layout := range []DiffLayout{DiffSplit, DiffUnified} {
			d, top := &DiffState{Old: NewBuffer(c.old), New: NewBuffer(c.new), Layout: layout, FitContent: true}, 0.0
			if c.patch != nil {
				d.SetPatch(c.patch[0])
				top = diffSeparatorHeight
			}
			tt := newTester(func() { DiffView(d).Style(style.Width(style.Fill)) }, 800, 600)
			tt.Frame()
			tt.Frame()
			lh := float64(d.eds[1].view.lineHeight)
			if a, b := d.LineTop(DiffOld, d.Old.LineCount()), d.LineTop(DiffNew, d.New.LineCount()); a != top+lh || b != top+lh {
				t.Errorf("%s, layout %v: the old side ends at %v, the new at %v, want %v", c.name, layout, a, b, top+lh)
			}
			if h := d.root.Bounds().H; float64(h) != top+lh {
				t.Errorf("%s, layout %v: the viewer is %v high, want %v", c.name, layout, h, top+lh)
			}
			line, ok := accessOf(tt, c.role, "")
			if !ok || line.Description != c.number[layout] || float64(line.Bounds.Y) != top || float64(line.Bounds.H) != lh {
				t.Errorf("%s, layout %v: the line is read %q at %+v (%v), want %q at %v", c.name, layout, line.Description, line.Bounds, ok, c.number[layout], top)
			}
		}
	}
}

// A minimap beside a diff shows its changes and the part in view, which
// it follows as the diff scrolls (OnView), and scrolls the diff as it is
// dragged (SetScrollY).
func TestDiffMinimap(t *testing.T) {
	var a []string
	for i := range 600 {
		a = append(a, "line "+strconv.Itoa(i))
	}
	b := append([]string(nil), a...)
	for i := 25; i < len(b); i += 50 {
		b[i] = "changed"
	}
	d := &DiffState{Old: NewBuffer(strings.Join(a, "\n")), New: NewBuffer(strings.Join(b, "\n")), KeepScrollbars: true}
	var box ui.Rect
	var scale float64
	var mini ui.Element
	d.OnView = func() { mini.Repaint() }
	tt := newTester(func() {
		c := ui.Current()
		ui.Row().Style(fillStyle).Children(func() {
			DiffView(d).Style(style.Grow(1), style.Height(style.Fill))
			mini = ui.Box().Style(style.Width(18), style.Height(style.Fill))
			mini.Draw(func(p *ui.Painter, r ui.Rect) {
				scale = float64(r.H) / max(d.LineTop(DiffNew, d.New.LineCount()), 1)
				at := func(y float64) float32 { return r.Y + float32(y*scale) }
				for _, h := range d.Hunks() {
					top := at(d.LineTop(DiffNew, h.NewStart))
					bottom := at(d.LineTop(DiffNew, max(h.NewEnd, h.NewStart+1)))
					p.Fill(ui.Rect{X: r.X, Y: top, W: r.W, H: max(bottom-top, 2)}, style.RGB(46, 160, 67), 0)
				}
				box = ui.Rect{X: r.X, Y: at(d.ScrollY()), W: r.W, H: float32(d.ViewportHeight() * scale)}
				p.Border(box, c.Theme().Border, 1, 0)
			})
			mini.OnPointer(func(ev ui.PointerEvent) {
				if ev.Kind == ui.PointerPress || ev.Kind == ui.PointerMove {
					d.SetScrollY(float64(ev.Y)/max(scale, 1e-9) - d.ViewportHeight()/2)
				}
			})
		})
	}, 800, 600)
	tt.Frame()
	tt.Frame()
	total := d.LineTop(DiffNew, d.New.LineCount())
	if box.Y != 0 || math.Abs(float64(box.H)-600*600/total) > 0.01 {
		t.Fatalf("the view's box at %v, want at the top, %v high", box, 600*600/total)
	}
	tt.Press(791, 300)
	tt.Move(791, 400)
	tt.Release(791, 400)
	tt.Frame()
	want := 400*total/600 - 300
	if want <= 0 || want >= d.eds[1].scrollMax() {
		t.Fatalf("the fixture scrolls to %v, out of 0 to %v", want, d.eds[1].scrollMax())
	}
	if math.Abs(d.ScrollY()-want) > 0.01 {
		t.Fatalf("dragging the minimap to 400 scrolled to %v, want %v", d.ScrollY(), want)
	}
	if mid := float64(box.Y + box.H/2); math.Abs(mid-400) > 0.01 {
		t.Fatalf("the view's box is centered at %v, want 400", mid)
	}
	// The wheel over the diff moves the box.
	before := box.Y
	tt.Scroll(600, 300, 0, -100)
	tt.Frame()
	if box.Y >= before {
		t.Fatalf("the view's box stayed at %v as the diff scrolled up", box.Y)
	}
}

// The line between the sides of a split view runs across the separators,
// and is dragged from over them.
func TestDiffSplitLineCrossesSeparators(t *testing.T) {
	var old strings.Builder
	for i := range 40 {
		old.WriteString("line " + strconv.Itoa(i) + "\n")
	}
	nw := strings.Replace(strings.Replace(old.String(), "line 2\n", "line two\n", 1), "line 37\n", "line thirty-seven\n", 1)
	d := &DiffState{Old: NewBuffer(old.String()), New: NewBuffer(nw), Layout: DiffSplit}
	tt := newTester(func() { DiffView(d).Style(fillStyle) }, 901, 600)
	waitCompared(t, tt, d)
	tt.Frame()
	var sep platform.AccessNode
	for _, a := range uihook.AccessTree(tt.Tester).Nodes {
		if a.Role == ui.RoleGroup && strings.HasSuffix(a.Label, "unmodified lines") {
			sep = a
		}
	}
	if sep.Bounds.H == 0 {
		t.Fatalf("no separator in %q", tt.Texts())
	}
	img := tt.Image()
	line := img.RGBAAt(450, int(d.eds[0].r.Y+d.eds[0].view.lineHeight/2))
	y := float32(sep.Bounds.Y + sep.Bounds.H/2)
	if got := img.RGBAAt(450, int(y)); got != line {
		t.Fatalf("over the separator the line is drawn %v, over the lines %v", got, line)
	}
	tt.Press(450.5, y)
	tt.Move(540.5, y)
	tt.Release(540.5, y)
	if d.SplitPercent != 60 {
		t.Fatalf("dragged from over the separator to 540 of 900 DIPs, SplitPercent is %v", d.SplitPercent)
	}
}

// A hunk's header in a split view is drawn across both sides, its text
// cut at the old side's edge; unified, nothing cuts it.
func TestDiffSplitHeaderKeepsToOldSide(t *testing.T) {
	const header = "@@ -21,6 +21,7 @@ import jakarta.servlet.AsyncContext;"
	files, err := ParsePatch("--- a/x\n+++ b/x\n" + header + "\n a\n b\n c\n+d\n e\n f\n g\n")
	if err != nil {
		t.Fatal(err)
	}
	// headerBox returns the box of the header's text, not that of the
	// separator labeled with it.
	headerBox := func(tt *tester) platform.RectF {
		t.Helper()
		a, ok := accessOf(tt, platform.RoleText, header)
		if !ok {
			t.Fatalf("no %q in %q", header, tt.Texts())
		}
		return a.Bounds
	}
	d := &DiffState{}
	d.SetPatch(files[0])
	tt := newTester(func() { DiffView(d).Style(fillStyle) }, 901, 400)
	tt.Frame()
	tt.Press(450.5, 200)
	tt.Move(0, 200)
	tt.Release(0, 200)
	tt.Frame()
	old, _, newX := sideWidths(d)
	if old > 200 {
		t.Fatalf("dragged to the left edge, the old side is %v wide", old)
	}
	sepNode, ok := accessOf(tt, ui.RoleGroup, header)
	if !ok {
		t.Fatalf("no separator %q in %q", header, tt.Texts())
	}
	sep := ui.Rect{X: float32(sepNode.Bounds.X), Y: float32(sepNode.Bounds.Y), W: float32(sepNode.Bounds.W), H: float32(sepNode.Bounds.H)}
	img := tt.Image()
	s := float32(img.Bounds().Dx()) / 901
	barMidY := int((sep.Y + sep.H/2) * s)
	barBg := img.RGBAAt(int((sep.X+sep.W-20)*s), barMidY)
	edBg := img.RGBAAt(int((newX+20)*s), int((sep.Y+sep.H+10)*s))
	if barBg == edBg {
		t.Fatalf("the header bar does not span the new side: bar=%v, editor=%v", barBg, edBg)
	}
	y0, y1 := int((sep.Y+6)*s), int((sep.Y+sep.H-6)*s)
	oldInk := false
	for py := y0; py < y1; py++ {
		for px := int(6 * s); px < int(old*s); px++ {
			if img.RGBAAt(px, py) != barBg {
				oldInk = true
				break
			}
		}
		for px := int((newX + 1) * s); px < int((sep.X+sep.W-12)*s); px++ {
			if got := img.RGBAAt(px, py); got != barBg {
				t.Fatalf("the header's text drew at (%v, %v) past the old side's right edge %v: %v != %v",
					float32(px)/s, float32(py)/s, old, got, barBg)
			}
		}
	}
	if !oldInk {
		t.Fatal("the header's text drew nothing on the old side")
	}

	// Unified, nothing cuts it: it is as wide as in a view twice as wide.
	d.Layout = DiffUnified
	tt.Frame()
	whole := headerBox(tt)
	tt.SetSize(1801, 400)
	tt.Frame()
	if r := headerBox(tt); whole.W != r.W || float32(whole.W) <= old {
		t.Fatalf("unified, the header's text is %v wide, %v in a wider view", whole.W, r.W)
	}
}
