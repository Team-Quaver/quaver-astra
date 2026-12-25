package ui

import (
	"math"

	"github.com/egoist/mygo/internal/text"
	"github.com/egoist/mygo/style"
)

// decorate draws the underline and the strikethrough of runes from to to
// of l, laid out at (x, y), in c: lines a little below the baseline and
// across the middle of lowercase letters, as thick as the font's size
// asks, on whole device pixels.
func (p *Painter) decorate(l *text.Layout, x, y float32, from, to int, c style.Color, under, strike bool) {
	p.decorateAs(l, x, y, from, to, c, under, strike, nil)
}

// decorateAs is decorate with the lines drawn as d says, when given:
// in its color and thickness, the underline that far below the baseline,
// dotted or wavy.
func (p *Painter) decorateAs(l *text.Layout, x, y float32, from, to int, c style.Color, under, strike bool, d *lineDeco) {
	if l == nil || !under && !strike || from >= to {
		return
	}
	size := l.Params.Style.FontSize()
	s := p.scale
	thick := float32(math.Max(1, math.Round(float64(size/14*s)))) / s
	underThick := thick
	var wavy, dotted bool
	under0 := max(1, size*0.09)
	if under {
		if below, th, ok := p.fontUnderline(l, from); ok {
			under0 = below
			underThick = float32(math.Max(1, math.Round(float64(th*s)))) / s
		}
	}
	if d != nil {
		if d.color.IsSet() {
			c = d.color
		}
		if d.thick > 0 {
			thick = float32(math.Max(1, math.Round(float64(d.thick*s)))) / s
			underThick = thick
		}
		if d.offset != 0 {
			under0 = d.offset
		}
		wavy, dotted = d.wavy, d.dotted
	}
	for li := range l.Lines {
		line := &l.Lines[li]
		a, b := max(from, line.Start), min(to, line.End)
		if a >= b {
			continue
		}
		base := y + line.Baseline
		for _, r := range l.Selection(a, b) {
			if r.Y+r.H <= line.Y || r.Y >= line.Y+line.Height {
				continue
			}
			if under {
				uy := float32(math.Round(float64((base+under0)*s))) / s
				switch {
				case wavy:
					p.wave((x+r.X)*s, (x+r.X+r.W)*s, (uy+underThick/2)*s, underThick*s, p.e.theme.Resolve(c))
				case dotted:
					p.dots((x+r.X)*s, (x+r.X+r.W)*s, (uy+underThick)*s, underThick*s, p.e.theme.Resolve(c))
				default:
					p.Fill(Rect{x + r.X, uy, r.W, underThick}, c, 0)
				}
			}
			if strike {
				sy := float32(math.Round(float64((base-size*0.28)*s))) / s
				p.Fill(Rect{x + r.X, sy - thick/2, r.W, thick}, c, 0)
			}
		}
	}
}
