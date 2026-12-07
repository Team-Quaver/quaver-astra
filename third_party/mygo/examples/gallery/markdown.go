package main

import (
	"math/rand/v2"
	"time"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"github.com/egoist/mygo/ui/markdown"
)

// markdownSample is what the Markdown page shows, and streams.
const markdownSample = "## Streaming Markdown\n\n" +
	"MyGo parses **CommonMark** and *GitHub Flavored Markdown* as it streams in: only the block being written is parsed again, and the end shows what its half-written syntax will become, so `**bol` is already **bold**.\n\n" +
	"### What it shows\n\n" +
	"1. Headings, paragraphs, *emphasis*, **strong**, ~~strikethrough~~ and `code`\n" +
	"2. Lists, ordered and not:\n" +
	"   - nested items\n" +
	"   - and [links](https://github.com/egoist/mygo) that open in the browser\n" +
	"3. Task lists:\n" +
	"   - [x] parse incrementally\n" +
	"   - [ ] take over the world\n\n" +
	"> Text can be selected across blocks, and copied as text or, from the context menu, as Markdown.\n\n" +
	"```go\n" +
	"// message shows a reply as it streams in, and settles once it is done:\n" +
	"// m.Text and m.Done are signals.\n" +
	"func message(m *Message) {\n" +
	"\tmarkdown.Stream(m.Text, m.Done, &app.md)\n" +
	"}\n" +
	"```\n\n" +
	"| Renderer | Streaming | Selection |\n" +
	"|---|:-:|---|\n" +
	"| Re-parse everything | O(n²) | per block |\n" +
	"| **MyGo** | O(the open block) | across blocks |\n\n" +
	"Math such as $$e^{i\\pi} + 1 = 0$$ shows as its TeX unless the app renders it, and footnotes[^1] are listed at the end.\n\n" +
	"---\n\n" +
	"[^1]: Like this one.\n"

var (
	revealNames = []string{"Word", "Character", "Sentence", "Line", "Paragraph", "At once"}
	revealUnits = []markdown.RevealUnit{markdown.ByWord, markdown.ByCharacter, markdown.BySentence, markdown.ByLine, markdown.ByParagraph, markdown.AtOnce}
	mdControls  = s.Of(s.Direction(s.Horizontal), s.Gap(12), s.Align(s.Center))
	mdBox       = s.Of(s.Padding(20, 24), s.Radius(10), s.BorderWidth(1), s.BorderColor(s.Palette.Border),
		s.Background(s.Palette.Background), s.MaxWidth(760))
)

func (g *gallery) markdownPage() {
	var opts markdown.Options
	unit, wrap := ui.NewSignal(0), ui.NewSignal(false)
	// A stream counts the streams started: each streams the sample anew.
	stream := ui.NewSignal(0)
	ui.Effect(func() {
		opts.Reveal = &markdown.Reveal{Unit: revealUnits[unit.Get()]}
		opts.WrapCode = wrap.Get()
	})
	ui.Text("markdown.View shows Markdown, and markdown.Stream a reply as it streams in, at an even pace, fading in.").Style(muted)
	ui.Row().Style(mdControls).Children(func() {
		ui.PrimaryButton("Stream it").OnClick(func() { stream.Update(inc) })
		ui.Segmented(unit, revealNames...).Label("Stream by")
		ui.Checkbox(wrap, "Wrap code")
	})
	ui.Column().Style(mdBox).Children(func() {
		ui.Dynamic(func() {
			if stream.Get() == 0 {
				markdown.View(markdownSample, &opts)
				return
			}
			text, done := ui.NewSignal(""), ui.NewSignal(false)
			streamInto(text, done)
			markdown.Stream(text, done, &opts)
		})
	})
}

// streamInto streams the sample into text, a few bytes at a time, at the
// uneven pace of a language model's tokens, on the window's clock, and
// sets done at its end. The stream stops as the part streaming goes.
func streamInto(text *ui.Signal[string], done *ui.Signal[bool]) {
	c := ui.Current()
	r := rand.New(rand.NewPCG(3, 4))
	var cancel func()
	ui.OnCleanup(func() {
		if cancel != nil {
			cancel()
		}
	})
	var step func()
	step = func() {
		src, i := markdownSample, len(text.Peek())
		// Tokens of 1 to 8 bytes.
		n := min(len(src)-i, 1+r.IntN(8))
		for n < len(src)-i && src[i+n]&0xC0 == 0x80 {
			n++
		}
		text.Set(src[:i+n])
		if i+n == len(src) {
			done.Set(true)
			return
		}
		cancel = c.After(time.Duration(10+r.IntN(40))*time.Millisecond, step)
	}
	cancel = c.After(0, step)
}
