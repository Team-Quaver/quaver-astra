package gputest

import "github.com/egoist/mygo/internal/scene"

// PanesScene returns a 2111×1317 frame of a chat app's window with two
// panes, as #4134 measured one: a sidebar of 20 rows in a scrolled list,
// each with a label in a clip of its own that reaches out of the list's,
// an icon and a fade; and two panes with a rounded border and a header's,
// each with a transcript of messages (inline pills and a label) and a
// composer casting two shadows.
func PanesScene() *scene.Scene {
	s := &scene.Scene{Width: 2111, Height: 1317, Clear: scene.Color{R: 246, G: 247, B: 249, A: 255}}
	atlas, text, glyphs := glyphContent()
	s.MaskAtlas, s.Text = atlas, text
	ink := scene.Color{R: 30, G: 30, B: 34, A: 255}
	label := func(x, y float32, k int) {
		start := len(s.Glyphs)
		for _, g := range glyphs[:k] {
			g.X, g.Y, g.Color = g.X-40+x, y, ink
			s.Glyphs = append(s.Glyphs, g)
		}
		s.Ops = append(s.Ops, scene.Op{Kind: scene.OpGlyphs, Start: int32(start), End: int32(len(s.Glyphs))})
	}
	r4 := scene.Uniform
	line := scene.Color{R: 220, G: 222, B: 228, A: 255}
	fill := func(r scene.Rect, radius float32, c scene.Color) {
		s.Ops = append(s.Ops, scene.Op{Kind: scene.OpFill, Rect: r, Radii: r4(radius), Color: c})
	}
	border := func(r scene.Rect, radius float32, w [4]float32) {
		s.Ops = append(s.Ops, scene.Op{Kind: scene.OpFill, Rect: r, Radii: r4(radius), Border: w, BorderColor: line})
	}
	// The titlebar and its buttons.
	fill(scene.Rect{W: 2111, H: 56}, 0, scene.Color{R: 236, G: 237, B: 240, A: 255})
	for i := range 3 {
		fill(scene.Rect{X: 20 + float32(i)*28, Y: 20, W: 16, H: 16}, 8, scene.Color{R: 200, G: uint8(80 + 40*i), B: 80, A: 255})
	}
	// The sidebar's list, scrolled, its rows' clips as wide as the sidebar.
	s.Ops = append(s.Ops, scene.Op{Kind: scene.OpPushClip, Rect: scene.Rect{X: 60.5, Y: 230, W: 423, H: 1070}})
	for i := range 20 {
		y := 237.5 + float32(i)*49.25
		if i == 3 {
			fill(scene.Rect{X: 66, Y: y - 4, W: 414, H: 42}, 8, scene.Color{R: 225, G: 228, B: 236, A: 255})
		}
		s.Ops = append(s.Ops, scene.Op{Kind: scene.OpPushClip, Rect: scene.Rect{X: 70.25 + float32(i%2)*37, Y: y, W: 430, H: 34}})
		label(72+float32(i%2)*37, y+8.5, 4+i%5)
		s.Ops = append(s.Ops, scene.Op{Kind: scene.OpPopClip})
		fill(scene.Rect{X: 452, Y: y + 9, W: 16, H: 16}, 4, scene.Color{R: 120, G: 124, B: 135, A: 255})
	}
	s.Ops = append(s.Ops, scene.Op{Kind: scene.OpPopClip})
	for p := range 2 {
		x := 506 + float32(p)*802
		pane := scene.Rect{X: x, Y: 60, W: 794, H: 1248}
		fill(pane, 12, scene.Color{R: 255, G: 255, B: 255, A: 255})
		border(scene.Rect{X: x + 1, Y: 61, W: 792, H: 60}, 12, [4]float32{0, 0, 1, 0})
		label(x+24, 80, 6)
		// The transcript.
		s.Ops = append(s.Ops, scene.Op{Kind: scene.OpPushClip, Rect: scene.Rect{X: x + 3, Y: 122, W: 788, H: 1005}})
		for m := range 7 {
			y := 140 + float32(m)*138
			for k := range 3 + m%4 {
				fill(scene.Rect{X: x + 30 + float32(k)*120, Y: y + 4 + float32(k%2)*40, W: 90, H: 24}, 6, scene.Color{R: 238, G: 240, B: 244, A: 255})
			}
			label(x+32, y+8, 12)
			label(x+32, y+48, 9)
		}
		s.Ops = append(s.Ops, scene.Op{Kind: scene.OpPopClip})
		// The composer, casting two shadows.
		composer := scene.Rect{X: x + 24, Y: 1150, W: 746, H: 130}
		for _, sh := range []struct{ blur, dy float32 }{{4, 1}, {24, 8}} {
			c := composer
			c.Y += sh.dy
			s.Ops = append(s.Ops, scene.Op{Kind: scene.OpShadow, Rect: c, Radii: r4(16), Color: scene.Color{A: 40}, Blur: sh.blur,
				Cast: composer, CastRadii: r4(16)})
		}
		fill(composer, 16, scene.Color{R: 255, G: 255, B: 255, A: 255})
		label(x+48, 1180, 10)
		border(pane, 12, r4(1))
	}
	return s
}
