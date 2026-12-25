package terminal

import "slices"

// Link is a link an app supplies through Options.LinkAt: the text a click
// opens or passes to OpenLink, whether it is a file path, and the cells of
// the viewport it covers. An app that knows how its programs lay out their
// output, as one that rewrites paths with an indent on a continuation row
// the terminal did not soft-wrap, supplies links the built-in detection
// misses. The cells are per-row ranges because a link's rows need not
// cover the same columns: an indented continuation row keeps its indent
// outside the link.
type Link struct {
	// Text is what OpenLink takes and what OnHoverLink and HoveredLink
	// report. A Link with Path false opens as a URL.
	Text string
	// Path marks a file path, as the built-in detection reports it.
	Path bool
	// Spans are the cells Text covers, one range per row, in viewport
	// cells. They may be in any order; the terminal sorts and clips them.
	Spans []LinkSpan
}

// LinkSpan is one row's cells of a link: columns Col0 up to Col1, end
// exclusive, of row Row of the viewport, where row 0 is the first row
// shown.
type LinkSpan struct {
	Row, Col0, Col1 int
}

// LinkScreen is what Options.LinkAt reads of the terminal: a read-only view
// of the rows the view shows. It is passed in place of the terminal because
// linkAt runs with the terminal's lock held, which Terminal.RowText and
// Terminal.Viewport take: calling them from the callback would deadlock.
// LinkScreen reads the rows without locking again.
//
// A LinkScreen is valid only during the call that receives it: it must not
// be kept, and calling it after the callback returns is undefined.
type LinkScreen struct {
	s *linkScreen
}

// linkScreen is the state of a LinkScreen during one Options.LinkAt call.
type linkScreen struct {
	v          *view
	cols, rows int
	valid      bool
}

// Size returns the viewport's columns and rows, as Viewport reports them.
func (s LinkScreen) Size() (cols, rows int) {
	if s.s == nil || !s.s.valid {
		return 0, 0
	}
	return s.s.cols, s.s.rows
}

// RowText returns the text of viewport row row, 0 the first shown, and the
// cell column of each of its runes: len(cols) is the number of runes in
// text. A wide character takes its two cells, its rune at the first, as
// Terminal.RowText returns, and the blanks at the end of the row are
// included. Out of range rows return "" and nil.
func (s LinkScreen) RowText(row int) (text string, cols []int) {
	if s.s == nil || !s.s.valid || row < 0 || row >= s.s.rows {
		return "", nil
	}
	v := s.s.v
	if v.t.term == nil {
		return "", nil
	}
	rt, rc := v.t.term.RowText(row)
	return string(rt), rc
}

// Wraps reports whether viewport row row soft-wraps into the next, as the
// built-in detection follows soft wraps.
func (s LinkScreen) Wraps(row int) bool {
	if s.s == nil || !s.s.valid || s.s.v.t.term == nil {
		return false
	}
	return s.s.v.wraps(row)
}

// linkSpans is the cells of a link in the viewport: one range for each row
// it covers, sorted by row and column; nil is no link.
type linkSpans []LinkSpan

func (s linkSpans) on() bool { return len(s) > 0 }

// normalizeSpans clips spans to the viewport, drops empty ranges, sorts
// them and merges ranges that overlap, as a provider's answer may hold
// any of those.
func normalizeSpans(spans []LinkSpan, cols, rows int) linkSpans {
	out := make(linkSpans, 0, len(spans))
	for _, s := range spans {
		if s.Row < 0 || s.Row >= rows {
			continue
		}
		col0, col1 := max(s.Col0, 0), min(s.Col1, cols)
		if col1 <= col0 {
			continue
		}
		out = append(out, LinkSpan{Row: s.Row, Col0: col0, Col1: col1})
	}
	if len(out) == 0 {
		return nil
	}
	slices.SortFunc(out, func(a, b LinkSpan) int {
		if a.Row != b.Row {
			return a.Row - b.Row
		}
		if a.Col0 != b.Col0 {
			return a.Col0 - b.Col0
		}
		return a.Col1 - b.Col1
	})
	merged := out[:0]
	for _, s := range out {
		if n := len(merged); n > 0 {
			last := &merged[n-1]
			if last.Row == s.Row && s.Col0 <= last.Col1 {
				if s.Col1 > last.Col1 {
					last.Col1 = s.Col1
				}
				continue
			}
		}
		merged = append(merged, s)
	}
	return merged
}
