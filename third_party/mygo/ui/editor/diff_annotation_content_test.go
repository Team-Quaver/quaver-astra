package editor

import (
	"testing"

	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

// What an annotation holds may change on its own, as a writing box changing
// from one editor to another: the frame after the change shows it, without
// anything having the whole viewer laid out.
func TestDiffAnnotationLaysOutContentThatChanges(t *testing.T) {
	for name, layout := range map[string]DiffLayout{"unified": DiffUnified, "split": DiffSplit} {
		t.Run(name, func(t *testing.T) {
			second := ui.NewSignal(false)
			d := &DiffState{
				Layout:      layout,
				Old:         NewBuffer("one\ntwo\nthree\n"),
				New:         NewBuffer("one\nchanged\nthree\n"),
				Annotations: []DiffAnnotation{{Side: DiffNew, Line: 1, Height: 120, Key: "box"}},
			}
			painted := map[bool]ui.Rect{}
			d.RenderAnnotation = func(DiffAnnotation) {
				ui.Column().Style(style.Width(style.Fill)).Children(func() {
					ui.DynamicOn(second.Get, func(on bool) {
						ui.Box().Style(style.Width(style.Fill), style.Height(40)).
							Draw(func(_ *ui.Painter, r ui.Rect) { painted[on] = r })
					})
				})
			}
			tt := newTester(func() { DiffView(d).Style(fillStyle) }, 700, 400)
			tt.Frame()
			tt.Frame()
			first := painted[false]
			if first.W <= 0 || first.H != 40 {
				t.Fatalf("the first content is painted at %+v", first)
			}
			for _, to := range []bool{true, false} {
				clear(painted)
				second.Set(to)
				// Not tt.Frame, which refreshes the viewer before each frame.
				tt.Tester.Frame()
				if got := painted[to]; got != first {
					t.Fatalf("content changed to %v is painted at %+v, want %+v", to, got, first)
				}
			}
		})
	}
}
