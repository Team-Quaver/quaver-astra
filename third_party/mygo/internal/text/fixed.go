package text

// NewFixed returns a text system that lays out text without fonts, the
// same on every system, for tests whose sizes must not depend on the
// fonts a system has: every rune is half an em wide, as where the system
// has no text engine, and a paragraph breaks at its spaces into lines no
// wider than it is laid out in, a word wider than a line taking one of
// its own. Apps never call it, so their binaries do not have it.
func NewFixed() *System {
	s := New()
	s.start(&fixedEngine{})
	return s
}

// fixedEngine is the engine of NewFixed's systems.
type fixedEngine struct{ stubEngine }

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
		run := shapedRun{font: f, start: start, end: end}
		for i := start; i < end; i++ {
			run.glyphs = append(run.glyphs, Glyph{Font: f, X: float32(i-start) * adv, Advance: adv, Cluster: i, RTL: rtl})
		}
		lines = append(lines, shapedLine{start: start, end: end, runs: []shapedRun{run}})
		if end >= len(text) {
			return lines
		}
		start = end
	}
}
