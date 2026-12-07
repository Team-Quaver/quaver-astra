package main

import (
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"github.com/egoist/mygo/ui/richtext"
)

// sampleNote is the text the Rich Text page starts with.
func sampleNote() richtext.Text {
	bold := richtext.Attributes{Weight: 700}
	return richtext.TextOf(
		richtext.Paragraph{Style: richtext.ParagraphStyle{Heading: 1}, Runs: []richtext.Run{{Text: "Trip to Lisbon"}}},
		richtext.Paragraph{Runs: []richtext.Run{
			{Text: "Flights land at "}, {Text: "10:40", Attributes: bold}, {Text: " on Friday. The hotel is in "},
			{Text: "Alfama", Attributes: richtext.Attributes{Italic: true}}, {Text: ", near the "},
			{Text: "castle", Attributes: richtext.Attributes{Link: "https://en.wikipedia.org/wiki/S%C3%A3o_Jorge_Castle"}}, {Text: "."},
		}},
		richtext.Paragraph{Style: richtext.ParagraphStyle{Heading: 2}, Runs: []richtext.Run{{Text: "Pack"}}},
		richtext.Paragraph{Style: richtext.ParagraphStyle{List: richtext.Tasks, Checked: true}, Runs: []richtext.Run{{Text: "Passport"}}},
		richtext.Paragraph{Style: richtext.ParagraphStyle{List: richtext.Tasks}, Runs: []richtext.Run{{Text: "Walking shoes"}}},
		richtext.Paragraph{Style: richtext.ParagraphStyle{List: richtext.Tasks}, Runs: []richtext.Run{{Text: "Adapter for "}, {Text: "type F", Attributes: richtext.Attributes{Code: true}}, {Text: " sockets"}}},
		richtext.Paragraph{Style: richtext.ParagraphStyle{Heading: 2}, Runs: []richtext.Run{{Text: "Eat"}}},
		richtext.Paragraph{Style: richtext.ParagraphStyle{List: richtext.Numbers}, Runs: []richtext.Run{{Text: "Pastéis de nata", Attributes: bold}, {Text: " at Manteigaria"}}},
		richtext.Paragraph{Style: richtext.ParagraphStyle{List: richtext.Numbers, Indent: 1}, Runs: []richtext.Run{{Text: "Warm, with cinnamon"}}},
		richtext.Paragraph{Style: richtext.ParagraphStyle{List: richtext.Numbers}, Runs: []richtext.Run{{Text: "Grilled sardines"}}},
		richtext.Paragraph{Style: richtext.ParagraphStyle{Quote: true}, Runs: []richtext.Run{{Text: "Lisbon is a city to walk, slowly, uphill."}}},
		richtext.Paragraph{Runs: []richtext.Run{{Text: "Type "}, {Text: "# ", Attributes: richtext.Attributes{Code: true}}, {Text: ", "}, {Text: "- ", Attributes: richtext.Attributes{Code: true}}, {Text: " or "}, {Text: "**bold**", Attributes: richtext.Attributes{Code: true}}, {Text: " to format as you write."}}},
	)
}

var (
	formatRow = s.Of(s.Direction(s.Horizontal), s.Gap(4), s.Align(s.Center))
	tool      = s.Of(s.Padding(4, 9), s.MinWidth(30))
	toolOn    = s.Of(tool, s.Background(s.Palette.Accent.Alpha(0.18)))
	rule      = s.Of(s.Width(1), s.Height(20), s.Background(s.Palette.Border))
	editorBox = s.Height(460)
)

// richText shows a rich text editor with a toolbar formatting its
// selection, which shows the selection's formats.
func (g *gallery) richText() {
	doc := richtext.NewDocument(sampleNote())
	f := ui.NewMemoFunc(doc.Formatting, func(x, y richtext.Formatting) bool { return x == y })
	button := func(label string, on func(f richtext.Formatting) bool, run func()) {
		ui.Button(label).OnClick(run).Style(s.Dynamic(func() s.Attr {
			if on(f.Get()) {
				return toolOn
			}
			return tool
		}))
	}
	is := func(v richtext.FormatState) func(func(richtext.Formatting) richtext.FormatState) func(richtext.Formatting) bool {
		return func(get func(richtext.Formatting) richtext.FormatState) func(richtext.Formatting) bool {
			return func(f richtext.Formatting) bool { return get(f) == v }
		}
	}
	on := is(richtext.FormatOn)
	ui.Row().Style(formatRow).Children(func() {
		button("B", on(func(f richtext.Formatting) richtext.FormatState { return f.Bold }), doc.ToggleBold)
		button("I", on(func(f richtext.Formatting) richtext.FormatState { return f.Italic }), doc.ToggleItalic)
		button("U", on(func(f richtext.Formatting) richtext.FormatState { return f.Underline }), doc.ToggleUnderline)
		button("S", on(func(f richtext.Formatting) richtext.FormatState { return f.Strikethrough }), doc.ToggleStrikethrough)
		button("</>", on(func(f richtext.Formatting) richtext.FormatState { return f.Code }), doc.ToggleCode)
		ui.Box().Style(rule)
		for level, name := range []string{"Body", "H1", "H2", "H3"} {
			button(name, func(f richtext.Formatting) bool { return !f.ParagraphsMixed && f.Paragraph.Heading == level }, func() { doc.SetHeading(level) })
		}
		ui.Box().Style(rule)
		button("• List", func(f richtext.Formatting) bool { return f.Paragraph.List == richtext.Bullets }, func() { doc.ToggleList(richtext.Bullets) })
		button("1. List", func(f richtext.Formatting) bool { return f.Paragraph.List == richtext.Numbers }, func() { doc.ToggleList(richtext.Numbers) })
		button("☑ Tasks", func(f richtext.Formatting) bool { return f.Paragraph.List == richtext.Tasks }, func() { doc.ToggleList(richtext.Tasks) })
		button("❝", func(f richtext.Formatting) bool { return f.Paragraph.Quote }, doc.ToggleQuote)
		button("{ }", func(f richtext.Formatting) bool { return f.Paragraph.CodeBlock }, doc.ToggleCodeBlock)
		ui.Box().Style(rule)
		button("Left", func(f richtext.Formatting) bool { return f.Paragraph.Align == richtext.AlignStart }, func() { doc.SetAlign(richtext.AlignStart) })
		button("Center", func(f richtext.Formatting) bool { return f.Paragraph.Align == richtext.AlignCenter }, func() { doc.SetAlign(richtext.AlignCenter) })
		button("Right", func(f richtext.Formatting) bool { return f.Paragraph.Align == richtext.AlignEnd }, func() { doc.SetAlign(richtext.AlignEnd) })
		ui.Box().Style(rule)
		ui.Button("Undo").Disabled(func() bool { doc.Version(); return !doc.CanUndo() }).OnClick(func() { doc.Undo() })
		ui.Button("Redo").Disabled(func() bool { doc.Version(); return !doc.CanRedo() }).OnClick(func() { doc.Redo() })
	})
	richtext.Editor(doc, richtext.EditorOptions{Label: "Note"}).Style(editorBox)
	ui.Text("⌘B, ⌘I, ⌘U, ⇧⌘X, ⌘E and ⌘K format; ⇧⌘7, ⇧⌘8 and ⇧⌘L make lists, Tab and ⇧Tab indent them; ⌥⌘1–3 make headings.").Style(small)
}
