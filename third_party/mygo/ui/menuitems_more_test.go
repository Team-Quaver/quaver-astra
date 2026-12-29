package ui

import (
	"fmt"
	"image/color"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/egoist/mygo/internal/platform"
	"github.com/egoist/mygo/style"
)

// itemsMenu is an area with a menu drawn in the window that build fills,
// in theme.
func itemsMenu(theme **Theme, build func(m *Menu)) func() {
	return func() {
		Box().Style(style.Width(style.Fill), style.Height(style.Fill)).Label("Area").PopoverMenu(build)
		if theme != nil && *theme != nil {
			Current().SetTheme(*theme)
		}
	}
}

// shownText is where the text s shows, rather than an element labeled s.
func shownText(t *testing.T, tt *Tester, s string) Rect {
	t.Helper()
	for _, id := range tt.findAll(s) {
		if k := tt.e.n(id).kind; k == kindText || k == kindRun {
			return tt.e.windowRect(tt.e.shownBox(id))
		}
	}
	t.Fatalf("no text %q: %q", s, shownTexts(tt))
	return Rect{}
}

// ink is the color of the pixel of text s that contrasts most with the
// menu's panel beside it: the color the text is drawn in.
func ink(t *testing.T, tt *Tester, s string) style.Color {
	t.Helper()
	r := shownText(t, tt, s)
	img := tt.Image()
	sc := float32(img.Bounds().Dx()) / tt.e.n(tt.e.root).w
	p := img.RGBAAt(int((r.X-3)*sc), int((r.Y+r.H/2)*sc))
	bg := style.RGB(p.R, p.G, p.B)
	best, ratio := bg, 1.0
	for y := int(r.Y * sc); y <= int((r.Y+r.H)*sc); y++ {
		for x := int(r.X * sc); x <= int((r.X+r.W)*sc); x++ {
			p := img.RGBAAt(x, y)
			c := style.RGB(p.R, p.G, p.B)
			if k := contrastRatio(c, bg); k > ratio {
				best, ratio = c, k
			}
		}
	}
	return best
}

func sameRGB(a, b style.Color) bool {
	return absDiff(a.R, b.R) <= 2 && absDiff(a.G, b.G) <= 2 && absDiff(a.B, b.B) <= 2
}

// TestMenuItemDanger: a Danger item is in the theme's Danger color, and
// on the highlight in its text color where red is not legible on it.
func TestMenuItemDanger(t *testing.T) {
	var chose []string
	var theme *Theme
	tt := NewTester(itemsMenu(&theme, func(m *Menu) {
		m.Item("Rename").OnClick(func() { chose = append(chose, "Rename") })
		m.Item("Delete…").Danger().OnClick(func() { chose = append(chose, "Delete") })
		m.Item("Erase").Danger().Disabled(true)
	}), 400, 300)
	tt.RightClickAt(Point{20, 20})
	tt.Advance(time.Second)
	th := tt.e.theme
	res := th.Resolve
	if c := ink(t, tt, "Delete…"); !sameRGB(c, res(style.Palette.Danger)) {
		t.Errorf("Delete… in %v, not the theme's Danger %v", c, res(style.Palette.Danger))
	}
	if c := ink(t, tt, "Rename"); !sameRGB(c, res(style.Palette.Text)) {
		t.Errorf("Rename in %v, not the theme's Text %v", c, res(style.Palette.Text))
	}
	if c := ink(t, tt, "Erase"); !sameRGB(c, res(style.Palette.TextMuted)) {
		t.Errorf("Erase, disabled, in %v, not TextMuted %v", c, res(style.Palette.TextMuted))
	}
	// Highlighted, it takes the highlight's text, as red is not legible
	// on the theme's blue.
	tt.Hover("Delete…")
	if c := ink(t, tt, "Delete…"); !sameRGB(c, res(style.Palette.AccentText)) {
		t.Errorf("Delete…, highlighted, in %v, not AccentText %v", c, res(style.Palette.AccentText))
	}
	// On a highlight it is legible on, it keeps the Danger color.
	pale := *th
	pale.Accent, pale.AccentText, pale.Danger = style.Hex("#e4e4e7"), style.Hex("#18181b"), style.Hex("#991b1b")
	theme = &pale
	tt.Key(0, KeyEscape)
	tt = NewTester(itemsMenu(&theme, func(m *Menu) {
		m.Item("Rename")
		m.Item("Delete…").Danger().OnClick(func() { chose = append(chose, "Delete") })
	}), 400, 300)
	tt.RightClickAt(Point{20, 20})
	tt.Advance(time.Second)
	tt.Hover("Delete…")
	if c := ink(t, tt, "Delete…"); !sameRGB(c, pale.Danger) {
		t.Errorf("Delete… on a pale highlight in %v, not Danger %v", c, pale.Danger)
	}
	tt.Click("Delete…")
	if !slices.Equal(chose, []string{"Delete"}) {
		t.Errorf("chose %q", chose)
	}
}

// TestMenuItemMutedOnHighlight: the muted text of the item highlighted,
// its subtitle, trailing text and keys, takes the highlight's text on the
// themes' saturated highlights, which TextMuted is not legible on, and
// stays TextMuted on a pale one (#2937).
func TestMenuItemMutedOnHighlight(t *testing.T) {
	paleOf := func(th *Theme) *Theme {
		p := *th
		p.Accent, p.AccentText = p.Background.Mix(p.Text, 0.10), p.Text
		return &p
	}
	keys := shortcutText(Cmd, KeyB)
	for _, tc := range []struct {
		name  string
		theme *Theme
		muted func(*Theme) style.Color
	}{
		{"light", LightTheme(), func(th *Theme) style.Color { return th.AccentText }},
		{"dark", DarkTheme(), func(th *Theme) style.Color { return th.AccentText }},
		{"pale", paleOf(LightTheme()), func(th *Theme) style.Color { return th.TextMuted }},
		{"dark pale", paleOf(DarkTheme()), func(th *Theme) style.Color { return th.TextMuted }},
	} {
		t.Run(tc.name, func(t *testing.T) {
			theme := tc.theme
			tt := NewTester(itemsMenu(&theme, func(m *Menu) {
				m.Item("Back Up Now").Subtitle("Last run: 3 minutes ago").Trailing("2.4 MB").Shortcut(Cmd, KeyB)
			}), 400, 300)
			tt.RightClickAt(Point{20, 20})
			tt.Advance(time.Second)
			tt.Hover("Back Up Now")
			if c := ink(t, tt, "Back Up Now"); !sameRGB(c, theme.AccentText) {
				t.Errorf("the label in %v, not AccentText %v", c, theme.AccentText)
			}
			want := tc.muted(theme)
			for _, s := range []string{"Last run: 3 minutes ago", "2.4 MB", keys} {
				if c := ink(t, tt, s); !sameRGB(c, want) {
					t.Errorf("%s in %v, not %v", s, c, want)
				}
			}
		})
	}
}

// rowFill is the color of the row behind the text s shows as.
func rowFill(t *testing.T, tt *Tester, s string) style.Color {
	t.Helper()
	r := shownText(t, tt, s)
	img := tt.Image()
	sc := float32(img.Bounds().Dx()) / tt.e.n(tt.e.root).w
	p := img.RGBAAt(int((r.X-3)*sc), int((r.Y+r.H/2)*sc))
	return style.RGB(p.R, p.G, p.B)
}

// TestMenuHighlightOfTheTheme: a theme's MenuHighlight and
// MenuHighlightText highlight the items of its drawn menus in place of
// its accent, colors of the Palette among them, and the Danger color
// and the muted text of the item highlighted are kept by whether they
// are legible on them; left zero, the highlight is the accent.
func TestMenuHighlightOfTheTheme(t *testing.T) {
	build := func(m *Menu) {
		m.Item("Back Up Now").Subtitle("Last run: 3 minutes ago")
		m.Item("Delete…").Danger()
	}
	open := func(theme *Theme) *Tester {
		tt := NewTester(itemsMenu(&theme, build), 400, 300)
		tt.RightClickAt(Point{20, 20})
		tt.Advance(time.Second)
		return tt
	}
	for _, base := range []*Theme{LightTheme(), DarkTheme()} {
		tt := open(base)
		res := tt.e.theme.Resolve
		tt.Hover("Back Up Now")
		if c := rowFill(t, tt, "Back Up Now"); !sameRGB(c, res(style.Palette.Accent)) {
			t.Errorf("dark %v: the highlight left zero is %v, not Accent %v", base.Dark, c, res(style.Palette.Accent))
		}
		th := *base
		th.MenuHighlight, th.MenuHighlightText = style.Palette.SurfaceHover, style.Palette.Text
		tt = open(&th)
		res = tt.e.theme.Resolve
		tt.Hover("Back Up Now")
		if c := rowFill(t, tt, "Back Up Now"); !sameRGB(c, res(style.Palette.SurfaceHover)) {
			t.Errorf("dark %v: the highlight is %v, not SurfaceHover %v", base.Dark, c, res(style.Palette.SurfaceHover))
		}
		if c := ink(t, tt, "Back Up Now"); !sameRGB(c, res(style.Palette.Text)) {
			t.Errorf("dark %v: the label on the highlight in %v, not Text %v", base.Dark, c, res(style.Palette.Text))
		}
	}
	// Red and muted text legible on a pale highlight keep their colors,
	// though they would not be on the theme's blue accent.
	pale := *LightTheme()
	pale.MenuHighlight, pale.MenuHighlightText, pale.Danger = style.Hex("#e4e4e7"), style.Hex("#18181b"), style.Hex("#991b1b")
	tt := open(&pale)
	tt.Hover("Back Up Now")
	if c := ink(t, tt, "Last run: 3 minutes ago"); !sameRGB(c, pale.TextMuted) {
		t.Errorf("the subtitle on a pale highlight in %v, not TextMuted %v", c, pale.TextMuted)
	}
	tt.Hover("Delete…")
	if c := ink(t, tt, "Delete…"); !sameRGB(c, pale.Danger) {
		t.Errorf("Delete… on a pale highlight in %v, not Danger %v", c, pale.Danger)
	}
}

// TestMenuItemDisabledInk: a disabled item, its label and its shortcut,
// is drawn in TextMuted, not faded further, in both themes.
func TestMenuItemDisabledInk(t *testing.T) {
	for _, dark := range []bool{false, true} {
		tt := NewTester(itemsMenu(nil, func(m *Menu) {
			m.Item("Redo").Shortcut(Ctrl, KeyY).Disabled(true)
			m.Item("Cut").Shortcut(Ctrl, KeyX)
		}), 400, 300)
		if dark {
			tt.SetDark(true)
		}
		tt.RightClickAt(Point{20, 20})
		tt.Advance(time.Second)
		res := tt.e.theme.Resolve
		for _, s := range []string{"Redo", shortcutText(Ctrl, KeyY)} {
			if c := ink(t, tt, s); !sameRGB(c, res(style.Palette.TextMuted)) {
				t.Errorf("dark=%v: %s, disabled, at most %v, not TextMuted %v", dark, s, c, res(style.Palette.TextMuted))
			}
		}
		if c := ink(t, tt, "Cut"); !sameRGB(c, res(style.Palette.Text)) {
			t.Errorf("dark=%v: Cut at most %v, not Text %v", dark, c, res(style.Palette.Text))
		}
	}
}

// TestMenuItemSubtitleAndTrailing: the subtitle is a smaller line under
// the label in TextMuted, the trailing text between the label and the
// shortcut, and assistive technology reads both, and the tooltip, as the
// item's description.
func TestMenuItemSubtitleAndTrailing(t *testing.T) {
	var chose []string
	tt := NewTester(itemsMenu(nil, func(m *Menu) {
		m.Item("Back Up Now").Subtitle("Last run: 3 minutes ago").Tooltip("Copies new files").OnClick(func() { chose = append(chose, "Back Up") })
		m.Item("Image.png").Trailing("2.4 MB").Shortcut(Cmd, KeyO)
	}), 400, 300)
	tt.RightClickAt(Point{20, 20})
	tt.Advance(time.Second)
	label, sub := shownText(t, tt, "Back Up Now"), shownText(t, tt, "Last run: 3 minutes ago")
	if sub.Y < label.Y+label.H-1 || sub.X != label.X {
		t.Errorf("the subtitle at %+v is not a line under the label at %+v", sub, label)
	}
	th := tt.e.theme
	if size := tt.e.style(tt.find("Last run: 3 minutes ago")).FontSize; !(size > 0 && size < th.FontSize) {
		t.Errorf("the subtitle in a font of size %v, not smaller than the label's %v", size, th.FontSize)
	}
	if c := ink(t, tt, "Last run: 3 minutes ago"); !sameRGB(c, th.Resolve(style.Palette.TextMuted)) {
		t.Errorf("the subtitle in %v, not TextMuted", c)
	}
	name, size, keys := shownText(t, tt, "Image.png"), shownText(t, tt, "2.4 MB"), shownText(t, tt, shortcutText(Cmd, KeyO))
	if size.X <= name.X+name.W || size.X+size.W > keys.X {
		t.Errorf("the trailing text at %+v is not between the label at %+v and the shortcut at %+v", size, name, keys)
	}
	if n, ok := accessNodeOf(tt, "Back Up Now"); !ok || n.Role != platform.RoleMenuItem || n.Description != "Last run: 3 minutes ago\nCopies new files" {
		t.Errorf("Back Up Now: %+v", n)
	}
	if n, ok := accessNodeOf(tt, "Image.png"); !ok || n.Description != "2.4 MB" {
		t.Errorf("Image.png: description %q", n.Description)
	}
	tt.Click("Last run: 3 minutes ago")
	if !slices.Equal(chose, []string{"Back Up"}) {
		t.Errorf("clicking the subtitle chose %q", chose)
	}
}

// TestMenuItemSubtitleInTheSystemsMenu: the system's menu has the
// subtitle, and the label of an item with Content.
func TestMenuItemSubtitleInTheSystemsMenu(t *testing.T) {
	tt := NewTester(func() {
		Box().Style(style.Width(300), style.Height(200)).Label("Files").ContextMenu(func(m *Menu) {
			m.Item("Back Up Now").Subtitle("Last run: now").Trailing("2.4 MB").Danger()
			m.Item("Download").Content(func(MenuItemContent) { Text("40%") })
		})
	}, 300, 200)
	tt.RightClick("Files")
	items := tt.SystemMenu().Items
	if items[0].Label != "Back Up Now" || items[0].Subtitle != "Last run: now" || items[1].Label != "Download" {
		t.Errorf("items %+v, %+v", items[0], items[1])
	}
	if !slices.Equal(tt.Menu(), []string{"Back Up Now", "Download"}) {
		t.Errorf("menu %q", tt.Menu())
	}
}

// TestMenuItemIDOfTheSystemsMenu: the system's menu chooses the item it
// showed, though its label changed since.
func TestMenuItemIDOfTheSystemsMenu(t *testing.T) {
	n := 3
	var chosen []string
	tt := NewTester(func() {
		Box().Style(style.Width(300), style.Height(200)).Label("Files").ContextMenu(func(m *Menu) {
			m.Item("Sync " + itoa(n) + " Files").ID("sync").OnClick(func() { chosen = append(chosen, "sync") })
			m.Item("Clear " + itoa(n) + " Files").OnClick(func() { chosen = append(chosen, "clear") })
		})
	}, 300, 200)
	tt.RightClick("Files")
	n = 4
	if err := tt.ChooseMenuItem("Sync 3 Files"); err != nil {
		t.Fatal(err)
	}
	tt.RightClick("Files")
	n = 5
	if err := tt.ChooseMenuItem("Clear 4 Files"); err != nil {
		t.Fatal(err)
	}
	if !slices.Equal(chosen, []string{"sync", "clear"}) {
		t.Errorf("chose %q", chosen)
	}
}

func itoa(n int) string { return string(rune('0' + n)) }

// TestMenuItemOnHighlightInSubmenus: the item leading to a submenu stays
// highlighted while the submenu's item is, and both hear the highlight
// leave as the menus close.
func TestMenuItemOnHighlightInSubmenus(t *testing.T) {
	var told []string
	tell := func(s string) func(bool) {
		return func(on bool) {
			if on {
				told = append(told, "+"+s)
			} else {
				told = append(told, "-"+s)
			}
		}
	}
	tt := NewTester(itemsMenu(nil, func(m *Menu) {
		m.Item("Open").OnHighlight(tell("Open"))
		m.Submenu("Theme", func(m *Menu) {
			for _, th := range []string{"Light", "Dark"} {
				m.Item(th).OnHighlight(tell(th))
			}
		}).OnHighlight(tell("Theme"))
	}), 400, 300)
	tt.RightClickAt(Point{20, 20})
	tt.Key(0, KeyDown)
	told = nil
	tt.Key(0, KeyDown)
	tt.Key(0, KeyRight)
	if want := []string{"-Open", "+Theme", "+Light"}; !slices.Equal(told, want) {
		t.Errorf("into the submenu: told %q, want %q", told, want)
	}
	told = nil
	tt.Key(0, KeyEscape)
	tt.Key(0, KeyEscape)
	if want := []string{"-Light", "-Theme"}; !slices.Equal(told, want) {
		t.Errorf("closing: told %q, want %q", told, want)
	}
}

// TestMenuItemContentKeys: the keys go through an item with Content,
// which assistive technology reads by its label, typing goes to it by its
// label, and Enter chooses it; highlighted, its text is in the
// highlight's text color.
func TestMenuItemContentKeys(t *testing.T) {
	var chose []string
	tt := NewTester(itemsMenu(nil, func(m *Menu) {
		m.Item("Open").OnClick(func() { chose = append(chose, "Open") })
		m.Item("Download").Trailing("40%").Content(func(MenuItemContent) {
			Text("Downloading report.pdf")
		}).OnClick(func() { chose = append(chose, "Download") })
		m.Item("Close").OnClick(func() { chose = append(chose, "Close") })
	}), 400, 300)
	tt.RightClickAt(Point{20, 20})
	tt.Advance(time.Second)
	tt.Key(0, KeyDown)
	if !tt.HasText("Downloading report.pdf") || slices.Contains(shownTexts(tt), "Download") || !tt.HasText("40%") {
		t.Fatalf("the content does not replace the label beside its trailing text: %q", shownTexts(tt))
	}
	tt.Key(0, KeyHome)
	wantFocus(t, tt, "Open")
	tt.Key(0, KeyDown)
	wantFocus(t, tt, "Download")
	if c := ink(t, tt, "Downloading report.pdf"); !sameRGB(c, tt.e.theme.Resolve(style.Palette.AccentText)) {
		t.Errorf("the content's text, highlighted, in %v", c)
	}
	tt.Key(0, KeyDown)
	wantFocus(t, tt, "Close")
	tt.Key(0, KeyD)
	wantFocus(t, tt, "Download")
	tt.Key(0, KeyEnter)
	if !slices.Equal(chose, []string{"Download"}) || tt.HasText("Open") {
		t.Errorf("Enter chose %q, the menu shows %v", chose, tt.HasText("Open"))
	}
}

// TestMenuItemContentWithAnInput: an input in an item's Content takes
// the focus as it is clicked, and the text typed, Space too; the items
// after it follow what is typed, as a filter, the field keeping its focus
// and its text; and the menu keeps Up, Down, Enter and Escape. It holds
// for every menu drawn in the window: a PopoverMenu, a
// PopoverMenuButton's and a ContextMenu drawn as PopoverMenus says.
func TestMenuItemContentWithAnInput(t *testing.T) {
	for _, how := range []string{"PopoverMenu", "PopoverMenuButton", "PopoverMenus"} {
		t.Run(how, func(t *testing.T) {
			var chose []string
			filter := NewSignal("")
			builds := 0
			build := func(m *Menu) {
				builds++
				m.Item("Filter").Content(func(MenuItemContent) {
					TextInput(filter).Label("Filter text")
				})
				for _, f := range []string{"Alpha", "Beta", "Gamma ray"} {
					if !strings.Contains(strings.ToLower(f), strings.ToLower(filter.Get())) {
						continue
					}
					m.Item(f).OnClick(func() { chose = append(chose, f) })
				}
			}
			view := itemsMenu(nil, build)
			switch how {
			case "PopoverMenuButton":
				view = func() { PopoverMenuButton("File", build).Label("File") }
			case "PopoverMenus":
				view = func() {
					Current().SetMenuPresentation(PopoverMenus)
					Box().Style(style.Width(style.Fill), style.Height(style.Fill)).Label("Area").ContextMenu(build)
				}
			}
			tt := NewTester(view, 400, 300)
			if how == "PopoverMenuButton" {
				tt.Click("File")
			} else {
				tt.RightClickAt(Point{20, 20})
			}
			tt.Advance(time.Second)
			if err := tt.Click("Filter text"); err != nil {
				t.Fatal(err)
			}
			if !tt.HasText("Alpha") {
				t.Fatalf("a click in the field closed the menu: %q", shownTexts(tt))
			}
			field := tt.e.focused
			if field == 0 || tt.e.n(field).flags&flagTextInput == 0 {
				t.Fatal("the field did not take the focus")
			}
			tt.Type("a r")
			if filter.Peek() != "a r" {
				t.Fatalf("typed %q into the field", filter.Peek())
			}
			if tt.HasText("Alpha") || tt.HasText("Beta") || !tt.HasText("Gamma ray") {
				t.Errorf("the filter left %q", shownTexts(tt))
			}
			if tt.e.focused != field {
				t.Error("the field lost the focus as the items after it changed")
			}
			tt.Key(0, KeyEnter)
			if len(chose) != 0 || !tt.HasText("Gamma ray") {
				t.Fatalf("Enter in the field: chose %q, menu shows %v", chose, tt.HasText("Gamma ray"))
			}
			tt.Key(0, KeyDown)
			wantFocus(t, tt, "Gamma ray")
			tt.Key(0, KeyEnter)
			if !slices.Equal(chose, []string{"Gamma ray"}) || tt.HasText("Gamma ray") {
				t.Errorf("Down, Enter from the field: chose %q, menu shows %v", chose, tt.HasText("Gamma ray"))
			}
			// Closed, it follows nothing: typing elsewhere builds no menu.
			builds = 0
			filter.Set("b")
			tt.Frame()
			if builds != 0 {
				t.Errorf("the closed menu was built %d times", builds)
			}
		})
	}
}

// TestMenuFollowsBuild: a menu drawn in the window shows its items anew
// as what its build read changes. The highlight and the keys' focus stay
// on an item that changed in place, as on one of the same ID; an open
// submenu follows too; OnHighlight is not told again of an item that kept
// the highlight; and a menu left with no items closes.
func TestMenuFollowsBuild(t *testing.T) {
	files := NewSignal(3)
	moves := NewSignal(2)
	var told []string
	tt := NewTester(itemsMenu(nil, func(m *Menu) {
		n := files.Get()
		if n == 0 {
			return
		}
		m.Item(fmt.Sprintf("Sync %d files", n)).ID("sync").
			OnHighlight(func(on bool) { told = append(told, fmt.Sprint(on)) })
		m.Item(fmt.Sprintf("Pending %d", n))
		m.Submenu("Move to", func(m *Menu) {
			for _, f := range []string{"Inbox", "Archive", "Spam"}[:moves.Get()] {
				m.Item(f)
			}
		})
	}), 400, 300)
	tt.RightClickAt(Point{20, 20})
	tt.Advance(time.Second)
	tt.Key(0, KeyDown)
	wantFocus(t, tt, "Sync 3 files")
	told = nil
	files.Set(4)
	tt.Frame()
	if !tt.HasText("Sync 4 files") || !tt.HasText("Pending 4") || tt.HasText("Pending 3") {
		t.Fatalf("the menu shows %q", shownTexts(tt))
	}
	wantFocus(t, tt, "Sync 4 files")
	if len(told) != 0 {
		t.Errorf("OnHighlight told %q of the item keeping the highlight", told)
	}
	// The keys go on from it.
	tt.Key(0, KeyDown)
	wantFocus(t, tt, "Pending 4")
	tt.Key(0, KeyDown)
	tt.Key(0, KeyRight)
	wantFocus(t, tt, "Inbox")
	moves.Set(3)
	tt.Frame()
	if !tt.HasText("Spam") {
		t.Fatalf("the open submenu did not follow: %q", shownTexts(tt))
	}
	wantFocus(t, tt, "Inbox")
	files.Set(0)
	tt.Frame()
	if tt.HasText("Inbox") || tt.HasText("Move to") {
		t.Errorf("a menu with no items stays: %q", shownTexts(tt))
	}
}

// TestMenuMaxWidth: a menu of a MaxWidth ends long labels with an
// ellipsis, keeping the trailing text and the shortcut, and its submenus
// take its width unless they set their own.
func TestMenuMaxWidth(t *testing.T) {
	long := "A very long name of a file A very long name of a file A very long name of a file end.txt"
	width := float32(240)
	tt := NewTester(itemsMenu(nil, func(m *Menu) {
		m.MaxWidth(width)
		m.Item(long).Subtitle(long).Trailing("12 KB").Shortcut(Cmd, KeyO)
		m.Item("Short")
		m.Submenu("More", func(m *Menu) {
			m.Item(long + " in the submenu")
		})
		m.Submenu("Wide", func(m *Menu) {
			m.MaxWidth(0)
			m.Item(long + " wide")
		})
	}), 1200, 400)
	tt.RightClickAt(Point{20, 20})
	tt.Advance(time.Second)
	panel, ok := tt.AccessByRole(RoleMenu, "")
	if !ok {
		t.Fatal("no menu")
	}
	if panel.Bounds.W > width+0.5 {
		t.Errorf("the menu is %v wide, past its MaxWidth %v", panel.Bounds.W, width)
	}
	lr := shownText(t, tt, long)
	size, keys := shownText(t, tt, "12 KB"), shownText(t, tt, shortcutText(Cmd, KeyO))
	if lr.X+lr.W > size.X || size.X+size.W > keys.X || keys.X+keys.W > panel.Bounds.X+panel.Bounds.W {
		t.Errorf("label %+v, trailing %+v, shortcut %+v in the menu at %+v", lr, size, keys, panel.Bounds)
	}
	// The label and the subtitle end with an ellipsis, a line each.
	for id, c := range tt.e.tcache {
		if c.l != nil && tt.e.texts[nodeID(id)] == long && len(c.l.Lines) != 1 {
			t.Errorf("the label or the subtitle takes %d lines", len(c.l.Lines))
		}
	}
	if _, ok := tt.AccessByRole(RoleMenuItem, long); !ok {
		t.Error("assistive technology does not read the whole label")
	}
	tt.Key(0, KeyEnd)
	tt.Key(0, KeyUp)
	tt.Key(0, KeyRight)
	if sub, ok := tt.AccessByRole(RoleMenu, "More"); !ok || sub.Bounds.W > width+0.5 {
		t.Errorf("the submenu is %v wide (%v)", sub.Bounds.W, ok)
	}
	tt.Key(0, KeyLeft)
	tt.Key(0, KeyDown)
	tt.Key(0, KeyRight)
	if sub, ok := tt.AccessByRole(RoleMenu, "Wide"); !ok || sub.Bounds.W <= width {
		t.Errorf("the submenu of no MaxWidth is %v wide (%v)", sub.Bounds.W, ok)
	}
}

// TestShortcutTextInABrowserOnAMac: in a browser on a Mac, shortcuts are
// written with the Mac's symbols for the keys pressed, Command sent as
// Control and Control as Super.
func TestShortcutTextInABrowserOnAMac(t *testing.T) {
	defer func(was bool) { platform.MacBrowser = was }(platform.MacBrowser)
	platform.MacBrowser = true
	for _, c := range []struct {
		mods Modifiers
		key  Key
		want string
	}{
		{Ctrl | Shift, KeyZ, "⇧⌘Z"},
		{Super, KeyD, "⌃D"},
		{Super | Ctrl | Alt, KeyEnter, "⌃⌥⌘↩"},
	} {
		if got := shortcutText(c.mods, c.key); got != c.want {
			t.Errorf("shortcutText(%v, %v) = %q, want %q", c.mods, c.key, got, c.want)
		}
	}
}

// TestMenuAimsAtSubmenuOnTheLeft: a submenu open on the left of its menu
// is aimed at as one on the right is.
func TestMenuAimsAtSubmenuOnTheLeft(t *testing.T) {
	tt := NewTester(itemsMenu(nil, func(m *Menu) {
		m.Item("Open")
		m.Submenu("Move to", func(m *Menu) {
			for _, f := range []string{"Desktop", "Documents", "Downloads", "Music", "Pictures"} {
				m.Item(f)
			}
		})
		m.Item("Copy")
		m.Item("Rename")
	}), 600, 400)
	highlighted := func() []string {
		var out []string
		for _, n := range tt.accessTree().Nodes {
			if n.Role == platform.RoleMenuItem && tt.e.ext[nodeID(n.ID)] != nil && tt.e.style(nodeID(n.ID)).Background.IsSet() {
				out = append(out, n.Label)
			}
		}
		return out
	}
	openMoveTo := func() Rect {
		t.Helper()
		for range 3 {
			tt.Key(0, KeyEscape)
		}
		tt.RightClickAt(Point{570, 40})
		mv := box(t, tt, "Move to")
		tt.MoveTo(mv.Center())
		if !tt.HasText("Desktop") {
			t.Fatal("the submenu did not open on Move to")
		}
		return mv
	}
	mv := openMoveTo()
	if d := box(t, tt, "Desktop"); d.X+d.W > mv.X+mv.W/2 {
		t.Fatalf("the submenu at %+v does not open before the menu at %+v", d, mv)
	}
	cp := box(t, tt, "Copy")
	cy := cp.Y + cp.H/2
	tt.MoveTo(Point{mv.X + 10, cy})
	if !tt.HasText("Desktop") || !slices.Equal(highlighted(), []string{"Move to"}) {
		t.Fatalf("crossing Copy toward the submenu: submenu shows %v, highlighted %q", tt.HasText("Desktop"), highlighted())
	}
	tt.Advance(menuAimGrace + 40*time.Millisecond)
	if tt.HasText("Desktop") || !slices.Equal(highlighted(), []string{"Copy"}) {
		t.Fatalf("resting on Copy past the grace: submenu shows %v, highlighted %q", tt.HasText("Desktop"), highlighted())
	}
	// Heading right, away from it, Copy takes the highlight at once.
	openMoveTo()
	tt.MoveTo(Point{mv.X + mv.W - 10, cy})
	if tt.HasText("Desktop") || !slices.Equal(highlighted(), []string{"Copy"}) {
		t.Fatalf("moving away from the submenu: submenu shows %v, highlighted %q", tt.HasText("Desktop"), highlighted())
	}
	// As moving straight down, outside the triangle, does Rename.
	openMoveTo()
	rn := box(t, tt, "Rename")
	tt.MoveTo(Point{mv.X + mv.W/2 - 4, rn.Y + rn.H/2})
	if tt.HasText("Desktop") || !slices.Equal(highlighted(), []string{"Rename"}) {
		t.Fatalf("moving down to Rename: submenu shows %v, highlighted %q", tt.HasText("Desktop"), highlighted())
	}
	// The keys move the highlight at once, as ever.
	openMoveTo()
	tt.Key(0, KeyDown)
	if tt.HasText("Desktop") || !slices.Equal(highlighted(), []string{"Copy"}) {
		t.Fatalf("Down with the submenu open: submenu shows %v, highlighted %q", tt.HasText("Desktop"), highlighted())
	}
}

// TestEditMenuEnabled: the Edit menu's items are enabled where the focus
// takes their commands, and on a Mac where a shortcut takes their keys,
// as a window's Cmd+V or a list's Cmd+C, whose choice runs it.
func TestEditMenuEnabled(t *testing.T) {
	value, notes := NewSignal(""), NewSignal("read only")
	disabled := NewSignal(false)
	pasted := 0
	tt := NewTester(func() {
		Shortcut(Cmd, KeyV, func() { pasted++ })
		Column().Children(func() {
			TextInput(value).Label("field").Disabled(disabled)
			TextInput(notes).ReadOnly(true).Label("notes")
			Box().Style(style.Width(100), style.Height(20)).Focusable().Label("list")
		})
	}, 300, 200)
	mac := platform.MacKeys
	check := func(where string, want map[string]bool) {
		t.Helper()
		for name, on := range want {
			if got := commandEnabled(tt, name); got != on {
				t.Errorf("%s: %s enabled %v, want %v", where, name, got, on)
			}
		}
	}
	check("no focus, with the window's Cmd+V", map[string]bool{"copy": false, "paste": mac, "selectAll": false})
	tt.Command("paste")
	if want := map[bool]int{true: 1}[mac]; pasted != want {
		t.Errorf("Paste with no focus ran the window's Cmd+V %d times, want %d", pasted, want)
	}
	tt.Click("field")
	tt.SetClipboard("x")
	check("an empty text input", map[string]bool{"copy": false, "cut": false, "paste": true})
	tt.Type("hi")
	tt.Command("selectAll")
	check("a text input with its text selected", map[string]bool{"cut": true, "copy": true, "selectAll": true})
	tt.Click("notes")
	if !tt.Focused("notes") {
		t.Fatal("notes did not take the focus")
	}
	tt.Command("selectAll")
	check("a read-only text input", map[string]bool{"copy": true, "cut": false, "paste": mac})
	tt.Click("list")
	check("an element taking no commands", map[string]bool{"copy": false, "paste": mac})

	tt.Click("field")
	tt.Command("selectAll")
	disabled.Set(true)
	tt.Frame()
	check("a text input disabled with the focus", map[string]bool{"copy": false, "selectAll": false})
}

// TestEditMenuEnabledSelectable: Select All is enabled in selectable
// text where there is something to select: the text of the container,
// the line between its empty paragraphs, not a lone empty one, and not a
// container disabled with the focus.
func TestEditMenuEnabledSelectable(t *testing.T) {
	disabled := NewSignal(false)
	empty := style.Of(style.Width(150), style.Height(25))
	tt := NewTester(func() {
		Column().Selectable().Style(style.Gap(8)).Disabled(disabled).Children(func() {
			Text("First")
			Text("Last")
			Text("").Style(empty).Label("empty")
		})
		Column().Selectable().Children(func() {
			Text("").Style(empty).Label("blank")
			Text("").Style(empty)
		})
		Column().Selectable().Children(func() {
			Text("").Style(empty).Label("alone")
		})
	}, 200, 300)
	tt.Click("empty")
	if !commandEnabled(tt, "selectAll") {
		t.Error("an empty paragraph: Select All disabled, want enabled for the container's text")
	}
	tt.Click("blank")
	if !commandEnabled(tt, "selectAll") {
		t.Error("empty paragraphs: Select All disabled, want enabled for the newline between them")
	}
	tt.Click("alone")
	if commandEnabled(tt, "selectAll") {
		t.Error("a lone empty paragraph: Select All enabled, want disabled as there is nothing to select")
	}
	selectBetween(t, tt, "First", 0, "Last", 4)
	disabled.Set(true)
	tt.Frame()
	if commandEnabled(tt, "selectAll") {
		t.Error("the focused container disabled: Select All enabled, want disabled as it takes no command")
	}
}

// TestAccelerator writes keys as the system's menus take them.
func TestAccelerator(t *testing.T) {
	for _, c := range []struct {
		mods Modifiers
		key  Key
		want string
	}{
		{Super, KeyC, "Super+C"},
		{Ctrl | Shift, KeyZ, "Ctrl+Shift+Z"},
		{Alt, KeyF4, "Alt+F4"},
		{0, KeyDelete, "Delete"},
		{Ctrl, KeyComma, "Ctrl+,"},
		{Ctrl, KeyContextMenu, ""},
	} {
		if got := accelerator(c.mods, c.key); got != c.want {
			t.Errorf("accelerator(%v, %v) = %q, want %q", c.mods, c.key, got, c.want)
		}
	}
}

// TestContextMenuFromTheKeyboard: the menu key and Shift+F10 open the
// context menu of the focus, and nothing over an element without one.
func TestContextMenuFromTheKeyboard(t *testing.T) {
	chosen := 0
	tt := NewTester(func() {
		Column().Style(style.Padding(20), style.Gap(8), style.Align(style.Start)).Children(func() {
			Button("First")
			Button("Second").ContextMenu(func(m *Menu) {
				m.Item("Duplicate").OnClick(func() { chosen++ })
			})
		})
	}, 400, 300)
	tt.Key(0, KeyTab)
	tt.Key(0, KeyContextMenu)
	if tt.Menu() != nil {
		t.Fatalf("the menu key opened %q over a button without a menu", tt.Menu())
	}
	tt.Key(0, KeyTab)
	tt.Key(0, KeyContextMenu)
	if !slices.Equal(tt.Menu(), []string{"Duplicate"}) {
		t.Fatalf("the menu key opened %q", tt.Menu())
	}
	tt.CloseMenu()
	tt.Key(Shift, KeyF10)
	if err := tt.ChooseMenuItem("Duplicate"); err != nil {
		t.Fatalf("Shift+F10: %v", err)
	}
	if chosen != 1 {
		t.Errorf("chosen %d times", chosen)
	}
}

// TestMenuAndContextMenuOfOneElement: a click shows an element's menu,
// a right-click its context menu.
func TestMenuAndContextMenuOfOneElement(t *testing.T) {
	var chosen []string
	tt := NewTester(func() {
		Box().Style(style.Width(100), style.Height(40)).Label("Both").Menu(func(m *Menu) {
			m.Item("From the menu").OnClick(func() { chosen = append(chosen, "menu") })
		}).ContextMenu(func(m *Menu) {
			m.Item("From the context menu").OnClick(func() { chosen = append(chosen, "context") })
		})
	}, 300, 200)
	tt.Click("Both")
	if got := tt.Menu(); !slices.Equal(got, []string{"From the menu"}) {
		t.Fatalf("a click shows %q", got)
	}
	tt.ChooseMenuItem("From the menu")
	tt.RightClick("Both")
	if got := tt.Menu(); !slices.Equal(got, []string{"From the context menu"}) {
		t.Fatalf("a right-click shows %q", got)
	}
	tt.ChooseMenuItem("From the context menu")
	if !slices.Equal(chosen, []string{"menu", "context"}) {
		t.Errorf("chose %q", chosen)
	}
}

// TestMenuButtonAccessibility: a menu button of the system's menus is a
// focusable menu button assistive technology presses, which opens it.
func TestMenuButtonAccessibility(t *testing.T) {
	tt := NewTester(func() {
		MenuButton("Sort by", func(m *Menu) { m.Item("Name") })
	}, 400, 300)
	n := accessNode(t, tt.accessTree(), platform.RoleMenuButton, "Sort by")
	if n.Actions&platform.ActionPress == 0 || n.States&platform.AccessFocusable == 0 {
		t.Errorf("the menu button: %+v", n)
	}
	tt.send(platform.SurfaceEvent{Kind: platform.AccessAction, ID: n.ID, Action: platform.AccessPress})
	if tt.Menu() == nil {
		t.Error("pressing it does not open the menu")
	}
}

// TestMenuItemIconColor: a drawn menu draws a template icon in its item's
// IconColor, in the text's color without one, dimmed as its label when
// disabled, an icon in its own colors in them, and on the highlight in
// the highlight's text color.
func TestMenuItemIconColor(t *testing.T) {
	tmpl := squareIcon(t, color.NRGBA{A: 255}, true)
	blue := squareIcon(t, color.NRGBA{B: 255, A: 255}, false)
	red := style.RGB(220, 20, 20)
	tt := NewTester(itemsMenu(nil, func(m *Menu) {
		m.Item("Trash").Icon(tmpl).IconColor(red)
		m.Item("Plain").Icon(tmpl)
		m.Item("Off").Icon(tmpl).IconColor(red).Disabled(true)
		m.Item("Own").Icon(blue).IconColor(red)
	}), 400, 300)
	tt.RightClickAt(Point{20, 20})
	tt.Advance(time.Second)
	at := func(s string) color.RGBA {
		r := shownText(t, tt, s)
		return pixel(tt, Point{r.X - 8 - 8, r.Y + r.H/2})
	}
	reddish := func(c color.RGBA) bool { return c.R > 180 && c.G < 70 && c.B < 70 }
	if c := at("Trash"); !reddish(c) {
		t.Errorf("the icon with IconColor is %v, want red", c)
	}
	if c := at("Plain"); reddish(c) || c.R > 120 {
		t.Errorf("the icon without IconColor is %v, want the text's dark color", c)
	}
	muted := tt.e.theme.Resolve(style.Palette.TextMuted)
	if c := at("Off"); absDiff(c.R, muted.R) > 30 || absDiff(c.G, muted.G) > 30 || absDiff(c.B, muted.B) > 30 {
		t.Errorf("the disabled item's icon is %v, want TextMuted %v as its label", c, muted)
	}
	if c := at("Own"); c.R > 70 || c.B < 180 {
		t.Errorf("the icon in its own colors is %v, want blue", c)
	}
	tt.Hover("Trash")
	want := tt.e.theme.Resolve(style.Palette.AccentText)
	if c := at("Trash"); absDiff(c.R, want.R) > 40 || absDiff(c.G, want.G) > 40 || absDiff(c.B, want.B) > 40 {
		t.Errorf("the highlighted icon is %v, want the highlight's text color %v", c, want)
	}
}

// TestMenuIconBitmapTemplate: a template icon is decoded white with its
// alpha, premultiplied, for the drawing to tint; what is not an image
// decodes to nothing, and an icon is decoded once.
func TestMenuIconBitmapTemplate(t *testing.T) {
	ic := squareIcon(t, color.NRGBA{A: 128}, true).p
	b := decodeMenuIcon(ic)
	if b == nil {
		t.Fatal("no bitmap of the icon")
	}
	if pix := b.img.Pixels(); pix[0] != 128 || pix[1] != 128 || pix[2] != 128 || pix[3] != 128 {
		t.Errorf("premultiplied pixel = %v, want [128 128 128 128]", pix[:4])
	}
	if decodeMenuIcon(ic) != b {
		t.Error("the icon was decoded again")
	}
	if decodeMenuIcon(&platform.MenuIcon{PNG: []byte("not a png")}) != nil {
		t.Error("a bitmap of what is not an image")
	}
}
