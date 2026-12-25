package main

import (
	"math"
	"math/rand/v2"
	"runtime"
	"strings"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"github.com/egoist/mygo/ui/shader"
)

const (
	// thinkTime is how long the assistant thinks before it writes, in
	// seconds, and wordsPerSecond how fast it writes.
	thinkTime, wordsPerSecond = 1.6, 28
	// The glow comes up over fadeIn seconds and goes over fadeOut; the
	// orb's liveliness follows the work over liven.
	fadeIn, fadeOut, liven = 0.35, 0.9, 0.5
	// The composer's ring: Pad DIPs of glow around the field, whose
	// corners are fieldRadius.
	ringPadding, fieldRadius = 12, 16
	// maxWidth is the conversation's width at most.
	maxWidth = 660
	// replySize is the size of the replies' text and replyLeading its line
	// height, which "Thinking…" takes too, so that the row keeps its
	// height as the first words replace it.
	replySize, replyLeading = 15, 1.5
)

// suggestions are what the empty conversation offers to ask.
var suggestions = []string{"Summarize my week", "Draft a reply to the team", "Plan three days in Kyoto"}

// message is one of the conversation's: the user's, or the assistant's,
// of which shown words show so far.
type message struct {
	id    int
	mine  bool
	text  string
	words []string
	shown *ui.Signal[int]
}

// app is the window's state.
type app struct {
	messages *ui.Signal[[]*message]
	input    *ui.Signal[string]
	busy     *ui.Signal[bool]
	list     *ui.ListElement[*message, int]
	next     int
	replies  int
	// The assistant's work, by the conversation's clock (now, in
	// seconds): when the last message was sent (asked), and when the
	// assistant began to write (writing, 0 before).
	now, asked, writing float64
	// glow is how much the window's edges glow, from 0 to 1, energy how
	// lively the orb is, and orbPhase how far its colors have moved.
	glow, energy, orbPhase float64
	// still stops what moves on its own, while the desktop asks for less
	// motion.
	still bool
	// stops are the edge glow's colors around the window, moving about.
	stops stops
	sh    shaders
	// loop moves the conversation on while something moves; ring and edge
	// are the composer's ring and the window's edges, which it paints
	// anew, as the drawings that move do themselves.
	loop       *ui.FrameLoop
	ring, edge ui.Element
	c          *ui.Context
}

func newApp() *app {
	return &app{sh: newShaders(), stops: newStops(rand.Float64),
		messages: ui.NewSignalFunc[[]*message](nil, nil), input: ui.NewSignal(""), busy: ui.NewSignal(false)}
}

var (
	rootStyle = s.Of(s.Width(s.Fill), s.Height(s.Fill), s.Background(s.Palette.Background))
	welcome   = s.Of(s.Grow(1), s.Align(s.Center), s.Justify(s.Center), s.Gap(10), s.Padding(40, 24, 0, 24))
	greeting  = s.Of(s.FontSize(28), s.FontWeight(600), s.TextColor(s.Palette.Text), s.Padding(4, 0, 0, 0))
	muted     = s.Of(s.FontSize(14), s.TextColor(s.Palette.TextMuted))
	chips     = s.Of(s.Direction(s.Horizontal), s.Gap(8), s.Justify(s.Center), s.Padding(18, 0, 0, 0))
	chip      = s.Of(s.Padding(9, 14), s.Radius(999), s.BorderWidth(1), s.BorderColor(s.Palette.Border),
		s.Cursor(s.CursorPointer), s.FontSize(13), s.TextColor(s.Palette.Text), s.Hover(s.Background(s.Palette.SurfaceHover)))
	listStyle = s.Of(s.Grow(1), s.Padding(52, 24, 16, 24), s.Gap(22))
	centered  = s.Align(s.Center)
	column    = s.Of(s.Width(s.Fill), s.MaxWidth(maxWidth))
	bubble    = s.Of(s.Padding(9, 14), s.Radius(18), s.Background(s.Palette.Surface), s.MaxWidth(460))
	mineRow   = s.Direction(s.Horizontal)
	theirs    = s.Of(s.Direction(s.Horizontal), s.Gap(12), s.Align(s.Start))
	avatar    = s.Of(s.Width(30), s.Height(30), s.NoShrink(true), s.Y(-3))
	replyText = s.Of(s.FontSize(replySize), s.LineHeight(replyLeading), s.TextColor(s.Palette.Text), s.Grow(1), s.MinWidth(0.01))
	thinking  = s.Of(s.Width(120), s.Height(replySize*replyLeading))
	bar       = s.Of(s.Direction(s.Horizontal), s.Justify(s.Center), s.Padding(0, 24-ringPadding, 22-ringPadding, 24-ringPadding))
	ringBox   = s.Of(s.Direction(s.Horizontal), s.Grow(1), s.MaxWidth(maxWidth+2*ringPadding), s.Padding(ringPadding))
	field     = s.Of(s.Direction(s.Horizontal), s.Grow(1), s.Align(s.Center), s.Gap(8), s.Padding(6, 6, 6, 16),
		s.Radius(fieldRadius), s.Background(s.Palette.Surface))
	inputStyle = s.Of(s.Grow(1), s.Background(s.Transparent), s.BorderColor(s.Transparent), s.Padding(8, 0),
		s.Focused(s.BorderColor(s.Transparent)))
	sendStyle = s.Of(s.Width(34), s.Height(34), s.Radius(17), s.Cursor(s.CursorPointer))
	overlay   = s.Of(s.Position(s.Absolute), s.Top(0.01), s.Left(0.01), s.Right(0.01), s.Bottom(0.01))
)

func (a *app) view() {
	a.c = ui.Current()
	ui.Shortcut(0, ui.KeyEscape, func() {
		if a.busy.Peek() {
			a.stop()
		}
	})
	a.loop = ui.OnFrame(a.tick)
	ui.Column().Style(rootStyle).Children(func() {
		ui.Show(func() bool { return len(a.messages.Get()) == 0 }, a.welcome, a.conversation)
		a.composer()
		// The title bar, under the window controls, drags the window.
		ui.Box().Style(s.Dynamic(func() s.Attr {
			return s.Of(s.Position(s.Absolute), s.Top(0.01), s.Left(0.01), s.Right(0.01), s.Height(s.Length(max(a.c.TitleBar().Get().Height, 32))))
		})).DragWindow()
		// The edges' glow, over everything; the pointer goes through it,
		// as it does through what takes no input.
		a.edge = ui.Box().Style(overlay).Draw(a.drawEdge)
	})
}

// tick moves the conversation on to the frame's time, and paints anew
// what moves; it runs while something does. The assistant works in real
// time, as a model streams whether the window shows or not: once the
// window shows again after frames paused while it was hidden, the clock
// catches up and the reply shows as far as it came.
func (a *app) tick(f ui.Frame) bool {
	a.still = a.c.Preferences().ReduceMotion
	a.step(f.Delta.Seconds())
	a.ring.Repaint()
	a.edge.Repaint()
	return a.moving()
}

// wake has the conversation move on, as the assistant starts to work.
func (a *app) wake() {
	if a.loop != nil && !a.loop.Running() {
		a.loop.Start()
	}
}

// welcome builds the empty conversation: the orb, a greeting, and
// suggestions to ask.
func (a *app) welcome() {
	ui.Column().Style(welcome).Children(func() {
		ui.Box().Style(s.Width(150), s.Height(150)).Draw(a.drawOrb).Label("Assistant")
		ui.Text("How can I help?").Style(greeting)
		ui.Text("Ask anything, or start with one of these.").Style(muted)
		ui.Row().Style(chips).Children(func() {
			for _, q := range suggestions {
				ui.Box().Style(chip).Role(ui.RoleButton).Label(q).OnClick(func() { a.send(q) }).Children(func() { ui.Text(q) })
			}
		})
	})
	// The orb drifts unless the desktop asks for less motion.
	a.wake()
}

// conversation builds the messages, following the end as replies grow.
func (a *app) conversation() {
	a.list = ui.List(a.messages, func(m *message) int { return m.id }, func(m *message, _ ui.ListRow) {
		// Each message in the middle, the list as wide as the window, so
		// that it scrolls wherever the pointer is.
		ui.Column().Style(centered).Children(func() {
			ui.Column().Style(column).Children(func() { a.message(m) })
		})
	}).Style(listStyle)
	a.follow()
}

// follow keeps the list at its end.
func (a *app) follow() {
	if a.list != nil && a.list.Valid() {
		a.list.ScrollTo(len(a.messages.Peek())-1, s.End)
	}
}

// last reports whether m is the conversation's last message.
func (a *app) last(m *message) bool {
	ms := a.messages.Get()
	return len(ms) > 0 && ms[len(ms)-1] == m
}

// message builds a message: the user's in a bubble on the right, the
// assistant's beside its orb, thinking until it writes.
func (a *app) message(m *message) {
	if m.mine {
		ui.Row().Style(mineRow).Children(func() {
			ui.Spacer()
			ui.Text(m.text).Selectable().Style(bubble)
		})
		return
	}
	ui.Row().Style(theirs).Children(func() {
		// The last reply's orb moves with the assistant's work; an
		// earlier one's rests.
		var orb ui.Element
		orb = ui.Box().Style(avatar).Draw(func(p *ui.Painter, r ui.Rect) {
			if a.lastPeek(m) {
				a.drawOrb(p, r)
			} else {
				a.drawStillOrb(p, r, m.id)
			}
		})
		ui.Watch(func() bool { return a.last(m) }, func(_, _ bool) { orb.Repaint() })
		ui.Show(func() bool { return m.shown.Get() == 0 && a.last(m) && a.busy.Get() }, func() {
			ui.Box().Style(thinking).Label("Thinking").Draw(a.drawThinking)
		}, func() {
			ui.Text(func() string { return strings.Join(m.words[:m.shown.Get()], "") }).Selectable().Style(replyText)
		})
	})
}

// lastPeek is last, untracked, for drawings.
func (a *app) lastPeek(m *message) bool {
	ms := a.messages.Peek()
	return len(ms) > 0 && ms[len(ms)-1] == m
}

// composer builds the field to write in, in its glowing ring, and the
// button that sends, or stops the assistant.
func (a *app) composer() {
	ready := func() bool { return strings.TrimSpace(a.input.Get()) != "" }
	submit := func() {
		if a.busy.Peek() {
			a.stop()
		} else if strings.TrimSpace(a.input.Peek()) != "" {
			a.send(a.input.Peek())
		}
	}
	ui.Row().Style(bar).Children(func() {
		a.ring = ui.Row().Style(ringBox).Draw(a.drawRing).Children(func() {
			ui.Row().Style(field).Children(func() {
				in := ui.TextInput(a.input).Placeholder("Ask anything").OnSubmit(func() {
					if !a.busy.Peek() {
						submit()
					}
				})
				in.Label("Message").Style(inputStyle).Focus()
				var send ui.Element
				send = ui.Box().Style(s.Dynamic(func() s.Attr {
					if a.busy.Get() || ready() {
						return s.Of(sendStyle, s.Background(s.Palette.Text))
					}
					return s.Of(sendStyle, s.Background(s.Palette.Border))
				})).Role(ui.RoleButton).Label(func() string {
					if a.busy.Get() {
						return "Stop"
					}
					return "Send"
				}).OnClick(submit).Draw(func(p *ui.Painter, r ui.Rect) {
					drawSendIcon(p, r, a.busy.Peek(), p.Theme().Background)
				})
				ui.Watch(a.busy.Get, func(_, _ bool) { send.Repaint() })
			})
		})
	})
}

// drawSendIcon draws the button's icon: an arrow up, or a square while
// the assistant works.
func drawSendIcon(p *ui.Painter, r ui.Rect, busy bool, c s.Color) {
	cx, cy := r.X+r.W/2, r.Y+r.H/2
	if busy {
		p.Fill(ui.Rect{X: cx - 5, Y: cy - 5, W: 10, H: 10}, c, 2)
		return
	}
	var arrow ui.Path
	arrow.MoveTo(cx, cy+7).LineTo(cx, cy-7).MoveTo(cx-6, cy-1).LineTo(cx, cy-7).LineTo(cx+6, cy-1)
	p.StrokePath(&arrow, 2.2, c)
}

// drawEdge draws the window's edges glowing while the assistant works:
// its outline stroked with a conic gradient of the glow's colors, their
// stops moving about, a crisp line and lines blurred over it (edge.kage).
// Without a GPU, the window's every pixel shaded every frame costs too
// much: none.
func (a *app) drawEdge(p *ui.Painter, r ui.Rect) {
	if a.glow <= 0.001 || !p.Accelerated() {
		return
	}
	corner := float32(10)
	if runtime.GOOS == "darwin" {
		corner = 16
	}
	edge.Draw(p, r, shader.Options{Values: a.sh.edge.Float(edgeCorner, corner).Float(edgeOpacity, float32(ease(a.glow))),
		Uniforms: map[string]any{"Stops": flat(a.stops.gradient(a.now))}})
}

// flat returns the gradient's stops as the shader's array of vec4s takes
// them: the numbers in order.
func flat(g [len(glowColors) + 2][4]float32) []float32 {
	out := make([]float32, 0, 4*len(g))
	for _, x := range g {
		out = append(out, x[:]...)
	}
	return out
}

// drawRing draws the composer's ring, faint at rest and bright while the
// assistant works.
func (a *app) drawRing(p *ui.Painter, r ui.Rect) {
	if !p.Accelerated() {
		return
	}
	ring.Draw(p, r, shader.Options{Values: a.sh.ring.
		Float(ringTime, float32(a.now)).Float(ringStrength, float32(0.25+0.75*ease(a.glow))).
		Float(ringPad, ringPadding).Float(ringRadius, fieldRadius)})
}

// drawThinking draws "Thinking…" with a shine sweeping across it.
func (a *app) drawThinking(p *ui.Painter, r ui.Rect) {
	const text = "Thinking…"
	t := p.Theme()
	l := p.ShapeText(text, s.FontSize(replySize), 0)
	y := r.Y + (r.H-l.Height)/2
	if a.moving() {
		p.AnimationFrame()
	}
	if !p.Accelerated() {
		p.Text(l, r.X, y, t.TextMuted)
		return
	}
	shimmer.Text(p, r.X, y, text, replySize, shader.Options{Values: a.sh.shimmer.
		Float(shimmerTime, float32(a.now)).Color(shimmerBase, t.TextMuted).Color(shimmerShine, t.Text)})
}

// drawStillOrb draws an earlier reply's orb, at rest, its colors where
// the reply's id leaves them.
func (a *app) drawStillOrb(p *ui.Painter, r ui.Rect, id int) {
	if !p.Accelerated() {
		a.drawOrb(p, r)
		return
	}
	orb.Draw(p, r, shader.Options{Values: a.sh.still.Float(orbPhase, float32(id)*1.7).Float(orbEnergy, 0)})
}

// send asks the assistant text, which it answers after thinking.
func (a *app) send(text string) {
	text = strings.TrimSpace(text)
	a.next++
	mine := &message{id: a.next, mine: true, text: text, shown: ui.NewSignal(0)}
	a.next++
	reply := replies[a.replies%len(replies)]
	a.replies++
	answer := &message{id: a.next, text: reply, words: splitWords(reply), shown: ui.NewSignal(0)}
	a.messages.Update(func(ms []*message) []*message { return append(ms, mine, answer) })
	a.input.Set("")
	a.busy.Set(true)
	a.asked, a.writing = a.now, 0
	a.follow()
	a.wake()
}

// stop has the assistant stop where it is.
func (a *app) stop() {
	a.busy.Set(false)
	if ms := a.messages.Peek(); len(ms) > 0 {
		if m := ms[len(ms)-1]; !m.mine && m.shown.Peek() == 0 {
			m.words = []string{"Stopped."}
			m.shown.Set(1)
		}
	}
}

// step moves the conversation on by dt seconds: the assistant thinks,
// then writes word by word; the glow and the orb follow its work.
func (a *app) step(dt float64) {
	dt = max(dt, 0)
	a.now += dt
	busy := a.busy.Peek()
	if busy {
		ms := a.messages.Peek()
		m := ms[len(ms)-1]
		if a.writing == 0 && a.now-a.asked >= thinkTime {
			// It began to write as it stopped thinking, however late the
			// clock tells.
			a.writing = a.asked + thinkTime
		}
		if a.writing > 0 {
			n := min(len(m.words), int((a.now-a.writing)*wordsPerSecond)+1)
			if n != m.shown.Peek() {
				m.shown.Set(n)
				a.follow()
			}
			if n == len(m.words) {
				busy = false
				a.busy.Set(false)
			}
		}
	}
	if busy {
		a.glow = min(1, a.glow+dt/fadeIn)
	} else {
		a.glow = max(0, a.glow-dt/fadeOut)
	}
	goal := 0.0
	if busy {
		goal = 1
	}
	a.energy += (goal - a.energy) * (1 - math.Exp(-dt/liven))
	if a.glow > 0 && !a.still {
		a.stops.step(a.now)
	}
	if !a.still {
		a.orbPhase += dt * (0.5 + 1.8*a.energy)
	}
}

// moving reports whether something moves on its own: the assistant's
// work, the glow fading, the orb calming down, or the welcome's orb, which
// drifts unless the desktop asks for less motion.
func (a *app) moving() bool {
	return a.busy.Peek() || a.glow > 0 || a.energy > 0.01 || (len(a.messages.Peek()) == 0 && !a.still)
}

// ease is CSS's ease-in-out, for the glow's fades.
func ease(x float64) float64 { return x * x * (3 - 2*x) }

// splitWords splits text into words with the spaces after them, which
// joined give it back.
func splitWords(text string) []string {
	var words []string
	start := 0
	for i := 1; i < len(text); i++ {
		if text[i-1] == ' ' || text[i-1] == '\n' {
			if text[i] != ' ' && text[i] != '\n' {
				words = append(words, text[start:i])
				start = i
			}
		}
	}
	return append(words, text[start:])
}

var replies = []string{
	"Here's your week at a glance.\n\nYou shipped the new onboarding flow on Tuesday, and sign-ups are up 18% since. Thursday's design review settled the navigation question: tabs stay, the sidebar goes. Two things still need you: the Q3 budget draft is due Monday, and Priya is waiting on your feedback for the pricing page.",
	"Here's a draft:\n\nHi all, thanks for pushing through this sprint. The release is on track for Friday; the remaining risk is the migration, which Sam is testing tonight. If anything slips, we'll cut the export feature and ship it the week after. Let's keep tomorrow's stand-up to ten minutes.",
	"Day 1: Higashiyama. Start at Kiyomizu-dera early, walk down Sannenzaka to Gion, and end with dinner in Pontocho.\n\nDay 2: Arashiyama. The bamboo grove at sunrise, Tenryu-ji's garden, then the river by boat.\n\nDay 3: Fushimi Inari before the crowds, sake tasting in Fushimi, and a last evening at Nishiki Market.",
}
