package main

import (
	"time"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"github.com/egoist/mygo/ui/markdown"
)

const demoMarkdown = "### A reply, streamed\n\n" +
	"The parser reads **CommonMark** and *GitHub's* extensions as text comes. Only the block being written is parsed again, so `**bol` is already **bold**.\n\n" +
	"- [x] tables, task lists and ~~strikethrough~~\n- [ ] [links](https://github.com/egoist/mygo) and footnotes\n\n" +
	"```go\nmarkdown.Stream(c, reply, &app.md)\n```\n\n" +
	"| Strategy | Per token |\n|---|--:|\n| Re-parse all | O(n) |\n| **MyGo** | O(open block) |\n\n" +
	"Text comes in at an even pace and fades in. Pick how much shows at a time above, and stream it again.\n"

var (
	demoRevealNames = []string{"Word", "Sentence", "Line", "Paragraph"}
	demoRevealUnits = []markdown.RevealUnit{markdown.ByWord, markdown.BySentence, markdown.ByLine, markdown.ByParagraph}
)

var (
	mdPage     = s.Of(s.AlignSelf(s.Stretch), s.Grow(1), s.MinHeight(0), s.Gap(12))
	mdControls = s.Of(s.Direction(s.Horizontal), s.Gap(12), s.Align(s.Center), s.NoShrink(true))
	mdScroll   = s.Of(s.Grow(1), s.MinHeight(0))
)

func init() {
	demo("markdown", func() {
		c := ui.Current()
		var opts markdown.Options
		unit := ui.NewSignal(0)
		ui.Effect(func() { opts.Reveal = &markdown.Reveal{Unit: demoRevealUnits[unit.Get()]} })
		// The reply, streamed again with each click: a run of its own,
		// which the view makes anew.
		run := ui.NewSignal(0)
		ui.Column().Style(mdPage).Children(func() {
			// The controls stay at the top as the reply grows below them.
			ui.Row().Style(mdControls).Children(func() {
				ui.PrimaryButton("Stream it").OnClick(func() { run.Update(inc) })
				ui.Segmented(unit, demoRevealNames...).Label("Stream by")
			})
			ui.ScrollView().Style(mdScroll).Children(func() {
				ui.Dynamic(func() {
					if run.Get() == 0 {
						markdown.View(demoMarkdown, &opts)
						return
					}
					// About 200 bytes a second, as a language model
					// streams: a few bytes each step of the window's clock.
					text, done := ui.NewSignal(""), ui.NewSignal(false)
					var step, cancel func()
					ui.OnCleanup(func() {
						if cancel != nil {
							cancel()
						}
					})
					step = func() {
						n := min(len(demoMarkdown), len(text.Peek())+7)
						for n < len(demoMarkdown) && demoMarkdown[n]&0xC0 == 0x80 {
							n++
						}
						text.Set(demoMarkdown[:n])
						if n == len(demoMarkdown) {
							done.Set(true)
							return
						}
						cancel = c.After(35*time.Millisecond, step)
					}
					cancel = c.After(0, step)
					markdown.Stream(text, done, &opts)
				})
			})
		})
	})
}
