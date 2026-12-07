package ui

import (
	"encoding/json"
	"os"
	"strconv"
	"testing"
)

var fzOldAlign = map[string]Align{
	"start": Start, "center": Center, "end": End, "stretch": Stretch,
	"space-between": SpaceBetween, "space-around": SpaceAround, "space-evenly": SpaceEvenly, "baseline": Baseline,
}

func (n *fzNode) buildOld(c *context, out *[]*node) {
	var e *node
	switch n.Kind {
	case "row":
		e = coreRow(c)
	case "col":
		e = coreColumn(c)
	default:
		e = coreText(c, n.Text).FontSize(10)
	}
	*out = append(*out, e)
	if l := n.W; l != nil {
		if l.Pct {
			e.WidthPercent(l.V)
		} else {
			e.Width(l.V)
		}
	}
	if l := n.H; l != nil {
		if l.Pct {
			e.HeightPercent(l.V)
		} else {
			e.Height(l.V)
		}
	}
	bound := func(l *fzLen, px, pct func(float32) *node) {
		if l == nil {
			return
		}
		if l.Pct {
			pct(l.V)
		} else {
			px(l.V)
		}
	}
	bound(n.MinW, e.MinWidth, e.MinWidthPercent)
	bound(n.MaxW, e.MaxWidth, e.MaxWidthPercent)
	bound(n.MinH, e.MinHeight, e.MinHeightPercent)
	bound(n.MaxH, e.MaxHeight, e.MaxHeightPercent)
	if n.Grow != 0 {
		e.Grow(n.Grow)
	}
	if n.Shrink != nil {
		e.Shrink(*n.Shrink)
	}
	bound(n.Basis, e.Basis, e.BasisPercent)
	if n.Gap != 0 {
		e.Gap(n.Gap)
	}
	if n.Pad != [4]float32{} {
		e.Padding(n.Pad[:]...)
	}
	if n.Margin != [4]float32{} {
		m := n.Margin
		for i := range m {
			if m[i] == fzAuto {
				m[i] = Auto
			}
		}
		e.Margin(m[:]...)
	}
	if n.Wrap {
		e.Wrap()
	}
	if n.Reverse {
		e.Reverse()
	}
	if n.Align != "" {
		e.AlignItems(fzOldAlign[n.Align])
	}
	if n.Justify != "" {
		e.Justify(fzOldAlign[n.Justify])
	}
	if n.Self != "" {
		e.AlignSelf(fzOldAlign[n.Self])
	}
	if n.Content != "" {
		e.AlignContent(fzOldAlign[n.Content])
	}
	if n.Abs {
		e.Absolute()
	}
	bound(n.Inset[0], e.Top, e.TopPercent)
	bound(n.Inset[1], e.Right, e.RightPercent)
	bound(n.Inset[2], e.Bottom, e.BottomPercent)
	bound(n.Inset[3], e.Left, e.LeftPercent)
	if n.Aspect != 0 {
		e.AspectRatio(n.Aspect)
	}
	if len(n.Kids) > 0 {
		e.Children(func() {
			for _, k := range n.Kids {
				k.buildOld(c, out)
			}
		})
	}
}

// TestRecordLayoutFuzz writes FZ_OUT, the cases of FZ_SEEDS seeds from
// FZ_FROM, with their boxes as this MyGo lays them out.
func TestRecordLayoutFuzz(t *testing.T) {
	path := os.Getenv("FZ_OUT")
	if path == "" {
		t.Skip("FZ_OUT not set")
	}
	from, _ := strconv.ParseUint(os.Getenv("FZ_FROM"), 10, 64)
	n, _ := strconv.ParseUint(os.Getenv("FZ_SEEDS"), 10, 64)
	fzFixedText = true
	defer func() { fzFixedText = false }()
	var cases []*fzCase
	if in := os.Getenv("FZ_IN"); in != "" {
		b, err := os.ReadFile(in)
		if err != nil {
			t.Fatal(err)
		}
		if err := json.Unmarshal(b, &cases); err != nil {
			t.Fatal(err)
		}
	} else {
		for seed := from; seed < from+n; seed++ {
			cases = append(cases, fzMake(seed))
		}
	}
	for _, cs := range cases {
		cs.Boxes = nil
		var nodes []*node
		coreNewTester(func(c *context) {
			nodes = nodes[:0]
			coreColumn(c).Size(cs.W, cs.H).Children(func() { cs.Root.buildOld(c, &nodes) })
		}, int(cs.W), int(cs.H))
		for _, e := range nodes {
			cs.Boxes = append(cs.Boxes, [4]float32{e.x, e.y, e.w, e.h})
		}
	}
	b, err := json.Marshal(cases)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, b, 0o644); err != nil {
		t.Fatal(err)
	}
}
