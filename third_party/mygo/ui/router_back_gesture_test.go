package ui

import (
	"testing"
	"time"

	"github.com/egoist/mygo/style"
)

// An app's own gesture takes a Router's page back on a desktop, with no
// fingers: the page before, a parameterized one kept as it was left,
// shows beneath; Cancel slides the page back and keeps the history, and
// Finish goes back one entry from where the gesture left the page.
func TestRouterBeginBack(t *testing.T) {
	r := NewRouter("/notes")
	states := map[string]*ScrollState{"1": NewScrollState(), "2": NewScrollState()}
	s := states["1"]
	tt := NewTester(func() {
		r.View(func(rt *Route) {
			switch {
			case rt.Match("/notes"):
				Text("All notes")
			case rt.Match("/notes/{id}"):
				Text("Note " + rt.Param("id"))
				ScrollView().TrackScroll(states[rt.Param("id")]).Style(style.Width(style.Fill), style.Height(100)).Children(func() {
					Box().Style(style.Height(1000), style.NoShrink(true))
				})
			}
		})
	}, 400, 300)
	if r.BeginBack() != nil {
		t.Fatal("no page before, yet a gesture")
	}
	var nilBack *BackGesture
	nilBack.Update(0.5) // does nothing
	nilBack.Finish()
	r.Push("/notes/1")
	tt.Advance(time.Second)
	s.ScrollTo(0, 300)
	tt.Frame()
	r.Push("/notes/2")
	tt.Advance(time.Second)
	g := r.BeginBack()
	if g == nil {
		t.Fatal("no gesture")
	}
	g.Update(0.25)
	tt.Frame()
	if !tt.HasExactText("Note 1") || shownX(tt, "Note 2") != 100 || shownX(tt, "Note 1") != -0.75*0.3*400 {
		t.Fatalf("following: %q, the page at %v, the one before at %v", tt.Texts(), shownX(tt, "Note 2"), shownX(tt, "Note 1"))
	}
	g.Cancel()
	g.Update(0.9) // ended: nothing
	tt.Advance(time.Second)
	if r.Path() != "/notes/2" || tt.HasExactText("Note 1") || shownX(tt, "Note 2") != 0 {
		t.Fatalf("cancelled: at %s, %q, the page at %v", r.Path(), tt.Texts(), shownX(tt, "Note 2"))
	}
	g = r.BeginBack()
	g.Update(0.7)
	tt.Frame()
	g.Finish()
	if r.Path() != "/notes/1" {
		t.Fatalf("finished: at %s", r.Path())
	}
	if x := shownX(tt, "Note 2"); x < 0.7*400*0.9 {
		t.Errorf("going back, the page starts from where the gesture left it: %v", x)
	}
	tt.Advance(time.Second)
	if tt.HasText("Note 2") || shownX(tt, "Note 1") != 0 || s.Y() != 300 {
		t.Errorf("gone back: %q, at %v, scrolled to %v", tt.Texts(), shownX(tt, "Note 1"), s.Y())
	}
	g.Finish() // ended: nothing
	if r.Path() != "/notes/1" {
		t.Errorf("a gesture ended went back again: at %s", r.Path())
	}
	// Right to left, the page goes to the left.
	tt.SetDirection(RightToLeft)
	tt.Frame()
	g = r.BeginBack()
	g.Update(0.25)
	tt.Frame()
	if x := shownX(tt, "Note 1"); x != -100 {
		t.Errorf("right to left: the page at %v", x)
	}
	g.Cancel()
	tt.Advance(time.Second)
	// With less motion, the pages do not slide: Finish goes back all the
	// same.
	tt.SetReduceMotion(true)
	r.Push("/notes/2")
	tt.Advance(time.Second)
	g = r.BeginBack()
	g.Update(0.5)
	tt.Frame()
	if g == nil || tt.HasExactText("Note 1") || shownX(tt, "Note 2") != 0 {
		t.Fatalf("less motion: the page moved, %q", tt.Texts())
	}
	g.Finish()
	tt.Frame()
	if r.Path() != "/notes/1" {
		t.Errorf("less motion, finished: at %s", r.Path())
	}
}
