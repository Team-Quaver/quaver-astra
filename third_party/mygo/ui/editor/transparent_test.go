package editor

import (
	"fmt"
	"image"
	"strings"
	"testing"

	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

// near reports whether two pictures differ by at most by in any channel, and
// where they first do.
func near(a, b *image.RGBA, by int) (bool, image.Point) {
	for i := range a.Pix {
		if d := int(a.Pix[i]) - int(b.Pix[i]); d > by || d < -by {
			return false, image.Pt(i%a.Stride/4, i/a.Stride)
		}
	}
	return true, image.Point{}
}

// A Transparent theme shows what is behind an editor or a diff: over
// Background it looks as an opaque one does, and over another color that color
// comes through, the tinted lines included.
func TestThemeTransparent(t *testing.T) {
	const old, nw = "a\ngone\nchanged one\nb\nc\nd\n", "a\nchanged two\nb\nnew\nc\nd\n"
	for _, bg := range []style.Color{style.Hex("#ffffff"), style.Hex("#0d1117"), style.Hex("#f6f1e4")} {
		views := map[string]func(*Theme){
			"editor": func(theme *Theme) { View(&State{Buffer: NewBuffer(nw), Theme: theme}).Style(fillStyle) },
		}
		for name, d := range map[string]DiffState{
			"split": {}, "unified": {Layout: DiffUnified}, "connected": {Connectors: true},
		} {
			views[name] = func(theme *Theme) {
				state := &DiffState{Old: NewBuffer(old), New: NewBuffer(nw), Layout: d.Layout, Connectors: d.Connectors, Theme: theme,
					Flagged: []DiffFlag{{DiffNew, 3, 3}, {DiffNew, 5, 5}}}
				state.SetSelectedLines(DiffLineRange{Side: DiffNew, Start: 2, End: 3}, true)
				DiffView(state).Style(fillStyle)
			}
		}
		for name, view := range views {
			paint := func(behind style.Color, transparent bool) *image.RGBA {
				tt := newTester(func() {
					ui.Column().Style(fillStyle, style.Background(behind)).Children(func() {
						view(&Theme{Background: bg, Transparent: transparent})
					})
				}, 600, 200)
				tt.Frame()
				tt.Frame()
				return tt.Image()
			}
			opaque := paint(bg, false)
			if same, at := near(opaque, paint(bg, true), 3); !same {
				t.Errorf("%s on %v: transparent looks different over its own background at %v", name, bg, at)
			}
			red := style.Hex("#c02020")
			through := paint(red, true)
			if hidden, _ := near(paint(red, false), opaque, 0); !hidden {
				t.Errorf("%s: an opaque theme shows what is behind it", name)
			}
			kept := 0
			for i := 0; i < len(through.Pix); i += 4 {
				if through.Pix[i] == opaque.Pix[i] && through.Pix[i+1] == opaque.Pix[i+1] && through.Pix[i+2] == opaque.Pix[i+2] {
					kept++
				}
			}
			if share := float64(kept) / float64(len(through.Pix)/4); share > 0.1 {
				t.Errorf("%s on %v: %.0f%% of it hides what is behind", name, bg, share*100)
			}
		}
	}
}

// Turning Transparent on paints an editor shown already anew, including the
// bridge column of a connected split diff.
func TestThemeTransparentTurnsOn(t *testing.T) {
	d := &DiffState{Old: NewBuffer("a\nb\n"), New: NewBuffer("a\nc\n"), Connectors: true}
	red := style.Hex("#c02020")
	tt := newTester(func() {
		ui.Column().Style(fillStyle, style.Background(red)).Children(func() { DiffView(d).Style(fillStyle) })
	}, 400, 200)
	tt.Frame()
	at := func(x, y int) [3]uint8 {
		c := tt.Image().RGBAAt(x, y)
		return [3]uint8{c.R, c.G, c.B}
	}
	if got := at(100, 180); got == [3]uint8{0xc0, 0x20, 0x20} {
		t.Fatal("the red shows at first")
	}
	if got := at(200, 180); got == [3]uint8{0xc0, 0x20, 0x20} {
		t.Fatal("the red shows in the bridge at first")
	}
	d.Theme = &Theme{Transparent: true}
	d.Refresh()
	tt.Frame()
	if got := at(100, 180); got != [3]uint8{0xc0, 0x20, 0x20} {
		t.Fatalf("%x shows, not the red behind", got)
	}
	if got := at(200, 180); got != [3]uint8{0xc0, 0x20, 0x20} {
		t.Fatalf("%x shows in the bridge, not the red behind", got)
	}
}

// A Transparent theme with a clear Background still leaves the bridge unpainted
// and tints changed lines rather than filling them opaque, while separators
// match opaque rendering over Background and sticky headers stay filled.
func TestThemeTransparentExtras(t *testing.T) {
	red := style.Hex("#c02020")

	t.Run("clear background with connectors", func(t *testing.T) {
		const old, nw = "a\ngone\nchanged one\nb\nc\n", "a\nchanged two\nb\nnew\nc\n"
		tt := newTester(func() {
			ui.Column().Style(fillStyle, style.Background(red)).Children(func() {
				DiffView(&DiffState{
					Old:        NewBuffer(old),
					New:        NewBuffer(nw),
					Connectors: true,
					Theme:      &Theme{Background: style.Transparent, Transparent: true},
				}).Style(fillStyle)
			})
		}, 600, 200)
		tt.Frame()
		tt.Frame()
		img := tt.Image()
		if c := img.RGBAAt(300, 180); c.R != 0xc0 || c.G != 0x20 || c.B != 0x20 {
			t.Errorf("bridge pixel = %02x%02x%02x, want c02020", c.R, c.G, c.B)
		}
		if c := img.RGBAAt(450, 25); c.R < 0x80 {
			t.Errorf("changed line hides red behind it: %02x%02x%02x", c.R, c.G, c.B)
		}
	})

	t.Run("separators", func(t *testing.T) {
		var oldB, newB strings.Builder
		for i := range 30 {
			switch i {
			case 1:
				oldB.WriteString("old1\n")
				newB.WriteString("new1\n")
			case 25:
				oldB.WriteString("old25\n")
				newB.WriteString("new25\n")
			default:
				fmt.Fprintf(&oldB, "same line %d\n", i)
				fmt.Fprintf(&newB, "same line %d\n", i)
			}
		}
		for _, bg := range []style.Color{style.Hex("#ffffff"), style.Hex("#0d1117")} {
			paint := func(transparent bool) *image.RGBA {
				tt := newTester(func() {
					ui.Column().Style(fillStyle, style.Background(bg)).Children(func() {
						DiffView(&DiffState{
							Old:   NewBuffer(oldB.String()),
							New:   NewBuffer(newB.String()),
							Theme: &Theme{Background: bg, Transparent: transparent},
						}).Style(fillStyle)
					})
				}, 600, 300)
				tt.Frame()
				tt.Frame()
				return tt.Image()
			}
			if same, at := near(paint(false), paint(true), 3); !same {
				t.Errorf("separator on %v differs at %v", bg, at)
			}
		}
	})

	t.Run("sticky headers stay filled", func(t *testing.T) {
		var sb strings.Builder
		sb.WriteString("func outer() {\n")
		for i := range 40 {
			fmt.Fprintf(&sb, "\tline%d := %d\n", i, i)
		}
		sb.WriteString("}\n")
		buf := NewBuffer(sb.String())
		buf.SetLanguage(LanguageNamed("go"))
		bg := style.Hex("#ffffff")
		st := &State{Buffer: buf, Theme: &Theme{Background: bg, Transparent: true}}
		tt := newTester(func() {
			ui.Column().Style(fillStyle, style.Background(red)).Children(func() {
				View(st).Style(fillStyle)
			})
		}, 400, 200)
		tt.Frame()
		st.SetScrollY(200)
		tt.Frame()
		img := tt.Image()
		if top := img.RGBAAt(350, 5); top.R != 255 || top.G != 255 || top.B != 255 {
			t.Errorf("sticky header pixel = %02x%02x%02x, want ffffff", top.R, top.G, top.B)
		}
		if body := img.RGBAAt(350, 150); body.R != 0xc0 || body.G != 0x20 || body.B != 0x20 {
			t.Errorf("body pixel = %02x%02x%02x, want c02020", body.R, body.G, body.B)
		}
	})
}
