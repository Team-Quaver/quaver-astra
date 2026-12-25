package ui

import (
	"testing"

	"github.com/egoist/mygo/style"
)

// A split with no height of its own is as high as its taller pane at the
// width the pane has, from its first frame and as the window or the
// divider changes it.
func TestSplitContentHeight(t *testing.T) {
	const long = "a longer run of words that wraps in the pane it is in, over several lines"
	for _, c := range []struct {
		what  string
		make  func(size *Signal[float32], first, second func()) *SplitElement
		sizes []float32
		style []style.Attr
		set   func(sp *SplitElement)
	}{
		{"a split", Split, []float32{100, 50, 300, 100}, nil, nil},
		{"a wide split", Split, []float32{100, 50, 300, 100}, []style.Attr{style.Width(style.Fill)}, nil},
		{"with padding", Split, []float32{100, 50, 300}, []style.Attr{style.Padding(9)}, nil},
		{"by its second pane", Split, []float32{100, 50, 300}, nil, func(sp *SplitElement) { sp.Second() }},
		{"in percent", SplitPercent, []float32{20, 10, 50}, nil, nil},
		{"with a gap", Split, []float32{100, 50}, nil, func(sp *SplitElement) { sp.Gap(20) }},
		{"with limits of the room", Split, []float32{300, 50}, nil, func(sp *SplitElement) { sp.LimitsFunc(fifth) }},
		{"one above the other", SplitVertical, []float32{100, 50, 200}, nil, nil},
	} {
		collapsed := NewSignal(false)
		view := func(size *Signal[float32]) func() {
			return func() {
				Column().Style(style.Width(style.Fill), style.Align(style.Start)).Children(func() {
					sp := c.make(size, func() { Text(long).Label("a") }, func() { Text(long).Label("b") }).Collapsed(collapsed)
					sp.Element.Label("split").Style(c.style...)
					if c.set != nil {
						c.set(sp)
					}
					Text("below").Label("below")
				})
			}
		}
		size := NewSignal(c.sizes[0])
		width := float32(600)
		tt := NewTester(view(size), width, 600)
		check := func(when string) {
			t.Helper()
			tt.Frame()
			fresh := NewTester(view(NewSignal(size.Peek())), width, 600)
			fresh.Frame()
			sp, below := box(t, tt, "split"), box(t, tt, "below")
			if want := box(t, fresh, "split"); sp != want {
				t.Errorf("%s, %s: the split is at %v, want %v as a new one", c.what, when, sp, want)
			}
			if below.Y != sp.Y+sp.H {
				t.Errorf("%s, %s: what is below is at %v, want %v", c.what, when, below.Y, sp.Y+sp.H)
			}
			if c.what == "one above the other" {
				return
			}
			b := box(t, tt, "b")
			high := b.H
			if !collapsed.Peek() {
				high = max(high, box(t, tt, "a").H)
			}
			if want := high + 2*(b.Y-sp.Y); sp.H != want {
				t.Errorf("%s, %s: the split is %v high, want its taller pane's %v", c.what, when, sp.H, want)
			}
		}
		check("first")
		for _, w := range []float32{300, 600} {
			width = w
			tt.Resize(w, 600)
			check("resized")
		}
		for _, v := range c.sizes[1:] {
			size.Set(v)
			check("divided anew")
		}
		if c.what == "by its second pane" {
			continue
		}
		collapsed.Set(true)
		check("collapsed")
		collapsed.Set(false)
		check("shown again")
	}
}

// A split in a row aligned by baselines is at that of its first pane
// that shows.
func TestSplitBaseline(t *testing.T) {
	collapsed := NewSignal(false)
	tt := NewTester(func() {
		Row().Style(style.Align(style.Baseline)).Children(func() {
			Text("beside").Label("beside")
			Split(NewSignal[float32](100), func() { Text("a").Style(style.FontSize(40)).Label("a") }, func() { Text("b").Label("b") }).
				Collapsed(collapsed).Style(style.Width(300))
		})
	}, 600, 300)
	tt.Frame()
	if a, beside := box(t, tt, "a"), box(t, tt, "beside"); a.Y != 0 || beside.Y < 10 {
		t.Errorf("the first pane's text is at %v and the one beside at %v, want it lower, on the same baseline", a, beside)
	}
	collapsed.Set(true)
	tt.Frame()
	if b, beside := box(t, tt, "b"), box(t, tt, "beside"); b.Y != beside.Y {
		t.Errorf("collapsed, the pane's text is at %v and the one beside at %v, want one baseline", b, beside)
	}
}
