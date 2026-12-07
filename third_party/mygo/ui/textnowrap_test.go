package ui

import (
	"testing"

	"github.com/egoist/mygo/style"
)

// A text that does not wrap, centered or at its end, or cut, lays out
// anew as its width changes: it shows as one laid out at that width.
func TestNoWrapTextFollowsItsWidth(t *testing.T) {
	cases := map[string]style.Attr{
		"center": style.Of(style.NoWrap(true), style.TextAlign(style.Center)),
		"end":    style.Of(style.NoWrap(true), style.TextAlign(style.End)),
		"cut":    style.Of(style.NoWrap(true), style.MaxLines(1)),
	}
	for name, ts := range cases {
		t.Run(name, func(t *testing.T) {
			view := func(w *Signal[float32]) func() {
				return func() {
					Column().Style(style.Width(style.Fill), style.Height(style.Fill), style.Background(gWhite), style.Align(style.Start)).Children(func() {
						Box().Style(style.Dynamic(func() style.Attr { return style.Width(w.Get()) })).Children(func() {
							Text("Hello there, a long line").Style(ts, style.Width(style.Fill))
						})
					})
				}
			}
			w := NewSignal[float32](280)
			tt := NewTester(view(w), 300, 60)
			w.Set(90)
			tt.Frame()
			w.Set(220)
			tt.Frame()
			want := NewTester(view(NewSignal[float32](220)), 300, 60).Image()
			if d := sameImage(tt.Image(), want); d != "" {
				t.Errorf("resized, the text shows as laid out at another width: %s", d)
			}
		})
	}
}
