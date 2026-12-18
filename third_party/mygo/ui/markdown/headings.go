package markdown

import (
	"iter"
	"slices"
	"strings"

	"github.com/egoist/mygo/ui"
	"github.com/egoist/mygo/ui/markdown/parser"
)

// Heading describes a Markdown heading for a table of contents.
type Heading struct {
	Level  int    // 1 through 6
	Text   string // the heading's inline text
	Anchor string // the name to pass to ScrollToAnchor, without a leading #
}

// Headings returns the top-level Markdown headings in document order,
// with the built-in anchors for ScrollToAnchor. In a Stream it follows
// the source revealed so far. A binding reading Headings follows changes
// to the list. The caller may modify the returned slice.
func (v *ViewElement) Headings() []Heading {
	st := v.st
	if st.headings == nil {
		sig := ui.NewSignalFunc(st.topHeadings(), slices.Equal)
		st.headings = sig.Get
		st.syncHeadings = func() { sig.Set(st.topHeadings()) }
	}
	return slices.Clone(st.headings())
}

func (st *viewState) topHeadings() []Heading {
	var out []Heading
	for i, h := range headingAnchors(st.doc) {
		if st.doc.Block(i).Parent == 0 {
			out = append(out, h)
		}
	}
	return out
}

// headingNamed returns the heading whose anchor is name, or -1.
func (st *viewState) headingNamed(name string) int {
	name = strings.ToLower(name)
	for i, h := range headingAnchors(st.doc) {
		if h.Anchor == name {
			return i
		}
	}
	return -1
}

// headingAnchors numbers duplicate anchors in document order, skipping
// any name already used, as GitHub does. Nested headings also take names.
func headingAnchors(d *parser.Document) iter.Seq2[int, Heading] {
	return func(yield func(int, Heading) bool) {
		seen := map[string]int{}
		for i := 1; i < d.Len(); i++ {
			b := d.Block(i)
			if b.Kind != parser.Heading {
				continue
			}
			text := parser.PlainText(d.Inlines(i))
			slug := Slug(text)
			anchor := slug
			for _, taken := seen[anchor]; taken; _, taken = seen[anchor] {
				seen[slug]++
				anchor = slug + "-" + itoa(seen[slug])
			}
			seen[anchor] = 0
			if !yield(i, Heading{Level: b.Level, Text: text, Anchor: anchor}) {
				return
			}
		}
	}
}
