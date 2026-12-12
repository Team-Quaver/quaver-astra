package text

// NewFixed returns a text system that lays out text without fonts, the
// same on every system, for tests whose sizes must not depend on the
// fonts a system has: every rune is half an em wide, as where the system
// has no text engine, and a paragraph breaks at its spaces into lines no
// wider than it is laid out in, a word wider than a line taking one of
// its own. Arabic takes a fallback font of a taller ascent, as on
// systems whose UI font has no Arabic (macOS), so that tests see text
// move a line's baseline everywhere. Apps never call it, so their
// binaries do not have it.
func NewFixed() *System {
	s := New()
	s.start(&fixedEngine{})
	return s
}

// fixedEngine is the engine of NewFixed's systems.
type fixedEngine struct {
	stubEngine
	// fallbacks are the fonts Arabic falls back to, by size.
	fallbacks map[float32]*Font
}

// fallback returns the font that runes of r's script take in style's
// font: the style's own, or for Arabic, one as wide with an ascent of a
// whole em.
func (e *fixedEngine) fallback(f *Font, r rune) *Font {
	if r < 0x0600 || r > 0x06ff {
		return f
	}
	if fb, ok := e.fallbacks[f.Size]; ok {
		return fb
	}
	if e.fallbacks == nil {
		e.fallbacks = map[float32]*Font{}
	}
	fb := &Font{Size: f.Size, Ascent: f.Size, Descent: f.Descent}
	e.fallbacks[f.Size] = fb
	return fb
}

func (e *fixedEngine) shape(text []rune, style Style, spans []Span, width float32, rtl, wholeWords bool) []shapedLine {
	f := e.font(style)
	adv := f.Size / 2
	var lines []shapedLine
	for start := 0; ; {
		end := len(text)
		if width > 0 {
			// Whole words while they fit, without the spaces after the
			// last, and at least one.
			end = start
			for i := start; i < len(text); {
				j := i
				for j < len(text) && text[j] != ' ' {
					j++
				}
				if end > start && float32(j-start)*adv > width {
					break
				}
				for j < len(text) && text[j] == ' ' {
					j++
				}
				end, i = j, j
			}
		}
		// A run for each stretch of runes of one font.
		var runs []shapedRun
		for i := start; i < end; i++ {
			rf := e.fallback(f, text[i])
			if len(runs) == 0 || runs[len(runs)-1].font != rf {
				runs = append(runs, shapedRun{font: rf, start: i, end: i})
			}
			run := &runs[len(runs)-1]
			run.glyphs = append(run.glyphs, Glyph{Font: rf, X: float32(i-start) * adv, Advance: adv, Cluster: i, RTL: rtl})
			run.end = i + 1
		}
		if len(runs) == 0 {
			runs = []shapedRun{{font: f, start: start, end: end}}
		}
		lines = append(lines, shapedLine{start: start, end: end, runs: runs})
		if end >= len(text) {
			return lines
		}
		start = end
	}
}
