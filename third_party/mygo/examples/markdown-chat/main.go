// Markdown-chat is a chat with a pretend language model whose replies
// stream in token by token as Markdown: markdown.Stream shows a reply
// while it comes and once it is done, and the list follows the end while
// its last message shows.
//
//	go run ./examples/markdown-chat
package main

import (
	"log"
	"math/rand/v2"
	"strings"
	"time"

	"github.com/egoist/mygo"
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"github.com/egoist/mygo/ui/markdown"
)

// message is a message of the chat: its text and whether it is done
// coming are signals, which its view follows.
type message struct {
	id   int
	mine bool
	text *ui.Signal[string]
	done *ui.Signal[bool]
}

type chat struct {
	messages *ui.Signal[[]*message]
	input    *ui.Signal[string]
	md       markdown.Options
	next     int
	replies  int
	// reveal is how replies come in: by word, sentence, line or
	// paragraph, or at once.
	reveal *ui.Signal[int]
	// stream streams replies in, token by token; without it, as in tests,
	// they come whole.
	stream bool
	list   *ui.ListElement[*message, int]
	c      *ui.Context
}

func newChat() *chat {
	return &chat{
		messages: ui.NewSignalFunc[[]*message](nil, nil),
		input:    ui.NewSignal(""),
		reveal:   ui.NewSignal(0),
	}
}

var (
	revealNames = []string{"Word", "Sentence", "Line", "Paragraph", "At once"}
	revealUnits = []markdown.RevealUnit{markdown.ByWord, markdown.BySentence, markdown.ByLine, markdown.ByParagraph, markdown.AtOnce}

	page   = s.Of(s.Width(s.Fill), s.Height(s.Fill))
	bar    = s.Of(s.Direction(s.Horizontal), s.Gap(8), s.Align(s.Center), s.Padding(8, 20))
	muted  = s.TextColor(s.Palette.TextMuted)
	bubble = s.Of(s.Padding(8, 12), s.Radius(14), s.Background(s.Palette.Surface), s.MaxWidth(520))
	rule   = s.Of(s.Height(1), s.Background(s.Palette.Border))
)

func (app *chat) view() {
	c := ui.Current()
	app.c = c
	ui.Effect(func() {
		app.md.Reveal = &markdown.Reveal{Unit: revealUnits[app.reveal.Get()]}
	})
	// streaming says the last reply is still coming.
	streaming := ui.NewMemo(func() bool {
		ms := app.messages.Get()
		return len(ms) > 0 && !ms[len(ms)-1].done.Get()
	})
	ui.Column().Style(page).Children(func() {
		ui.Row().Style(bar).Children(func() {
			ui.Text("Stream by").Style(muted)
			ui.Segmented(app.reveal, revealNames...).Label("Stream by")
		})
		ui.Box().Style(rule)
		ui.Column().Style(s.Grow(1), s.MinHeight(0)).Children(func() {
			ui.Show(func() bool { return len(app.messages.Get()) == 0 }, func() {
				ui.Column().Style(s.Grow(1), s.Align(s.Center), s.Justify(s.Center)).Children(func() {
					ui.Text("Ask anything: the replies are canned, streamed as a model streams them.").Style(muted)
				})
			}, func() {
				app.list = ui.List(app.messages, func(m *message) int { return m.id }, func(m *message, _ ui.ListRow) {
					app.message(m)
				}).RowStyle(s.Padding(8, 20)).Style(s.Grow(1))
			})
		})
		ui.Box().Style(rule)
		ui.Row().Style(bar, s.Padding(12, 20)).Children(func() {
			in := ui.TextInput(app.input).Placeholder("Message").OnSubmit(app.send)
			in.Style(s.Grow(1))
			in.Focus()
			ui.Show(streaming, func() {
				ui.Button("Stop").OnClick(func() {
					ms := app.messages.Peek()
					ms[len(ms)-1].done.Set(true)
				})
			}, func() {
				ui.PrimaryButton("Send").Disabled(func() bool { return strings.TrimSpace(app.input.Get()) == "" }).OnClick(app.send)
			})
		})
	})
}

// message makes a message: the user's in a bubble on the right, the
// model's as Markdown.
func (app *chat) message(m *message) {
	if m.mine {
		ui.Row().Style(s.Grow(1), s.Justify(s.End)).Children(func() {
			ui.Text(m.text).Selectable().Style(bubble)
		})
		return
	}
	ui.Column().Style(s.Grow(1), s.MaxWidth(760)).Children(func() {
		markdown.Stream(m.text, m.done, &app.md)
	})
}

// send sends the input, and streams the next reply in.
func (app *chat) send() {
	text := strings.TrimSpace(app.input.Peek())
	if text == "" {
		return
	}
	app.next++
	mine := &message{id: app.next, mine: true, text: ui.NewSignal(text), done: ui.NewSignal(true)}
	app.input.Set("")
	app.next++
	reply := &message{id: app.next, text: ui.NewSignal(""), done: ui.NewSignal(false)}
	app.messages.Update(func(ms []*message) []*message { return append(ms, mine, reply) })
	if app.list != nil && app.list.Valid() {
		app.list.ScrollTo(len(app.messages.Peek())-1, s.End)
	}
	src := replies[app.replies%len(replies)]
	app.replies++
	if !app.stream {
		reply.text.Set(src)
		reply.done.Set(true)
		return
	}
	c := app.c
	go func() {
		for i := 0; i < len(src); {
			// Tokens of a few bytes, at the uneven pace of a model.
			n := min(len(src)-i, 2+rand.IntN(7))
			for n < len(src)-i && src[i+n]&0xC0 == 0x80 {
				n++
			}
			i += n
			text := src[:i]
			time.Sleep(time.Duration(8+rand.IntN(30)) * time.Millisecond)
			stopped := make(chan bool, 1)
			c.Post(func() {
				if reply.done.Peek() {
					stopped <- true
					return
				}
				reply.text.Set(text)
				app.follow()
				stopped <- false
			})
			if <-stopped {
				return
			}
		}
		c.Post(func() { reply.done.Set(true) })
	}()
}

// follow keeps the list at its end while its last message shows.
func (app *chat) follow() {
	if app.list == nil || !app.list.Valid() {
		return
	}
	n := len(app.messages.Peek())
	if _, last := app.list.Visible(); last >= n-1 {
		app.list.ScrollTo(n-1, s.End)
	}
}

var replies = []string{
	"Here is a minimal **LRU cache** in Go, safe for concurrent use:\n\n" +
		"```go\ntype LRU struct {\n\tmu    sync.Mutex\n\tcap   int\n\titems map[string]*list.Element\n\torder *list.List\n}\n\n" +
		"func (c *LRU) Get(key string) (any, bool) {\n\tc.mu.Lock()\n\tdefer c.mu.Unlock()\n\tif e, ok := c.items[key]; ok {\n\t\tc.order.MoveToFront(e)\n\t\treturn e.Value.(*entry).value, true\n\t}\n\treturn nil, false\n}\n```\n\n" +
		"A few things to note:\n\n1. `container/list` keeps the order of use in O(1).\n2. The mutex makes `Get` a writer too, since it moves the entry.\n3. For heavy read traffic, consider **sharding** by key hash.\n",
	"## Comparing the options\n\n| Strategy | Read latency | Staleness | Complexity |\n|---|--:|:-:|---|\n| No cache | ~41 ms | none | trivial |\n| Cache-aside | ~0.2 ms | medium | low |\n| Write-through | ~0.2 ms | low | medium |\n\n" +
		"> **Tip:** start with *cache-aside*; move to write-through once staleness bites.\n\nSee the [Go blog on profiling](https://go.dev/blog/pprof) to find what to cache first.",
	"Sure. The area of a circle is $$A = \\pi r^2$$ and its circumference $$C = 2\\pi r$$.\n\n" +
		"- [x] Measure the radius\n- [x] Square it\n- [ ] Multiply by π\n\nThat's all there is to it~ unless you need ~~approximations~~ the exact value, which `math.Pi` gives to 15 digits.",
}

func main() {
	app := newChat()
	app.stream = true
	mygo.App.WhenReady(func() {
		mygo.NewWindow(mygo.WindowOptions{
			Title:   "Markdown chat",
			Width:   820,
			Height:  720,
			Content: ui.View(app.view),
		})
	})
	if err := mygo.App.Run(); err != nil {
		log.Fatal(err)
	}
}
