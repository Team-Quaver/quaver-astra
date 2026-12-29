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
			text := headingText(d.Inlines(i))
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

// headingText returns the visible plain text of a heading's inlines,
// dropping inline HTML tags consumed by the renderer (formatting tags,
// HTML anchors, <picture>/<source>) while keeping unrecognized tags that
// render as literal text.
func headingText(in []parser.Inline) string {
	var b strings.Builder
	var anchors int
	for k := range in {
		switch n := &in[k]; n.Kind {
		case parser.Text, parser.Code, parser.Math, parser.Mention, parser.Reference:
			b.WriteString(n.Text)
		case parser.SoftBreak, parser.LineBreak:
			b.WriteByte(' ')
		case parser.FootnoteRef:
			b.WriteString("[^" + n.Text + "]")
		case parser.HTML:
			t, closing, selfClosing := htmlTagName(n.Text)
			switch t {
			case "br":
				b.WriteByte(' ')
			case "img":
				if !closing {
					alt := htmlAttr(n.Text, "alt")
					if alt == "" {
						alt = "image"
					}
					b.WriteString("[" + alt + "]")
				}
			case "picture", "source":
			case "a":
				if closing {
					if anchors > 0 {
						anchors--
						continue
					}
					b.WriteString(n.Text)
				} else if _, _, ok := htmlAnchorNames(n.Text); ok {
					if !selfClosing {
						anchors++
					}
				} else {
					b.WriteString(n.Text)
				}
			case "b", "strong", "i", "em", "u", "ins", "s", "del", "strike", "code", "kbd", "samp", "mark", "sub", "sup", "small":
			default:
				b.WriteString(n.Text)
			}
		}
	}
	return strings.TrimSpace(b.String())
}

// htmlAnchorNamed returns the block to scroll to for an HTML anchor
// (<a id="…"> or <a name="…">) matching name, ignoring case, or -1.
func (st *viewState) htmlAnchorNamed(name string) int {
	if name == "" {
		return -1
	}
	d := st.doc
	src := d.Source()
	for i := 1; i < d.Len(); i++ {
		b := d.Block(i)
		switch b.Kind {
		case parser.Heading, parser.Paragraph, parser.TableCell:
			if strings.IndexByte(src[b.Start:b.End], '<') < 0 {
				continue
			}
			for _, n := range d.Inlines(i) {
				if n.Kind != parser.HTML {
					continue
				}
				if id, aname, ok := htmlAnchorNames(n.Text); ok &&
					(strings.EqualFold(id, name) || strings.EqualFold(aname, name)) {
					return st.visibleAnchorTarget(i)
				}
			}
		case parser.HTMLBlock:
			if htmlBlockHasAnchor(d.Lines(i), name) {
				return st.visibleAnchorTarget(i)
			}
		}
	}
	return -1
}

// visibleAnchorTarget returns block i if it is shown, else the next shown
// sibling block in the same container, falling back to the previous shown
// sibling once the document is complete.
func (st *viewState) visibleAnchorTarget(i int) int {
	if st.shows(i) {
		return i
	}
	d := st.doc
	parent := d.Block(i).Parent
	for j := d.Block(i).Next; j < d.Block(parent).Next; j = d.Block(j).Next {
		if st.shows(j) {
			return j
		}
	}
	if d.Streaming() {
		return -1
	}
	prev := -1
	for j := parent + 1; j < i; j = d.Block(j).Next {
		if st.shows(j) {
			prev = j
		}
	}
	if prev >= 0 {
		return prev
	}
	if parent > 0 && st.shows(parent) {
		return parent
	}
	return -1
}
