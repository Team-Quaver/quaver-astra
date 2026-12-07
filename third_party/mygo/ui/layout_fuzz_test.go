package ui

import (
	"encoding/json"
	"math"
	"os"
	"strconv"
	"testing"

	"github.com/egoist/mygo/internal/text"
	sty "github.com/egoist/mygo/style"
)

var fzAlign = map[string]sty.Alignment{
	"start": sty.Start, "center": sty.Center, "end": sty.End, "stretch": sty.Stretch,
	"space-between": sty.SpaceBetween, "space-around": sty.SpaceAround, "space-evenly": sty.SpaceEvenly, "baseline": sty.Baseline,
}

func (l *fzLen) length() sty.Length {
	if l.Pct {
		return sty.Percent(l.V)
	}
	return sty.Px(l.V)
}

// build makes the tree with 1.0's API, its elements labeled by their
// place, depth first, from *i.
func (n *fzNode) build(i *int) {
	var e Element
	attrs := []sty.Attr{}
	switch n.Kind {
	case "row":
		e = Row()
	case "col":
		e = Column()
	default:
		e = Text(n.Text)
		attrs = append(attrs, sty.FontSize(10))
	}
	e.Label("n" + strconv.Itoa(*i))
	*i++
	for _, p := range []struct {
		l *fzLen
		f func(sty.Length) sty.Attr
	}{
		{n.W, func(l sty.Length) sty.Attr { return sty.Width(l) }},
		{n.H, func(l sty.Length) sty.Attr { return sty.Height(l) }},
		{n.MinW, func(l sty.Length) sty.Attr { return sty.MinWidth(l) }},
		{n.MaxW, func(l sty.Length) sty.Attr { return sty.MaxWidth(l) }},
		{n.MinH, func(l sty.Length) sty.Attr { return sty.MinHeight(l) }},
		{n.MaxH, func(l sty.Length) sty.Attr { return sty.MaxHeight(l) }},
		{n.Inset[0], func(l sty.Length) sty.Attr { return sty.Top(l) }},
		{n.Inset[1], func(l sty.Length) sty.Attr { return sty.Right(l) }},
		{n.Inset[2], func(l sty.Length) sty.Attr { return sty.Bottom(l) }},
		{n.Inset[3], func(l sty.Length) sty.Attr { return sty.Left(l) }},
		{n.Basis, func(l sty.Length) sty.Attr { return sty.Basis(l) }},
	} {
		if p.l != nil {
			attrs = append(attrs, p.f(p.l.length()))
		}
	}
	if n.Grow != 0 {
		attrs = append(attrs, sty.Grow(n.Grow))
	}
	if n.Shrink != nil {
		attrs = append(attrs, sty.Shrink(*n.Shrink))
	}
	if n.Gap != 0 {
		attrs = append(attrs, sty.Gap(n.Gap))
	}
	if n.Pad != [4]float32{} {
		attrs = append(attrs, sty.Padding(n.Pad[0], n.Pad[1], n.Pad[2], n.Pad[3]))
	}
	if n.Margin != [4]float32{} {
		m := n.Margin
		for i := range m {
			if m[i] == fzAuto {
				m[i] = sty.AutoMargin
			}
		}
		attrs = append(attrs, sty.Margin(m[0], m[1], m[2], m[3]))
	}
	if n.Wrap {
		attrs = append(attrs, sty.Wrap(true))
	}
	if n.Reverse {
		attrs = append(attrs, sty.Reverse(true))
	}
	if n.Align != "" {
		attrs = append(attrs, sty.Align(fzAlign[n.Align]))
	}
	if n.Justify != "" {
		attrs = append(attrs, sty.Justify(fzAlign[n.Justify]))
	}
	if n.Self != "" {
		attrs = append(attrs, sty.AlignSelf(fzAlign[n.Self]))
	}
	if n.Content != "" {
		attrs = append(attrs, sty.AlignContent(fzAlign[n.Content]))
	}
	if n.Abs {
		attrs = append(attrs, sty.Position(sty.Absolute))
	}
	if n.Aspect != 0 {
		attrs = append(attrs, sty.AspectRatio(n.Aspect))
	}
	e.Style(attrs...)
	if len(n.Kids) > 0 {
		e.Children(func() {
			for _, k := range n.Kids {
				k.build(i)
			}
		})
	}
}

// fzLayout lays the case out in 1.0 and returns its elements' boxes.
func fzLayout(c *fzCase) [][4]float32 {
	tt := newTesterWith(func(h *testHost) { h.text = text.NewFixed() }, func() {
		i := 0
		Column().Style(sty.Width(c.W), sty.Height(c.H)).Children(func() { c.Root.build(&i) })
	}, c.W, c.H)
	var out [][4]float32
	for i := range fzCount(c.Root) {
		r, _ := tt.Find("n" + strconv.Itoa(i))
		out = append(out, [4]float32{r.X, r.Y, r.W, r.H})
	}
	return out
}

// fzDiffers returns the first element whose box 1.0 lays out unlike
// pre-1.0, or -1.
func fzDiffers(c *fzCase, got [][4]float32) int {
	for i, b := range c.Boxes {
		for j := range b {
			if math.Abs(float64(b[j]-got[i][j])) > 0.02 {
				return i
			}
		}
	}
	return -1
}

// fzLoad reads the cases recorded of pre-1.0: a case without a tree is
// fzMake's of its seed.
func fzLoad(t *testing.T) []*fzCase {
	path := os.Getenv("FZ_CASES")
	if path == "" {
		path = "testdata/layoutfuzz.json"
	}
	b, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	var cases []*fzCase
	if err := json.Unmarshal(b, &cases); err != nil {
		t.Fatal(err)
	}
	for i, c := range cases {
		if c.Root == nil {
			m := fzMake(c.Seed)
			m.Boxes = c.Boxes
			cases[i] = m
		}
		if len(cases[i].Boxes) != fzCount(cases[i].Root) {
			t.Fatalf("seed %d: %d boxes for %d elements", c.Seed, len(cases[i].Boxes), fzCount(cases[i].Root))
		}
	}
	return cases
}

// TestLayoutFuzz lays out random trees of boxes, rows, columns and texts
// of fixed widths, and wants the boxes MyGo laid out before 1.0, recorded
// in testdata/layoutfuzz.json.
func TestLayoutFuzz(t *testing.T) {
	cases := fzLoad(t)
	failed, tried := 0, 0
	for _, c := range cases {
		tried++
		got := fzLayout(c)
		if i := fzDiffers(c, got); i >= 0 {
			failed++
			if failed <= 10 {
				j, _ := json.Marshal(c.Root)
				t.Errorf("seed %d, %v×%v: n%d is %v, want %v\n%s", c.Seed, c.W, c.H, i, got[i], c.Boxes[i], j)
			}
		}
	}
	if failed > 0 {
		t.Errorf("%d of %d cases differ", failed, tried)
	}
	t.Logf("%d cases", tried)
}
