package main

import (
	"image/png"
	"os"
	"strings"
	"testing"
	"time"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"github.com/egoist/mygo/ui/shader"
)

// A suggestion asks the assistant, which thinks, the window glowing, then
// writes its reply word by word, and the glow fades once it is done.
func TestReply(t *testing.T) {
	a := newApp()
	tt := ui.NewTester(a.view, 860, 700)
	if err := tt.Click("Summarize my week"); err != nil {
		t.Fatal(err)
	}
	if len(a.messages.Peek()) != 2 || !a.busy.Peek() {
		t.Fatalf("%d messages, busy %v after a suggestion, want 2, busy", len(a.messages.Peek()), a.busy.Peek())
	}
	tt.Frame()
	if !tt.HasText("Summarize my week") {
		t.Error("the question does not show")
	}
	reply := a.messages.Peek()[1]
	a.step(thinkTime / 2)
	if reply.shown.Peek() != 0 || a.glow <= 0 {
		t.Fatalf("%d words shown, glow %.2f while thinking, want none, glowing", reply.shown.Peek(), a.glow)
	}
	a.step(thinkTime / 2)
	a.step(0.1)
	if reply.shown.Peek() == 0 || reply.shown.Peek() == len(reply.words) {
		t.Fatalf("%d of %d words shown a moment into writing, want some", reply.shown.Peek(), len(reply.words))
	}
	for range 200 {
		a.step(0.05)
	}
	if a.busy.Peek() || reply.shown.Peek() != len(reply.words) || a.glow != 0 {
		t.Fatalf("busy %v, %d of %d words, glow %.2f long after, want done, all, no glow", a.busy.Peek(), reply.shown.Peek(), len(reply.words), a.glow)
	}
	if got := strings.Join(reply.words, ""); got != reply.text {
		t.Errorf("the words join into %q, want the reply", got)
	}
	tt.Frame()
	if !tt.HasText(reply.text) {
		t.Error("the reply does not show")
	}
}

// Return sends what was typed; Escape stops the assistant while it
// thinks.
func TestTypeAndStop(t *testing.T) {
	a := newApp()
	tt := ui.NewTester(a.view, 860, 700)
	tt.Type("Hello there")
	tt.Key(0, ui.KeyEnter)
	if len(a.messages.Peek()) != 2 || a.messages.Peek()[0].text != "Hello there" || a.input.Peek() != "" {
		t.Fatalf("messages %d, input %q after Return, want the question sent", len(a.messages.Peek()), a.input.Peek())
	}
	tt.Key(0, ui.KeyEscape)
	if a.busy.Peek() || a.messages.Peek()[1].shown.Peek() != 1 || a.messages.Peek()[1].words[0] != "Stopped." {
		t.Fatalf("busy %v, reply %v after Escape, want stopped", a.busy.Peek(), a.messages.Peek()[1].words)
	}
}

// Screen readers find the suggestions and the send button as buttons,
// named by what they do, the send button's name following the assistant.
func TestButtonsReadAsButtons(t *testing.T) {
	a := newApp()
	tt := ui.NewTester(a.view, 860, 700)
	for _, q := range suggestions {
		if _, ok := tt.AccessByRole(ui.RoleButton, q); !ok {
			t.Errorf("no button %q", q)
		}
	}
	if _, ok := tt.AccessByRole(ui.RoleButton, "Send"); !ok {
		t.Error("no button Send")
	}
	tt.Type("Hello there")
	tt.Key(0, ui.KeyEnter)
	tt.Frame()
	if _, ok := tt.AccessByRole(ui.RoleButton, "Stop"); !ok {
		t.Error("no button Stop while the assistant thinks")
	}
}

// splitWords keeps the spaces and line breaks, which joined give the text
// back.
func TestSplitWords(t *testing.T) {
	for _, s := range []string{"one", "one two", "a  b\n\nc ", "Day 1: x.\n\nDay 2"} {
		w := splitWords(s)
		if strings.Join(w, "") != s {
			t.Errorf("splitWords(%q) = %q", s, w)
		}
	}
	if n := len(splitWords("a b  c\n\nd")); n != 4 {
		t.Errorf("%d words in \"a b  c\\n\\nd\", want 4", n)
	}
}

// The conversation scrolls: once it is longer than the window, it shows
// its end, the whole of the last reply above the composer, not under it.
func TestScrollsToEnd(t *testing.T) {
	a := newApp()
	tt := ui.NewTester(a.view, 860, 500)
	for i := range 3 {
		if i == 0 {
			if err := tt.Click("Summarize my week"); err != nil {
				t.Fatal(err)
			}
		} else {
			if err := tt.Click("Message"); err != nil {
				t.Fatal(err)
			}
			tt.Type("And then?")
			tt.Key(0, ui.KeyEnter)
		}
		// The reply comes in word by word, as it shows.
		for a.busy.Peek() {
			a.step(0.1)
			tt.Frame()
		}
	}
	if len(a.messages.Peek()) != 6 {
		t.Fatalf("%d messages, want 6", len(a.messages.Peek()))
	}
	last := a.messages.Peek()[len(a.messages.Peek())-1]
	tt.Advance(2 * time.Second)
	r, ok := tt.Find(last.text)
	field, _ := tt.Find("Message")
	// The list ends ringPadding and the field's own 6 above the field,
	// and its rows 16 above that once they settled: a reply still
	// gliding is cut off at the list's end, not that far above it.
	// The rows shown end past the last.
	_, end := a.list.Visible()
	atEnd := end == len(a.messages.Peek())
	if !ok || !atEnd || r.H <= 0 || r.Y+r.H > field.Y-ringPadding-6-12 {
		t.Fatalf("the end of the conversation is not in view: the last reply at %+v, the field at %+v, at the end %v", r, field, atEnd)
	}
	if r.H < 3*replySize {
		t.Errorf("the last reply shows %.0f DIPs of its lines, want all of them", r.H)
	}
}

// The edge glow's stops lie in order around the window, and move to new
// places every shuffleEvery seconds, easing there over shuffleTime.
func TestStops(t *testing.T) {
	n := 0
	s := newStops(func() float64 { n++; return float64(n%7) / 7 })
	sorted := func(st []stop) bool {
		for i := 1; i < len(st); i++ {
			if st[i].at < st[i-1].at {
				return false
			}
		}
		return true
	}
	if !sorted(s.show(0)) {
		t.Fatal("the stops are not in order")
	}
	s.step(0)
	from, to := s.from, s.to
	mid := s.show(shuffleTime / 2)
	for i := range mid {
		if want := (from[i].at + to[i].at) / 2; mid[i].at < want-1e-9 || mid[i].at > want+1e-9 {
			t.Errorf("stop %d halfway at %.3f, want %.3f", i, mid[i].at, want)
		}
	}
	if got := s.show(shuffleTime); !sorted(got) || got[0] != to[0] {
		t.Error("the stops did not arrive in order")
	}
	s.step(shuffleEvery / 2)
	if s.since != 0 {
		t.Error("the stops moved again before their time")
	}
	s.step(shuffleEvery)
	if s.since != shuffleEvery {
		t.Error("the stops did not move again on time")
	}
	g := s.gradient(1)
	if g[0][3] != 0 || g[len(g)-1][3] != 1 || [3]float32(g[0][:3]) != [3]float32(g[len(g)-1][:3]) {
		t.Errorf("gradient %v, want the colors between two stops of one color at 0 and 1", g)
	}
	for i := 1; i < len(g); i++ {
		if g[i][3] < g[i-1][3] {
			t.Errorf("gradient %v, out of order", g)
		}
	}
	// Its colors round-trip through Oklab.
	l, a, b := oklab(glowColors[3])
	if c := srgb(l, a, b); c != glowColors[3] {
		t.Errorf("%v through Oklab is %v", glowColors[3], c)
	}
}

// The assistant works in real time: a reply asked for before the window
// went out of sight, its frames paused, has come as far as the time
// tells once it shows again, done if long enough.
func TestCatchesUp(t *testing.T) {
	a := newApp()
	a.send("Summarize my week")
	a.step(thinkTime + 0.5)
	if m := a.messages.Peek()[1]; m.shown.Peek() == 0 || !a.busy.Peek() {
		t.Fatalf("%d words, busy %v half a second into writing, want some, writing", m.shown.Peek(), a.busy.Peek())
	}
	a = newApp()
	a.send("Summarize my week")
	a.step(60)
	if m := a.messages.Peek()[1]; a.busy.Peek() || m.shown.Peek() != len(m.words) {
		t.Fatalf("busy %v, %d of %d words a minute later, want the whole reply", a.busy.Peek(), m.shown.Peek(), len(m.words))
	}
}

// A reply that comes all at once, as when the window shows again after it
// was hidden, shows its end at once rather than gliding up from below.
func TestJumpsOnCatchUp(t *testing.T) {
	a := newApp()
	tt := ui.NewTester(a.view, 860, 500)
	if err := tt.Click("Summarize my week"); err != nil {
		t.Fatal(err)
	}
	a.step(60)
	tt.Frame()
	last := a.messages.Peek()[len(a.messages.Peek())-1]
	r, ok := tt.Find(last.text)
	field, _ := tt.Find("Message")
	if !ok || r.Y+r.H > field.Y-ringPadding-6-12 {
		t.Errorf("the reply that came at once ends at %.0f, want it in view above %.0f at once", r.Y+r.H, field.Y-ringPadding-6-12)
	}
}

// The edges' glow lies along the window's edges, in the glow's colors,
// strongest at the edge and gone well inside it.
func TestEdgeGlow(t *testing.T) {
	a := newApp()
	n := 0
	a.stops = newStops(func() float64 { n++; return float64(n%7) / 7 })
	img := ui.Render(func() {
		ui.Current().Root().Style(s.Background(s.RGB(255, 255, 255)))
		ui.Box().Style(s.Width(s.Fill), s.Height(s.Fill)).Draw(func(p *ui.Painter, r ui.Rect) {
			edge.Draw(p, r, shader.Options{Values: a.sh.edge.Float(edgeCorner, 16).Float(edgeOpacity, 1),
				Uniforms: map[string]any{"Stops": flat(a.stops.gradient(0))}})
		})
	}, 300, 200, 1)
	if dir := os.Getenv("CHAT_GLOW_PNG"); dir != "" {
		f, _ := os.Create(dir)
		png.Encode(f, img)
		f.Close()
	}
	white := func(x, y int) bool {
		c := img.RGBAAt(x, y)
		return c.R >= 250 && c.G >= 250 && c.B >= 250
	}
	if white(1, 100) || white(150, 1) || white(298, 100) || white(150, 198) {
		t.Error("an edge does not glow")
	}
	if !white(150, 100) || !white(60, 100) {
		t.Error("the glow reaches well inside")
	}
}

// The window draws frames while the assistant works and the glow fades,
// on its frame loop, and asks for none once all is still; nothing reads a
// signal untracked.
func TestRestsWhenDone(t *testing.T) {
	a := newApp()
	tt := ui.NewTester(a.view, 860, 700)
	tt.SetPreferences(ui.Preferences{ReduceMotion: true})
	tt.Frame()
	if err := tt.Click("Summarize my week"); err != nil {
		t.Fatal(err)
	}
	if !tt.Animating() {
		t.Fatal("no frames while the assistant thinks")
	}
	for range 400 {
		tt.Advance(50 * time.Millisecond)
		if !tt.Animating() {
			break
		}
	}
	if a.busy.Peek() || tt.Animating() || tt.FrameRequested() {
		t.Fatalf("busy %v, animating %v once done", a.busy.Peek(), tt.Animating())
	}
	if u := tt.Untracked(); len(u) > 0 {
		t.Errorf("untracked reads: %v", u)
	}
}
