package ui

import (
	"testing"

	"github.com/egoist/mygo/style"
)

// Each Style call merges over the ones before it, over the widget's own
// style; a binding redoes its own layer, under the calls after it; a
// Style given again and again, as from a handler, merges into one layer.
func TestStyleCallsMerge(t *testing.T) {
	red, blue := style.RGB(255, 0, 0), style.RGB(0, 0, 255)
	wide := NewSignal(false)
	var later, base Element
	tt := NewTester(func() {
		Box().Style(style.Padding(8), style.Gap(4)).Style(style.Width(100)).Label("static")
		Box().Style(style.Dynamic(func() style.Attr {
			if wide.Get() {
				return style.Of(style.Width(200), style.Background(red))
			}
			return style.Of(style.Width(50), style.Background(red))
		})).Style(style.Background(blue)).Label("bound")
		later = Box().Style(style.Height(10)).Label("later")
		// A base style set after Style stays under it.
		base = Box().Style(style.Width(30)).Label("base")
		base.BaseStyle(style.Width(10), style.Height(20))
	}, 400, 300)
	st := func(label string) *cstyle {
		t.Helper()
		return tt.e.style(tt.find(label))
	}
	if s := st("static"); s.Padding != style.Pad(8) || s.Gap != 4 || s.Width != 100 {
		t.Errorf("static: padding %v, gap %v, width %v; want both calls", s.Padding, s.Gap, s.Width)
	}
	if s := st("bound"); s.Width != 50 || s.Background != blue {
		t.Errorf("bound: width %v, background %v; want 50 and the call after the binding's blue", s.Width, s.Background)
	}
	wide.Set(true)
	tt.Frame()
	if s := st("bound"); s.Width != 200 || s.Background != blue {
		t.Errorf("bound once wide: width %v, background %v; want 200, still blue", s.Width, s.Background)
	}
	if s := st("base"); s.Width != 30 || s.Height != 20 {
		t.Errorf("base: width %v, height %v; want the app's 30 over the base's height 20", s.Width, s.Height)
	}
	for i := range 100 {
		later.Style(style.Width(style.Length(i + 1)))
	}
	tt.Frame()
	if s := st("later"); s.Width != 100 || s.Height != 10 {
		t.Errorf("later: width %v, height %v; want the last call's 100 over the first's height", s.Width, s.Height)
	}
	if x := tt.e.ext[tt.find("later")]; x != nil && len(x.layers) != 0 {
		t.Errorf("styles given one after another make %d layers, not one", len(x.layers))
	}
}

// The styles of states merge field by field, the app's over the
// widget's, as their own fields do: a Link the app gives a hover color
// keeps its underline. An empty one takes the widget's away, and the
// same styles merged make the same style.
func TestStateStylesMerge(t *testing.T) {
	red, blue := style.RGB(255, 0, 0), style.RGB(0, 0, 255)
	color := NewSignal(red)
	hovers := map[style.Color]style.Attr{red: style.TextColor(red), blue: style.TextColor(blue)}
	tt := NewTester(func() {
		Column().Children(func() {
			Link("Docs", "").Style(style.Hover(style.TextColor(red)))
			Link("Bound", "").Style(style.Dynamic(func() style.Attr { return style.Hover(hovers[color.Get()]) }))
			Link("Plain", "").Style(style.Hover())
			Link("Twice", "").Style(style.Hover(style.TextColor(red))).Style(style.Hover(style.FontWeight(style.Bold)))
		})
	}, 400, 300)
	hovered := func(label string) *cstyle {
		t.Helper()
		if err := tt.Hover(label); err != nil {
			t.Fatal(err)
		}
		return tt.e.style(tt.find(label))
	}
	if s := hovered("Docs"); !s.Underline || s.TextColor != red {
		t.Errorf("Docs hovered: underline %v, color %v; want the link's underline and the app's red", s.Underline, s.TextColor)
	}
	if s := hovered("Plain"); s.Underline {
		t.Error("Plain hovered: underlined, though an empty Hover takes the link's away")
	}
	if s := hovered("Twice"); !s.Underline || s.TextColor != red || s.FontWeight != style.Bold {
		t.Errorf("Twice hovered: underline %v, color %v, weight %v; want all three", s.Underline, s.TextColor, s.FontWeight)
	}
	if s := hovered("Bound"); !s.Underline || s.TextColor != red {
		t.Errorf("Bound hovered: underline %v, color %v; want the underline and red", s.Underline, s.TextColor)
	}
	id := tt.find("Bound")
	before := tt.e.n(id).style
	color.Notify() // the binding runs again, giving the same Hover
	tt.Frame()
	if after := tt.e.n(id).style; after != before {
		t.Errorf("the same Hover given again made style %d, not %d", after, before)
	}
	color.Set(blue)
	tt.Frame()
	if s := tt.e.style(id); !s.Underline || s.TextColor != blue {
		t.Errorf("Bound hovered once blue: underline %v, color %v; want the underline and blue", s.Underline, s.TextColor)
	}
}

// FocusVisible's style shows while the keyboard gave the element the
// focus, over Focused's, and not while a click did, as CSS's
// :focus-visible.
func TestFocusVisibleStyle(t *testing.T) {
	red, blue := style.RGB(255, 0, 0), style.RGB(0, 0, 255)
	var b Element
	tt := NewTester(func() {
		Column().Children(func() {
			Button("First")
			b = Button("Second").Style(style.Focused(style.Background(red)), style.FocusVisible(style.BorderColor(blue)))
		})
	}, 400, 300)
	id := b.node()
	if err := tt.Click("Second"); err != nil {
		t.Fatal(err)
	}
	if s := tt.e.style(id); s.Background != red || s.BorderColor == blue {
		t.Errorf("clicked: background %v, border %v; want Focused's red without FocusVisible's blue", s.Background, s.BorderColor)
	}
	tt.Key(0, KeyTab)
	tt.Key(Shift, KeyTab)
	if tt.e.focused != id {
		t.Fatal("Shift+Tab did not bring the focus back to Second")
	}
	if s := tt.e.style(id); s.Background != red || s.BorderColor != blue {
		t.Errorf("tabbed to: background %v, border %v; want Focused's red and FocusVisible's blue", s.Background, s.BorderColor)
	}
}

// A binding's changes show also where the one after it set nothing as the
// element was made, or what the first had set.
func TestLayerAfterThatChangesNothing(t *testing.T) {
	for name, after := range map[string]style.Attr{
		"a false When":          style.When(func() bool { return false }, style.Opacity(0.5)),
		"an empty Dynamic":      style.Dynamic(func() style.Attr { return style.Attr{} }),
		"a Dynamic of the same": style.Dynamic(func() style.Attr { return style.Width(10) }),
	} {
		t.Run(name, func(t *testing.T) {
			height := NewSignal(float32(20))
			var box Element
			tt := NewTester(func() {
				box = Box().Style(
					style.Dynamic(func() style.Attr { return style.Of(style.Width(10), style.Height(height.Get())) }),
					after,
				)
			}, 300, 200)
			tt.Frame()
			for _, want := range []float32{40, 30, 20} {
				height.Set(want)
				tt.Frame()
				if got := box.Bounds(); got.W != 10 || got.H != want {
					t.Fatalf("the box is %v by %v, want 10 by %v", got.W, got.H, want)
				}
			}
		})
	}
}
