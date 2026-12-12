package editor

import (
	"bytes"
	"image/color"
	"strings"
	"testing"

	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

// diffTexts are a text of 40 lines and the same with a line changed
// and one deleted, whose diff starts with a separator of the lines
// before them.
func diffTexts() (old, nw string) {
	var o, n strings.Builder
	for i := range 40 {
		o.WriteString("same line\n")
		switch i {
		case 20:
			n.WriteString("changed line\n")
		case 30:
		default:
			n.WriteString("same line\n")
		}
	}
	return o.String(), n.String()
}

// A theme of LightDark colors paints a diff as the same theme of its
// side's plain colors in each appearance: the separators' bars, the
// changed lines and their gutters, which the viewer mixes from the
// theme's colors, included (#3208).
func TestDiffAdaptiveTheme(t *testing.T) {
	old, nw := diffTexts()
	light := Theme{Background: style.RGB(255, 255, 255), Text: style.RGB(20, 20, 20), Added: style.Hex("#1a7f37"), Deleted: style.Hex("#cf222e"), Modified: style.Hex("#0969da")}
	dark := Theme{Background: style.RGB(10, 10, 12), Text: style.RGB(240, 240, 240), Added: style.Hex("#3fb950"), Deleted: style.Hex("#f85149"), Modified: style.Hex("#58a6ff")}
	adaptive := Theme{
		Background: style.LightDark(light.Background, dark.Background),
		Text:       style.LightDark(light.Text, dark.Text),
		Added:      style.LightDark(light.Added, dark.Added),
		Deleted:    style.LightDark(light.Deleted, dark.Deleted),
		Modified:   style.LightDark(light.Modified, dark.Modified),
	}
	frame := func(th *Theme, dark bool, layout DiffLayout) []byte {
		d := &DiffState{Layout: layout, Old: NewBuffer(old), New: NewBuffer(nw), Theme: th}
		tt := ui.NewTester(func() {
			DiffView(d).Style(fillStyle).Label("Diff")
		}, 600, 900)
		tt.SetDark(dark)
		tt.Frame()
		return tt.Image().Pix
	}
	for _, layout := range []DiffLayout{DiffUnified, DiffSplit} {
		for _, isDark := range []bool{false, true} {
			plain := &light
			if isDark {
				plain = &dark
			}
			if !bytes.Equal(frame(&adaptive, isDark, layout), frame(plain, isDark, layout)) {
				t.Errorf("layout %v, dark %v: the LightDark theme paints other pixels than its side's colors", layout, isDark)
			}
		}
	}
}

// The separators' bars follow the window's theme as it changes, as the
// lines do, though the change only paints the window again.
func TestDiffSeparatorFollowsTheme(t *testing.T) {
	old, nw := diffTexts()
	d := &DiffState{Layout: DiffUnified, Old: NewBuffer(old), New: NewBuffer(nw)}
	tt := ui.NewTester(func() {
		DiffView(d).Style(fillStyle).Label("Diff")
	}, 600, 900)
	tt.Frame()
	bar := func(th *ui.Theme) color.RGBA {
		c := mixLab(th.Background, th.Text, 0.06)
		return color.RGBA{c.R, c.G, c.B, 255}
	}
	// A point of the bar of the first separator, past its text.
	at := func() color.RGBA { return tt.Image().RGBAAt(500, 16) }
	if got, want := at(), bar(ui.LightTheme()); got != want {
		t.Fatalf("light: bar %v, want %v", got, want)
	}
	tt.SetDark(true)
	if got, want := at(), bar(ui.DarkTheme()); got != want {
		t.Fatalf("dark: bar %v, want %v", got, want)
	}
	tt.SetDark(false)
	if got, want := at(), bar(ui.LightTheme()); got != want {
		t.Fatalf("light again: bar %v, want %v", got, want)
	}
}
