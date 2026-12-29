package updater

import (
	"net/url"
	"strconv"
	"strings"
	"unicode"

	"github.com/egoist/mygo/plugins/updater/internal/markdown"
	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"github.com/egoist/mygo/ui/netimage"
)

// notes makes release notes, in the manner of the page of package
// updater. Their text is selectable across blocks, and links open in the
// browser.
func notes(c *ui.Context, blocks []markdown.Block, imageBase string) {
	n := &notesStyle{rtl: notesRightToLeft(blocks), small: rem(c, 12), imageBase: imageBase}
	ui.Column().Selectable().Children(func() { n.blocks(c, blocks, false, 0) })
}

// notesStyle is how release notes look. Like the page's notes, whose dir
// is auto, they are laid out from the right when the language they are
// written in is written from right to left, whatever the window's.
type notesStyle struct {
	rtl       bool
	small     float32
	imageBase string
}

// rightToLeft reports whether the first strongly directional letter of
// blocks is of a script written from right to left, as text does.
func notesRightToLeft(blocks []markdown.Block) bool {
	var rtl, found bool
	var inlines func([]markdown.Inline)
	text := func(s string) {
		for _, r := range s {
			if found {
				return
			}
			switch {
			case unicode.In(r, unicode.Hebrew, unicode.Arabic, unicode.Syriac, unicode.Thaana, unicode.Nko, unicode.Samaritan, unicode.Mandaic, unicode.Adlam):
				rtl, found = true, true
			case unicode.IsLetter(r):
				found = true
			}
		}
	}
	inlines = func(ins []markdown.Inline) {
		for _, in := range ins {
			text(in.Text)
			inlines(in.Children)
		}
	}
	var walk func([]markdown.Block)
	walk = func(bs []markdown.Block) {
		for _, b := range bs {
			inlines(b.Inlines)
			text(b.Text)
			for _, item := range b.Items {
				walk(item)
			}
			walk(b.Blocks)
		}
	}
	walk(blocks)
	return rtl
}

// blocks makes blocks, apart by the room between paragraphs, or by none
// in the items of a list (tight). depth counts the lists around them.
func (n *notesStyle) blocks(c *ui.Context, blocks []markdown.Block, tight bool, depth int) {
	for i, b := range blocks {
		var gap float32
		switch {
		case i == 0 || tight:
		case b.Kind == markdown.Heading:
			gap = 12
		case blocks[i-1].Kind == markdown.Heading:
			gap = 4
		default:
			gap = 8
		}
		ui.Box().Style(style.Padding(gap, 0, 0, 0)).Children(func() { n.block(c, b, depth) })
	}
}

// headingSizes are the sizes of headings of levels 1, 2 and the others,
// in parts of 13 DIPs.
var headingSizes = [...]float32{16, 14, 13}

func (n *notesStyle) block(c *ui.Context, b markdown.Block, depth int) {
	switch b.Kind {
	case markdown.Heading:
		size := headingSizes[min(b.Level, len(headingSizes))-1]
		n.paragraph(b.Inlines, style.Of(style.FontSize(rem(c, size)), style.FontWeight(style.Bold)))
	case markdown.List:
		ui.Column().Children(func() {
			for i, item := range b.Items {
				ui.Row().Style(style.Align(style.Start)).Children(func() {
					marker := bullet(depth)
					if b.Ordered {
						marker = strconv.Itoa(i+1) + "."
					}
					// The marker ends next to the item and stays out of text selection.
					ui.Text(marker).Style(style.Width(20), style.NoShrink(true), style.TextAlign(style.End), style.Padding(0, 6, 0, 0)).Unselectable()
					ui.Column().Style(style.Grow(1)).Children(func() { n.blocks(c, item, true, depth+1) })
				})
			}
		})
	case markdown.Quote:
		ui.Row().Style(style.Align(style.Stretch), style.Gap(10), style.TextColor(style.Palette.TextMuted)).Children(func() {
			ui.Box().Style(style.Width(3), style.Background(style.Palette.Border))
			ui.Column().Style(style.Grow(1)).Children(func() { n.blocks(c, b.Blocks, false, depth) })
		})
	case markdown.Code:
		ui.Box().Style(style.Background(track), style.Radius(3), style.Overflow(style.Clip)).Children(func() {
			ui.Text(b.Text).Style(style.Font("monospace"), style.FontSize(n.small), style.NoWrap(true), style.Padding(6, 8))
		})
	case markdown.Rule:
		ui.Divider()
	default:
		if !n.images(b.Inlines) {
			n.paragraph(b.Inlines, style.Attr{})
		}
	}
}

// images makes the pictures of a paragraph that holds only pictures, and
// reports whether it did: a picture in a line of text stays a link, as a
// RichText holds text alone.
func (n *notesStyle) images(inlines []markdown.Inline) bool {
	var pictures []string
	for _, in := range inlines {
		switch in.Kind {
		case markdown.Image:
			pictures = append(pictures, in.URL)
		case markdown.Text:
			if strings.TrimSpace(in.Text) != "" {
				return false
			}
		default:
			return false
		}
	}
	if len(pictures) == 0 {
		return false
	}
	for _, raw := range pictures {
		src, ok := noteImageURL(n.imageBase, raw)
		if !ok {
			ui.Link(raw, raw)
			continue
		}
		ui.Box().Style(style.Width(style.Fill), style.Height(220), style.Radius(4), style.Overflow(style.Clip)).Children(func() {
			netimage.Image(src, netimage.Options{Fit: ui.Contain}).Style(style.Width(style.Fill), style.Height(style.Fill))
		})
	}
	return true
}

// noteImageURL resolves the URL of an image in release notes against base,
// and reports whether it is one the window may load: HTTP or HTTPS.
func noteImageURL(base, raw string) (string, bool) {
	u, err := url.Parse(strings.TrimSpace(raw))
	if err != nil {
		return "", false
	}
	if !u.IsAbs() {
		b, err := url.Parse(base)
		if err != nil || b.Scheme == "" {
			return "", false
		}
		u = b.ResolveReference(u)
	}
	switch strings.ToLower(u.Scheme) {
	case "http", "https":
		return u.String(), true
	}
	return "", false
}

// paragraph makes the text of a paragraph or heading, which shares the
// surrounding notes container's selection.
func (n *notesStyle) paragraph(inlines []markdown.Inline, st style.Attr) {
	align := style.Start
	if n.rtl {
		align = style.End
	}
	ui.RichText(func() { n.runs(inlines, style.Attr{}, "") }).Style(st, style.TextAlign(align))
}

// bullet returns the marker of the items of a list in depth lists, as
// browsers draw them.
func bullet(depth int) string {
	switch depth {
	case 0:
		return "•"
	case 1:
		return "◦"
	}
	return "▪"
}

// runs makes the runs of inlines, in st, of a RichText: those of a link
// to url, when set, open it in the browser.
func (n *notesStyle) runs(inlines []markdown.Inline, st style.Attr, url string) {
	run := func(text string, st style.Attr) {
		if url != "" {
			ui.Link(text, url).Style(st)
		} else {
			ui.Text(text).Style(st)
		}
	}
	for _, in := range inlines {
		switch in.Kind {
		case markdown.Text:
			run(in.Text, st)
		case markdown.CodeSpan:
			run(in.Text, style.Of(st, style.Font("monospace"), style.FontSize(n.small), style.Background(track)))
		case markdown.Emphasis:
			n.runs(in.Children, style.Of(st, style.Italic(true)), url)
		case markdown.Strong:
			n.runs(in.Children, style.Of(st, style.FontWeight(style.Bold)), url)
		case markdown.Link:
			n.runs(in.Children, st, in.URL)
		case markdown.Image:
			if u, ok := noteImageURL(n.imageBase, in.URL); ok {
				ui.Link(in.Text, u).Style(st)
			} else {
				ui.Text(in.Text).Style(st)
			}
		}
	}
}
