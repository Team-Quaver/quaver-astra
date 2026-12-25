package ui

import (
	"context"
	"slices"
	"strconv"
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

func TestRouterSystemStackWithoutKeepAlive(t *testing.T) {
	s := &stackHost{can: true, moves: true}
	r := NewRouter("/")
	r.SystemStack = true
	r.MaxKeepAlive = -1
	tt := stackTester(s, r, nil)
	defer tt.Close()
	home := s.last()[0]
	r.Push("/notes")
	tt.Frame()
	if got := s.last(); len(got) != 2 || got[0] != home {
		t.Fatalf("after leaving home: %+v", got)
	}
	tt.send(platform.SurfaceEvent{Kind: platform.SurfaceStackPopped, To: 1})
	if got := s.last(); len(got) != 1 || got[0] != home || !tt.HasExactText("/") {
		t.Errorf("popped to %+v, showing %q", got, tt.Texts())
	}
}

func TestRouterSystemStackLayoutTitle(t *testing.T) {
	s := &stackHost{can: true, moves: true}
	r := NewRouter("/settings/edit")
	r.SystemStack = true
	title := NewSignal("Edit")
	tt := phoneTester(s, func() {
		r.View(func(rt *Route) {
			if rt.Match("/settings/{section...}") {
				rt.Title("Settings")
				rt.View(func(in *Route) {
					in.KeepAlive(false)
					in.Title(title)
				})
			} else {
				rt.Title("About")
			}
		})
	}, 400, 600)
	defer tt.Close()
	edit := s.last()[0]
	r.Push("/about")
	tt.Frame()
	if got := s.last(); len(got) != 2 || edit.Title != "Edit" || got[0] != edit {
		t.Fatalf("after leaving the editor: %+v", got)
	}
	r.Back()
	title.Set("New title")
	tt.Frame()
	if got := s.last(); len(got) != 1 || got[0].Title != "New title" {
		t.Errorf("after returning to the editor: %+v", got)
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

func TestRouterSystemStackPreventPopWithTitle(t *testing.T) {
	s := &stackHost{can: true, moves: true}
	r := NewRouter("/")
	r.SystemStack = true
	title := NewSignal("Editor")
	tt := phoneTester(s, func() {
		r.View(func(rt *Route) {
			if rt.Match("/edit") {
				rt.Title(title)
				Dynamic(func() {
					Text(r.Title())
					rt.PreventPop(true)
				})
			}
		})
	}, 400, 600)
	r.Push("/edit")
	tt.Frame()
	title.Set("Draft")
	tt.Frame()
	if !tt.HasText("Draft") || !s.last()[1].PreventPop {
		t.Errorf("after renaming the editor: %q, stack %+v", tt.Texts(), s.last())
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

// A view made again, as for a new theme, keeps the stack: the new one is
// there before the old one goes. Its screens stay as they are, the back
// button and the taps on it work, and the stack goes with the last view.
func TestRouterSystemStackViewMadeAgain(t *testing.T) {
	s := &stackHost{can: true, moves: true}
	r := NewRouter("/")
	r.SystemStack = true
	on, theme := NewSignal(true), NewSignal(0)
	var stacked bool
	var attempted int
	tt := phoneTester(s, func() {
		Show(on, func() {
			DynamicOn(theme.Get, func(n int) {
				stacked = r.InSystemStack()
				r.View(func(rt *Route) {
					rt.Title("Home")
					if rt.Match("/edit") {
						rt.Title("Edit")
						rt.HideTabs(true)
						rt.PreventPop(true)
						rt.OnPopAttempt(func() { attempted = n })
					}
				})
			})
		})
	}, 400, 600)
	r.Push("/edit")
	tt.Frame()
	want := s.last()
	for n := 1; n < 4; n++ {
		theme.Set(n)
		tt.Frame()
		if got := s.last(); !stacked || !slices.Equal(got, want) {
			t.Fatalf("made again %d times: the stack is %+v, want %+v; InSystemStack said %v", n, got, want, stacked)
		}
		tt.send(platform.SurfaceEvent{Kind: platform.SurfaceStackPopAttempt, ID: want[1].Key})
		if attempted != n {
			t.Errorf("made again %d times: view %d took the attempt to go back", n, attempted)
		}
	}
	r.Push("/more")
	tt.Frame()
	tt.send(platform.SurfaceEvent{Kind: platform.SurfaceStackPopped, To: 2})
	tt.Frame()
	if got, _ := s.titles(); r.Path() != "/edit" || !slices.Equal(got, []string{"Home", "Edit"}) {
		t.Errorf("popped to the editor: at %s, stack %q", r.Path(), got)
	}
	on.Set(false)
	tt.Frame()
	if s.last() != nil || tt.e.stack != nil {
		t.Errorf("the view gone, the stack is %+v", s.last())
	}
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

func TestRouterSystemStackPreventPop(t *testing.T) {
	s := &stackHost{can: true, moves: true}
	r := NewRouter("/")
	r.SystemStack = true
	dirty := NewSignal(false)
	tt := phoneTester(s, func() {
		r.View(func(rt *Route) {
			if rt.Match("/edit") {
				rt.PreventPop(dirty)
			} else {
				rt.PreventPop(true)
			}
		})
	}, 400, 600)
	r.Push("/edit")
	tt.Frame()
	if s.last()[0].PreventPop || s.last()[1].PreventPop {
		t.Fatalf("root and clean editor: %+v", s.last())
	}
	key := s.last()[1].Key
	dirty.Set(true)
	tt.Frame()
	if sc := s.last()[1]; !sc.PreventPop || sc.Key != key {
		t.Fatalf("dirty editor: %+v", sc)
	}
	dirty.Set(false)
	tt.Frame()
	if sc := s.last()[1]; sc.PreventPop || sc.Key != key {
		t.Errorf("saved editor: %+v", sc)
	}
}

func TestRouterSystemStackPendingPreventPop(t *testing.T) {
	s := &stackHost{can: true, moves: true}
	r := NewRouter("/")
	r.SystemStack = true
	f := newFetcher()
	tt := phoneTester(s, func() {
		r.View(func(rt *Route) {
			if rt.Match("/edit") {
				rt.PreventPop(NewAsync(nil, func(ctx context.Context, _ struct{}) (bool, error) {
					v, err := f.fetch(ctx, "")
					return v == "dirty", err
				}))
			}
		})
	}, 400, 600)
	defer tt.Close()
	r.Push("/edit")
	tt.Frame()
	r.Push("/picker")
	tt.Frame()
	if got := s.last(); len(got) != 3 || got[1].PreventPop {
		t.Fatalf("pending editor: %+v", got)
	}
	land(t, tt, f.next(t), fetchReply{v: "dirty"})
	if got := s.last(); !got[1].PreventPop || got[2].PreventPop {
		t.Errorf("loaded editor: %+v", got)
	}
}

func TestRouterSystemStackPreventPopLifetime(t *testing.T) {
	s := &stackHost{can: true, moves: true}
	r := NewRouter("/")
	r.SystemStack = true
	show := NewSignal(false)
	dirty := NewSignal(true)
	tt := phoneTester(s, func() {
		r.View(func(rt *Route) {
			if rt.Match("/edit") {
				Show(show, func() { rt.PreventPop(NewMemo(dirty.Get)) })
			} else {
				rt.PreventPop(func() bool { return dirty.Get() })
			}
		})
	}, 400, 600)
	r.Push("/edit")
	tt.Frame()
	show.Set(true)
	tt.Frame()
	if !s.last()[1].PreventPop {
		t.Error("showing the editor did not protect it")
	}
	show.Set(false)
	tt.Frame()
	if s.last()[1].PreventPop {
		t.Error("the hidden editor still prevents going back")
	}
	for i := range keptPages + 2 {
		r.Push("/" + strconv.Itoa(i))
		tt.Frame()
	}
	if got := tt.DisposedMemos(); len(got) != 0 {
		t.Errorf("stack still reads a disposed binding: %v", got)
	}
}

func TestRouterSystemStackDropProtectedView(t *testing.T) {
	s := &stackHost{can: true, moves: true}
	r := NewRouter("/")
	r.SystemStack = true
	show := NewSignal(true)
	tt := phoneTester(s, func() {
		r.View(func(rt *Route) {
			if rt.Match("/edit/{rest...}") {
				Show(show, func() { rt.View(func(inner *Route) { inner.PreventPop(true) }) })
			}
		})
	}, 400, 600)
	r.Push("/edit/note")
	tt.Frame()
	if !s.last()[1].PreventPop {
		t.Fatal("the nested editor did not prevent going back")
	}
	show.Set(false)
	tt.Frame()
	if s.last()[1].PreventPop {
		t.Error("the removed view still prevents going back")
	}
}

func TestRouterSystemStackBackgroundLayout(t *testing.T) {
	s := &stackHost{can: true, moves: true}
	r := NewRouter("/")
	r.SystemStack = true
	show, dirty := NewSignal(true), NewSignal(false)
	tt := phoneTester(s, func() {
		r.View(func(rt *Route) {
			if rt.Match("/edit/{rest...}") {
				rt.PreventPop(dirty)
				Show(show, func() { rt.View(func(*Route) { Text("Note") }) })
			}
		})
	}, 400, 600)
	r.Push("/edit/note")
	tt.Frame()
	r.Push("/picker")
	tt.Frame()
	show.Set(false)
	tt.Frame()
	dirty.Set(true)
	tt.Frame()
	if got := s.last(); !got[1].PreventPop || got[2].PreventPop {
		t.Errorf("dirty layout beneath the picker: %+v", got)
	}
}

func TestRouterSystemStackReplacedRouter(t *testing.T) {
	s := &stackHost{can: true, moves: true}
	first := NewSignal(true)
	var attempts int
	view := func() {
		r := NewRouter("/")
		r.SystemStack = true
		r.Push("/edit")
		r.View(func(rt *Route) {
			rt.PreventPop(true)
			rt.OnPopAttempt(func() { attempts++ })
		})
	}
	tt := phoneTester(s, func() { Show(first, view, view) }, 400, 600)
	tap := platform.SurfaceEvent{Kind: platform.SurfaceStackPopAttempt, ID: s.last()[1].Key}
	first.Set(false)
	tt.Frame()
	tt.send(tap)
	if attempts != 0 {
		t.Error("the new editor received a tap from the previous router")
	}
	tap.ID = s.last()[1].Key
	tt.send(tap)
	if attempts != 1 {
		t.Errorf("got %d attempts, want one from the current editor", attempts)
	}
}

func TestRouterSystemStackDynamicEditor(t *testing.T) {
	s := &stackHost{can: true, moves: true}
	r := NewRouter("/")
	r.SystemStack = true
	editor := NewSignal(1)
	var attempted int
	tt := phoneTester(s, func() {
		r.View(func(rt *Route) {
			DynamicOn(editor.Get, func(id int) {
				rt.PreventPop(true)
				rt.OnPopAttempt(func() { attempted = id })
			})
		})
	}, 400, 600)
	r.Push("/edit")
	tt.Frame()
	editor.Set(2)
	tt.Frame()
	screen := s.last()[1]
	tt.send(platform.SurfaceEvent{Kind: platform.SurfaceStackPopAttempt, ID: screen.Key})
	if !screen.PreventPop || attempted != 2 {
		t.Errorf("after replacing the editor: screen %+v, attempt handled by editor %d", screen, attempted)
	}
}

func TestRouterSystemStackPendingEditor(t *testing.T) {
	s := &stackHost{can: true, moves: true}
	r := NewRouter("/")
	r.SystemStack = true
	f := newFetcher()
	editor := NewSignal(1)
	var attempted int
	tt := phoneTester(s, func() {
		r.View(func(rt *Route) {
			if !rt.Match("/edit") {
				return
			}
			name := NewAsync(nil, f.fetch)
			Dynamic(func() {
				id := editor.Get()
				rt.PreventPop(true)
				rt.OnPopAttempt(func() { attempted = id })
				if id == 2 {
					Text(name.Get())
				} else {
					Text("First")
				}
			})
		})
	}, 400, 600)
	defer tt.Close()
	r.Push("/edit")
	tt.Frame()
	editor.Set(2)
	tt.Frame()
	tap := platform.SurfaceEvent{Kind: platform.SurfaceStackPopAttempt, ID: s.last()[1].Key}
	tt.send(tap)
	if !tt.HasText("First") || !s.last()[1].PreventPop || attempted != 1 {
		t.Errorf("pending replacement: %q, stack %+v, attempt handled by %d", tt.Texts(), s.last(), attempted)
	}
	land(t, tt, f.next(t), fetchReply{v: "Second"})
	tt.send(tap)
	if !tt.HasText("Second") || attempted != 2 {
		t.Errorf("loaded replacement: %q, attempt handled by %d", tt.Texts(), attempted)
	}
}

func TestRouterSystemStackRemountOverEditor(t *testing.T) {
	s := &stackHost{can: true, moves: true}
	r := NewRouter("/")
	r.SystemStack = true
	show := NewSignal(true)
	tt := phoneTester(s, func() {
		Show(show, func() {
			r.View(func(rt *Route) {
				if rt.Match("/edit") {
					rt.HideTabs(true)
					rt.PreventPop(true)
				}
			})
		})
	}, 400, 600)
	r.Push("/edit")
	tt.Frame()
	r.Push("/picker")
	tt.Frame()
	show.Set(false)
	tt.Frame()
	show.Set(true)
	tt.Frame()
	if sc := s.last()[1]; !sc.HideTabs || !sc.PreventPop {
		t.Errorf("editor beneath the picker after remount: %+v", sc)
	}
	r.Back()
	tt.Frame()
	if sc := s.last()[1]; !sc.HideTabs || !sc.PreventPop {
		t.Errorf("editor after going back: %+v", sc)
	}
}

func TestRouterSystemStackPopAttempt(t *testing.T) {
	s := &stackHost{can: true, moves: true}
	r := NewRouter("/")
	r.SystemStack = true
	var attempts []string
	tt := phoneTester(s, func() {
		r.View(func(rt *Route) {
			rt.PreventPop(true)
			rt.OnPopAttempt(func() { attempts = append(attempts, rt.Path()) })
		})
	}, 400, 600)
	r.Push("/one")
	tt.Frame()
	r.Push("/two")
	tt.Frame()
	tap := platform.SurfaceEvent{Kind: platform.SurfaceStackPopAttempt, ID: s.last()[2].Key}
	tt.send(tap)
	if r.Path() != "/two" || !slices.Equal(attempts, []string{"/two"}) {
		t.Fatalf("back button: at %s, attempts %v", r.Path(), attempts)
	}
	// The app confirms. A second tap already on its way belongs to /two.
	r.Back()
	tt.Frame()
	tt.send(tap)
	if r.Path() != "/one" || !s.last()[1].PreventPop || len(attempts) != 1 {
		t.Errorf("after confirmation: at %s, stack %+v, attempts %v", r.Path(), s.last(), attempts)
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

// Where the router takes the pages back itself, as on Android, every way
// the user goes back asks the page first.
func TestRouterPreventPop(t *testing.T) {
	for _, stacked := range []bool{false, true} {
		s := &stackHost{can: true}
		r := NewRouter("/")
		r.SystemStack = stacked
		dirty := NewSignal(true)
		attempts := 0
		tt := phoneTester(s, func() {
			BackButton(r)
			r.View(func(rt *Route) {
				if rt.Match("/edit") {
					rt.PreventPop(dirty)
					rt.OnPopAttempt(func() { attempts++ })
				}
			})
		}, 400, 600)
		r.Push("/list")
		tt.Frame()
		r.Push("/edit")
		tt.Frame()
		tt.Advance(time.Second)
		tries := []struct {
			name string
			try  func()
		}{
			{"the Back key", func() { tt.Key(0, KeyBack) }},
			{"BackButton", func() { tt.Click("Back") }},
			{"the app's gesture", func() { g := r.BeginBack(); g.Update(0.5); g.Finish() }},
		}
		if stacked {
			tries = append(tries, struct {
				name string
				try  func()
			}{"the toolbar's arrow", func() {
				tt.send(platform.SurfaceEvent{Kind: platform.SurfaceStackPopped, To: len(s.last()) - 1})
			}})
		}
		for i, c := range tries {
			c.try()
			tt.Frame()
			if r.Path() != "/edit" || attempts != i+1 {
				t.Fatalf("stacked %v: after %s: at %s, %d attempts, want %d", stacked, c.name, r.Path(), attempts, i+1)
			}
		}
		// Android's predictive back does not move the page that stays.
		tt.send(platform.SurfaceEvent{Kind: platform.SurfaceBackGesture, Text: "started"})
		if r.views[0].peek != nil {
			t.Errorf("stacked %v: the back gesture moves the page", stacked)
		}
		tt.send(platform.SurfaceEvent{Kind: platform.SurfaceBackGesture, Text: "cancelled"})
		// A page pushed over it goes back to it, but not past it.
		r.Push("/picker")
		tt.Frame()
		r.userBack(2)
		if r.Path() != "/picker" {
			t.Errorf("stacked %v: went back past the editor to %s", stacked, r.Path())
		}
		tt.Key(0, KeyBack)
		tt.Frame()
		if r.Path() != "/edit" || attempts != len(tries) {
			t.Errorf("stacked %v: back from the picker: at %s, %d attempts", stacked, r.Path(), attempts)
		}
		dirty.Set(false)
		tt.Frame()
		for _, c := range tries {
			c.try()
			tt.Frame()
			if r.Path() != "/list" {
				t.Errorf("stacked %v: %s once saved: at %s", stacked, c.name, r.Path())
			}
			r.Push("/edit")
			tt.Frame()
			tt.Advance(time.Second)
		}
		if attempts != len(tries) {
			t.Errorf("stacked %v: %d attempts once saved", stacked, attempts-len(tries))
		}
		dirty.Set(true)
		tt.Frame()
		r.Back()
		if r.Path() != "/list" {
			t.Errorf("stacked %v: Router.Back stayed at %s", stacked, r.Path())
		}
	}
}

func TestRouterSystemStackBeforeNavigate(t *testing.T) {
	// Android (!moves): blocking SurfaceStackPopped keeps router and stack untouched.
	sa := &stackHost{can: true, moves: false}
	ra := NewRouter("/")
	ra.SystemStack = true
	allowA := true
	ra.BeforeNavigate = func(NavigationEvent) bool { return allowA }
	tta := stackTester(sa, ra, nil)
	defer tta.Close()
	ra.Push("/notes")
	tta.Frame()
	stacksBefore := len(sa.stacks)
	allowA = false
	tta.send(platform.SurfaceEvent{Kind: platform.SurfaceStackPopped, To: 1})
	if ra.Path() != "/notes" || len(sa.stacks) != stacksBefore {
		t.Fatalf("Android blocked pop: path=%q stacks %d->%d", ra.Path(), stacksBefore, len(sa.stacks))
	}

	// Android (!moves): redirecting inside BeforeNavigate updates the native stack.
	ra.BeforeNavigate = func(ev NavigationEvent) bool {
		if ev.Kind == NavigateBack {
			ra.Replace("/notes/9")
			return false
		}
		return true
	}
	tta.send(platform.SurfaceEvent{Kind: platform.SurfaceStackPopped, To: 1})
	if got, _ := sa.titles(); ra.Path() != "/notes/9" || !slices.Equal(got, []string{"Home", "Note 9"}) {
		t.Fatalf("Android redirected pop: path=%q stack=%q", ra.Path(), got)
	}

	// iOS (moves): UIKit already popped before sending SurfaceStackPopped, so
	// blocking re-syncs SetStack with the retained stack.
	si := &stackHost{can: true, moves: true}
	ri := NewRouter("/")
	ri.SystemStack = true
	allowI := true
	ri.BeforeNavigate = func(NavigationEvent) bool { return allowI }
	tti := stackTester(si, ri, nil)
	defer tti.Close()
	ri.Push("/notes")
	tti.Frame()
	ri.Push("/notes/7")
	tti.Frame()
	stacksBefore = len(si.stacks)
	shownBefore := si.shown
	allowI = false
	tti.send(platform.SurfaceEvent{Kind: platform.SurfaceStackPopped, To: 2})
	if ri.Path() != "/notes/7" || len(si.stacks) != stacksBefore+1 {
		t.Fatalf("iOS blocked pop: path=%q stacks %d->%d", ri.Path(), stacksBefore, len(si.stacks))
	}
	if got, _ := si.titles(); !slices.Equal(got, []string{"Home", "Notes", "Note 7"}) {
		t.Fatalf("iOS blocked pop re-synced wrong stack: %q", got)
	}
	if si.shown != shownBefore+1 {
		t.Errorf("iOS blocked pop shown=%d, want %d", si.shown, shownBefore+1)
	}

	// iOS (moves): redirecting inside BeforeNavigate updates SetStack once with the new screen.
	stacksBefore = len(si.stacks)
	ri.BeforeNavigate = func(ev NavigationEvent) bool {
		if ev.Kind == NavigateBack {
			ri.Replace("/notes/9")
			return false
		}
		return true
	}
	tti.send(platform.SurfaceEvent{Kind: platform.SurfaceStackPopped, To: 2})
	if got, _ := si.titles(); ri.Path() != "/notes/9" || len(si.stacks) != stacksBefore+1 || !slices.Equal(got, []string{"Home", "Notes", "Note 9"}) {
		t.Fatalf("iOS redirected pop: path=%q stacks %d->%d titles=%q", ri.Path(), stacksBefore, len(si.stacks), got)
	}

	// iOS (moves): blocked pop resets titleScrollTold so the rebuilt native
	// controller receives the scroll offset again.
	st := &stackHost{can: true, moves: true}
	rt := NewRouter("/a")
	rt.SystemStack = true
	ttt := phoneTester(st, func() {
		rt.View(func(*Route) {
			ScrollView().Label("content").Style(fillStyle).Children(func() {
				Box().Style(style.Height(2000), style.NoShrink(true))
			})
		})
	}, 400, 600)
	defer ttt.Close()
	th := &titleScrollHost{testHost: ttt.h}
	ttt.e.host = th
	rt.Push("/a/b")
	ttt.Frame()
	ttt.Scroll(Point{X: 200, Y: 300}, 0, 120)
	ttt.Frame()
	scrollCount := len(th.scrolls)
	rt.BeforeNavigate = func(NavigationEvent) bool { return false }
	ttt.send(platform.SurfaceEvent{Kind: platform.SurfaceStackPopped, To: 1})
	ttt.Frame()
	if len(th.scrolls) <= scrollCount || th.scrolls[len(th.scrolls)-1] != 120 {
		t.Fatalf("iOS blocked pop did not resend title scroll: %v (count before=%d)", th.scrolls, scrollCount)
	}

	// PreventPop runs before BeforeNavigate on user back attempts, then
	// BeforeNavigate guards the pop once PreventPop is cleared.
	for _, moves := range []bool{false, true} {
		sh := &stackHost{can: true, moves: moves}
		r := NewRouter("/")
		r.SystemStack = true
		dirty := NewSignal(true)
		var attempts, guardCalls int
		allow := true
		r.BeforeNavigate = func(NavigationEvent) bool {
			guardCalls++
			return allow
		}
		tt := phoneTester(sh, func() {
			r.View(func(rt *Route) {
				switch {
				case rt.Match("/"):
					rt.Title("Home")
				case rt.Match("/edit"):
					rt.Title("Edit")
					rt.PreventPop(dirty)
					rt.OnPopAttempt(func() { attempts++ })
				}
			})
		}, 400, 600)
		r.Push("/edit")
		tt.Frame()
		guardCalls = 0
		allow = false
		if moves {
			tt.send(platform.SurfaceEvent{Kind: platform.SurfaceStackPopAttempt, ID: r.current().key})
		} else {
			tt.send(platform.SurfaceEvent{Kind: platform.SurfaceStackPopped, To: 1})
		}
		if attempts != 1 || guardCalls != 0 || r.Path() != "/edit" {
			tt.Close()
			t.Fatalf("moves=%v with PreventPop: attempts=%d guardCalls=%d path=%q", moves, attempts, guardCalls, r.Path())
		}
		dirty.Set(false)
		tt.Frame()
		tt.send(platform.SurfaceEvent{Kind: platform.SurfaceStackPopped, To: 1})
		if guardCalls != 1 || r.Path() != "/edit" {
			tt.Close()
			t.Fatalf("moves=%v blocked by BeforeNavigate: guardCalls=%d path=%q", moves, guardCalls, r.Path())
		}
		allow = true
		tt.send(platform.SurfaceEvent{Kind: platform.SurfaceStackPopped, To: 1})
		tt.Close()
		if guardCalls != 2 || r.Path() != "/" {
			t.Fatalf("moves=%v allowed after PreventPop cleared: guardCalls=%d path=%q", moves, guardCalls, r.Path())
		}
	}
}

func TestRouterSystemStackReset(t *testing.T) {
	s := &stackHost{can: true, moves: true}
	r := NewRouter("/")
	r.SystemStack = true
	tt := phoneTester(s, func() {
		r.View(func(rt *Route) {
			switch {
			case rt.Match("/"):
				rt.Title("Home")
			case rt.Match("/notes"):
				rt.Title("Notes")
			case rt.Match("/notes/{id}"):
				rt.Title("Note " + rt.Param("id"))
				rt.HideTabs(true)
				rt.PreventPop(true)
			}
			Text(rt.Path())
		})
	}, 400, 600)
	defer tt.Close()

	r.Push("/notes")
	tt.Frame()
	r.Push("/notes/7")
	tt.Frame()
	if last := s.last(); len(last) != 3 || !last[2].HideTabs || !last[2].PreventPop {
		t.Fatalf("before reset: %+v", last)
	}

	// Resetting to the current page makes it the sole root screen without HideTabs or PreventPop.
	noteKey := s.last()[2].Key
	r.Reset("/notes/7")
	tt.Frame()
	if last := s.last(); len(last) != 1 || last[0].Key != noteKey || last[0].Title != "Note 7" || last[0].HideTabs || last[0].PreventPop || r.CanGoBack() {
		t.Fatalf("reset current in stack: %+v, back=%v", last, r.CanGoBack())
	}

	// Resetting to another page replaces the stack with a fresh root screen.
	r.Push("/notes")
	tt.Frame()
	r.Reset("/")
	tt.Frame()
	if last := s.last(); len(last) != 1 || last[0].Key == noteKey || last[0].Title != "Home" || r.CanGoBack() {
		t.Fatalf("reset to home in stack: %+v, back=%v", last, r.CanGoBack())
	}
}
