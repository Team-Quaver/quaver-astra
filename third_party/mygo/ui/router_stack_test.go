package ui

import (
	"slices"
	"testing"
	"time"

	"github.com/egoist/mygo/internal/platform"
	"github.com/egoist/mygo/style"
)

// stackHost is a system's stack of screens, as phones have, recording what
// the content tells it.
type stackHost struct {
	can, moves bool
	stacks     [][]platform.StackScreen
	shown      int
}

func (s *stackHost) CanStack() bool                          { return s.can }
func (s *stackHost) StackMoves() bool                        { return s.moves }
func (s *stackHost) SetStack(screens []platform.StackScreen) { s.stacks = append(s.stacks, screens) }
func (s *stackHost) StackShown()                             { s.shown++ }

// titles returns the titles of the stack last set, and how many times one
// was.
func (s *stackHost) titles() ([]string, int) {
	if len(s.stacks) == 0 {
		return nil, 0
	}
	var out []string
	for _, sc := range s.stacks[len(s.stacks)-1] {
		out = append(out, sc.Title)
	}
	return out, len(s.stacks)
}

// last returns the stack last set.
func (s *stackHost) last() []platform.StackScreen {
	if len(s.stacks) == 0 {
		return nil
	}
	return s.stacks[len(s.stacks)-1]
}

// phoneTester is a Tester of a phone's window, which follows fingers from
// the start and shows a Router's pages in s, if not nil.
func phoneTester(s *stackHost, view func(), w, h float32) *Tester {
	return newTesterWith(func(th *testHost) {
		th.fingers = true
		if s != nil {
			th.stack = s
		}
	}, view, w, h)
}

var fillStyle = style.Of(style.Width(style.Fill), style.Height(style.Fill))

// stackTester shows r's pages, with in set to InSystemStack as the view is
// made.
func stackTester(s *stackHost, r *Router, in *bool) *Tester {
	return phoneTester(s, func() {
		if in != nil {
			*in = r.InSystemStack()
		}
		r.View(func(rt *Route) {
			switch {
			case rt.Match("/"):
				rt.Title("Home")
			case rt.Match("/notes"):
				rt.Title("Notes")
			case rt.Match("/notes/{id}"):
				rt.Title("Note " + rt.Param("id"))
			}
			Text(rt.Path())
			Box().Style(fillStyle)
		})
	}, 400, 600)
}

// The history up to the page shown is the system's stack: a push pushes a
// screen and shows the page at once, the system moving it.
func TestRouterSystemStack(t *testing.T) {
	withOverscroll(t, overscrollBounce)
	s := &stackHost{can: true, moves: true}
	r := NewRouter("/")
	r.SystemStack = true
	var in bool
	tt := stackTester(s, r, &in)
	if got, n := s.titles(); !slices.Equal(got, []string{"Home"}) || n != 1 || !in || !r.InSystemStack() {
		t.Fatalf("first frame: stack %q (%d sets), in the stack %v", got, n, in)
	}
	if s.shown != 1 {
		t.Errorf("shown %d times after the first stack", s.shown)
	}
	r.Push("/notes")
	tt.Frame()
	r.Push("/notes/7")
	tt.Frame()
	if got, n := s.titles(); !slices.Equal(got, []string{"Home", "Notes", "Note 7"}) || n != 3 {
		t.Fatalf("pushed: stack %q (%d sets)", got, n)
	}
	if s.shown != 3 {
		t.Errorf("shown %d times after three stacks", s.shown)
	}
	if r.views[0].moving[0] != nil || !tt.HasText("/notes/7") || tt.HasExactText("/notes") {
		t.Errorf("the router slides its pages while the system moves them: %q", tt.Texts())
	}
	// The system's swipe from the edge is its own.
	tt.FingerDown(Point{5, 300})
	tt.FingerMove(Point{20, 300})
	tt.FingerMove(Point{250, 300})
	tt.FingerUp(Point{250, 300})
	if r.views[0].peek != nil || r.Path() != "/notes/7" {
		t.Errorf("the router took the edge swipe the system's stack has: at %s", r.Path())
	}
	// Frames that change nothing tell the surface nothing.
	tt.Frame()
	tt.Advance(time.Second)
	if _, n := s.titles(); n != 3 {
		t.Errorf("a frame changing nothing set the stack: %d sets", n)
	}
	// The user pops a screen: the router goes back, the surface hears of
	// the stack as the system has it, and once the page shows.
	shown := s.shown
	tt.send(platform.SurfaceEvent{Kind: platform.SurfaceStackPopped, To: 2})
	if r.Path() != "/notes" || !tt.HasText("/notes") {
		t.Fatalf("popped to two screens: at %s, showing %q", r.Path(), tt.Texts())
	}
	if got, n := s.titles(); !slices.Equal(got, []string{"Home", "Notes"}) || n != 4 {
		t.Errorf("popped: stack %q (%d sets)", got, n)
	}
	if s.shown != shown+1 {
		t.Errorf("shown %d times, want %d", s.shown, shown+1)
	}
	// Going back from the view pops it.
	r.Back()
	tt.Frame()
	if got, _ := s.titles(); !slices.Equal(got, []string{"Home"}) {
		t.Errorf("back: stack %q", got)
	}
	// Replacing the page replaces its screen, of another key.
	r.Push("/notes")
	tt.Frame()
	key := s.last()[1].Key
	r.Replace("/notes/9")
	tt.Frame()
	last := s.last()
	if len(last) != 2 || last[1].Title != "Note 9" || last[1].Key == key || last[0].Key != s.stacks[0][0].Key {
		t.Errorf("replaced: stack %+v, the replaced key %d", last, key)
	}
}

// A title changing changes the screen's title.
func TestRouterSystemStackTitle(t *testing.T) {
	s := &stackHost{can: true, moves: true}
	r := NewRouter("/")
	r.SystemStack = true
	title := NewSignal("Inbox")
	tt := phoneTester(s, func() {
		r.View(func(rt *Route) { rt.Title(title) })
	}, 400, 600)
	title.Set("Inbox (3)")
	tt.Frame()
	if got, n := s.titles(); !slices.Equal(got, []string{"Inbox (3)"}) || n != 2 || s.shown != 2 {
		t.Errorf("stack %q (%d sets), shown %d times", got, n, s.shown)
	}
}

// The router going away takes the stack away.
func TestRouterSystemStackGoes(t *testing.T) {
	s := &stackHost{can: true, moves: true}
	r := NewRouter("/")
	r.SystemStack = true
	on := NewSignal(true)
	tt := phoneTester(s, func() {
		Show(on, func() {
			r.View(func(rt *Route) { rt.Title("Home") })
		})
	}, 400, 600)
	on.Set(false)
	tt.Frame()
	if got, n := s.titles(); got != nil || n != 2 || r.InSystemStack() || tt.e.stack != nil {
		t.Errorf("gone: stack %q (%d sets), in the stack %v", got, n, r.InSystemStack())
	}
	tt.send(platform.SurfaceEvent{Kind: platform.SurfaceStackPopped, To: 1})
}

// A page that asks to hide the bar of tabs tells the surface so: the flag
// goes with the screen of the page, past the window's own, which the bar
// belongs to.
func TestRouterSystemStackHideTabs(t *testing.T) {
	s := &stackHost{can: true, moves: true}
	r := NewRouter("/")
	r.SystemStack = true
	hide := NewSignal(true)
	tt := phoneTester(s, func() {
		r.View(func(rt *Route) {
			switch {
			case rt.Match("/"):
				rt.Title("Home")
				rt.HideTabs(true)
			case rt.Match("/notes"):
				rt.Title("Notes")
				rt.HideTabs(hide)
			}
		})
	}, 400, 600)
	r.Push("/notes")
	tt.Frame()
	last := s.last()
	if len(last) != 2 {
		t.Fatalf("the stack holds %d screens, want 2", len(last))
	}
	if last[0].HideTabs {
		t.Errorf("the window's own page hides the bar of tabs")
	}
	if !last[1].HideTabs {
		t.Errorf("the page that asked does not hide the bar of tabs")
	}
	// As UIKit's hidesBottomBarWhenPushed, the page asks as it goes onto
	// the stack: no longer asking changes nothing while it stays there.
	hide.Set(false)
	tt.Frame()
	if last = s.last(); len(last) != 2 || !last[1].HideTabs {
		t.Errorf("the page no longer asks while shown: stack %+v", last)
	}
	// Going back takes the flag away with the page.
	r.Back()
	tt.Frame()
	if last = s.last(); len(last) != 1 || last[0].HideTabs {
		t.Errorf("back: stack %+v", last)
	}
	// Pushed again, the page asks again.
	r.Push("/notes")
	tt.Frame()
	if last = s.last(); len(last) != 2 || last[1].HideTabs {
		t.Errorf("pushed again, not asking: stack %+v", last)
	}
}

// Where the system shows the bar but leaves the pages to the content, as on
// Android, the router slides them and takes the system's back gesture.
func TestRouterSystemStackStill(t *testing.T) {
	s := &stackHost{can: true}
	r := NewRouter("/")
	r.SystemStack = true
	tt := stackTester(s, r, nil)
	r.Push("/notes")
	tt.Frame()
	if r.views[0].moving[0] == nil {
		t.Errorf("the page doesn't slide in")
	}
	tt.Advance(time.Second)
	if got, _ := s.titles(); !slices.Equal(got, []string{"Home", "Notes"}) {
		t.Errorf("stack %q", got)
	}
	tt.send(platform.SurfaceEvent{Kind: platform.SurfaceBackGesture, Text: "started"})
	if r.views[0].peek == nil {
		t.Errorf("the router doesn't take the system's back gesture")
	}
	// The toolbar's back arrow pops the screen: the page slides back.
	tt.send(platform.SurfaceEvent{Kind: platform.SurfaceStackPopped, To: 1})
	if r.Path() != "/" || r.views[0].moving[0] == nil {
		t.Errorf("popped: at %s, sliding %v", r.Path(), r.views[0].moving[0] != nil)
	}
}

// A window that can't show a stack, or a router without SystemStack, tells
// the surface nothing.
func TestRouterSystemStackNone(t *testing.T) {
	for _, c := range []struct {
		name   string
		can    bool
		system bool
	}{{"can't", false, true}, {"not asked", true, false}} {
		s := &stackHost{can: c.can, moves: true}
		r := NewRouter("/")
		r.SystemStack = c.system
		var in bool
		tt := stackTester(s, r, &in)
		r.Push("/notes")
		tt.Frame()
		if len(s.stacks) != 0 || s.shown != 0 || in {
			t.Errorf("%s: %d stacks, shown %d times, in the stack %v", c.name, len(s.stacks), s.shown, in)
		}
		if r.views[0].moving[0] == nil {
			t.Errorf("%s: the page doesn't slide in", c.name)
		}
	}
	// Nor on a desktop, which has no fingers.
	r := NewRouter("/")
	r.SystemStack = true
	var in bool
	tt := newTesterWith(func(h *testHost) { h.stack = &stackHost{can: true} }, func() {
		in = r.InSystemStack()
		r.View(func(*Route) {})
	}, 400, 600)
	if in || r.InSystemStack() || tt.e.stack != nil {
		t.Errorf("a desktop shows the stack")
	}
}

// Only the window's first router with SystemStack shows its pages as the
// stack.
func TestRouterSystemStackFirst(t *testing.T) {
	s := &stackHost{can: true, moves: true}
	a, b := NewRouter("/"), NewRouter("/")
	a.SystemStack, b.SystemStack = true, true
	var inA, inB bool
	phoneTester(s, func() {
		inA = a.InSystemStack()
		a.View(func(rt *Route) { rt.Title("A") })
		inB = b.InSystemStack()
		b.View(func(rt *Route) { rt.Title("B") })
	}, 400, 600)
	if !inA || inB || !a.InSystemStack() || b.InSystemStack() {
		t.Errorf("in the stack: a %v %v, b %v %v", inA, a.InSystemStack(), inB, b.InSystemStack())
	}
	if got, _ := s.titles(); !slices.Equal(got, []string{"A"}) {
		t.Errorf("stack %q", got)
	}
}
