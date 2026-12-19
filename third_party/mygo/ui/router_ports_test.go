package ui

import (
	"testing"
	"time"

	"github.com/egoist/mygo/internal/platform"
)

// A Router's Animation times the pages' slide: halfway along a linear
// curve the page is halfway in, and a spring slides it as long as it
// takes to settle.
func TestRouterAnimation(t *testing.T) {
	r := NewRouter("/notes")
	r.Animation = &Animation{Duration: 100 * time.Millisecond, Ease: Linear}
	tt := NewTester(func() {
		r.View(func(rt *Route) { Text("Page " + rt.Path()) })
	}, 400, 300)
	// 50 ms in: the frame after the push and Advance's own each move the
	// clock on by 16 ms (Tester.Frame).
	r.Push("/notes/1")
	tt.Frame()
	tt.Advance(18 * time.Millisecond)
	if x := shownX(tt, "Page /notes/1"); x < 195 || x > 205 {
		t.Errorf("halfway along its curve, the page is at %v", x)
	}
	tt.Advance(60 * time.Millisecond)
	if x := shownX(tt, "Page /notes/1"); x != 0 || tt.HasExactText("Page /notes") {
		t.Errorf("once in, the page is at %v, showing %q", x, tt.Texts())
	}
	r.Animation = &Snappy
	r.Push("/notes/1/2")
	tt.Frame()
	tt.Advance(150 * time.Millisecond)
	if x := shownX(tt, "Page /notes/1/2"); x <= 0 || x >= 200 {
		t.Errorf("sprung partway, the page is at %v", x)
	}
	tt.Advance(2 * time.Second)
	if x := shownX(tt, "Page /notes/1/2"); x != 0 || tt.Animating() {
		t.Errorf("sprung in, the page is at %v, animating %v", x, tt.Animating())
	}
}

// The keys that go back and forward do so from a text input too, which
// takes no part of them.
func TestEditorLeavesHistoryKeys(t *testing.T) {
	r := NewRouter("/a")
	r.Transition = PageNone
	text := NewSignal("")
	tt := NewTester(func() {
		r.View(func(rt *Route) { TextInput(text).Label("input") })
	}, 300, 200)
	r.Push("/b")
	tt.Frame()
	tt.Key(0, KeyTab)
	tt.Type("hi")
	tt.Key(backKey())
	if r.Path() != "/a" {
		t.Errorf("from a text input, the back keys left %q", r.Path())
	}
	tt.Key(0, KeyForward)
	if r.Path() != "/b" {
		t.Errorf("from a text input, the forward key left %q", r.Path())
	}
}

// In a router inside another's page, the keys go back in the router the
// focus is in; away from the outer page and back, the inner one is as it
// was, the focus in it again.
func TestRouterNested(t *testing.T) {
	outer, inner := NewRouter("/settings"), NewRouter("/general")
	outer.Transition, inner.Transition = PageNone, PageNone
	tt := NewTester(func() {
		outer.View(func(r *Route) {
			switch {
			case r.Match("/settings"):
				Text("Settings")
				inner.View(func(r *Route) {
					Text("Section " + r.Path())
					Button("Inside " + r.Path())
				})
			default:
				Text("Elsewhere")
			}
		})
	}, 400, 300)
	inner.Push("/fonts")
	tt.Frame()
	tt.Click("Inside /fonts")
	tt.Key(backKey())
	if inner.Path() != "/general" || outer.Path() != "/settings" {
		t.Fatalf("back in the inner router: %q, %q", outer.Path(), inner.Path())
	}
	inner.Forward()
	tt.Frame()
	tt.Click("Inside /fonts")
	focused := tt.e.focused
	outer.Push("/away")
	tt.Frame()
	tt.Key(backKey())
	if !tt.HasText("Section /fonts") || tt.e.focused != focused {
		t.Fatalf("back in the outer router: %q, the focus on %d, not %d", tt.Texts(), tt.e.focused, focused)
	}
}

// Android's back comes as Escape, then the Back key, at once (the phones'
// host): where nothing takes the Escape and a Router takes the Back, the
// page it goes back to has neither, though it takes Escape itself, as a
// bar of tabs leaving its tab.
func TestRouterBackLeavesEscape(t *testing.T) {
	r := NewRouter("/")
	r.Transition = PageNone
	escapes := 0
	tt := NewTester(func() {
		r.View(func(rt *Route) {
			switch {
			case rt.Match("/"):
				Shortcut(0, KeyEscape, func() { escapes++ })
				Text("Home")
			default:
				Text("Detail")
			}
		})
	}, 400, 300)
	r.Push("/detail")
	tt.Frame()
	if !tt.HasText("Detail") {
		t.Fatalf("shows %q", tt.Texts())
	}
	for _, k := range []platform.Key{platform.KeyEscape, platform.KeyBack} {
		tt.send(platform.SurfaceEvent{Kind: platform.KeyPressed, Key: k})
		tt.send(platform.SurfaceEvent{Kind: platform.KeyReleased, Key: k})
	}
	tt.Frame()
	if !tt.HasText("Home") || escapes != 0 {
		t.Fatalf("shows %q, after %d escapes", tt.Texts(), escapes)
	}
	// Escape alone still reaches it.
	tt.Key(0, KeyEscape)
	if escapes != 1 {
		t.Fatalf("Escape: %d escapes", escapes)
	}
}
