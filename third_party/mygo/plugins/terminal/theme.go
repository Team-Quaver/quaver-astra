package terminal

import (
	"github.com/egoist/mygo/plugins/terminal/internal/vt"
	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

// Theme is the colors of a terminal, which programs may change (OSC 4,
// 10, 11, 12) until the terminal resets. GhosttyTheme returns Ghostty's
// themes.
type Theme struct {
	Foreground, Background style.Color
	// Cursor colors the cursor, its alpha too: the foreground when zero.
	// CursorText colors the text under a block cursor: the background
	// when zero.
	Cursor, CursorText style.Color
	// Selection highlights the selected text: the foreground, a third
	// opaque, when zero. SelectionText colors the selected text: its own
	// colors when zero.
	Selection, SelectionText style.Color
	// Search highlights the matches of a search (Terminal.Search) and
	// SearchText colors their text, as Ghostty's search-background and
	// search-foreground; SearchSelected and SearchSelectedText the selected
	// match, as search-selected-background and search-selected-foreground.
	// Ghostty's colors when zero: a light amber and a light orange, under
	// black text.
	Search, SearchText, SearchSelected, SearchSelectedText style.Color
	// Palette holds the 16 colors of programs: black, red, green, yellow,
	// blue, magenta, cyan and white, then their bright kinds.
	Palette [16]style.Color
}

// DarkTheme returns the colors of terminals in dark windows: the window's
// background and text, with Visual Studio Code's palette.
func DarkTheme() *Theme {
	ut := ui.DarkTheme()
	return &Theme{
		Foreground: ut.Text, Background: ut.Background,
		Palette: [16]style.Color{
			style.Hex("#000000"), style.Hex("#cd3131"), style.Hex("#0dbc79"), style.Hex("#e5e510"),
			style.Hex("#2472c8"), style.Hex("#bc3fbc"), style.Hex("#11a8cd"), style.Hex("#e5e5e5"),
			style.Hex("#666666"), style.Hex("#f14c4c"), style.Hex("#23d18b"), style.Hex("#f5f543"),
			style.Hex("#3b8eea"), style.Hex("#d670d6"), style.Hex("#29b8db"), style.Hex("#ffffff"),
		},
	}
}

// LightTheme returns the colors of terminals in light windows: the
// window's background and text, with Visual Studio Code's palette.
func LightTheme() *Theme {
	ut := ui.LightTheme()
	return &Theme{
		Foreground: ut.Text, Background: ut.Background,
		Palette: [16]style.Color{
			style.Hex("#000000"), style.Hex("#cd3131"), style.Hex("#00bc00"), style.Hex("#949800"),
			style.Hex("#0451a5"), style.Hex("#bc05bc"), style.Hex("#0598bc"), style.Hex("#555555"),
			style.Hex("#666666"), style.Hex("#cd3131"), style.Hex("#14ce14"), style.Hex("#b5ba00"),
			style.Hex("#0451a5"), style.Hex("#bc05bc"), style.Hex("#0598bc"), style.Hex("#a5a5a5"),
		},
	}
}

var themes = [2]*Theme{LightTheme(), DarkTheme()}

func defaultTheme(dark bool) *Theme {
	if dark {
		return themes[1]
	}
	return themes[0]
}

// dark reports whether the theme's background is dark.
func (th *Theme) dark() bool {
	b := th.Background
	return 299*int(b.R)+587*int(b.G)+114*int(b.B) < 128*1000
}

// palette returns the 256 colors of the theme: its 16, the 6×6×6 cube and
// the 24 grays of xterm.
func (th *Theme) palette() *[256]vt.RGB {
	var p [256]vt.RGB
	for i, c := range th.Palette {
		p[i] = rgb(c)
	}
	levels := [6]uint8{0, 95, 135, 175, 215, 255}
	for i := range 216 {
		p[16+i] = vt.RGB{R: levels[i/36], G: levels[i/6%6], B: levels[i%6]}
	}
	for i := range 24 {
		v := uint8(8 + 10*i)
		p[232+i] = vt.RGB{R: v, G: v, B: v}
	}
	return &p
}

// apply makes the theme the terminal's defaults.
func (th *Theme) apply(t *vt.Terminal) {
	var cursor *vt.RGB
	if th.Cursor.A > 0 {
		c := rgb(th.Cursor)
		cursor = &c
	}
	t.SetColors(rgb(th.Foreground), rgb(th.Background), cursor, th.palette())
}

func rgb(c style.Color) vt.RGB { return vt.RGB{R: c.R, G: c.G, B: c.B} }

func color(c vt.RGB) style.Color { return style.RGB(c.R, c.G, c.B) }
