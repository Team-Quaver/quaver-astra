package ui

import (
	"runtime"
	"time"

	"github.com/egoist/mygo/style"
)

// Theme holds the colors and metrics of a window. Styles name its colors
// through style.Palette, so that they follow the theme the window shows;
// Resolve gives a color as the theme shows it. Components can associate
// their own values with derived themes using NewThemeKey.
type Theme struct {
	Dark bool
	// DisableAutoDimming keeps disabled elements at their opacity, which
	// otherwise show at half of it with what is inside them. An app that
	// sets it shows being disabled in styles of its own (s.Disabled);
	// input, focus and accessibility still follow the disabled state.
	DisableAutoDimming bool
	// DisabledOpacity is the share of their opacity disabled elements
	// show at, as a design system's disabled controls fade to 0.64: half
	// when zero or outside (0, 1].
	DisabledOpacity float32
	// Background fills the window.
	Background style.Color
	// Surface is the face of buttons, inputs and other controls;
	// SurfaceHover and SurfacePressed while hovered or pressed.
	Surface        style.Color
	SurfaceHover   style.Color
	SurfacePressed style.Color
	// Border outlines controls.
	Border style.Color
	// Text and TextMuted color text.
	Text      style.Color
	TextMuted style.Color
	// Accent colors primary buttons, checked controls and focus rings;
	// AccentText is text on it.
	Accent        style.Color
	AccentHover   style.Color
	AccentPressed style.Color
	AccentText    style.Color
	// InactiveAccent is what the accent fades to in a window not drawn
	// active (Context.WindowActive), as AppKit's controls turn gray:
	// checked boxes, filled bars and primary buttons, their hover and
	// press, and selections. The zero color keeps the accent.
	InactiveAccent style.Color
	Danger         style.Color
	Warning        style.Color
	Success        style.Color
	// Selection highlights selected text. Focus is the ring around the
	// control with the keyboard focus, FocusRingWidth DIPs wide (2 by
	// default; 0 is 2) and FocusRingOffset DIPs outside its edge (1 in
	// LightTheme and DarkTheme): 0 puts the ring on the edge, and a
	// negative offset inside it. Element.FocusRingOffset and
	// Element.FocusRingColor change them for one element.
	Selection       style.Color
	Focus           style.Color
	FocusRingWidth  float32
	FocusRingOffset float32
	// Scrollbar colors the thumbs of scroll bars, ScrollbarWidth DIPs
	// wide (0 is 6): the defaults of ScrollbarStyle, which overrides them
	// where it sets a field. It styles their tracks, hover and drag
	// colors, the width of their bars and thumbs, their corners and
	// shortest thumb.
	Scrollbar      style.Color
	ScrollbarWidth float32
	ScrollbarStyle ScrollbarStyle
	// BorderStrong outlines check boxes and radio buttons, which stand
	// out more than the borders of fields. The zero color is Border a
	// quarter of the way to Text.
	BorderStrong style.Color
	// Inverse fills tooltips and toasts, the theme turned over so that
	// they stand out from what they are over: dark in a light theme,
	// light in a dark one. InverseText is text on it. Left zero, they are
	// Text and Background.
	Inverse     style.Color
	InverseText style.Color
	// MenuHighlight fills the item highlighted in the menus drawn in the
	// window, their submenus and the options of selects and comboboxes,
	// and MenuHighlightText is text on it. Left zero, they are Accent and
	// AccentText, as the system's menus highlight in its accent; a theme
	// whose menus highlight as its rows hover sets them, as SurfaceHover
	// and Text.
	MenuHighlight     style.Color
	MenuHighlightText style.Color
	// Radius rounds the corners of the built-in controls in the theme: 6
	// in LightTheme and DarkTheme, which their corners are made for, so
	// that those rounder or squarer than a button's (a menu's 8, a
	// segment's 4) move with it, to no less than 0; a radius the app sets
	// on an element stays. FontSize sizes text, and Font is its family
	// ("" is the system's).
	Radius   float32
	FontSize float32
	Font     string
	// Spacing is the unit of room that Space measures in, to size the
	// paddings and gaps of an app's own elements in step: 4 by default,
	// 3 compact, 5 roomy; 0 is 4. The built-in widgets' paddings, gaps
	// and sizes, made for 4, scale with the window's theme's, as do the
	// base styles of an app's components (Element.BaseStyle).
	Spacing float32
	// TooltipDelay is how long the pointer rests on an element before its
	// tooltip shows: 0 is 0.6 seconds, and a negative delay shows it at
	// once.
	TooltipDelay time.Duration
	// TooltipWarm is for how long after a tooltip went the next one shows
	// at once, without the delay, as it does when the pointer comes
	// straight from an element whose tooltip shows: 0 is two thirds of
	// the delay. With a negative one the pointer rests on every element
	// for the whole delay, as suits the rows of a list, where Themed sets
	// it for them alone.
	TooltipWarm time.Duration

	// followed is what WithPreferences changed, nil where it has not.
	followed *followedTheme

	// extensions is shared by derived themes. Only ThemeKey.With
	// changes it, by copying, so Theme remains comparable.
	extensions *themeExtensions
}

// followedTheme is a theme before and after following the desktop's
// preferences.
type followedTheme struct {
	_        [0]func() // used by pointer, so there is no value equality to link
	from, to Theme
}

// token returns the theme's color of a token.
func (t *Theme) token(i int) style.Color {
	switch i {
	case 1:
		return t.Background
	case 2:
		return t.Surface
	case 3:
		return t.SurfaceHover
	case 4:
		return t.SurfacePressed
	case 5:
		return t.Border
	case 6:
		return t.Text
	case 7:
		return t.TextMuted
	case 8:
		return t.Accent
	case 9:
		return t.AccentHover
	case 10:
		return t.AccentPressed
	case 11:
		return t.AccentText
	case 12:
		return t.Danger
	case 13:
		return t.Warning
	case 14:
		return t.Success
	case 15:
		return t.Selection
	case 16:
		return t.Focus
	case 17:
		return t.Scrollbar
	case 18:
		if t.BorderStrong.IsSet() {
			return t.Resolve(t.BorderStrong)
		}
		return t.Resolve(t.Border).Mix(t.Resolve(t.Text), 0.25)
	case 19:
		if t.Inverse.IsSet() {
			return t.Resolve(t.Inverse)
		}
		return t.Resolve(t.Text)
	case 20:
		if t.InverseText.IsSet() {
			return t.Resolve(t.InverseText)
		}
		return t.Resolve(t.Background)
	case 21:
		if t.MenuHighlight.IsSet() {
			return t.MenuHighlight
		}
		return t.Accent
	case 22:
		if t.MenuHighlightText.IsSet() {
			return t.MenuHighlightText
		}
		return t.AccentText
	}
	return style.Color{}
}

// defaultFontSize is the size of the system's interface text.
func defaultFontSize() float32 {
	if runtime.GOOS == "darwin" {
		return 13
	}
	return 14
}

// LightTheme returns the theme of a light appearance.
func LightTheme() *Theme {
	return &Theme{
		Background:      style.Hex("#ffffff"),
		Surface:         style.Hex("#f4f4f5"),
		SurfaceHover:    style.Hex("#e9e9ec"),
		SurfacePressed:  style.Hex("#dddde1"),
		Border:          style.Hex("#d9d9de"),
		Text:            style.Hex("#18181b"),
		TextMuted:       style.Hex("#71717a"),
		Accent:          style.Hex("#2563eb"),
		AccentHover:     style.Hex("#1d4ed8"),
		AccentPressed:   style.Hex("#1e40af"),
		AccentText:      style.Hex("#ffffff"),
		InactiveAccent:  style.Hex("#71717a"),
		Danger:          style.Hex("#dc2626"),
		Warning:         style.Hex("#d97706"),
		Success:         style.Hex("#16a34a"),
		Selection:       style.RGBA(37, 99, 235, 0.25),
		Focus:           style.RGBA(37, 99, 235, 0.55),
		FocusRingWidth:  2,
		FocusRingOffset: 1,
		Scrollbar:       style.RGBA(0, 0, 0, 0.32),
		Radius:          6,
		FontSize:        defaultFontSize(),
		Spacing:         4,
	}
}

// DarkTheme returns the theme of a dark appearance.
func DarkTheme() *Theme {
	return &Theme{
		Dark:            true,
		Background:      style.Hex("#18181b"),
		Surface:         style.Hex("#27272a"),
		SurfaceHover:    style.Hex("#323236"),
		SurfacePressed:  style.Hex("#3c3c41"),
		Border:          style.Hex("#3f3f46"),
		Text:            style.Hex("#f4f4f5"),
		TextMuted:       style.Hex("#a1a1aa"),
		Accent:          style.Hex("#3b82f6"),
		AccentHover:     style.Hex("#60a5fa"),
		AccentPressed:   style.Hex("#2563eb"),
		AccentText:      style.Hex("#ffffff"),
		InactiveAccent:  style.Hex("#71717a"),
		Danger:          style.Hex("#ef4444"),
		Warning:         style.Hex("#f59e0b"),
		Success:         style.Hex("#22c55e"),
		Selection:       style.RGBA(59, 130, 246, 0.4),
		Focus:           style.RGBA(96, 165, 250, 0.6),
		FocusRingWidth:  2,
		FocusRingOffset: 1,
		Scrollbar:       style.RGBA(255, 255, 255, 0.35),
		Radius:          6,
		FontSize:        defaultFontSize(),
		Spacing:         4,
	}
}

// Space returns n units of the theme's Spacing, to size an app's own
// elements in step with one another:
//
//	t := ui.Current().Theme()
//	ui.Column().Style(s.Gap(t.Space(2)), s.Padding(t.Space(4)))
func (t *Theme) Space(n float32) float32 {
	s := t.Spacing
	if s <= 0 {
		s = 4
	}
	return n * s
}

// Rem returns n times the theme's FontSize, as CSS's rem, to size
// elements with the text.
func (t *Theme) Rem(n float32) float32 {
	if t.FontSize <= 0 {
		return n * defaultFontSize()
	}
	return n * t.FontSize
}

// WithAccent returns a copy of the theme in the accent a, as the default
// themes take the desktop's: AccentHover, AccentPressed, Selection and
// Focus are shades of a for the theme's appearance, lighter in the dark,
// and AccentText is white, or near black on an accent as light as
// yellow. An unset a keeps the theme's accent.
//
//	c.SetTheme(ui.DarkTheme().WithAccent(c.Preferences().Accent))
func (t *Theme) WithAccent(a style.Color) *Theme {
	u := *t
	if a.IsSet() {
		u.setAccent(t.Resolve(a))
	}
	return &u
}

// setAccent sets the accent a and its shades.
func (t *Theme) setAccent(a style.Color) {
	a.A = 255
	black, white := style.RGB(0, 0, 0), style.RGB(255, 255, 255)
	t.Accent = a
	if t.Dark {
		t.AccentHover, t.AccentPressed = a.Mix(white, 0.2), a.Mix(black, 0.15)
		t.Selection, t.Focus = a.Alpha(0.4), a.Mix(white, 0.2).Alpha(0.6)
	} else {
		t.AccentHover, t.AccentPressed = a.Mix(black, 0.12), a.Mix(black, 0.25)
		t.Selection, t.Focus = a.Alpha(0.25), a.Alpha(0.55)
	}
	// Text on the accent is near black where white would not stand out,
	// as on yellow.
	t.AccentText = white
	if l := (299*int(a.R) + 587*int(a.G) + 114*int(a.B)) / 1000; l > 165 {
		t.AccentText = style.RGB(24, 24, 27)
	}
}

// WithPreferences returns a copy of the theme following the desktop's
// settings p as the default themes do: in p's accent (WithAccent), with
// borders and secondary text stronger and the focus ring opaque under
// HighContrast, and FontSize TextScale times larger. A theme that
// followed them follows them again from what it was: the same settings
// twice change nothing, and settings turned off go back, keeping what was
// set since.
//
//	c.SetTheme(myTheme.WithPreferences(c.Preferences()))
func (t *Theme) WithPreferences(p Preferences) *Theme {
	from := *t
	if f := from.followed; f != nil {
		from.unfollow(f)
		from.followed = nil
	}
	u := from.follow(p)
	u.followed = &followedTheme{from: from, to: *u}
	return u
}

// unfollow puts back what following f changed, keeping what was set
// since. It covers each field follow changes.
func (t *Theme) unfollow(f *followedTheme) {
	back := func(c *style.Color, from, to style.Color) {
		if *c == to {
			*c = from
		}
	}
	back(&t.Accent, f.from.Accent, f.to.Accent)
	back(&t.AccentHover, f.from.AccentHover, f.to.AccentHover)
	back(&t.AccentPressed, f.from.AccentPressed, f.to.AccentPressed)
	back(&t.AccentText, f.from.AccentText, f.to.AccentText)
	back(&t.Selection, f.from.Selection, f.to.Selection)
	back(&t.Focus, f.from.Focus, f.to.Focus)
	back(&t.Border, f.from.Border, f.to.Border)
	back(&t.BorderStrong, f.from.BorderStrong, f.to.BorderStrong)
	back(&t.TextMuted, f.from.TextMuted, f.to.TextMuted)
	back(&t.Scrollbar, f.from.Scrollbar, f.to.Scrollbar)
	if t.FontSize == f.to.FontSize {
		t.FontSize = f.from.FontSize
	}
}

// follow returns a copy of the theme following p.
func (t *Theme) follow(p Preferences) *Theme {
	u := t.WithAccent(p.Accent)
	if p.HighContrast {
		text := t.Resolve(t.Text)
		u.Border = t.Resolve(t.Border).Mix(text, 0.45)
		u.BorderStrong = t.Resolve(style.Palette.BorderStrong).Mix(text, 0.45)
		u.TextMuted = t.Resolve(t.TextMuted).Mix(text, 0.4)
		u.Focus.A = 255
		u.Scrollbar = t.Resolve(t.Scrollbar).Alpha(1.6)
	}
	if s := p.TextScale; s > 0 && s != 1 {
		u.FontSize *= s
	}
	return u
}

// disabledOpacity returns the share of their opacity disabled elements
// show at (DisabledOpacity).
func (t *Theme) disabledOpacity() float32 {
	if o := t.DisabledOpacity; o > 0 && o <= 1 {
		return o
	}
	return 0.5
}
