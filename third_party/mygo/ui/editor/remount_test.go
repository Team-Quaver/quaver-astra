package editor

import (
	"image"
	"testing"

	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

// inkOf counts the pixels of img unlike its bottom right corner's.
func inkOf(img *image.RGBA) int {
	n, b := 0, img.Bounds()
	bg := img.RGBAAt(b.Max.X-2, b.Max.Y-2)
	for y := b.Min.Y; y < b.Max.Y; y++ {
		for x := b.Min.X; x < b.Max.X; x++ {
			if img.RGBAAt(x, y) != bg {
				n++
			}
		}
	}
	return n
}

func TestEditorFirstFrameScale(t *testing.T) {
	st := &State{Buffer: NewBuffer("one\ntwo")}
	show := ui.NewSignal(false)
	tt := ui.NewTester(func() {
		ui.Show(show, func() { View(st).Style(fillStyle) })
	}, 400, 200)
	defer tt.Close()
	tt.SetScale(2)
	show.Set(true)
	tt.Frame()
	if top := st.LineTop(1); top != 19.5 {
		t.Fatalf("second line at %v on the first frame at scale 2, want 19.5", top)
	}
}

// An editor a Dynamic makes again of the same State paints its lines: the
// old one's cleanup, run after the new one is made, leaves it (#3081).
func TestViewMadeAgainByDynamic(t *testing.T) {
	for _, keyed := range []bool{false, true} {
		st := &State{Buffer: NewBuffer("hello world\nsecond line\nthird\n")}
		gen := ui.NewSignal(0)
		tt := ui.NewTester(func() {
			ui.Column().Style(style.Width(style.Fill), style.Height(style.Fill)).Children(func() {
				if keyed {
					ui.DynamicOn(gen.Get, func(int) {
						View(st).Style(style.Grow(1), style.Width(style.Fill))
					})
					return
				}
				ui.Dynamic(func() {
					gen.Get()
					View(st).Style(style.Grow(1), style.Width(style.Fill))
				})
			})
		}, 400, 300)
		tt.Frame()
		tt.Frame()
		before := inkOf(tt.Image())
		if before == 0 {
			t.Fatal("no text painted")
		}
		for i := 1; i <= 2; i++ {
			gen.Set(i)
			tt.Frame()
			tt.Frame()
			if after := inkOf(tt.Image()); after != before {
				t.Errorf("keyed %v, run %d: %d pixels of text, %d at first", keyed, i, after, before)
			}
		}
		// It still follows its buffer's edits, from the one watch the
		// last editor made.
		st.Buffer.Set("hello world, again\nsecond line\nthird\n")
		tt.Frame()
		tt.Frame()
		if got := len(st.Buffer.wake); got != 1 {
			t.Errorf("keyed %v: %d watches of the buffer, want 1", keyed, got)
		}
		if after := inkOf(tt.Image()); after <= before {
			t.Errorf("keyed %v: the edit painted %d pixels, %d before it", keyed, after, before)
		}
		tt.Close()
	}
}

// So does a diff viewer, in either layout, and as its layout changes.
func TestDiffViewMadeAgainByDynamic(t *testing.T) {
	d := &DiffState{Old: NewBuffer("one\ntwo\nthree\n"), New: NewBuffer("one\n2\nthree\nfour\n")}
	gen := ui.NewSignal(0)
	tt := ui.NewTester(func() {
		ui.Column().Style(style.Width(style.Fill), style.Height(style.Fill)).Children(func() {
			ui.Dynamic(func() {
				gen.Get()
				DiffView(d).Style(style.Grow(1), style.Width(style.Fill))
			})
		})
	}, 500, 300)
	defer tt.Close()
	inks := map[DiffLayout]int{}
	for i, layout := range []DiffLayout{DiffSplit, DiffSplit, DiffUnified, DiffUnified, DiffSplit} {
		d.Layout = layout
		gen.Set(i)
		tt.Frame()
		tt.Frame()
		n := inkOf(tt.Image())
		if want, ok := inks[layout]; !ok {
			if n == 0 {
				t.Fatalf("run %d: nothing painted", i)
			}
			inks[layout] = n
		} else if n != want {
			t.Errorf("run %d, layout %v: %d pixels painted, %d at first", i, layout, n, want)
		}
		if got := len(d.New.wake); got != 2 {
			// The diff's own and its new side's editor's.
			t.Errorf("run %d: %d watches of the new text, want 2", i, got)
		}
		if got, want := len(d.Old.wake), map[DiffLayout]int{DiffSplit: 2, DiffUnified: 1}[layout]; got != want {
			// The diff's own, and its old side's editor's in a split view.
			t.Errorf("run %d, layout %v: %d watches of the old text, want %d", i, layout, got, want)
		}
	}
}

// The find bar opens with the query it took from the selection selected,
// so typing replaces it (#3082).
func TestFindSelectsQuery(t *testing.T) {
	for _, c := range []struct {
		text     string
		from, to int
	}{
		{"foo bar foo\n", 0, 3}, // the selection
		{"foo bar foo\n", 1, 1}, // the word at the caret
		{"naïve one\n", 0, 6},   // a word of a rune of two bytes
	} {
		st := &State{Buffer: NewBuffer(c.text)}
		tt := ui.NewTester(func() {
			View(st).Style(style.Width(style.Fill), style.Height(style.Fill))
		}, 500, 300)
		tt.Frame()
		tt.ClickAt(ui.Point{X: 200, Y: 150})
		tt.Frame()
		st.Select(c.from, c.to)
		tt.Frame()
		st.Run(Find)
		tt.Frame()
		tt.Frame()
		tt.Type("bar")
		tt.Frame()
		if got := st.FindQuery().Text; got != "bar" {
			t.Errorf("selecting %d to %d of %q: query %q, want %q", c.from, c.to, c.text, got, "bar")
		}
		tt.Close()
	}
}
