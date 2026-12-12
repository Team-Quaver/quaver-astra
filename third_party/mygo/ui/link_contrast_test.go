package ui

import (
	"slices"
	"testing"

	"github.com/egoist/mygo/internal/scene"
	sty "github.com/egoist/mygo/style"
)

// A link is underlined at rest where the desktop asks for more contrast,
// not otherwise, and a style of the app's still wins.
func TestLinkUnderlinedInHighContrast(t *testing.T) {
	red := sty.RGB(255, 0, 0)
	tt := NewTester(func() {
		Column().Children(func() {
			Link("Plain", "https://example.com").Style(sty.DecorationColor(red))
			Link("Own", "https://example.com").Style(sty.DecorationColor(red), sty.Underline(false))
			RichText(func() {
				Text("Read ")
				Link("the guide", "https://example.com").Style(sty.DecorationColor(red))
			})
		})
	}, 300, 120)
	// underlined returns which links paint an underline: a fill in red
	// within the link's height.
	underlined := func() (got []string) {
		tt.Frame()
		for _, l := range []string{"Plain", "Own", "the guide"} {
			r, ok := tt.Find(l)
			if !ok {
				t.Fatalf("no %q", l)
			}
			for _, op := range tt.h.last.Ops {
				y := op.Rect.Y / tt.e.scale
				if op.Kind == scene.OpFill && op.Color == sceneColor(red) && y >= r.Y && y <= r.Y+r.H {
					got = append(got, l)
					break
				}
			}
		}
		return got
	}
	if got := underlined(); len(got) != 0 {
		t.Errorf("at rest, %q are underlined", got)
	}
	tt.SetPreferences(Preferences{HighContrast: true})
	if got := underlined(); !slices.Equal(got, []string{"Plain", "the guide"}) {
		t.Errorf("in high contrast, %q are underlined, want the plain link and the sentence's", got)
	}
	tt.SetPreferences(Preferences{})
	if got := underlined(); len(got) != 0 {
		t.Errorf("after high contrast, %q are underlined", got)
	}
}
