package updater

import (
	"math"
	"slices"

	"github.com/egoist/mygo/plugins/updater/internal/frontend"
	"github.com/egoist/mygo/plugins/updater/internal/markdown"
	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

// window is the update window of a session.
type window struct {
	s     frontend.Session
	texts frontend.Texts
	icon  *ui.Bitmap // nil without an icon
	// imageBase resolves relative image URLs in release notes.
	imageBase string

	// The view the window shows, as of the session's last change: cur but
	// for its progress, which progress holds, so that the bar moving makes
	// nothing again. answered is the prompt the user answered, and checked
	// the checkbox, which each prompt resets.
	cur      *ui.Signal[frontend.View]
	progress *ui.Signal[float64]
	answered int
	checked  *ui.Signal[bool]
	// body, aside and buttons are the parts the window's size follows,
	// and fitted the size last asked of the window for them.
	body, aside, buttons ui.Element
	fitted               [2]int
	// fitter asks the session for a size, from another goroutine, as the
	// window resizes on the main thread; tests ask at once.
	fitter func(width, height int)
	// shown are the buttons of the view, for Enter on one with the focus.
	shown []shownButton
}

// shownButton is a button of the view and its element.
type shownButton struct {
	el ui.Element
	b  frontend.Button
}

// openNative creates the window of s, which shows at once.
func openNative(s frontend.Session) {
	w := newWindow(s)
	// Changes made while the window is being created show too.
	_, changed := s.Current()
	win := s.NewWindow(ui.View(w.view))
	go func() {
		for {
			select {
			case <-changed:
				var v frontend.View
				v, changed = s.Current()
				// Signals belong to the main thread: the change is
				// posted to it.
				win.Update(func() { w.set(v) })
			case <-s.Done():
				return
			}
		}
	}()
	frontend.Show(win, s.User())
}

func newWindow(s frontend.Session) *window {
	v, _ := s.Current()
	w := &window{s: s, texts: s.Texts(), answered: -1, imageBase: s.ImageBase()}
	w.fitter = func(width, height int) { go s.Fit(width, height) }
	w.cur = ui.NewSignalFunc(v, sameView)
	w.progress = ui.NewSignal(v.Progress)
	w.checked = ui.NewSignal(v.Checked)
	if png := s.Icon(); png != nil {
		w.icon, _ = ui.DecodeBitmap(png) // no icon when it is not an image
	}
	return w
}

// set shows v, on the main thread.
func (w *window) set(v frontend.View) {
	// A view the user has not answered shows its checkbox as the
	// session has it.
	if !sameView(w.cur.Peek(), v) && v.Prompt != w.answered {
		w.checked.Set(v.Checked)
	}
	w.cur.Set(v)
	w.progress.Set(v.Progress)
}

// sameView reports whether two views show the same but for their
// progress.
func sameView(a, b frontend.View) bool {
	return a.Prompt == b.Prompt && a.Release == b.Release && a.Title == b.Title && a.Message == b.Message &&
		a.Detail == b.Detail && a.Bar == b.Bar && a.Checkbox == b.Checkbox && a.Checked == b.Checked &&
		slices.Equal(a.Buttons, b.Buttons) && sameNotes(a.Notes, b.Notes)
}

// sameNotes reports whether two views' notes are the same parse: a view
// changes them only with its prompt.
func sameNotes(a, b []markdown.Block) bool {
	return len(a) == len(b) && (len(a) == 0 || &a[0] == &b[0])
}

// The room around the window's content and between its parts, in DIPs, as
// in the page of package updater.
const (
	padTop, padSide, padBottom = 18, 20, 20
	iconSize, iconGap          = 64, 18
	footGap                    = 12
	asideGap                   = 40
)

// view makes the update window: its parts are made again as the view
// changes, but for the progress, which its bar follows.
func (w *window) view() {
	c := ui.Current()
	c.SetThemes(theme(ui.LightTheme()), theme(ui.DarkTheme()))
	w.keys()
	page := style.Of(style.Width(style.Fill), style.Height(style.Fill), style.Padding(padTop, padSide, padBottom, padSide), style.Gap(footGap))
	root := ui.Column().Style(page)
	root.Children(func() {
		ui.Dynamic(func() {
			w.parts(c, w.cur.Get())
		})
	})
	// The window fits the parts as they are laid out.
	root.Draw(func(*ui.Painter, ui.Rect) { w.fit() })
}

// parts makes the parts of the view v.
func (w *window) parts(c *ui.Context, v frontend.View) {
	top := style.Of(style.Grow(1), style.Gap(iconGap), style.Align(style.Start))
	if v.Release {
		top = style.Of(top, style.Align(style.Stretch))
	}
	w.row(top).Children(func() {
		if w.icon != nil {
			ui.Image(w.icon).Style(style.Width(iconSize), style.Height(iconSize), style.NoShrink(true), style.AlignSelf(style.Start))
		}
		w.body = ui.Column().Style(style.Grow(1)).Children(func() { w.content(c, v) })
	})
	w.shown = w.shown[:0]
	foot := style.Of(style.Gap(10), style.NoShrink(true))
	w.row(foot).Children(func() {
		w.aside = w.row(foot).Children(func() { w.makeButtons(c, v, true) })
		ui.Spacer()
		w.buttons = w.row(foot).Children(func() { w.makeButtons(c, v, false) })
	})
}

// row makes a row.
func (w *window) row(s style.Attr) ui.Element { return ui.Row().Style(s) }

// rem returns size, in parts of the 13 DIPs of the page's text, at the
// theme's size of text.
func rem(c *ui.Context, size float32) float32 {
	base := c.Theme().FontSize
	if base <= 0 {
		base = 13
	}
	return base * size / 13
}

// content makes the texts, progress bar, release notes and checkbox of
// the view.
func (w *window) content(c *ui.Context, v frontend.View) {
	small := rem(c, 11)
	ui.Text(v.Title).Style(style.FontWeight(style.Bold), style.Padding(0, 0, 4, 0))
	if v.Message != "" {
		ui.Text(v.Message).Style(style.Padding(0, 0, 6, 0))
	}
	if v.Bar {
		ui.Box().Style(style.Padding(6, 0, 4, 0)).Children(func() {
			ui.ProgressBar(w.progress.Get).Label(v.Title)
		})
	}
	if v.Detail != "" {
		// All of it, however long: the window grows to fit it, and a
		// tooltip would cover the title.
		ui.Text(v.Detail).Style(style.FontSize(small), style.TextColor(style.Palette.TextMuted)).Selectable()
	}
	if len(v.Notes) > 0 {
		ui.Column().Style(style.Grow(1), style.Padding(6, 0, 0, 0)).Children(func() {
			ui.Text(w.texts.ReleaseNotes).Style(style.FontSize(small), style.FontWeight(style.Bold), style.Padding(0, 0, 4, 0))
			ui.ScrollView().Style(style.Grow(1), style.Background(panel), style.BorderWidth(1), style.BorderColor(style.Palette.Border),
				style.Padding(8, 12)).Children(func() {
				notes(c, v.Notes, w.imageBase)
			})
		})
	}
	if v.Checkbox {
		prompt := v.Prompt
		w.row(style.Padding(10, 0, 0, 0)).Children(func() {
			ui.Checkbox(w.checked, w.texts.AutomaticDownloads).OnChange(func() {
				if w.answered != prompt && prompt == w.cur.Peek().Prompt {
					w.s.SetAutomaticDownloads(w.checked.Peek())
				}
			})
		})
	}
}

// makeButtons makes the buttons of the view set aside, or the others.
func (w *window) makeButtons(c *ui.Context, v frontend.View, aside bool) {
	height := float32(math.Round(float64(rem(c, 24))))
	look := style.Of(style.Padding(0, 14), style.Height(height), style.MinWidth(84), style.NoWrap(true))
	for _, b := range v.Buttons {
		if b.Aside != aside {
			continue
		}
		var e ui.Element
		if b.Default {
			e = ui.PrimaryButton(b.Label).Style(look)
		} else {
			e = ui.Button(b.Label).Style(look, style.Shadow(style.BoxShadow{Y: 1, Blur: 1, Color: style.RGBA(0, 0, 0, 0.08)}))
		}
		prompt := v.Prompt
		e.Disabled(b.Disabled).OnClick(func() { w.respond(prompt, b) })
		w.shown = append(w.shown, shownButton{e, b})
	}
}

// keys answers with the button of Escape, and with that of Enter, or the
// button with the focus.
func (w *window) keys() {
	press := func(pick func(frontend.Button) bool) {
		v := w.cur.Peek()
		for _, b := range v.Buttons {
			if pick(b) {
				w.respond(v.Prompt, b)
				return
			}
		}
	}
	ui.Shortcut(0, ui.KeyEscape, func() { press(func(b frontend.Button) bool { return b.Cancel }) })
	ui.Shortcut(0, ui.KeyEnter, func() {
		for _, sb := range w.shown {
			if sb.el.Focused() {
				w.respond(w.cur.Peek().Prompt, sb.b)
				return
			}
		}
		press(func(b frontend.Button) bool { return b.Default })
	})
}

// respond answers the prompt with a button, once: the user's first answer
// to a prompt counts.
func (w *window) respond(prompt int, b frontend.Button) {
	if b.Disabled || w.answered == prompt || prompt != w.cur.Peek().Prompt {
		return
	}
	w.answered = prompt
	w.s.Respond(prompt, b.Action, w.checked.Peek())
}

// fit asks for the size the content needs, as laid out: the width of the
// buttons, and the height of the text.
func (w *window) fit() {
	b, a, f := w.body.Bounds(), w.aside.Bounds(), w.buttons.Bounds()
	if !w.body.Valid() {
		return
	}
	width := padSide + a.W + f.W + padSide
	if a.W > 0 {
		width += asideGap
	}
	height := padTop + b.H + footGap + max(a.H, f.H) + padBottom
	if w.icon != nil {
		height = max(height, padTop+iconSize+footGap+max(a.H, f.H)+padBottom)
	}
	size := [2]int{int(math.Ceil(float64(width))), int(math.Ceil(float64(height)))}
	if size != w.fitted {
		w.fitted = size
		w.fitter(size[0], size[1])
	}
}

// theme returns the look of the update window, that of the page of
// package updater, over base.
func theme(base *ui.Theme) *ui.Theme {
	t := *base
	light, dark := frontend.Background()
	if t.Dark {
		t.Background = style.Hex(dark)
		t.Surface = style.Hex("#5b5b5f")
		t.Border = style.RGBA(255, 255, 255, 0.15)
		t.Text, t.TextMuted = style.Hex("#f5f5f7"), style.Hex("#98989d")
		t.Accent = style.Hex("#0a84ff")
	} else {
		t.Background = style.Hex(light)
		t.Surface = style.Hex("#ffffff")
		t.Border = style.RGBA(0, 0, 0, 0.15)
		t.Text, t.TextMuted = style.Hex("#1d1d1f"), style.Hex("#6e6e73")
		t.Accent = style.Hex("#007aff")
	}
	black := style.RGB(0, 0, 0)
	t.SurfaceHover, t.SurfacePressed = t.Surface.Mix(black, 0.05), t.Surface.Mix(black, 0.1)
	t.AccentHover, t.AccentPressed = t.Accent.Mix(black, 0.08), t.Accent.Mix(black, 0.16)
	t.Selection, t.Focus = t.Accent.Alpha(0.25), t.Accent.Alpha(0.55)
	return &t
}

// panel is the background of the release notes, and track that of code.
var (
	panel = style.LightDark(style.Hex("#ffffff"), style.Hex("#141414"))
	track = style.LightDark(style.RGBA(0, 0, 0, 0.1), style.RGBA(255, 255, 255, 0.12))
)
