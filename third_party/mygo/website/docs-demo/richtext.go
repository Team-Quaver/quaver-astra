package main

import (
	"fmt"
	"strings"
	"unicode"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"github.com/egoist/mygo/ui/richtext"
)

var (
	formatBar = s.Of(s.Direction(s.Horizontal), s.Gap(4), s.AlignSelf(s.Stretch))
	tool      = s.Padding(3, 9)
	toolOn    = s.Of(tool, s.Background(s.Palette.Accent.Alpha(0.18)))
)

func init() {
	bold := richtext.Attributes{Weight: 700}
	demo("rich-text-editor", func() {
		doc := richtext.NewDocument(richtext.TextOf(
			richtext.Paragraph{Style: richtext.ParagraphStyle{Heading: 2}, Runs: []richtext.Run{{Text: "Trip to Lisbon"}}},
			richtext.Paragraph{Runs: []richtext.Run{{Text: "Flights land at "}, {Text: "10:40", Attributes: bold},
				{Text: ". The hotel is in "}, {Text: "Alfama", Attributes: richtext.Attributes{Italic: true}}, {Text: "."}}},
			richtext.Paragraph{Style: richtext.ParagraphStyle{List: richtext.Tasks, Checked: true}, Runs: []richtext.Run{{Text: "Passport"}}},
			richtext.Paragraph{Style: richtext.ParagraphStyle{List: richtext.Tasks}, Runs: []richtext.Run{{Text: "Adapter for "}, {Text: "type F", Attributes: richtext.Attributes{Code: true}}}},
		))
		f := ui.NewMemoFunc(doc.Formatting, func(x, y richtext.Formatting) bool { return x == y })
		ui.Row().Style(formatBar).Children(func() {
			for _, b := range []struct {
				label string
				on    func(f richtext.Formatting) bool
				run   func()
			}{
				{"B", func(f richtext.Formatting) bool { return f.Bold == richtext.FormatOn }, doc.ToggleBold},
				{"I", func(f richtext.Formatting) bool { return f.Italic == richtext.FormatOn }, doc.ToggleItalic},
				{"U", func(f richtext.Formatting) bool { return f.Underline == richtext.FormatOn }, doc.ToggleUnderline},
				{"H", func(f richtext.Formatting) bool { return f.Paragraph.Heading > 0 }, func() {
					doc.SetHeading(2 - min(doc.Formatting().Paragraph.Heading, 2))
				}},
				{"•", func(f richtext.Formatting) bool { return f.Paragraph.List == richtext.Bullets }, func() { doc.ToggleList(richtext.Bullets) }},
				{"☐", func(f richtext.Formatting) bool { return f.Paragraph.List == richtext.Tasks }, func() { doc.ToggleList(richtext.Tasks) }},
			} {
				ui.Button(b.label).OnClick(b.run).Style(s.Dynamic(func() s.Attr {
					if b.on(f.Get()) {
						return toolOn
					}
					return tool
				}))
			}
		})
		richtext.Editor(doc, richtext.EditorOptions{Label: "Note"}).Style(framed, s.Height(190))
		status(func() string {
			t := doc.Text()
			words := len(strings.FieldsFunc(t.PlainText(), unicode.IsSpace))
			return fmt.Sprintf("%d words · %d paragraphs", words, t.ParagraphCount())
		})
	})
}
