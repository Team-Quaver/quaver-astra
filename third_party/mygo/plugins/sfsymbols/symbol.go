package sfsymbols

import (
	"math"

	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

// SymbolElement is the element Symbol makes: a ui.Element, with the
// symbol's own modifiers. Each returns the element, so they chain as
// SwiftUI's do, and the ui.Element's own methods (Label, Tooltip, ...)
// are there too.
type SymbolElement struct {
	ui.Element
	s *symbol
}

// symbol is what a SymbolElement draws, read when it paints.
type symbol struct {
	name     string
	color    style.Color
	weight   Weight
	fill     bool
	natural  bool
	fallback *ui.SVG
}

// Symbol shows the SF Symbol named name, as SwiftUI's
// Image(systemName:): at the theme's font size and in its text color,
// drawn sharp at the display's scale, and named for assistive technology.
//
//	sfsymbols.Symbol("gearshape")
//	sfsymbols.Symbol("trash").Size(20).Color(s.Palette.Accent).Weight(sfsymbols.Semibold).Fill()
//	sfsymbols.Symbol("sparkles").Fallback(sparkles) // an SVG where the system has none
//
// Where the system has no symbol of that name, on another OS or a macOS
// without it, it draws its Fallback, or nothing, at the same size.
func Symbol(name string) SymbolElement {
	c := ui.Current()
	s := &symbol{name: name, color: style.Palette.Text}
	size := c.Theme().FontSize
	if size <= 0 {
		size = 13
	}
	e := ui.Box().BaseStyle(box(size)).Role(ui.RoleImage).Label(name)
	e.Draw(s.paint)
	return SymbolElement{Element: e, s: s}
}

// box is the style of a symbol size DIPs square.
func box(size float32) style.Attr {
	return style.Of(style.Width(size), style.Height(size), style.NoShrink(true))
}

// Size sets the symbol's box, size DIPs square. Call it before Style,
// whose sizes it would replace.
func (e SymbolElement) Size(size float32) SymbolElement {
	e.Element.BaseStyle(box(size))
	return e
}

// Color draws the symbol in col rather than the theme's text color, as
// SwiftUI's foregroundStyle: a color of style.Palette follows the theme.
func (e SymbolElement) Color(col style.Color) SymbolElement {
	if e.s != nil {
		e.s.color = col
		e.Repaint()
	}
	return e
}

// Weight draws the symbol's strokes at w, as SwiftUI's fontWeight.
func (e SymbolElement) Weight(w Weight) SymbolElement {
	if e.s != nil {
		e.s.weight = w
		e.Repaint()
	}
	return e
}

// Fill draws the symbol's filled variant where it has one ("trash.fill"
// for "trash"), and the symbol itself where it has none, as SwiftUI's
// symbolVariant(.fill).
func (e SymbolElement) Fill() SymbolElement {
	if e.s != nil {
		e.s.fill = true
		e.Repaint()
	}
	return e
}

// Natural draws the symbol at the size it has beside others of the same
// point size, rather than filling its box: see Options.Natural.
func (e SymbolElement) Natural() SymbolElement {
	if e.s != nil {
		e.s.natural = true
		e.Repaint()
	}
	return e
}

// Fallback draws svg, in the symbol's color, where the system has no such
// symbol.
func (e SymbolElement) Fallback(svg *ui.SVG) SymbolElement {
	if e.s != nil {
		e.s.fallback = svg
		e.Repaint()
	}
	return e
}

func (s *symbol) paint(p *ui.Painter, r ui.Rect) {
	side := min(r.W, r.H)
	if side <= 0 {
		return
	}
	box := ui.Rect{X: r.X + (r.W-side)/2, Y: r.Y + (r.H-side)/2, W: side, H: side}
	scale := p.Scale()
	if scale <= 0 {
		scale = 1
	}
	px := int(math.Ceil(float64(side * scale)))
	o := Options{Natural: s.natural, Weight: s.weight}
	// The bitmap is tinted in the color as the theme shows it: a change
	// of the theme paints it again, in the new one's.
	col := p.Theme().Resolve(s.color)
	if s.fill {
		if src, ok := Image(s.name+".fill", px, col, o); ok {
			p.Image(src, box, ui.Contain)
			return
		}
	}
	if src, ok := Image(s.name, px, col, o); ok {
		p.Image(src, box, ui.Contain)
		return
	}
	if s.fallback != nil {
		p.Icon(s.fallback, box, s.color)
	}
}
