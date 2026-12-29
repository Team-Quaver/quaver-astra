package ui

import (
	"testing"
	"time"

	"github.com/egoist/mygo/internal/platform"
	"github.com/egoist/mygo/style"
)

// Leaving a page while an input method still composes a word in one of its
// text inputs asks about it with the word in the input's value, and keeps
// the focus where the page stays.
func TestRouterAsksWithComposedText(t *testing.T) {
	for _, tc := range []struct {
		name  string
		leave func(r *Router)
	}{
		{"back", (*Router).Back},
		{"push", func(r *Router) { r.Push("/other") }},
		{"replace", func(r *Router) { r.Replace("/other") }},
		{"reset", func(r *Router) { r.Reset("/other") }},
		{"gesture", func(r *Router) { r.BeginBack().Finish() }},
	} {
		for _, stay := range []bool{false, true} {
			tt, r, v := composingPage(t, nil)
			var asked []string
			r.BeforeNavigate = func(NavigationEvent) bool {
				asked = append(asked, v.Peek())
				return !stay
			}
			handle(func() { tc.leave(r) })
			tt.Frame()
			if len(asked) != 1 || asked[0] != "one two" {
				t.Errorf("%s, stay %v: asked with %q, want one %q", tc.name, stay, asked, "one two")
			}
			if v.Peek() != "one two" {
				t.Errorf("%s, stay %v: the value is %q", tc.name, stay, v.Peek())
			}
			if stay {
				tt.Type(" three")
				if v.Peek() != "one two three" {
					t.Errorf("%s: typed on into %q, want the input focused, the word once", tc.name, v.Peek())
				}
				// Typing after the committed composition starts its own undo step.
				tt.Key(Cmd, KeyZ)
				if v.Peek() != "one two" {
					t.Errorf("%s: undo after typing left %q, want %q", tc.name, v.Peek(), "one two")
				}
			}
			tt.Close()
		}
	}
}

// PreventPop follows the word composed, OnPopAttempt finds it, and a back
// gesture that started before PreventPop became true slides the page back.
func TestRouterPreventPopWithComposedText(t *testing.T) {
	var attempts []string
	tt, r, v := composingPage(t, func(rt *Route, v *Signal[string]) {
		rt.PreventPop(func() bool { return v.Get() == "one two" })
		rt.OnPopAttempt(func() { attempts = append(attempts, v.Peek()) })
	})
	defer tt.Close()
	handle(func() {
		g := r.BeginBack()
		g.Update(0.6)
		g.Finish()
	})
	tt.Frame()
	if len(attempts) != 1 || attempts[0] != "one two" || r.Path() != "/edit" {
		t.Errorf("attempts %q at %s, want one of %q at /edit; the value is %q", attempts, r.Path(), "one two", v.Peek())
	}
	tt.Advance(slideTime + 50*time.Millisecond)
	if r.Transitioning() {
		t.Errorf("back gesture stayed transitioning after PreventPop blocked it")
	}
}

// Another query is the same page: a word composed in it, as in a search
// field, goes on being composed, including on Back without PreventPop.
func TestRouterKeepsComposingOnTheSamePage(t *testing.T) {
	tt, r, v := composingPage(t, nil)
	defer tt.Close()
	asked := 0
	r.BeforeNavigate = func(NavigationEvent) bool { asked++; return true }
	handle(func() { r.Replace("/edit?q=one") })
	tt.Frame()
	if asked != 1 || v.Peek() != "one " {
		t.Errorf("asked %d times, the value %q; want 1 and the word still composed", asked, v.Peek())
	}
	handle(func() { r.Push("/edit?q=two") })
	tt.Frame()
	handle(func() { r.userBack(1) })
	tt.Frame()
	if v.Peek() != "one " {
		t.Errorf("after same-path Back, value is %q; want word still composed", v.Peek())
	}
	tt.Compose("twos", 4)
	tt.Type("twos")
	if v.Peek() != "one twos" {
		t.Errorf("the value is %q, want %q", v.Peek(), "one twos")
	}
}

// A text input inside a shared layout keeps composing when only an inner
// page changes, while one inside the leaving inner page commits.
func TestRouterLayoutComposing(t *testing.T) {
	layoutVal := NewSignal("")
	innerVal := NewSignal("")
	r := NewRouter("/settings/general")
	tt := NewTester(func() {
		r.View(func(rt *Route) {
			if !rt.Match("/settings/{section...}") {
				Text("other")
				return
			}
			TextInput(layoutVal).Label("Filter")
			rt.View(func(sub *Route) {
				if sub.Match("/general") {
					TextInput(innerVal).Label("Bio")
					return
				}
				Text("fonts")
			})
		})
	}, 300, 300)
	defer tt.Close()

	// Composing in the shared layout stays active across inner route changes.
	tt.Click("Filter")
	tt.Type("fo")
	tt.Compose("nt", 2)
	var askedLayout string
	r.BeforeNavigate = func(NavigationEvent) bool {
		askedLayout = layoutVal.Peek()
		return true
	}
	handle(func() { r.Push("/settings/fonts") })
	tt.Frame()
	if askedLayout != "fo" || layoutVal.Peek() != "fo" {
		t.Fatalf("layout input committed on inner navigation: asked=%q val=%q", askedLayout, layoutVal.Peek())
	}
	tt.Compose("nts", 3)
	tt.Type("nts")
	if layoutVal.Peek() != "fonts" {
		t.Fatalf("layout input value %q, want %q", layoutVal.Peek(), "fonts")
	}

	// Composing in the inner page commits when leaving it for another inner page.
	handle(func() { r.Back() })
	tt.Frame()
	tt.Click("Bio")
	tt.Type("one ")
	tt.Compose("two", 3)
	var askedInner string
	r.BeforeNavigate = func(NavigationEvent) bool {
		askedInner = innerVal.Peek()
		return true
	}
	handle(func() { r.Push("/settings/fonts") })
	tt.Frame()
	if askedInner != "one two" || innerVal.Peek() != "one two" {
		t.Fatalf("inner input did not commit: asked=%q val=%q", askedInner, innerVal.Peek())
	}
}

// A custom TextInputClient unmarks its composed text before BeforeNavigate asks.
func TestRouterAsksWithComposedTextClient(t *testing.T) {
	c := &composingTestClient{text: "one "}
	r := NewRouter("/")
	r.Push("/edit")
	tt := NewTester(func() {
		r.View(func(rt *Route) {
			if rt.Path() != "/edit" {
				Text("other")
				return
			}
			Box().TextInputClient(c).Label("Editor").Style(style.Width(100), style.Height(40))
		})
	}, 300, 300)
	defer tt.Close()
	tt.Click("Editor")
	tt.Compose("two", 3)
	if c.marked == "" || c.unmarks != 0 {
		t.Fatalf("before leave: marked=%q unmarks=%d", c.marked, c.unmarks)
	}
	var sawText string
	var sawMarked string
	r.BeforeNavigate = func(NavigationEvent) bool {
		sawText = c.text
		sawMarked = c.marked
		return false
	}
	handle(func() { r.Back() })
	tt.Frame()
	if sawText != "one two" || sawMarked != "" || c.unmarks != 1 {
		t.Errorf("BeforeNavigate saw text=%q marked=%q unmarks=%d, want %q, %q, 1", sawText, sawMarked, c.unmarks, "one two", "")
	}
}

// SystemStack pop attempts also commit composed text before OnPopAttempt runs.
func TestRouterSystemStackPopAttemptWithComposedText(t *testing.T) {
	v := NewSignal("one ")
	r := NewRouter("/")
	r.SystemStack = true
	r.Push("/edit")
	var attempts []string
	tt := phoneTester(&stackHost{can: true, moves: true}, func() {
		r.View(func(rt *Route) {
			if rt.Path() != "/edit" {
				Text("other")
				return
			}
			rt.PreventPop(func() bool { return v.Get() != "" })
			rt.OnPopAttempt(func() { attempts = append(attempts, v.Peek()) })
			TextInput(v).Label("Note")
		})
	}, 300, 300)
	defer tt.Close()
	tt.Click("Note")
	tt.Compose("two", 3)
	key := r.current().key
	tt.e.event(platform.SurfaceEvent{Kind: platform.SurfaceStackPopAttempt, ID: key})
	tt.Frame()
	if len(attempts) != 1 || attempts[0] != "one two" {
		t.Errorf("SystemStack OnPopAttempt saw %q, want [%q]", attempts, "one two")
	}
}

type composingTestClient struct {
	text    string
	marked  string
	unmarks int
}

func (c *composingTestClient) TextForRange(r TextInputRange) (string, TextInputRange) {
	s := c.text + c.marked
	return s, TextInputRange{Start: 0, End: UTF16Len(s)}
}
func (c *composingTestClient) Selection() TextInputSelection {
	n := UTF16Len(c.text + c.marked)
	return TextInputSelection{Range: TextInputRange{Start: n, End: n}}
}
func (c *composingTestClient) MarkedRange() (TextInputRange, bool) {
	if c.marked == "" {
		return TextInputRange{}, false
	}
	start := UTF16Len(c.text)
	return TextInputRange{Start: start, End: start + UTF16Len(c.marked)}, true
}
func (c *composingTestClient) ReplaceText(_ *TextInputRange, s string) {
	c.marked = ""
	c.text += s
}
func (c *composingTestClient) SetMarkedText(_ *TextInputRange, s string, _ TextInputRange) {
	c.marked = s
}
func (c *composingTestClient) UnmarkText() {
	c.text += c.marked
	c.marked = ""
	c.unmarks++
}
func (c *composingTestClient) BoundsForRange(r TextInputRange) (Rect, TextInputRange, bool) {
	return Rect{0, 0, 1, 16}, r, true
}
func (c *composingTestClient) IndexForPoint(Point) (int, bool) { return 0, false }

// composingPage shows a page with a text input holding "one ", and "two"
// composed after it, over another page. page makes more of it.
func composingPage(t *testing.T, page func(rt *Route, v *Signal[string])) (*Tester, *Router, *Signal[string]) {
	t.Helper()
	v := NewSignal("")
	r := NewRouter("/")
	r.Push("/edit")
	tt := NewTester(func() {
		r.View(func(rt *Route) {
			if rt.Path() != "/edit" {
				Text("other")
				return
			}
			if page != nil {
				page(rt, v)
			}
			TextInput(v).Label("Note")
		})
	}, 300, 300)
	tt.Click("Note")
	tt.Type("one ")
	tt.Compose("two", 3)
	if v.Peek() != "one " {
		t.Fatalf("composing: the value is %q", v.Peek())
	}
	return tt, r, v
}
