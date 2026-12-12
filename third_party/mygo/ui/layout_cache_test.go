package ui

import (
	"fmt"
	"image"
	"math/rand/v2"
	"slices"
	"strconv"
	"strings"
	"testing"

	"github.com/egoist/mygo/internal/text"
	sty "github.com/egoist/mygo/style"
)

// lcNode is an element of a random tree: its kind, a choice for each of
// the styles lcStyles sets, its text and its children, each in a signal,
// so that the tree laid out frame after frame changes as the model does.
type lcNode struct {
	id       int
	kind     int // lcBox, lcText, lcInput, lcRich
	text     *Signal[int]
	styles   *Signal[[]uint8]
	children *Signal[[]*lcNode]
	value    *Signal[string]
}

const (
	lcBox = iota
	lcText
	lcInput
	lcRich
)

var lcTexts = []string{"", "7", "Hello", "a line of text that wraps in a narrow box", "two\nlines", "مرحبا بالعالم", "1234567890"}

// lcStyles are the styles of the random trees' elements, each a list of
// choices, the first of which sets nothing.
var lcStyles = [][]sty.Attr{
	{sty.Attr{}, sty.Direction(sty.Horizontal), sty.Direction(sty.Stacked), sty.Columns(sty.Repeat(2, sty.Fr(1))),
		sty.Of(sty.Direction(sty.Horizontal), sty.Wrap(true)), sty.Reverse(true),
		sty.Of(sty.Direction(sty.Horizontal), sty.WrapReverse(true)),
		sty.Columns(sty.Tracks(sty.Fixed(40), sty.Fr(1), sty.Fr(2))),
		sty.Columns(sty.RepeatAutoFill(sty.Fr(1).Min(45))),
		sty.Columns(sty.RepeatAutoFit(sty.Fr(1).Min(45))),
		sty.Of(sty.Columns(sty.Tracks(sty.PercentTrack(30), sty.Fr(1).Max(80))), sty.AutoFlow(sty.FlowRowDense), sty.AutoRows(sty.Tracks(sty.Fixed(25), sty.FitContent())))},
	{sty.Attr{}, sty.Padding(4), sty.Padding(2, 8, 0, 3),
		sty.Padding(sty.Pad(0, 0, 0, 9).Logical())},
	{sty.Attr{}, sty.Margin(5), sty.Margin(0, sty.AutoMargin),
		sty.Margin(sty.Pad(0, 0, 0, 7).Logical()), sty.Margin(sty.AutoMargin, 3)},
	{sty.Attr{}, sty.Gap(6), sty.Of(sty.GapX(3), sty.GapY(11))},
	{sty.Attr{}, sty.Width(50), sty.Width(130), sty.Width(sty.Percent(40)),
		sty.Width(sty.Fill), sty.Width(sty.MinContent), sty.Width(sty.MaxContent), sty.Width(sty.Fit)},
	{sty.Attr{}, sty.Height(30), sty.Height(90), sty.Height(sty.Percent(50)),
		sty.Height(sty.Fill), sty.Height(sty.Fit)},
	{sty.Attr{}, sty.MinWidth(60), sty.MaxWidth(80), sty.MinHeight(20),
		sty.MaxHeight(40), sty.MaxWidth(sty.Percent(50)), sty.MinWidth(0)},
	{sty.Attr{}, sty.Grow(1), sty.Grow(2)},
	{sty.Attr{}, sty.NoShrink(true)},
	{sty.Attr{}, sty.Justify(sty.Center), sty.Justify(sty.End), sty.Justify(sty.SpaceBetween),
		sty.Justify(sty.SpaceEvenly)},
	{sty.Attr{}, sty.Align(sty.Center), sty.Align(sty.End), sty.Align(sty.Start),
		sty.Align(sty.Baseline), sty.Align(sty.Stretch)},
	{sty.Attr{}, sty.AlignSelf(sty.Center), sty.AlignSelf(sty.End), sty.AlignSelf(sty.Baseline),
		sty.JustifySelf(sty.End)},
	{sty.Attr{}, sty.Of(sty.Position(sty.Absolute), sty.Top(4), sty.Left(6)),
		sty.Of(sty.Position(sty.Absolute), sty.Right(3), sty.Bottom(9)),
		sty.Of(sty.Position(sty.Absolute), sty.Left(sty.Percent(10)), sty.Right(sty.Percent(20))),
		sty.Of(sty.Position(sty.Absolute), sty.InsetStart(5), sty.Top(0), sty.Bottom(0)),
		sty.Attach(sty.AnchorBottomEnd, sty.AnchorCenter)},
	{sty.Attr{}, sty.Overflow(sty.Scroll), sty.Overflow(sty.ScrollX), sty.Overflow(sty.Clip)},
	{sty.Attr{}, sty.AspectRatio(1.5)},
	{sty.Attr{}, sty.FontSize(18), sty.FontWeight(sty.Bold), sty.Of(sty.FontSize(11), sty.LineHeight(1.6)),
		sty.LetterSpacing(1), sty.TextAlign(sty.Center), sty.FixedLineHeight(24),
		sty.Italic(true)},
	// What does not lay out.
	{sty.Attr{}, sty.Translate(5, 7), sty.Background(sty.RGB(200, 0, 0)),
		sty.TextColor(sty.RGB(0, 0, 200)), sty.Opacity(0.5),
		sty.Radius(4), sty.Underline(true)},
	{sty.Attr{}, sty.MaxLines(1), sty.NoWrap(true), sty.Of(sty.MaxLines(2), sty.Ellipsis("~")),
		sty.Balance(true)},
	{sty.Attr{}, sty.ColumnSpan(2), sty.ColumnStart(2), sty.Of(sty.RowStart(2), sty.RowSpan(2))},
	{sty.Attr{}, sty.BorderWidth(3), sty.BorderWidth(1, 0, 6, 2)},
	{sty.Attr{}, sty.Top(5), sty.Left(-3), sty.InsetEnd(4),
		sty.Of(sty.Position(sty.Sticky), sty.Top(5))},
	{sty.Attr{}, sty.Invisible(true), sty.Collapse(true), sty.Order(-1), sty.Order(2)},
}

// lcHidden is the index of the style choice that hides an element, past
// those of lcStyles.
var lcHidden = len(lcStyles)

// lcModel is a random tree changing at random.
type lcModel struct {
	rng  *rand.Rand
	root *lcNode
	ids  int
	w, h float32
	// at is the window's size as last laid out.
	at [2]float32
}

func newLCModel(seed uint64) *lcModel {
	m := &lcModel{rng: rand.New(rand.NewPCG(seed, 7)), w: 400, h: 300}
	m.root = m.newNode(lcBox)
	for range 12 {
		m.insert()
	}
	return m
}

func (m *lcModel) newNode(kind int) *lcNode {
	m.ids++
	styles := make([]uint8, len(lcStyles)+1)
	for i := range lcStyles {
		if m.rng.IntN(4) == 0 {
			styles[i] = uint8(m.rng.IntN(len(lcStyles[i])))
		}
	}
	if m.rng.IntN(12) == 0 {
		styles[lcHidden] = 1
	}
	return &lcNode{id: m.ids, kind: kind, text: NewSignal(m.rng.IntN(len(lcTexts))), styles: NewSignalFunc(styles, slices.Equal[[]uint8]),
		children: NewSignalFunc([]*lcNode(nil), slices.Equal[[]*lcNode]), value: NewSignal("")}
}

// all returns the nodes of the tree, with their parents.
func (m *lcModel) all() (nodes, parents []*lcNode) {
	var walk func(n, p *lcNode)
	walk = func(n, p *lcNode) {
		nodes, parents = append(nodes, n), append(parents, p)
		for _, c := range n.children.Peek() {
			walk(c, n)
		}
	}
	walk(m.root, nil)
	return nodes, parents
}

func (m *lcModel) insert() {
	var boxes []*lcNode
	nodes, _ := m.all()
	for _, n := range nodes {
		if n.kind == lcBox || n.kind == lcRich {
			boxes = append(boxes, n)
		}
	}
	p := boxes[m.rng.IntN(len(boxes))]
	kind := lcBox
	switch v := m.rng.IntN(12); {
	case v < 5:
		kind = lcText
	case v == 5:
		kind = lcInput
	case v == 6:
		kind = lcRich
	}
	if p.kind == lcRich {
		kind = lcText // only text goes inside text
	}
	kids := append([]*lcNode(nil), p.children.Peek()...)
	at := m.rng.IntN(len(kids) + 1)
	kids = append(kids[:at], append([]*lcNode{m.newNode(kind)}, kids[at:]...)...)
	p.children.Set(kids)
}

// mutate changes the tree at random, and tells how.
func (m *lcModel) mutate() string {
	nodes, parents := m.all()
	i := m.rng.IntN(len(nodes))
	n, p := nodes[i], parents[i]
	switch v := m.rng.IntN(18); {
	case v < 9:
		styles := append([]uint8(nil), n.styles.Peek()...)
		s := m.rng.IntN(len(styles))
		if s == lcHidden {
			styles[s] ^= 1
		} else {
			styles[s] = uint8(m.rng.IntN(len(lcStyles[s])))
		}
		n.styles.Set(styles)
		return fmt.Sprintf("style %d of n%d to %d", s, n.id, styles[s])
	case v < 12:
		n.text.Set(m.rng.IntN(len(lcTexts)))
		n.value.Set(lcTexts[m.rng.IntN(len(lcTexts))])
		return fmt.Sprintf("text of n%d", n.id)
	case v < 14:
		m.insert()
		return "insert"
	case v < 15 && p != nil:
		kids := append([]*lcNode(nil), p.children.Peek()...)
		for j, c := range kids {
			if c == n {
				kids = append(kids[:j], kids[j+1:]...)
				break
			}
		}
		p.children.Set(kids)
		return fmt.Sprintf("remove n%d", n.id)
	case v < 16 && p != nil && len(p.children.Peek()) > 1:
		kids := append([]*lcNode(nil), p.children.Peek()...)
		a, b := m.rng.IntN(len(kids)), m.rng.IntN(len(kids))
		kids[a], kids[b] = kids[b], kids[a]
		p.children.Set(kids)
		return fmt.Sprintf("swap in n%d", p.id)
	case v < 17:
		m.w, m.h = float32(200+m.rng.IntN(400)), float32(150+m.rng.IntN(300))
		return "window"
	}
	return "nothing"
}

func (n *lcNode) style() sty.Attr {
	var s []sty.Attr
	for i, c := range n.styles.Get()[:lcHidden] {
		if c > 0 {
			s = append(s, lcStyles[i][c])
		}
	}
	return sty.Of(s...)
}

func (n *lcNode) label() string { return "n" + strconv.Itoa(n.id) }

// build makes the element of n, and of what is inside it.
func (n *lcNode) build() {
	hidden := func() bool { return n.styles.Get()[lcHidden] != 0 }
	var el Element
	switch n.kind {
	case lcBox:
		el = Box().Children(func() { For(n.children, (*lcNode).label, (*lcNode).build) })
	case lcText:
		el = Text(func() string { return lcTexts[n.text.Get()] })
	case lcInput:
		el = TextInput(n.value).Element
	case lcRich:
		el = RichText(func() { For(n.children, (*lcNode).label, (*lcNode).build) })
	}
	el.Label(n.label()).Style(sty.Dynamic(n.style)).Hidden(hidden)
}

// lcBoxes returns the box of every element of the model as t shows it.
func lcBoxes(m *lcModel, tt *Tester) map[string]Rect {
	nodes, _ := m.all()
	out := make(map[string]Rect, len(nodes))
	for _, n := range nodes {
		if r, ok := tt.Find(n.label()); ok {
			out[n.label()] = r
		}
	}
	return out
}

// lcDiff tells how the boxes of a tree laid out frame after frame differ
// from those of one laid out anew.
func lcDiff(kept, fresh map[string]Rect) string {
	var d []string
	for k, r := range fresh {
		if kr, ok := kept[k]; !ok {
			d = append(d, fmt.Sprintf("%s missing, laid out anew at %v", k, r))
		} else if !nearRect(kr, r) {
			d = append(d, fmt.Sprintf("%s at %v, laid out anew at %v", k, kr, r))
		}
	}
	for k, r := range kept {
		if _, ok := fresh[k]; !ok {
			d = append(d, fmt.Sprintf("%s at %v, missing laid out anew", k, r))
		}
	}
	if len(d) > 4 {
		d = append(d[:4], fmt.Sprintf("and %d more", len(d)-4))
	}
	return strings.Join(d, "; ")
}

// A tree laid out frame after frame as it changes, by what the layout
// keeps of what did not change, is laid out as a tree made anew is.
func TestLayoutCacheMatches(t *testing.T) {
	seeds, frames := 30, 60
	if testing.Short() || raceEnabled {
		seeds = 8
	}
	var measured, made int
	for seed := range uint64(seeds) {
		m := newLCModel(seed)
		view := func() {
			Box().Style(sty.Width(sty.Fill), sty.Height(sty.Fill)).Children(m.root.build)
		}
		kept := NewTester(view, m.w, m.h)
		m.at = [2]float32{m.w, m.h}
		var log []string
		for f := range frames {
			if m.rng.IntN(3) > 0 {
				for range 1 + m.rng.IntN(3) {
					log = append(log, m.mutate())
				}
			} else {
				log = append(log, "unchanged")
			}
			before := kept.Stats()
			if m.at != [2]float32{m.w, m.h} {
				m.at = [2]float32{m.w, m.h}
				kept.Resize(m.w, m.h)
			} else {
				kept.Frame()
			}
			d := diff(kept.Stats(), before)
			measured += d.Measured
			fresh := NewTester(view, m.w, m.h)
			made += fresh.Stats().Measured
			if dd := lcDiff(lcBoxes(m, kept), lcBoxes(m, fresh)); dd != "" {
				if len(log) > 6 {
					log = log[len(log)-6:]
				}
				t.Fatalf("seed %d, frame %d, after %s: %s", seed, f, strings.Join(log, ", "), dd)
			}
		}
	}
	if measured >= made {
		t.Errorf("the trees kept measured %d elements, as many as laid out anew, %d: the layout kept nothing", measured, made)
	}
}

// What does not change the layout lays out nothing anew, and what changes
// it lays out what it changes.
func TestLayoutCacheReuses(t *testing.T) {
	dy, size := NewSignal[float32](0), NewSignal[float32](13)
	label, color := NewSignal("Row"), NewSignal(sty.RGB(0, 0, 0))
	tt := NewTester(func() {
		Box().Style(sty.Width(sty.Fill), sty.Height(sty.Fill), sty.Overflow(sty.Clip)).Children(func() {
			Column().Style(sty.Dynamic(func() sty.Attr { return sty.Of(sty.Y(dy.Get()), sty.FontSize(size.Get())) })).Children(func() {
				for i := range 100 {
					Row().Style(sty.Dynamic(func() sty.Attr { return sty.Of(sty.Height(28), sty.Gap(8), sty.TextColor(color.Get())) })).Children(func() {
						Text(func() string { return label.Get() + " " + strconv.Itoa(i) })
						Spacer()
						Text(strconv.Itoa(i * 7 % 100))
					})
				}
			})
		})
	}, 400, 300)
	frame := func(what string, want func(d Stats) bool) {
		t.Helper()
		before := tt.Stats()
		tt.Frame()
		if d := diff(tt.Stats(), before); !want(d) {
			t.Errorf("%s: measured %d, arranged %d, shaped %d", what, d.Measured, d.Arranged, d.Shaped)
		}
	}
	none := func(d Stats) bool { return d.Measured == 0 && d.Arranged == 0 && d.Shaped == 0 }
	frame("an unchanged frame", none)
	dy.Set(-40)
	frame("a column moved", none)
	color.Set(sty.RGB(255, 0, 0))
	frame("a text color", none)
	label.Set("Item")
	frame("the rows' first texts", func(d Stats) bool { return d.Shaped == 100 && d.Arranged >= 100 })
	size.Set(15)
	frame("the column's font size", func(d Stats) bool { return d.Shaped == 200 })
	frame("an unchanged frame again", none)
	before := tt.Stats()
	tt.Resize(500, 300)
	// The rows widen; their texts keep their shapes.
	if d := diff(tt.Stats(), before); d.Arranged < 100 || d.Shaped != 0 {
		t.Errorf("a wider window: arranged %d, shaped %d", d.Arranged, d.Shaped)
	}
}

// Each change lays out anew what it changes, as laying out anew does.
func TestLayoutCacheInvalidates(t *testing.T) {
	bitmap := NewBitmap(image.NewRGBA(image.Rect(0, 0, 20, 10)))
	v := NewSignal(false)
	typed := NewSignal("")
	isGrid, item := NewSignal(true), NewSignal(true)
	pick := func(a, b float32) func() float32 {
		return func() float32 {
			if v.Get() {
				return b
			}
			return a
		}
	}
	cases := []struct {
		name   string
		build  func()
		change func(tt *Tester)
	}{
		{"a span's weight", func() {
			Row().Children(func() {
				RichText(func() {
					Text("plain ")
					Text("bold").Style(sty.Dynamic(func() sty.Attr { return sty.FontWeight(sty.Weight(pick(400, 800)())) }))
				})
				Text("after").Label("after")
			})
		}, nil},
		{"a bitmap's size", func() {
			Row().Children(func() { Image(bitmap); Text("after").Label("after") })
		}, func(*Tester) { bitmap.Update(image.NewRGBA(image.Rect(0, 0, 50, 30))) }},
		{"an inherited font size", func() {
			Column().Style(sty.Dynamic(func() sty.Attr { return sty.FontSize(pick(13, 20)()) })).Children(func() {
				Row().Children(func() { Text("deep").Label("deep"); Text("after").Label("after") })
			})
		}, nil},
		{"a direction", func() {
			Row().Style(sty.Width(300)).Children(func() { Text("one").Label("one"); Text("two").Label("two") })
		}, func(tt *Tester) { tt.SetDirection(RightToLeft) }},
		{"a grid's tracks", func() {
			Box().Style(sty.Dynamic(func() sty.Attr { return sty.Columns(sty.Tracks(sty.Fixed(pick(40, 90)()), sty.Fr(1))) })).Children(func() {
				Text("a").Label("a")
				Text("b").Label("b")
			})
		}, nil},
		{"a text input's first baseline", func() {
			// Arabic falls back to a font of a taller ascent, which moves the
			// input's baseline but not its size: on macOS, and in the fixed
			// text system this case lays out with on every system.
			Row().Style(sty.Align(sty.Baseline)).Children(func() {
				TextInput(typed)
				Text("after").Label("after")
			})
		}, func(*Tester) { typed.Set("مرحبا بالعالم") }},
		{"a child of a fixed-size box in an invisible one", func() {
			Box().Style(sty.Invisible(true)).Children(func() {
				Box().Children(func() {
					Box().Style(sty.Width(50), sty.Height(90)).Children(func() {
						Show(v, func() { Text("after").Label("after") })
					})
				})
			})
		}, nil},
		{"a grid item's text removed as it aligns by its baseline", func() {
			// Finding its baseline lays it out before the grid asks its width.
			Box().Style(sty.Columns(sty.Repeat(2, sty.Fr(1))), sty.Overflow(sty.ScrollX)).Children(func() {
				Box().Label("a").Style(sty.Dynamic(func() sty.Attr {
					if v.Get() {
						return sty.AlignSelf(sty.Baseline)
					}
					return sty.Attr{}
				})).Children(func() {
					Show(func() bool { return !v.Get() }, func() { Text("7") })
				})
			})
		}, nil},
		{"a grid item changed while its parent was no grid", func() {
			Box().Style(sty.Dynamic(func() sty.Attr {
				if isGrid.Get() {
					return sty.Of(sty.Columns(sty.Tracks(sty.Fixed(40), sty.Fr(1), sty.Fr(2))), sty.Overflow(sty.ScrollX))
				}
				return sty.Attr{}
			})).Children(func() {
				Text("7")
				Box().Label("b").Children(func() { Show(item, func() { Text("7") }) })
			})
		}, func(tt *Tester) {
			isGrid.Set(false)
			tt.Frame()
			item.Set(false)
			tt.Frame()
			isGrid.Set(true)
		}},
		{"keyed children reordered", func() {
			Row().Children(func() {
				For(func() []string {
					if v.Get() {
						return []string{"b", "wide one"}
					}
					return []string{"wide one", "b"}
				}, func(s string) string { return s }, func(s string) { Text(s).Label(s) })
			})
		}, nil},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			v.Set(false)
			typed.Set("")
			bitmap.Update(image.NewRGBA(image.Rect(0, 0, 20, 10)))
			view := func() { Column().Children(tc.build) }
			newTester := NewTester
			if tc.name == "a text input's first baseline" {
				// Not every system's UI font lacks Arabic.
				newTester = func(view func(), w, h float32) *Tester {
					return newTesterWith(func(h *testHost) { h.text = text.NewFixed() }, view, w, h)
				}
			}
			kept := newTester(view, 300, 200)
			if tc.change != nil {
				tc.change(kept)
			} else {
				v.Set(true)
			}
			before := kept.Stats()
			kept.Frame()
			fresh := newTester(view, 300, 200)
			if tc.name == "a direction" {
				fresh.SetDirection(RightToLeft)
			}
			for _, l := range []string{"after", "deep", "one", "two", "a", "b", "wide one"} {
				k, okK := kept.Find(l)
				f, okF := fresh.Find(l)
				if okK != okF || !nearRect(k, f) {
					t.Errorf("%s at %v, laid out anew at %v", l, k, f)
				}
			}
			if d := diff(kept.Stats(), before); d.Arranged == 0 && tc.name != "a direction" {
				t.Error("nothing was laid out anew")
			}
		})
	}
}
