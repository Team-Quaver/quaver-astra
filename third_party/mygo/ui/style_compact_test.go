package ui

import (
	"bytes"
	"fmt"
	"math/rand/v2"
	"testing"
	"unsafe"

	sa "github.com/egoist/mygo/internal/styleattr"
	"github.com/egoist/mygo/style"
)

// compactLooks are styles made once, as an app's package-level styles
// are: each window keeps its id in the bundle (bundleID).
var compactLooks = [...]style.Attr{
	style.Of(style.Padding(2), style.TextColor(style.RGB(10, 20, 30))),
	style.Of(style.Width(40), style.Background(style.RGB(200, 100, 0))),
	style.Of(style.Height(12), style.Hover(style.Background(style.RGB(0, 0, 200)))),
}

// compactWorld is a window whose content is made anew (gen) among
// elements of each kind of style: churn leaves its table mostly free,
// and late shows elements made then, in slots high in the table.
type compactWorld struct {
	tt                    *Tester
	gen, dyn, pick, rows  *Signal[int]
	late, listShown       *Signal[bool]
	list                  *ListElement[int, int]
	lateEl, layered, plan Element
}

func newCompactWorld(seed uint64) *compactWorld {
	w := &compactWorld{gen: NewSignal(0), dyn: NewSignal(0), pick: NewSignal(0), rows: NewSignal(20),
		late: NewSignal(false), listShown: NewSignal(false)}
	w.tt = NewTester(func() {
		Column().Children(func() {
			Text("kept").Style(compactLooks[0])
			Dynamic(func() {
				g := w.gen.Get()
				if g == 0 {
					return
				}
				r := rand.New(rand.NewPCG(seed, uint64(g)))
				for i := range 10 + r.IntN(30) {
					switch r.IntN(5) {
					case 0:
						Text(fmt.Sprint("b", i)).Style(compactLooks[r.IntN(len(compactLooks))])
					case 1:
						Text(fmt.Sprint("f", g, ".", i)).Style(style.TextColor(style.RGB(uint8(g), uint8(i), 0)))
					case 2:
						Box().Style(style.Dynamic(func() style.Attr {
							return style.Of(style.Width(float32(w.dyn.Get()%40+i)), style.Height(3))
						}))
					case 3:
						Box().Style(compactLooks[1]).Style(style.Dynamic(func() style.Attr {
							return style.Of(style.Height(float32(w.dyn.Get()%30 + i)))
						}))
					case 4:
						Button(fmt.Sprint("btn", i)).Style(style.Width(float32(60+i)), style.Hover(style.Background(style.RGB(uint8(g), 0, 0))))
					}
				}
			})
			Show(func() bool { return w.late.Get() }, func() {
				// Made after the churn: slots high in the table.
				w.lateEl = Button("late").Style(style.Width(90), style.Hover(style.Background(style.RGB(1, 2, 3))))
				w.layered = Box().Style(style.Width(77), style.Background(style.RGB(9, 9, 9))).Style(style.Dynamic(func() style.Attr {
					return style.Of(style.Height(float32(w.dyn.Get()%25 + 5)))
				}))
				w.plan = Box().Style(style.Dynamic(func() style.Attr {
					return style.Of(style.Width(float32(w.dyn.Get()%35+7)), style.Height(4))
				}))
				Text("bundled late").Style(compactLooks[2])
			})
			Show(func() bool { return w.listShown.Get() }, func() {
				w.list = List(func() []int { return ints(w.rows.Get()) }, self, func(i int, r ListRow) {
					Text(fmt.Sprint("row ", i))
				}).RowStyle(style.Padding(3))
				w.list.Style(style.Height(120))
			})
		})
	}, 600, 1600)
	w.tt.Frame()
	return w
}

// churn makes the content anew n times, then shows the late elements
// and the list, and lets the churned content go: the table's low slots
// free, the late ones' high.
func (w *compactWorld) churn(n int) {
	for i := range n {
		w.gen.Set(i + 1)
		w.tt.Frame()
	}
	w.late.Set(true)
	w.listShown.Set(true)
	w.tt.Frame()
	w.gen.Set(0)
	w.tt.Frame()
}

// rest runs what idle runs to the style table: compacting, or only the
// sweep, for the twin that does not compact. Compacting, it fails unless
// every element holds the styles it held, and reports whether any id
// moved.
func (w *compactWorld) rest(t *testing.T, compact bool) bool {
	t.Helper()
	e := w.tt.e
	if !compact {
		if e.styles.grown > 0 {
			e.sweepStyles()
		}
		return false
	}
	type held struct {
		ids [4]uint32
		s   [4]cstyle
	}
	before := make([]held, len(e.nodes))
	for i := range e.nodes {
		n := &e.nodes[i]
		h := &before[i]
		h.ids = [4]uint32{n.base, n.app, n.style, n.rstyle}
		for k, id := range h.ids {
			h.s[k] = *e.styles.get(id)
		}
	}
	e.restStyles()
	moved := false
	for i := range e.nodes {
		n := &e.nodes[i]
		if n.gen == 0 || n.flags&flagRemoved != 0 {
			continue
		}
		h := &before[i]
		ids := [4]uint32{n.base, n.app, n.style, n.rstyle}
		for k, id := range ids {
			if id != 0 && !e.styles.valid(id) {
				t.Fatalf("compacted, node %d's style %d is %#x, which names no style", i, k, id)
			}
			if !e.styles.get(id).equal(&h.s[k]) {
				t.Fatalf("compacted, node %d's style %d changed (%#x, was %#x)", i, k, id, h.ids[k])
			}
		}
		if ids != h.ids {
			moved = true
		}
	}
	return moved
}

// sameAs fails unless every element of w has the box and the styles of
// its twin's, its layers' and its view's too, and the two windows show
// the same texts and, with pixels, draw the same.
func (w *compactWorld) sameAs(t *testing.T, o *compactWorld, when string, pixels bool) {
	t.Helper()
	a, b := w.tt.e, o.tt.e
	if len(a.nodes) != len(b.nodes) {
		t.Fatalf("%s: %d nodes, the twin %d", when, len(a.nodes), len(b.nodes))
	}
	same := func(i int, what string, p, q uint32) {
		t.Helper()
		if p == 0 && q == 0 {
			return
		}
		if !a.styles.valid(p) || !b.styles.valid(q) || !sameStyle(a.styles.get(p), b.styles.get(q)) {
			t.Fatalf("%s: node %d's %s style %#x is not its twin's (%#x)", when, i, what, p, q)
		}
	}
	for i := range a.nodes {
		x, y := &a.nodes[i], &b.nodes[i]
		if x.gen != y.gen || x.flags&flagRemoved != y.flags&flagRemoved || x.state != y.state {
			t.Fatalf("%s: node %d differs from its twin's", when, i)
		}
		if x.gen == 0 || x.flags&flagRemoved != 0 {
			continue
		}
		if x.laid && (x.x != y.x || x.y != y.y || x.w != y.w || x.h != y.h) {
			t.Fatalf("%s: node %d at %v,%v %vx%v, the twin's at %v,%v %vx%v", when, i, x.x, x.y, x.w, x.h, y.x, y.y, y.w, y.h)
		}
		same(i, "base", x.base, y.base)
		same(i, "app", x.app, y.app)
		same(i, "own", x.style, y.style)
		same(i, "resolved", x.rstyle, y.rstyle)
		if xa, ya := a.ext[i], b.ext[i]; xa != nil && ya != nil && x.styled == appLayers {
			for k := range xa.layers {
				same(i, fmt.Sprint("layer ", k), uint32(xa.layers[k]), uint32(ya.layers[k]))
			}
		}
	}
	if w.list != nil && o.list != nil && w.listShown.Peek() {
		same(int(w.list.id), "row", w.list.v.rowStyle, o.list.v.rowStyle)
		for k := range w.list.v.chosen {
			same(int(w.list.id), fmt.Sprint("chosen ", k), w.list.v.chosen[k], o.list.v.chosen[k])
		}
	}
	if fmt.Sprint(w.tt.Texts()) != fmt.Sprint(o.tt.Texts()) {
		t.Fatalf("%s: the texts differ from the twin's", when)
	}
	if pixels && !bytes.Equal(w.tt.Image().Pix, o.tt.Image().Pix) {
		t.Fatalf("%s: the window draws otherwise than its twin", when)
	}
}

// sameStyle reports whether two styles of two tables are the same, their
// states' styles, each table's own, compared by what they hold.
func sameStyle(p, q *cstyle) bool {
	x, y := *p, *q
	var xs, ys []*unsafe.Pointer
	sa.EachState(x.p(), func(at *unsafe.Pointer) { xs = append(xs, at) })
	sa.EachState(y.p(), func(at *unsafe.Pointer) { ys = append(ys, at) })
	if len(xs) != len(ys) {
		return false
	}
	for i := range xs {
		a, b := (*cstyle)(*xs[i]), (*cstyle)(*ys[i])
		if (a == nil) != (b == nil) || a != nil && !sameStyle(a, b) {
			return false
		}
		*xs[i], *ys[i] = nil, nil
	}
	return x.equal(&y)
}

// twins returns a window that compacts at rest and one that does not,
// churned alike and compacted once.
func twins(t *testing.T) (c, s *compactWorld) {
	c, s = newCompactWorld(1), newCompactWorld(1)
	c.churn(40)
	s.churn(40)
	n := len(c.tt.e.styles.list)
	if !c.rest(t, true) {
		t.Fatalf("nothing moved in a table of %d slots, %d free", n, len(c.tt.e.styles.free))
	}
	s.rest(t, false)
	if m := len(c.tt.e.styles.list); 2*m > n {
		t.Fatalf("compacted, the table has %d slots, was %d", m, n)
	}
	c.sameAs(t, s, "compacted", true)
	return c, s
}

// TestStyleCompactionHolders checks each kind of holder of a style id
// after the window's table was compacted: it was moved with its style,
// or it makes its style again, and the window draws as its twin that did
// not compact.
func TestStyleCompactionHolders(t *testing.T) {
	both := func(c, s *compactWorld, act func(w *compactWorld)) {
		act(c)
		act(s)
		c.tt.Frame()
		s.tt.Frame()
	}
	t.Run("elements", func(t *testing.T) {
		// base (a button's own), app, style and rstyle, its states'
		// resolved: hovered after the move.
		c, s := twins(t)
		r, _ := c.tt.Find("late")
		both(c, s, func(w *compactWorld) { w.tt.MoveTo(Point{r.X + 2, r.Y + 2}) })
		c.sameAs(t, s, "hovered", true)
		if c.tt.e.n(c.lateEl.id).states()&uint16(stateHover) == 0 {
			t.Fatal("the late button is not hovered")
		}
	})
	t.Run("layers", func(t *testing.T) {
		// An element's layers (appLayers) and the ping-pong slots their
		// merge takes (appPing): a bound layer changed after the move.
		c, s := twins(t)
		if c.tt.e.n(c.layered.id).styled != appLayers {
			t.Fatal("the layered box has no layers")
		}
		for v := range 4 {
			both(c, s, func(w *compactWorld) { w.dyn.Set(v + 1) })
			c.sameAs(t, s, fmt.Sprint("layers, dyn ", v+1), true)
		}
	})
	t.Run("dynamic", func(t *testing.T) {
		// A Dynamic's style before (prev, read from the element) and its
		// ping-pong slots (dynamicID's ping, in the binding).
		c, s := twins(t)
		for v := range 4 {
			both(c, s, func(w *compactWorld) { w.dyn.Set(10 + v) })
			c.sameAs(t, s, fmt.Sprint("dynamic, dyn ", 10+v), true)
		}
		if got := c.tt.e.style(c.plan.id).Width; got != style.Px(float32(13%35+7)) {
			t.Fatalf("the Dynamic's width is %v", got)
		}
	})
	t.Run("bundles", func(t *testing.T) {
		// A bundle keeps its id for the window (bundleID): an element
		// given it after the move takes the style the others hold.
		c, s := twins(t)
		both(c, s, func(w *compactWorld) { w.gen.Set(7) })
		c.sameAs(t, s, "bundles given again", true)
		e := c.tt.e
		var ids []uint32
		for i := range e.nodes {
			n := &e.nodes[i]
			if n.gen != 0 && n.flags&flagRemoved == 0 && n.app != 0 && e.styles.get(n.app).equal(e.styles.get(e.styles.bundleID(compactBundle(0)))) {
				ids = append(ids, n.app)
			}
		}
		if len(ids) < 2 {
			t.Fatalf("%d elements hold the first look", len(ids))
		}
		for _, id := range ids {
			if id != ids[0] {
				t.Fatalf("the elements given one bundle hold %#x and %#x", ids[0], id)
			}
		}
	})
	t.Run("views", func(t *testing.T) {
		// A list's row styles, which its view keeps for the rows it
		// makes later (virtual.eachStyleID): moved, and rows made after
		// the move take them.
		c, s := twins(t)
		e := c.tt.e
		if c.list.v.chosen == s.list.v.chosen {
			t.Fatalf("the list's row styles did not move: %#x", c.list.v.chosen)
		}
		for _, id := range c.list.v.chosen {
			if !e.styles.valid(id) {
				t.Fatalf("a row style %#x the list keeps names no style", id)
			}
		}
		both(c, s, func(w *compactWorld) { w.rows.Set(40) })
		both(c, s, func(w *compactWorld) { w.list.ScrollTo(39, style.End) })
		c.sameAs(t, s, "rows made after", true)
		if !c.tt.HasText("row 39") {
			t.Fatal("the list does not show its last row")
		}
	})
}

// TestStyleCompactionToolbar checks the base styles a toolbar's look
// went over (toolbar.flats), which no element holds while it shows: kept
// and moved, a button taken out of the toolbar after a compaction gets
// its base back.
func TestStyleCompactionToolbar(t *testing.T) {
	many := NewSignal(true)
	var bold, plain, out Element
	tt := NewTester(func() {
		Column().Children(func() {
			Show(func() bool { return many.Get() }, func() {
				for i := range 800 {
					Box().Style(style.Width(float32(i)+0.5), style.Height(1))
				}
			})
			out = Column()
			plain = Button("plain")
			Toolbar(func() {
				bold = Button("bold")
			})
		})
	}, 600, 800)
	tt.Frame()
	e := tt.e
	want := *e.styles.get(e.n(plain.id).base)
	plain.Remove()
	many.Set(false)
	tt.Frame()
	n := len(e.styles.list)
	e.restStyles()
	if 2*len(e.styles.list) > n {
		t.Fatalf("not compacted: %d slots, was %d", len(e.styles.list), n)
	}
	tt.Frame()
	if !bold.ReparentTo(out) {
		t.Fatal("not taken out of the toolbar")
	}
	tt.Frame()
	if b := e.n(bold.id).base; !e.styles.valid(b) || !e.styles.get(b).equal(&want) {
		t.Fatalf("the button out of the toolbar has base %#x, not a button's", b)
	}
}

// TestStyleSweepKeepsToolbarBases checks the base style a toolbar's look
// went over (toolbar.flats), which no element holds while the button is
// in the toolbar: a frame's sweep keeps it, so that the button taken out
// of the toolbar after the slot could be made again gets its own base
// back, not the style made there.
func TestStyleSweepKeepsToolbarBases(t *testing.T) {
	more := NewSignal(0)
	var bold, plain, out Element
	tt := NewTester(func() {
		Column().Children(func() {
			out = Column()
			plain = Button("plain")
			Toolbar(func() {
				bold = Button("bold")
			})
			Dynamic(func() {
				for i := range more.Get() {
					Box().Style(style.Width(float32(i) + 0.75))
				}
			})
		})
	}, 600, 800)
	tt.Frame()
	e := tt.e
	want := *e.styles.get(e.n(plain.id).base)
	plain.Remove()
	tt.Frame()
	e.sweepStyles() // a frame's
	more.Set(50)
	tt.Frame()
	if !bold.ReparentTo(out) {
		t.Fatal("not taken out of the toolbar")
	}
	tt.Frame()
	if b := e.n(bold.id).base; !e.styles.valid(b) || !e.styles.get(b).equal(&want) {
		t.Fatalf("the button out of the toolbar has base %#x (width %v), not a button's", b, e.styles.get(b).Width)
	}
}

// TestStyleCompactionAfterFrameSweep checks a table at rest whose last
// sweep, at a frame's start, came before that frame freed the elements
// removed, with no style made since: what they held is swept before
// anything moves, and every element shown keeps its styles.
func TestStyleCompactionAfterFrameSweep(t *testing.T) {
	early, many := NewSignal(true), NewSignal(true)
	var kept []Element
	boxes := func(n int, w float32) {
		for i := range n {
			Box().Style(style.Width(float32(i)+w), style.Height(1))
		}
	}
	tt := NewTester(func() {
		Column().Children(func() {
			// Slots in this order: the early boxes', freed first, the
			// kept boxes', and then the many boxes'.
			Show(func() bool { return early.Get() }, func() { boxes(300, 0.125) })
			for i := range 40 {
				kept = append(kept, Box().Style(style.Width(float32(i)+0.25), style.Height(2)))
			}
			Show(func() bool { return many.Get() }, func() { boxes(800, 0.5) })
		})
	}, 600, 800)
	tt.Frame()
	e := tt.e
	want := make([]cstyle, len(kept))
	for i, k := range kept {
		want[i] = *e.styles.get(e.n(k.id).style)
	}
	churn := 0
	sweepDue := func() {
		for range styleSweepAt + 1 {
			churn++
			e.styles.styleID(style.Height(float32(churn) + 0.5))
		}
	}
	early.Set(false)
	tt.Frame()
	sweepDue()
	tt.Frame() // it sweeps what the early boxes held
	sweepDue()
	many.Set(false)
	tt.Frame() // it sweeps as it starts, then frees the many boxes
	if e.styles.grown != 0 {
		t.Fatalf("%d styles made since the frame's sweep", e.styles.grown)
	}
	e.restStyles()
	for i, k := range kept {
		if id := e.n(k.id).style; !e.styles.valid(id) || int(id&styleSlotMask) >= len(e.styles.list) || !e.styles.get(id).equal(&want[i]) {
			t.Fatalf("at rest, box %d's style %#x is not its own (%d slots)", i, id, len(e.styles.list))
		}
	}
	tt.Frame()
}

// TestStyleListsRemadeLetGo checks that the row styles a list keeps
// for the rows it makes later go with the list: a list made anew 300
// times, each with rows of its own style, leaves a table at rest of what
// the last one shows.
func TestStyleListsRemadeLetGo(t *testing.T) {
	gen := NewSignal(0)
	tt := NewTester(func() {
		Dynamic(func() {
			g := gen.Get()
			List(ints(5), self, func(i int, r ListRow) { Text("row") }).RowStyle(style.Padding(float32(g) + 0.5))
		})
	}, 300, 400)
	tt.Frame()
	for g := range 300 {
		gen.Set(g + 1)
		tt.Frame()
	}
	e := tt.e
	e.restStyles()
	if e.styles.grown > 0 {
		e.sweepStyles()
	}
	if live := len(e.styles.list) - len(e.styles.free); live > 100 {
		t.Fatalf("%d styles live at rest after 300 lists, for one list", live)
	}
}

// TestStyleSweepKeepsTheTable checks that a window that draws, making
// thousands of styles a frame, sweeps as before: its table is not cut or
// made again at a frame's sweep, only at rest.
func TestStyleSweepKeepsTheTable(t *testing.T) {
	tt := NewTester(func() { Column() }, 200, 200)
	tt.Frame()
	e := tt.e
	k := 0
	cycle := func() {
		for range 5000 {
			k++
			e.styles.styleID(style.Width(float32(k) + 0.5))
		}
		tt.Frame() // due: it sweeps as the frame starts
	}
	for range 4 {
		cycle()
	}
	p, c := &e.styles.list[:1][0], cap(e.styles.list)
	for range 20 {
		cycle()
	}
	if q := &e.styles.list[:1][0]; q != p || cap(e.styles.list) != c {
		t.Fatalf("the table was made again as the window drew: cap %d, was %d", cap(e.styles.list), c)
	}
}

// layeredWindow is a window of 500 boxes, each with a constant style and
// a Dynamic one: 500 elements holding layers.
func layeredWindow() *Tester {
	v := NewSignal(1)
	tt := NewTester(func() {
		Column().Children(func() {
			for i := range 500 {
				Box().Style(style.Width(float32(i%7 + 1))).Style(style.Dynamic(func() style.Attr {
					return style.Of(style.Height(float32(v.Get() + i%5)))
				}))
			}
		})
	}, 600, 1600)
	tt.Frame()
	return tt
}

// TestStyleSweepAllocs checks that a frame's sweep over elements with
// layers allocates nothing: no id it keeps (eachStyleID) escapes.
func TestStyleSweepAllocs(t *testing.T) {
	e := layeredWindow().e
	e.sweepStyles()
	if a := testing.AllocsPerRun(20, e.sweepStyles); a != 0 {
		t.Fatalf("a sweep of 500 layered elements: %v allocs, want 0", a)
	}
}

// BenchmarkStyleSweepLayered is a frame's sweep of 500 elements with
// layers.
func BenchmarkStyleSweepLayered(b *testing.B) {
	e := layeredWindow().e
	b.ReportAllocs()
	for b.Loop() {
		e.sweepStyles()
	}
}

// compactBundle returns the bundle of compactLooks[i].
func compactBundle(i int) *sa.Bundle {
	_, _, p := sa.Words(compactLooks[i])
	return (*sa.Bundle)(p)
}

// FuzzStyleCompaction compacts a window's style table between random
// changes of its content, its bound styles, its list and the pointer,
// and checks each time that every element's styles and box are its
// twin's, a window that only sweeps.
func FuzzStyleCompaction(f *testing.F) {
	for seed := range 6 {
		f.Add(uint64(seed))
	}
	f.Fuzz(func(t *testing.T, seed uint64) {
		r := rand.New(rand.NewPCG(seed, 0x636f6d70616374))
		c, s := newCompactWorld(seed), newCompactWorld(seed)
		moved := 0
		for step := range 60 {
			op, v := r.IntN(7), r.IntN(100)
			for _, w := range []*compactWorld{c, s} {
				switch op {
				case 0, 1:
					// Made anew a few times: styles enough to compact.
					for range 1 + v%8 {
						w.gen.Set(w.gen.Peek() + 1)
						w.tt.Frame()
					}
				case 2:
					w.dyn.Set(v)
				case 3:
					w.late.Set(!w.late.Peek())
				case 4:
					w.listShown.Set(!w.listShown.Peek())
				case 5:
					w.gen.Set(0)
				case 6:
					w.tt.MoveTo(Point{float32(v * 8), float32(v * 25)})
				}
				w.tt.Frame()
			}
			if r.IntN(3) == 0 {
				if c.rest(t, true) {
					moved++
				}
				s.rest(t, false)
				c.tt.Frame()
				s.tt.Frame()
				c.sameAs(t, s, fmt.Sprint("seed ", seed, " step ", step), true)
				continue
			}
			c.sameAs(t, s, fmt.Sprint("seed ", seed, " step ", step), false)
		}
		t.Logf("seed %d: %d compactions moved styles", seed, moved)
	})
}

// BenchmarkStyleRest is what idle does to a window's style table of n
// slots, live of them held by elements made after the others, which no
// element holds: the sweep alone, and the sweep with the compaction.
func BenchmarkStyleRest(b *testing.B) {
	for _, c := range []struct{ n, live int }{{1000, 300}, {20000, 1000}} {
		for _, compact := range []bool{false, true} {
			name := fmt.Sprintf("slots=%d/live=%d/sweep", c.n, c.live)
			if compact {
				name = fmt.Sprintf("slots=%d/live=%d/compact", c.n, c.live)
			}
			b.Run(name, func(b *testing.B) {
				b.ReportAllocs()
				for range b.N {
					b.StopTimer()
					show := NewSignal(false)
					tt := NewTester(func() {
						Column().Children(func() {
							Show(func() bool { return show.Get() }, func() {
								for i := range c.live {
									Text("t").Style(style.Width(float32(i)+0.25), style.TextColor(style.RGB(uint8(i), 1, 2)))
								}
							})
						})
					}, 400, 300)
					e := tt.e
					for i := range c.n - c.live {
						e.styles.styleID(style.Width(float32(i) + 0.5))
					}
					show.Set(true)
					tt.Frame()
					b.StartTimer()
					if compact {
						e.restStyles()
					} else {
						e.sweepStyles() // what a frame's sweep costs
					}
					b.StopTimer()
					if compact && 2*len(e.styles.list) > c.n {
						b.Fatalf("compacted, %d slots of %d", len(e.styles.list), c.n)
					}
					tt.Close()
				}
			})
		}
	}
}

// BenchmarkStyleFrameAfterRest is a frame of a window whose content was
// made anew, the first after a rest (restStyles: the table compacted,
// its caches cleared) or with none: one that changes its bound styles
// (restyle), or that makes its content anew (remake).
func BenchmarkStyleFrameAfterRest(b *testing.B) {
	for _, remake := range []bool{false, true} {
		for _, rest := range []bool{false, true} {
			name := map[bool]string{false: "restyle", true: "remake"}[remake]
			b.Run(fmt.Sprint(name, "/rest=", rest), func(b *testing.B) {
				w := newCompactWorld(1)
				w.churn(40)
				b.ReportAllocs()
				for i := range b.N {
					b.StopTimer()
					for range 4 {
						w.gen.Set(w.gen.Peek() + 1)
						w.tt.Frame()
					}
					w.gen.Set(0)
					w.tt.Frame()
					if rest {
						w.tt.e.restStyles()
					}
					b.StartTimer()
					if remake {
						w.gen.Set(i%40 + 1)
					} else {
						w.dyn.Set(i + 1)
					}
					w.tt.Frame()
				}
			})
		}
	}
}

// TestStyleCompactionGridAndTable checks the ids the other views keep
// for rows they make later, and the bindings that make their style
// again: a grid's row and cell styles (virtual.eachStyleID), a table's
// rows' (its list's), chosen and striped (styleRow), a property bound
// among layers (BindEval, own) and a When (BindWhen, bundleID). Each
// changes after the move, and the window draws as its twin that did not
// compact.
func TestStyleCompactionGridAndTable(t *testing.T) {
	type world struct {
		tt       *Tester
		many, on *Signal[bool]
		v, rows  *Signal[int]
		gsel     *Signal[int]
		cells    *Signal[ColumnRange]
		trows    *Set[int]
		grid     *GridElement[int, int]
		table    *TableElement[int, int]
	}
	newWorld := func() *world {
		w := &world{many: NewSignal(true), on: NewSignal(false), v: NewSignal(0), rows: NewSignal(6),
			gsel: NewSignal(-1), cells: NewSignal(ColumnRange{}), trows: NewSet[int]()}
		late := NewSignal(false)
		w.tt = NewTester(func() {
			Column().Children(func() {
				Show(func() bool { return w.many.Get() }, func() {
					for i := range 900 {
						Box().Style(style.Width(float32(i)+0.5), style.Height(0.25))
					}
				})
				Show(func() bool { return late.Get() }, func() {
					w.grid = GridView(func() []int { return ints(w.rows.Get()) }, self, func(i int, r ListRow) {
						Text(fmt.Sprint("cell ", i))
					}).Select(w.gsel)
					w.grid.Style(style.Height(120))
					cols := []TableColumn{{ID: "a", Title: "A"}, {ID: "b", Title: "B"}}
					w.table = Table(func() []int { return ints(w.rows.Get()) }, self, cols, func(row, col int) {
						Textf("t%d.%d", row, col)
					}).SelectMany(w.trows).CellSelect(w.cells).CellsStyle(CellsStyle{Stripe: style.RGB(240, 240, 200)})
					w.table.Style(style.Height(160))
					Box().Style(style.Width(33), style.Height(7)).Style(style.Background(func() style.Color {
						return style.RGB(uint8(w.v.Get()*40), 10, 10)
					})).Style(style.When(func() bool { return w.on.Get() }, style.Height(19)))
					Box().Style(style.Width(21), style.When(func() bool { return w.on.Get() }, style.Height(17), style.Background(style.RGB(0, 200, 0))))
				})
			})
		}, 700, 1400)
		w.tt.Frame()
		late.Set(true)
		w.tt.Frame()
		w.many.Set(false)
		w.tt.Frame()
		return w
	}
	same := func(c, s *world, when string) {
		t.Helper()
		if fmt.Sprint(c.tt.Texts()) != fmt.Sprint(s.tt.Texts()) {
			t.Fatalf("%s: the texts differ from the twin's", when)
		}
		a, b := c.tt.e, s.tt.e
		for i := range a.nodes {
			x, y := &a.nodes[i], &b.nodes[i]
			if x.gen != 0 && x.flags&flagRemoved == 0 && x.laid && (x.x != y.x || x.y != y.y || x.w != y.w || x.h != y.h) {
				t.Fatalf("%s: node %d at %v,%v %vx%v, the twin's at %v,%v %vx%v", when, i, x.x, x.y, x.w, x.h, y.x, y.y, y.w, y.h)
			}
		}
		if !bytes.Equal(c.tt.Image().Pix, s.tt.Image().Pix) {
			t.Fatalf("%s: the window draws otherwise than its twin", when)
		}
	}
	c, s := newWorld(), newWorld()
	n := len(c.tt.e.styles.list)
	c.tt.e.restStyles()
	if s.tt.e.styles.grown > 0 {
		s.tt.e.sweepStyles()
	}
	if m := len(c.tt.e.styles.list); 2*m > n {
		t.Fatalf("not compacted: %d slots, was %d", m, n)
	}
	if c.grid.v.chosen == s.grid.v.chosen || c.table.Rows.v.chosen == s.table.Rows.v.chosen {
		t.Fatalf("the grid's or the table's row styles did not move: %#x, %#x", c.grid.v.chosen, c.table.Rows.v.chosen)
	}
	c.tt.Frame()
	s.tt.Frame()
	same(c, s, "compacted")
	steps := []struct {
		name string
		do   func(w *world)
	}{
		{"grid chosen", func(w *world) { w.gsel.Set(3) }},
		{"table rows chosen", func(w *world) { w.trows.Add(1); w.cells.Set(ColumnRange{Cursor: "b", Anchor: "a"}) }},
		{"table cells all", func(w *world) { w.trows.Add(4); w.cells.Set(ColumnRange{All: true}) }},
		{"bound among layers", func(w *world) { w.v.Set(3) }},
		{"when", func(w *world) { w.on.Set(true) }},
		{"rows made after", func(w *world) { w.rows.Set(9) }},
		{"grid chosen again", func(w *world) { w.gsel.Set(8) }},
		{"bound again", func(w *world) { w.v.Set(5) }},
		{"when off", func(w *world) { w.on.Set(false) }},
	}
	for i, st := range steps {
		st.do(c)
		st.do(s)
		c.tt.Frame()
		s.tt.Frame()
		same(c, s, st.name)
		if i%3 == 2 {
			c.tt.e.restStyles()
			c.tt.Frame()
			same(c, s, st.name+", at rest again")
		}
	}
}

// TestStyleRestCutsAFreeEnd checks a table whose free slots are all
// above those held already, as a window's that showed many elements
// after the rest of its content and let them go: nothing has to move,
// and the free end is cut.
func TestStyleRestCutsAFreeEnd(t *testing.T) {
	many := NewSignal(false)
	tt := NewTester(func() {
		Column().Children(func() {
			Text("kept").Style(style.Padding(2))
			Show(func() bool { return many.Get() }, func() {
				for i := range 900 {
					Box().Style(style.Width(float32(i)+0.5), style.Height(1))
				}
			})
		})
	}, 300, 300)
	tt.Frame()
	many.Set(true)
	tt.Frame()
	many.Set(false)
	tt.Frame()
	e := tt.e
	n := len(e.styles.list)
	e.restStyles()
	if m := len(e.styles.list); 2*m > n || len(e.styles.free) != 0 {
		t.Fatalf("at rest, the table keeps %d slots (was %d), %d of them free", m, n, len(e.styles.free))
	}
	if !tt.HasText("kept") {
		t.Fatal("the text kept is gone")
	}
}

// TestStyleBundleCutOff checks a bundle's id (bundleID) whose slot was
// cut off at rest after being made and swept until its generation came
// round to the bundle's again: it names no style past the table's end,
// and the bundle makes its style again.
func TestStyleBundleCutOff(t *testing.T) {
	many := NewSignal(true)
	tt := NewTester(func() {
		Column().Children(func() {
			Show(func() bool { return many.Get() }, func() {
				for i := range 600 {
					Box().Style(style.Width(float32(i)+0.5), style.Height(1))
				}
			})
			Box().Style(style.Width(4321), style.Height(3))
		})
	}, 300, 300)
	tt.Frame()
	e := tt.e
	st := &e.styles
	look := style.Of(style.Width(12345), style.Height(6))
	_, _, p := sa.Words(look)
	b := (*sa.Bundle)(p)
	id := st.bundleID(b)
	slot := id & styleSlotMask
	many.Set(false)
	tt.Frame()
	for i := 0; ; i++ {
		e.sweepStyles() // the slot is freed: its next generation
		if uint32(st.gens[slot]) == id>>styleSlotBits {
			break
		}
		if i > 2*styleGenMask {
			t.Fatal("the slot's generation never came round")
		}
		if got := st.styleID(style.Width(float32(i)+0.75), style.Height(9)); got&styleSlotMask != slot {
			t.Fatalf("made in slot %d, not %d", got&styleSlotMask, slot)
		}
	}
	e.restStyles()
	if int(slot) < len(st.list) {
		t.Fatalf("slot %d not cut off (%d slots)", slot, len(st.list))
	}
	if st.valid(id) {
		t.Fatalf("the bundle's id %#x names a style past the table's end (%d slots)", id, len(st.list))
	}
	got := st.bundleID(b)
	if !st.valid(got) || st.get(got).Width != style.Px(12345) {
		t.Fatalf("the bundle's style made again is %#x, width %v", got, st.get(got).Width)
	}
}

// TestStyleRestGuarded checks that a window does not rest its style
// table where ids are held in variables: in a frame, an event's
// handling, a Dynamic's remaking, or before a flush's layers merge. Once
// out of those, it does.
func TestStyleRestGuarded(t *testing.T) {
	for _, c := range []struct {
		name    string
		in, out func(e *engine)
	}{
		{"frame", func(e *engine) { e.inFrame = true }, func(e *engine) { e.inFrame = false }},
		{"handling", func(e *engine) { e.handling++ }, func(e *engine) { e.handling-- }},
		{"remaking", func(e *engine) { e.replacing = 1 }, func(e *engine) { e.replacing = 0 }},
		{"layers due", func(e *engine) { e.layersDue = append(e.layersDue, queuedLayers{}) }, func(e *engine) { e.layersDue = e.layersDue[:0] }},
	} {
		t.Run(c.name, func(t *testing.T) {
			w := newCompactWorld(1)
			w.churn(40)
			e := w.tt.e
			n, grown := len(e.styles.list), e.styles.grown
			c.in(e)
			e.restStyles()
			c.out(e)
			if len(e.styles.list) != n || e.styles.grown != grown {
				t.Fatalf("rested in it: %d slots, was %d; %d made since the last sweep, was %d", len(e.styles.list), n, e.styles.grown, grown)
			}
			e.restStyles()
			if 2*len(e.styles.list) > n {
				t.Fatalf("out of it, not rested: %d slots, was %d", len(e.styles.list), n)
			}
		})
	}
}

// TestStyleRestRegrowAfterCut checks a bundle's id of a slot cut off at
// rest after the table grows back past it: the slot made again keeps its
// generation, so the id names no style there, and the bundle makes its
// own again.
func TestStyleRestRegrowAfterCut(t *testing.T) {
	many := NewSignal(true)
	tt := NewTester(func() {
		Column().Children(func() {
			Box().Style(style.Width(4321), style.Height(3))
			Show(func() bool { return many.Get() }, func() {
				for i := range 600 {
					Box().Style(style.Width(float32(i)+0.5), style.Height(1))
				}
			})
		})
	}, 300, 300)
	tt.Frame()
	e := tt.e
	st := &e.styles
	look := style.Of(style.Width(12345), style.Height(6))
	_, _, p := sa.Words(look)
	b := (*sa.Bundle)(p)
	id := st.bundleID(b)
	slot := id & styleSlotMask
	many.Set(false)
	tt.Frame()
	e.restStyles()
	if int(slot) < len(st.list) {
		t.Fatalf("slot %d not cut off (%d slots)", slot, len(st.list))
	}
	for i := 0; len(st.list) <= int(slot); i++ {
		st.styleID(style.Width(float32(i)+0.25), style.Height(7))
	}
	if st.valid(id) {
		t.Fatalf("the bundle's id %#x names the style made again in its slot", id)
	}
	if got := st.bundleID(b); st.get(got).Width != style.Px(12345) {
		t.Fatalf("the bundle's style is %#x, width %v", got, st.get(got).Width)
	}
}

// TestStyleCompactionStaleIDs checks the ids of styles moved that are
// kept where compaction does not reach, after the slot they name was cut
// off, made again and came round to their generation, as 1,023 reuses
// would (alias): a bundle's (bundleID), the ping-pong slots of a merge of
// layers with a bound one (appPing) and of a Dynamic (dynamicID's ping),
// and a binding's last (restyled). None names the style made there, nor
// changes it.
func TestStyleCompactionStaleIDs(t *testing.T) {
	type world struct {
		tt       *Tester
		v        *Signal[int]
		lay, dyn Element
	}
	// rested returns a world compacted at rest, its values changed n
	// times before, and calls before with it first.
	rested := func(t *testing.T, n int, before func(w *world)) *world {
		w := &world{v: NewSignal(0)}
		many := NewSignal(true)
		w.tt = NewTester(func() {
			Column().Children(func() {
				Show(func() bool { return many.Get() }, func() {
					for i := range 600 {
						Box().Style(style.Width(float32(i)+0.5), style.Height(1))
					}
				})
				w.lay = Box().Style(style.Width(33), style.Height(7)).Style(style.Background(func() style.Color {
					return style.RGB(uint8(w.v.Get()), 10, 10)
				})).Style(style.Opacity(0.5))
				w.dyn = Box().Style(style.Dynamic(func() style.Attr {
					return style.Of(style.Width(float32(w.v.Get()%35+7)), style.Height(4))
				}))
				Button("late").Style(style.Width(90), style.Hover(style.Background(style.RGB(1, 2, 3))))
			})
		}, 400, 800)
		w.tt.e.insp = nil // the ping-pong slots are a window's without developer tools
		w.tt.Frame()
		for i := range n {
			w.v.Set(i + 1)
			w.tt.Frame()
		}
		before(w)
		many.Set(false)
		w.tt.Frame()
		e := w.tt.e
		ids := func() [2]uint32 { return [2]uint32{e.n(w.lay.id).app, e.n(w.dyn.id).app} }
		was := ids()
		e.restStyles()
		if ids() == was {
			t.Fatal("nothing moved")
		}
		return w
	}
	// alias makes the slot of id again, cut off at rest, and gives it
	// id's generation: the style there, a binding's own, is not id's.
	alias := func(t *testing.T, st *styleTable, id uint32) (cstyle, uint32) {
		t.Helper()
		slot := id & styleSlotMask
		if int(slot) < len(st.list) {
			t.Fatalf("slot %d not cut off (%d slots)", slot, len(st.list))
		}
		var got uint32
		for i := 0; len(st.list) <= int(slot); i++ {
			got = st.styleID(style.Width(float32(i)+0.375), style.Height(11))
		}
		if got&styleSlotMask != slot {
			t.Fatalf("made in slot %d, not %d", got&styleSlotMask, slot)
		}
		st.gens[slot], st.hashed[slot] = uint16(id>>styleSlotBits), hashOwn
		return st.list[slot], slot
	}
	t.Run("bundle", func(t *testing.T) {
		// The late button's style, which it holds.
		look := style.Of(style.Width(90), style.Hover(style.Background(style.RGB(1, 2, 3))))
		_, _, p := sa.Words(look)
		b := (*sa.Bundle)(p)
		var id uint32
		w := rested(t, 0, func(w *world) { id = w.tt.e.styles.bundleID(b) })
		st := &w.tt.e.styles
		alias(t, st, id)
		if got := st.bundleID(b); got == id || st.get(got).Width != style.Px(90) {
			t.Fatalf("the bundle's id is %#x (was %#x), width %v", got, id, st.get(got).Width)
		}
	})
	for n := range 2 {
		t.Run(fmt.Sprint("pings ", n), func(t *testing.T) {
			var lay, dyn uint32
			w := rested(t, 2+n, func(w *world) {
				lay, dyn = w.tt.e.n(w.lay.id).app, w.tt.e.n(w.dyn.id).app
				if p := w.tt.e.ext[w.lay.id].appPing; p[0] == 0 || p[1] == 0 {
					t.Fatalf("the merge's ping-pong slots are %#x", p)
				}
			})
			st := &w.tt.e.styles
			if lay&styleSlotMask > dyn&styleSlotMask {
				lay, dyn = dyn, lay
			}
			wasLay, slotLay := alias(t, st, lay)
			wasDyn, slotDyn := alias(t, st, dyn)
			w.v.Set(23)
			w.tt.Frame()
			if !st.list[slotLay].equal(&wasLay) || !st.list[slotDyn].equal(&wasDyn) {
				t.Fatal("a binding wrote over a slot its stale ping named")
			}
			e := w.tt.e
			if c := e.style(w.lay.id).Background; c != style.RGB(23, 10, 10) {
				t.Fatalf("the layered box's background is %v", c)
			}
			if wd := e.style(w.dyn.id).Width; wd != style.Px(23%35+7) {
				t.Fatalf("the Dynamic's width is %v", wd)
			}
		})
	}
	t.Run("binding", func(t *testing.T) {
		var last uint32
		w := rested(t, 0, func(w *world) { last = w.tt.e.n(w.dyn.id).style })
		st := &w.tt.e.styles
		// The slot the binding's next style takes, made with its last's
		// generation.
		slot := last & styleSlotMask
		for i := 0; len(st.list) < int(slot); i++ {
			st.styleID(style.Width(float32(i)+0.625), style.Height(13))
		}
		st.gens[slot] = uint16(last >> styleSlotBits)
		w.v.Set(29)
		w.tt.Frame()
		if wd := w.tt.e.style(w.dyn.id).Width; wd != style.Px(29%35+7) {
			t.Fatalf("the Dynamic's width is %v, its style %#x (its binding's last %#x)", wd, w.tt.e.n(w.dyn.id).style, last)
		}
	})
}
