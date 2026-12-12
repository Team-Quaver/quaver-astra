package ui

import (
	"math"
	"sync/atomic"
	"time"

	"github.com/egoist/mygo/internal/scene"
	"github.com/egoist/mygo/internal/widecolor"
	"github.com/egoist/mygo/style"
)

// Colors outside the sRGB gamut (style.Oklch, style.P3) paint as their
// nearest sRGB colors, which every renderer draws, and as they are on the
// renderers that draw a wide gamut, which read them from the scene's Wide
// colors (scene.Op.Wide, scene.Glyph.Wide).

// wideFuncs paint colors outside the sRGB gamut. wideOn holds them once
// the program made such a color (internal/widecolor), nil before, so
// that apps that make none do not link painting them, nor the window
// host's switch to a wide gamut.
type wideFuncs struct {
	// paint is Painter.wide's.
	paint func(p *Painter, c, c2, border style.Color) uint16
	// copy adds the wide colors of the ops from base on and of the last
	// glN glyphs, copied from the last scene, to this one's (Painter.copy).
	copy func(p *Painter, base, glN int)
	// host has the window's GPU renderer draw the scene's wide colors, or
	// not (useWide).
	host func(h *windowHost, s *scene.Scene)
}

var wideOn atomic.Pointer[wideFuncs]

type wideHook struct{}

func (wideHook) EnableWide() {
	wideOn.Store(&wideFuncs{
		paint: wideColors,
		copy:  copyWide,
		host:  func(h *windowHost, s *scene.Scene) { useWide(h, s, time.Now()) },
	})
}

func init() { widecolor.Register(wideHook{}) }

// copyWide is wideFuncs.copy. (The functions behind hooks are not
// methods, which the type descriptors of every app would list.)
func copyWide(p *Painter, base, glN int) {
	for i := base; i < len(p.s.Ops); i++ {
		if op := &p.s.Ops[i]; op.Wide != 0 {
			op.Wide = p.addWide(p.prev.Wide[op.Wide-1])
		}
	}
	for i := len(p.s.Glyphs) - glN; i < len(p.s.Glyphs); i++ {
		if g := &p.s.Glyphs[i]; g.Wide != 0 {
			g.Wide = p.addWide(p.prev.Wide[g.Wide-1])
		}
	}
}

// wideRGBA returns the wide color of c, with its alpha, if it has one and
// shows.
func wideRGBA(c style.Color) ([4]float32, bool) {
	r, g, b, ok := c.Wide()
	if !ok || c.A == 0 {
		return [4]float32{}, false
	}
	return [4]float32{r, g, b, float32(c.A) / 255}, true
}

// wide returns the Wide of an op with the colors c, c2 and border,
// resolved, the zero Color for those it does not draw (see scene.Op.Wide):
// 0 when none is outside the sRGB gamut.
func (p *Painter) wide(c, c2, border style.Color) uint16 {
	if !c.IsWide() && !c2.IsWide() && !border.IsWide() {
		// Most colors, inline: a Color goes through memory to a call,
		// and a wide one makes wideOn.
		return 0
	}
	return p.wideOf(c, c2, border)
}

// wideOf is wide for colors of which one is outside the sRGB gamut.
func (p *Painter) wideOf(c, c2, border style.Color) uint16 {
	if w := wideOn.Load(); w != nil {
		return w.paint(p, c, c2, border)
	}
	return 0
}

// wideColors is wideFuncs.paint.
func wideColors(p *Painter, c, c2, border style.Color) uint16 {
	var w scene.WideColors
	if a, ok := wideRGBA(c); ok {
		w.Color, w.Set = a, w.Set|scene.WideColor
	}
	if a, ok := wideRGBA(c2); ok {
		w.Color2, w.Set = a, w.Set|scene.WideColor2
	}
	if a, ok := wideRGBA(border); ok {
		w.Border, w.Set = a, w.Set|scene.WideBorder
	}
	if w.Set == 0 {
		return 0
	}
	return p.addWide(w)
}

// addWide adds w to the wide colors of the scene, unless the last ones
// added are w, and returns their Wide. Past what Wide counts, which no
// scene should reach, the colors draw as their nearest sRGB ones.
func (p *Painter) addWide(w scene.WideColors) uint16 {
	n := len(p.s.Wide)
	if n > 0 && p.s.Wide[n-1] == w {
		return uint16(n)
	}
	if n >= math.MaxUint16 {
		return 0
	}
	p.s.Wide = append(p.s.Wide, w)
	return uint16(n + 1)
}
