package gputest

import (
	"fmt"

	"github.com/egoist/mygo/internal/scene"
)

// NestedClipsCase is a scene of NestedClipsScene, named for what it holds.
type NestedClipsCase struct {
	Name  string
	Scene *scene.Scene
}

// NestedClipsCases are NestedClipsScene's scenes: the card square or
// rounded, as it is and scaled by 0.65 and 0.83 about its center.
func NestedClipsCases() []NestedClipsCase {
	var cases []NestedClipsCase
	for _, rounded := range []bool{false, true} {
		for _, scale := range []float32{1, 0.65, 0.83} {
			name := fmt.Sprintf("nested clips scale %g", scale)
			if rounded {
				name += " rounded"
			}
			cases = append(cases, NestedClipsCase{name, NestedClipsScene(scale, rounded)})
		}
	}
	return cases
}

// NestedClipsScene returns a 640×520 frame of a card of seven cells beside
// a list (#3404): each cell a clip of its own, holding a fill, a caption
// and a value, each text in a clip of its own, some longer than their
// clip, with lines between the cells; the card's clip rounded or not, at
// places between pixels. Scaled by scale about the card's center, as an
// animation shrinks it, the drawing in the card and its clips are
// transformed, which masks a rounded card's clip. The list is a clip of
// rows scrolled by a fraction of a pixel, cut at its edges, over a fill of
// its whole content, far taller than it.
func NestedClipsScene(scale float32, rounded bool) *scene.Scene {
	s := &scene.Scene{Width: 640, Height: 520, Clear: scene.Color{R: 246, G: 247, B: 249, A: 255}}
	atlas, text, disc := glyphContent()
	s.MaskAtlas, s.Text = atlas, text
	g := disc[0]
	label := func(x, y float32, n int, size float32, c scene.Color) scene.Op {
		start := int32(len(s.Glyphs))
		for i := range n {
			s.Glyphs = append(s.Glyphs, scene.Glyph{X: x + float32(i)*(size+1), Y: y, W: size, H: size, U: g.U, V: g.V, UW: g.UW, VH: g.VH, Color: c})
		}
		return scene.Op{Kind: scene.OpGlyphs, Start: start, End: int32(len(s.Glyphs))}
	}
	ink := scene.Color{R: 24, G: 24, B: 27, A: 255}
	gray := scene.Color{R: 113, G: 113, B: 122, A: 255}
	push := func(r scene.Rect) scene.Op { return scene.Op{Kind: scene.OpPushClip, Rect: r} }
	pop := scene.Op{Kind: scene.OpPopClip}

	// The list: a clip of rows over its content's fill.
	list := scene.Rect{X: 360, Y: 20, W: 260, H: 480}
	s.Ops = append(s.Ops, push(list),
		scene.Op{Kind: scene.OpFill, Rect: scene.Rect{X: list.X, Y: list.Y - 1200.5, W: list.W, H: 4000}, Color: scene.Color{R: 255, G: 255, B: 255, A: 255}})
	for i := range 13 {
		y := list.Y - 17.5 + float32(i)*40
		s.Ops = append(s.Ops, scene.Op{Kind: scene.OpFill, Rect: scene.Rect{X: list.X + 8, Y: y, W: list.W - 16, H: 36}, Radii: [4]float32{6, 6, 6, 6},
			Color: scene.Color{R: 228, G: 232, B: 240, A: 255}}, label(list.X+16, y+11, 9, 14, ink))
	}
	s.Ops = append(s.Ops, pop)

	// The card.
	card := scene.Rect{X: 20.5, Y: 20.25, W: 320, H: 480}
	var m scene.Affine
	if scale != 1 {
		cx, cy := card.X+card.W/2, card.Y+card.H/2
		m = scene.Translation(cx, cy).Mul(scene.Scaling(scale, scale)).Mul(scene.Translation(-cx, -cy))
	}
	in := func(op scene.Op) scene.Op {
		op.Transform = m
		return op
	}
	cardClip := push(card)
	if rounded {
		cardClip.Radii = [4]float32{16, 16, 16, 16}
	}
	s.Ops = append(s.Ops, in(cardClip), in(scene.Op{Kind: scene.OpFill, Rect: card, Color: scene.Color{R: 255, G: 255, B: 255, A: 255}}))
	for i := range 7 {
		cell := scene.Rect{X: card.X + 12, Y: card.Y + 12 + float32(i)*66, W: card.W - 24, H: 60}
		if i > 0 {
			// The line above it, in the card.
			s.Ops = append(s.Ops, in(scene.Op{Kind: scene.OpFill, Rect: scene.Rect{X: cell.X, Y: cell.Y - 3.5, W: cell.W, H: 1}, Color: scene.Color{R: 228, G: 228, B: 231, A: 255}}))
		}
		caption := scene.Rect{X: cell.X + 10, Y: cell.Y + 8, W: 150, H: 18}
		value := scene.Rect{X: cell.X + 10, Y: cell.Y + 30, W: 220.5, H: 24}
		long := 7 + i%3*3 // past its clip from 9 glyphs on
		s.Ops = append(s.Ops, in(push(cell)),
			in(scene.Op{Kind: scene.OpFill, Rect: scene.Rect{X: cell.X, Y: cell.Y, W: cell.W, H: cell.H}, Radii: [4]float32{8, 8, 8, 8},
				Color: scene.Color{R: 244, G: 244, B: 245, A: 255}}),
			in(push(caption)), in(label(caption.X, caption.Y+2, long, 14, gray)), in(pop),
			in(push(value)), in(label(value.X, value.Y+1, 5+i%4*4, 20, ink)), in(pop))
		if i == 3 {
			// A badge reaching out of its cell, which cuts it.
			badge := scene.Rect{X: cell.X + cell.W - 40, Y: cell.Y - 6, W: 52, H: 24}
			s.Ops = append(s.Ops, in(push(badge)),
				in(scene.Op{Kind: scene.OpFill, Rect: badge, Radii: [4]float32{12, 12, 12, 12}, Color: scene.Color{R: 37, G: 99, B: 235, A: 255}}), in(pop))
		}
		s.Ops = append(s.Ops, in(pop))
	}
	s.Ops = append(s.Ops, in(pop))
	return s
}
