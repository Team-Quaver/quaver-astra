package ui

import (
	"image"
	"image/color"
	"testing"

	"github.com/egoist/mygo/style"
)

// A style's zero fields follow the theme: the thumb's color and width,
// a bar six DIPs wider than the thumb, half its width as the corner, and
// 24 DIPs as the shortest thumb. A thumb wider than its bar is cut to it.
func TestScrollbarStyleResolve(t *testing.T) {
	th := *DarkTheme()
	th.Scrollbar, th.ScrollbarWidth = style.RGB(10, 20, 30), 8
	s := ScrollbarStyle{}.Resolve(&th)
	if s.TrackWidth != 14 || s.ThumbWidth != 8 || s.Radius != 4 || s.MinLength != 24 {
		t.Errorf("the defaults are %+v, want a 14 DIP bar with an 8 DIP thumb, radius 4, at least 24 long", s)
	}
	if s.Thumb != th.Scrollbar || s.Hover != th.Scrollbar || s.Active != th.Scrollbar || s.Track.A != 0 {
		t.Errorf("the default colors are %+v, want the theme's thumb and no track", s)
	}
	track, hover := style.RGB(1, 2, 3), style.RGB(4, 5, 6)
	s = ScrollbarStyle{TrackWidth: 8, ThumbWidth: 20, Radius: 1, MinLength: 5, Track: track, Hover: hover}.Resolve(&th)
	if s.ThumbWidth != 8 {
		t.Errorf("a thumb %v wide in an 8 DIP bar stays %v wide", 20, s.ThumbWidth)
	}
	if s.Radius != 1 || s.MinLength != 5 || s.Track != track || s.Hover != hover || s.Active != th.Scrollbar {
		t.Errorf("the style is %+v, want its own radius, length, track and hover, and the theme's active", s)
	}
	if s := (ScrollbarStyle{Square: true}).Resolve(&th); s.Radius != 0 || !s.Square {
		t.Errorf("a square style has radius %v and square %v, want 0 and true", s.Radius, s.Square)
	}
	if s := (ScrollbarStyle{Square: true, Radius: 2}).Resolve(&th); s.Radius != 2 || s.Square {
		t.Errorf("a radius with square has radius %v and square %v, want 2 and false", s.Radius, s.Square)
	}
	if s := (ScrollbarStyle{Flush: true}).Resolve(&th); !s.Flush {
		t.Error("a flush style is not flush")
	}
	// The theme's style is under the element's.
	th.ScrollbarStyle = ScrollbarStyle{TrackWidth: 20, Thumb: track}
	if s := (ScrollbarStyle{Thumb: hover}).Resolve(&th); s.TrackWidth != 20 || s.Thumb != hover {
		t.Errorf("over the theme's style, %+v", s)
	}
}

// Flush leaves the thumb at the ends of its track, as VS Code's scroll
// bar, and OffsetAt undoes Thumb there.
func TestScrollbarStyleFlush(t *testing.T) {
	st := ScrollbarStyle{TrackWidth: 14, ThumbWidth: 14, Square: true, Flush: true, MinLength: 20}
	s := Scrollbar{Box: Rect{0, 0, 100, 100}, View: 100, Content: 1000, Style: st}
	if start, length := s.Thumb(); start != 0 || length != 20 {
		t.Fatalf("at the top the thumb is %v long at %v, want 20 at 0", length, start)
	}
	s.Offset = 900
	if start, _ := s.Thumb(); start != 80 {
		t.Errorf("at the end the thumb starts at %v, want 80", start)
	}
	if got := s.OffsetAt(80); got != 900 {
		t.Errorf("OffsetAt(80) = %v, want 900", got)
	}
	s.Style.Flush, s.Offset = false, 0
	if start, _ := s.Thumb(); start != 2 {
		t.Errorf("with a gap the thumb starts at %v, want 2", start)
	}
	s.Offset = 900
	if start, _ := s.Thumb(); start != 78 {
		t.Errorf("with a gap at the end the thumb starts at %v, want 78", start)
	}
}

// pixelAt returns the color at (x, y) DIPs of img, of a window w DIPs wide.
func pixelAt(img *image.RGBA, w, x, y float32) color.RGBA {
	s := float32(img.Bounds().Dx()) / w
	return img.RGBAAt(int(x*s), int(y*s))
}

func asRGBA(c style.Color) color.RGBA { return color.RGBA{c.R, c.G, c.B, c.A} }

// A Scrollbar paints the thumb a scroll container shows for the same
// view, content and offset, pixel for pixel, dragged or not; and OffsetAt
// undoes Thumb.
func TestScrollbarLikeContainer(t *testing.T) {
	const content = 600
	offset := NewSignal[float32](0)
	dragging := NewSignal(false)
	var sc, bar Element
	tt := NewTester(func() {
		Row().Style(style.Width(200), style.Height(200)).Children(func() {
			sc = Column().Style(style.Width(100), style.Height(200), style.Overflow(style.Scroll)).Children(func() {
				Box().Style(style.Width(100), style.Height(content), style.NoShrink(true))
			})
			bar = Box().Style(style.Width(100), style.Height(200)).Draw(func(p *Painter, r Rect) {
				p.Scrollbar(Scrollbar{Box: r, View: r.H, Content: content, Offset: offset.Get()}, ScrollbarState{Dragging: dragging.Get()})
			})
		})
	}, 200, 200)
	same := func(what string) {
		t.Helper()
		img := tt.Image()
		s := img.Bounds().Dx() / 200
		painted := false
		for y := 0; y < 200*s; y++ {
			for x := 80 * s; x < 100*s; x++ {
				a, b := img.RGBAAt(x, y), img.RGBAAt(x+100*s, y)
				if a != b {
					t.Fatalf("%s: at (%d, %d) the container's bar is %v, the Scrollbar's %v", what, x, y, a, b)
				}
				painted = painted || a != img.RGBAAt(10*s, 10*s)
			}
		}
		if !painted {
			t.Fatalf("%s: no thumb painted", what)
		}
	}
	tt.MoveTo(Point{50, 100})
	same("at the top")
	sc.ScrollTo(0, 250)
	offset.Set(250)
	bar.Repaint()
	tt.Frame()
	same("scrolled")
	// The container's thumb held: both widen.
	g := Scrollbar{Box: Rect{0, 0, 100, 200}, View: 200, Content: content, Offset: 250}
	start, n := g.Thumb()
	dragging.Set(true)
	bar.Repaint()
	tt.Press(Point{95, start + n/2}, 0)
	tt.Frame()
	same("dragged")
	tt.Release(Point{95, start + n/2})
	for _, off := range []float32{0, 100, 250, 400} {
		g.Offset = off
		start, _ := g.Thumb()
		if got := g.OffsetAt(start); got < off-0.01 || got > off+0.01 {
			t.Errorf("OffsetAt(Thumb()) at %v = %v", off, got)
		}
	}
	if got := g.OffsetAt(-100); got != 0 {
		t.Errorf("OffsetAt above the track = %v, want 0", got)
	}
	if got := g.OffsetAt(500); got != content-200 {
		t.Errorf("OffsetAt below the track = %v, want %v", got, content-200)
	}
}

// scrollerTester shows a 100×100 scroll container labeled "scroller",
// scrolling both ways over 400×400 of content, in a 140×140 window, with
// the theme's scroll bars styled as st, the container set up by setup.
func scrollerTester(st ScrollbarStyle, setup func(Element)) (*Tester, Element) {
	var sc Element
	tt := NewTester(func() {
		th := *LightTheme()
		th.ScrollbarStyle = st
		Current().SetTheme(&th)
		sc = Box().Label("scroller").Style(style.Width(100), style.Height(100), style.Overflow(style.ScrollBoth)).Children(func() {
			Box().Label("content").OnClick(func() {}).Style(style.Width(400), style.Height(400), style.NoShrink(true), style.Background(style.RGB(255, 255, 255)))
		})
		if setup != nil {
			setup(sc)
		}
	}, 140, 140)
	return tt, sc
}

// A container's bars show while the pointer is over it, and not after it
// leaves; a theme's ScrollbarStyle paints their track and thumb, with the
// thumb's hover and drag colors, and a container's own style wins.
func TestScrollbarStylePaints(t *testing.T) {
	track, thumb, hover, active := style.RGB(10, 20, 30), style.RGB(200, 10, 20), style.RGB(30, 200, 40), style.RGB(40, 50, 220)
	tt, _ := scrollerTester(ScrollbarStyle{TrackWidth: 20, ThumbWidth: 8, MinLength: 40,
		Track: track, Thumb: thumb, Hover: hover, Active: active}, nil)
	at := func(x, y float32) color.RGBA { return pixelAt(tt.Image(), 140, x, y) }
	if c := at(90, 20); c == asRGBA(thumb) {
		t.Error("the bar shows with the pointer away")
	}
	tt.MoveTo(Point{50, 50})
	// The 20 DIP track is at x 80 to 100, its corner with the horizontal
	// bar from y 83; the 8 DIP thumb is centered in it, x 86 to 94, from
	// y 2 to 42.
	if got := at(82, 70); got != asRGBA(track) {
		t.Errorf("the track at (82, 70) is %v, want %v", got, track)
	}
	if got := at(90, 20); got != asRGBA(thumb) {
		t.Errorf("the thumb at (90, 20) is %v, want %v", got, thumb)
	}
	// Over the track, the thumb takes its hover color, and the cursor is
	// the arrow.
	tt.MoveTo(Point{90, 70})
	if got := at(90, 20); got != asRGBA(hover) {
		t.Errorf("the hovered thumb is %v, want %v", got, hover)
	}
	if c := tt.Cursor(); c != style.CursorDefault {
		t.Errorf("over the bar the cursor is %v", c)
	}
	// Dragged, its active color.
	tt.Press(Point{90, 20}, 0)
	tt.Frame()
	if got := at(90, 20); got != asRGBA(active) {
		t.Errorf("the dragged thumb is %v, want %v", got, active)
	}
	tt.Release(Point{90, 20})
	tt.MoveTo(Point{130, 130})
	if got := at(90, 20); got == asRGBA(thumb) || got == asRGBA(hover) {
		t.Errorf("the pointer gone, the thumb still paints %v", got)
	}

	// A container's own style wins over the theme's.
	blue := style.RGB(0, 0, 255)
	tt, _ = scrollerTester(ScrollbarStyle{Thumb: thumb}, func(sc Element) { sc.ScrollbarStyle(ScrollbarStyle{Thumb: blue}) })
	tt.MoveTo(Point{50, 50})
	if got := pixelAt(tt.Image(), 140, 94, 20); got != asRGBA(blue) {
		t.Errorf("a container's thumb is %v, want its own %v", got, blue)
	}
}

// A square thumb fills its bar's corners, and a thumb as wide as its bar
// changes color rather than growing when dragged, as VS Code's.
func TestScrollbarStyleSquare(t *testing.T) {
	thumb, active := style.RGB(200, 10, 20), style.RGB(40, 50, 220)
	tt, _ := scrollerTester(ScrollbarStyle{TrackWidth: 14, ThumbWidth: 14, Square: true, Thumb: thumb, Active: active}, nil)
	tt.MoveTo(Point{50, 50})
	// The 14 DIP bar is at x 86 to 100, the thumb from y 2: its top-left
	// corner is square.
	if got := pixelAt(tt.Image(), 140, 86, 2); got != asRGBA(thumb) {
		t.Errorf("the square thumb's corner is %v, want %v", got, thumb)
	}
	tt.Press(Point{93, 10}, 0)
	tt.Frame()
	// The thumb has no room to grow: x 85, just left of the bar, is the
	// content, not the dragged thumb.
	if got := pixelAt(tt.Image(), 140, 85, 20); got != (color.RGBA{255, 255, 255, 255}) {
		t.Errorf("the dragged full-width thumb grew to x 85: %v", got)
	}
	tt.Release(Point{93, 10})
}

// Dragging a thumb scrolls the content as far through it as the thumb
// goes along its track, and a press on the track pages toward it; neither
// reaches the content under the bar.
func TestScrollbarDragAndPage(t *testing.T) {
	tt, sc := scrollerTester(ScrollbarStyle{}, nil)
	tt.MoveTo(Point{50, 50})
	x := func() *nodeExt { return tt.e.ext[sc.node()] }
	g := tt.e.barGeometry(sc.node(), tt.e.absRect(sc.node()))
	if !g.vertical || !g.horizontal {
		t.Fatalf("the bars are %+v", g)
	}
	// The vertical thumb, dragged 10 DIPs down.
	tx, ty := g.v.X+g.v.W/2, g.v.Y+g.v.H/2
	tt.Press(Point{tx, ty}, 0)
	tt.MoveTo(Point{tx - 30, ty + 10})
	travel := g.vTrack.H - 4 - g.v.H
	if want := 10 * 300 / travel; !near(x().scroll.scrollY, want) || x().scroll.scrollX != 0 {
		t.Errorf("dragged 10 DIPs, scrolled to %v, %v, want 0, %v", x().scroll.scrollX, x().scroll.scrollY, want)
	}
	tt.Release(Point{tx - 30, ty + 10})
	if tt.e.barDrag.id != 0 {
		t.Error("the drag goes on after the release")
	}
	// A press below the thumb pages down, 90 of the 100 DIPs it shows.
	was := x().scroll.scrollY
	tt.MoveTo(Point{tx, 70})
	tt.Press(Point{tx, 70}, 0)
	tt.Release(Point{tx, 70})
	if !near(x().scroll.scrollY, was+90) {
		t.Errorf("a press on the track scrolled from %v to %v, want a page of 90", was, x().scroll.scrollY)
	}
	if tt.e.focused != 0 {
		t.Error("a press on the bar focused the content")
	}
}

// Scrollbars(false) hides the bars and the targets they make: a press
// there goes to the content, and the wheel still scrolls. ScrollbarAxes
// hides one of them.
func TestScrollbarsHidden(t *testing.T) {
	visible := NewSignal(false)
	tt, sc := scrollerTester(ScrollbarStyle{}, func(sc Element) {
		Effect(func() { sc.Scrollbars(visible.Get()) })
	})
	tt.MoveTo(Point{50, 50})
	plain := tt.Image()
	tt.MoveTo(Point{95, 50})
	if img := tt.Image(); sameImage(plain, img) != "" {
		t.Error("hidden bars paint")
	}
	tt.Press(Point{95, 50}, 0)
	tt.Release(Point{95, 50})
	if tt.e.barDrag.id != 0 || tt.e.ext[sc.node()].scroll.scrollY != 0 {
		t.Error("a hidden bar took the press")
	}
	tt.Scroll(Point{50, 50}, 0, 30)
	if tt.e.ext[sc.node()].scroll.scrollY != 30 {
		t.Errorf("hidden bars stop the wheel: scrolled %v", tt.e.ext[sc.node()].scroll.scrollY)
	}
	visible.Set(true)
	tt.Frame()
	if img := tt.Image(); sameImage(plain, img) == "" {
		t.Error("shown again, the bars do not paint")
	}

	tt, sc = scrollerTester(ScrollbarStyle{}, func(sc Element) { sc.ScrollbarAxes(true, false) })
	tt.MoveTo(Point{50, 50})
	g := tt.e.barGeometry(sc.node(), tt.e.absRect(sc.node()))
	if g.vertical || !g.horizontal {
		t.Errorf("ScrollbarAxes(true, false) leaves the bars %v, %v", g.horizontal, g.vertical)
	}
}

// KeepScrollbars shows a container's bars with the pointer away, looking
// as they do on hover, and a kept thumb drags as a hovered one does.
func TestKeepScrollbars(t *testing.T) {
	for _, scale := range []float32{1, 2} {
		tt, sc := scrollerTester(ScrollbarStyle{Thumb: style.RGB(240, 20, 30)}, func(sc Element) { sc.KeepScrollbars(true) })
		tt.SetScale(scale)
		tt.MoveTo(Point{120, 120})
		away := tt.Image()
		tt.MoveTo(Point{50, 50})
		if sameImage(away, tt.Image()) != "" {
			t.Errorf("scale %v: a kept bar looks otherwise with the pointer away", scale)
		}
		if c := pixelAt(away, 140, 94, 20); c != (color.RGBA{240, 20, 30, 255}) {
			t.Errorf("scale %v: the kept thumb paints %v", scale, c)
		}
		tt.MoveTo(Point{120, 120})
		g := tt.e.barGeometry(sc.node(), tt.e.absRect(sc.node()))
		x, y := g.v.X+g.v.W/2, g.v.Y+g.v.H/2
		tt.Press(Point{x, y}, 0)
		tt.MoveTo(Point{x, y + 20})
		tt.Release(Point{x, y + 20})
		if tt.e.ext[sc.node()].scroll.scrollY <= 0 {
			t.Errorf("scale %v: dragging a kept thumb did not scroll", scale)
		}
	}
}

// ScrollbarInsets moves the bars in from the container's edges; right to
// left, the vertical bar is on the left, and its corner with the
// horizontal one at the bottom left.
func TestScrollbarInsetsAndRTL(t *testing.T) {
	tt, sc := scrollerTester(ScrollbarStyle{}, func(sc Element) { sc.ScrollbarInsets(style.Pad(20, 4, 0, 0)) })
	g := tt.e.barGeometry(sc.node(), tt.e.absRect(sc.node()))
	if g.vTrack != (Rect{84, 20, 12, 71}) || g.hTrack != (Rect{0, 88, 87, 12}) {
		t.Errorf("inset, the tracks are %v and %v", g.vTrack, g.hTrack)
	}
	tt, sc = scrollerTester(ScrollbarStyle{}, nil)
	tt.SetDirection(RightToLeft)
	box := tt.e.absRect(sc.node())
	g = tt.e.barGeometry(sc.node(), box)
	if g.vTrack.X != box.X || g.hTrack.X != box.X+9 || g.hTrack.X+g.hTrack.W != box.X+box.W {
		t.Errorf("right to left, the tracks are %v and %v in %v", g.vTrack, g.hTrack, box)
	}
}

// A virtual list's bar drags and pages its rows as a container's does.
func TestScrollbarVirtualList(t *testing.T) {
	items := ints(1000)
	var l *ListElement[int, int]
	tt := NewTester(func() {
		l = List(items, self, func(i int, r ListRow) {}).RowHeight(20).Style(style.Padding(0))
	}, 300, 400)
	tt.MoveTo(Point{150, 200})
	id := l.node()
	off := func() float64 { o, _, _ := tt.e.ext[id].scroll.virt.bar(); return o }
	g := tt.e.barGeometry(id, tt.e.absRect(id))
	if !g.vertical {
		t.Fatal("the list shows no bar")
	}
	tx, ty := g.v.X+g.v.W/2, g.v.Y+g.v.H/2
	tt.Press(Point{tx, ty}, 0)
	tt.MoveTo(Point{tx, ty + 100})
	tt.Release(Point{tx, ty + 100})
	travel := g.vTrack.H - 4 - g.v.H
	if want := 100 * (20000 - g.viewH) / travel; off() < float64(want)-1 || off() > float64(want)+1 {
		t.Errorf("dragged 100 DIPs, the list is at %v, want %v", off(), want)
	}
}

// A scroll container shows its bars to the pointer over it, though it
// takes no clicks: they go to what holds it, and to what it is over.
func TestScrollbarsTakeNoClicks(t *testing.T) {
	var outer, under int
	var sc Element
	tt := NewTester(func() {
		Box().Style(style.Width(200), style.Height(200)).Children(func() {
			Box().OnClick(func() { under++ }).Style(style.Position(style.Absolute), style.Width(200), style.Height(200))
			Box().OnClick(func() { outer++ }).Style(style.Width(200), style.Height(200)).Children(func() {
				sc = ScrollView().Style(style.Height(100), style.MaxHeight(100)).Children(func() {
					Box().Style(style.Height(400))
				})
			})
		})
	}, 200, 200)
	tt.ClickAt(Point{50, 50})
	if outer != 1 || under != 0 {
		t.Fatalf("a click in the scroll container: %d to what holds it, %d to what is under it", outer, under)
	}
	tt.MoveTo(Point{50, 50})
	if !tt.e.barsShown(sc.node(), tt.e.ext[sc.node()]) {
		t.Fatal("the pointer over the container: its bars do not show")
	}
	tt.MoveTo(Point{50, 150})
	if tt.e.barsShown(sc.node(), tt.e.ext[sc.node()]) {
		t.Fatal("the pointer left the container: its bars show")
	}
}

// A scroll container shows its bars while the thumb of one inside it is
// dragged, though what was under the pointer went, as the rows the thumb
// drags away do.
func TestScrollbarsShowWhileInnerThumbDrags(t *testing.T) {
	tt := NewTester(func() {
		ScrollView().Label("page").Children(func() {
			List(ints(10000), self, textRow).RowHeight(20).Label("list").Style(style.Height(200), style.Width(300))
			Box().Style(style.Height(800))
		})
	}, 400, 300)
	page, l := tt.find("page"), box(t, tt, "list")
	p := Point{l.X + l.W - 4, l.Y + 5}
	tt.MoveTo(p)
	tt.Press(p, 0)
	if tt.e.barDrag.id != tt.find("list") {
		t.Fatalf("the press dragged %d, not the list's thumb", tt.e.barDrag.id)
	}
	// The row under the pointer went, and nothing hit it anew.
	tt.e.under = 0
	if !tt.e.barsShown(page, tt.e.ext[page]) {
		t.Error("the page hid its bars while the list's thumb dragged")
	}
	tt.Release(p)
}

// A scroll container keeps its bars while what the pointer is over goes
// from inside it, as the rows a fast scroll makes anew do.
func TestScrollbarsStayAsRowsGo(t *testing.T) {
	tt := NewTester(func() {
		ScrollView().Children(func() {
			List(ints(10000), self, func(i int, _ ListRow) {
				// What the pointer is over, made for each item.
				Row().ContextMenu(func(m *Menu) { m.Item("Open") }).Children(func() { Textf("Row %d", i) })
			}).RowHeight(20).Style(style.Height(200), style.Width(300))
			Box().Style(style.Height(800))
		})
	}, 400, 300)
	bar := func() int {
		img := tt.Image()
		n := 0
		for y := range 300 {
			for x := 388; x < 400; x++ {
				if img.Pix[img.PixOffset(x, y)] < 200 {
					n++
				}
			}
		}
		return n
	}
	p := Point{100, 50}
	tt.MoveTo(p)
	tt.Frame()
	shown := bar()
	if shown == 0 {
		t.Fatal("the page shows no bar with the pointer over it")
	}
	// Far past the rows made: the row under the pointer goes, and the
	// frame paints before the pointer is hit anew.
	tt.Scroll(p, 0, 4000)
	if got := bar(); got != shown {
		t.Errorf("the page's bar painted %d pixels as the rows went, not %d", got, shown)
	}
}
