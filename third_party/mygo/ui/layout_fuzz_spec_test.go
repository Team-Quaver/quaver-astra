package ui

import (
	"fmt"
	"math/rand/v2"
	"strings"
)

// The layout fuzz (layout_fuzz_test.go) lays out random trees of boxes and
// compares their boxes with what MyGo laid out before 1.0, recorded in
// testdata/layoutfuzz.json. This file holds the trees, which the
// recording program (testdata/layoutfuzz-record) builds with the pre-1.0
// API from the same file.

// fzLen is a length: DIPs, or a percentage of the parent's.
type fzLen struct {
	V   float32
	Pct bool `json:",omitempty"`
}

func (l *fzLen) String() string {
	if l.Pct {
		return fmt.Sprintf("%g%%", l.V)
	}
	return fmt.Sprintf("%g", l.V)
}

// fzAuto is an automatic margin.
const fzAuto = -1

// fzNode is an element of a random tree: a row, a column, or a text, with
// the layout properties set that are not zero.
type fzNode struct {
	Kind                         string     // "row", "col" or "text"
	Text                         string     `json:",omitempty"`
	W, H, MinW, MaxW, MinH, MaxH *fzLen     `json:",omitempty"`
	Basis                        *fzLen     `json:",omitempty"`
	Grow                         float32    `json:",omitempty"`
	Shrink                       *float32   `json:",omitempty"`
	Gap                          float32    `json:",omitempty"`
	Pad                          [4]float32 `json:",omitempty"`
	Margin                       [4]float32 `json:",omitempty"` // fzAuto for automatic
	Wrap                         bool       `json:",omitempty"`
	Reverse                      bool       `json:",omitempty"`
	Align, Justify, Self         string     `json:",omitempty"`
	Content                      string     `json:",omitempty"`
	Abs                          bool       `json:",omitempty"`
	Inset                        [4]*fzLen  `json:",omitempty"` // top, right, bottom, left
	Aspect                       float32    `json:",omitempty"`
	Kids                         []*fzNode  `json:",omitempty"`
}

// fzCase is a tree laid out in a window W×H, and the boxes of its elements,
// depth first, as pre-1.0 laid them out: x, y, width and height.
type fzCase struct {
	Seed  uint64
	W, H  float32
	Root  *fzNode
	Boxes [][4]float32 `json:",omitempty"`
}

// fzGen makes random trees.
type fzGen struct{ r *rand.Rand }

func (g *fzGen) chance(p float64) bool { return g.r.Float64() < p }

func (g *fzGen) pick(v ...float32) float32 { return v[g.r.IntN(len(v))] }

func (g *fzGen) pickS(v ...string) string { return v[g.r.IntN(len(v))] }

// size returns a width or height, or nil, in a parent of a known size or not.
func (g *fzGen) size(p float64) *fzLen {
	if !g.chance(p) {
		return nil
	}
	if g.chance(0.25) {
		return &fzLen{V: g.pick(25, 50, 100), Pct: true}
	}
	return &fzLen{V: g.pick(0, 10, 20, 35, 50, 80, 120, 200)}
}

func (g *fzGen) bound(p float64) *fzLen {
	if !g.chance(p) {
		return nil
	}
	if g.chance(0.2) {
		return &fzLen{V: g.pick(30, 50, 100), Pct: true}
	}
	return &fzLen{V: g.pick(0, 10, 30, 60, 100, 150)}
}

var fzAligns = []string{"start", "center", "end", "stretch"}

func (g *fzGen) node(depth int) *fzNode {
	n := &fzNode{}
	switch {
	case depth > 0 && g.chance(0.2):
		n.Kind = "text"
		words := make([]string, 1+g.r.IntN(4))
		for i := range words {
			words[i] = strings.Repeat("x", 1+g.r.IntN(8))
		}
		n.Text = strings.Join(words, " ")
	case g.chance(0.5):
		n.Kind = "row"
	default:
		n.Kind = "col"
	}
	n.W, n.H = g.size(0.4), g.size(0.4)
	n.MinW, n.MaxW = g.bound(0.12), g.bound(0.1)
	n.MinH, n.MaxH = g.bound(0.1), g.bound(0.08)
	if g.chance(0.25) {
		n.Grow = g.pick(1, 1, 2)
	}
	if g.chance(0.15) {
		v := g.pick(0, 0, 0, 2)
		n.Shrink = &v
	}
	if g.chance(0.1) {
		if g.chance(0.2) {
			n.Basis = &fzLen{V: 50, Pct: true}
		} else {
			n.Basis = &fzLen{V: g.pick(0, 20, 50, 100)}
		}
	}
	if g.chance(0.3) {
		for i := range n.Pad {
			n.Pad[i] = g.pick(0, 2, 5, 10)
		}
	}
	if g.chance(0.2) {
		for i := range n.Margin {
			n.Margin[i] = g.pick(0, 3, 8)
			if g.chance(0.08) {
				n.Margin[i] = fzAuto
			}
		}
	}
	if g.chance(0.15) {
		n.Self = g.pickS(fzAligns...)
	}
	if depth > 0 && g.chance(0.07) {
		n.Abs = true
		for i := range n.Inset {
			if g.chance(0.4) {
				if g.chance(0.2) {
					n.Inset[i] = &fzLen{V: g.pick(10, 50), Pct: true}
				} else {
					n.Inset[i] = &fzLen{V: g.pick(0, 5, 20)}
				}
			}
		}
	}
	if g.chance(0.05) {
		n.Aspect = g.pick(0.5, 1, 2)
	}
	if n.Kind == "text" {
		return n
	}
	if g.chance(0.3) {
		n.Gap = g.pick(4, 10)
	}
	if g.chance(0.15) {
		n.Wrap = true
		if g.chance(0.4) {
			n.Content = g.pickS("start", "center", "end", "stretch", "space-between")
		}
	}
	if g.chance(0.05) {
		n.Reverse = true
	}
	if g.chance(0.3) {
		n.Align = g.pickS(fzAligns...)
	}
	if g.chance(0.3) {
		n.Justify = g.pickS("start", "center", "end", "space-between", "space-around", "space-evenly")
	}
	if depth < 3 {
		kids := g.r.IntN(5)
		if depth == 0 {
			kids = 1 + g.r.IntN(4)
		}
		for range kids {
			n.Kids = append(n.Kids, g.node(depth+1))
		}
	}
	return n
}

// fzMake returns the case of seed.
func fzMake(seed uint64) *fzCase {
	g := &fzGen{r: rand.New(rand.NewPCG(seed, 0x6c61796f7574))}
	c := &fzCase{Seed: seed, W: g.pick(120, 300, 500), H: g.pick(100, 200, 400)}
	c.Root = g.node(0)
	return c
}

// fzCount counts the elements of a tree.
func fzCount(n *fzNode) int {
	c := 1
	for _, k := range n.Kids {
		c += fzCount(k)
	}
	return c
}
