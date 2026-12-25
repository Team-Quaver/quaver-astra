//go:build linux && !android

package ui

import "github.com/egoist/mygo/internal/text"

// fontUnderline returns how far below the baseline and how thick Pango's
// font draws its underline, in DIPs, matching GTK 4 labels.
func (p *Painter) fontUnderline(l *text.Layout, from int) (below, thick float32, ok bool) {
	return p.e.text.UnderlineMetrics(l, from)
}
