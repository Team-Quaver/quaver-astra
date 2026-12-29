package editor

import (
	"time"
	"unicode/utf8"

	"github.com/egoist/mygo/internal/l10n"
	"github.com/egoist/mygo/internal/reactive"
	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

// The parts of an editor around its text: its find bar, its go to line
// bar, its completions, its hovers and the app's popup. Each is made
// once, shown while open (ui.Show), and placed by the editor, as an
// element with the behavior the part needs that a render function styles
// and fills, given a handle to what the part shows and does: the State's
// (RenderFindBar and the others), else the editor's own look
// (DefaultFindBar and the others), which an app's can call to wrap. Their
// fields are signals, which the editor's state follows both ways.

// parts are the signals and elements of an editor's parts.
type parts struct {
	findOpen, replacing                  *ui.Signal[bool]
	query, replacement                   *ui.Signal[string]
	caseSens, wholeWord, regex, inSel    *ui.Signal[bool]
	status                               *ui.Signal[string]
	invalid                              *ui.Signal[bool]
	findSize                             *ui.Signal[int]
	goOpen                               *ui.Signal[bool]
	goText, goStatus, goRange            *ui.Signal[string]
	compOpen, hoverOpen, popupOpen       *ui.Signal[bool]
	compGen, compSel, hoverGen, popupGen *ui.Signal[int]
	findBar, goBar                       ui.Element
	// findBox and goBox hold the bars, over the part of the text that
	// shows: a bar sits in its box's flow, at the top right or the top
	// middle, unless its render function places it from the box's edges
	// (Position Absolute). barPad is the room right of the find bar, the
	// scroll bar's.
	findBox, goBox                        ui.Element
	barPad                                *ui.Signal[float32]
	queryIn                               *ui.TextInputElement
	goIn                                  ui.Element
	caretAnchor, hoverAnchor, popupAnchor ui.Element
	// markAnchor covers the gutter mark under the pointer and shows its
	// Tooltip, markTipText.
	markAnchor           ui.Element
	markTipText          *ui.Signal[string]
	popupPanel           ui.Element
	focusGoTo            bool
	hoverWait, hoverHide func()
	hoverAsked           int
}

// mountParts makes the parts of the editor around its text.
func (ed *editor) mountParts(c *ui.Context) {
	p := &ed.parts
	p.findOpen, p.replacing = mirror(false), mirror(false)
	p.query, p.replacement = mirror(""), mirror("")
	p.caseSens, p.wholeWord, p.regex, p.inSel = mirror(false), mirror(false), mirror(false), mirror(false)
	p.status, p.invalid, p.findSize = mirror(""), mirror(false), mirror(2)
	p.goOpen, p.goText, p.goStatus, p.goRange = mirror(false), mirror(""), mirror(""), mirror("")
	p.compOpen, p.hoverOpen, p.popupOpen = mirror(false), mirror(false), mirror(false)
	p.compGen, p.compSel, p.hoverGen, p.popupGen = mirror(0), mirror(0), mirror(0), mirror(0)
	p.hoverAsked = -1
	ed.syncParts()

	// What the fields and toggles change goes to the finder.
	ui.Effect(func() {
		q, r := p.query.Get(), p.replacement.Get()
		opts := [4]bool{p.caseSens.Get(), p.wholeWord.Get(), p.regex.Get(), p.inSel.Get()}
		replacing := p.replacing.Get()
		ui.Untrack(func() struct{} {
			f := &ed.find
			changed := q != f.query || opts != [4]bool{f.caseSens, f.wholeWord, f.regex, f.inSelection}
			if !changed && r == f.replace && replacing == f.replacing {
				return struct{}{}
			}
			if opts[3] && !f.inSelection {
				f.scope = nil
			}
			f.query, f.replace = q, r
			f.caseSens, f.wholeWord, f.regex, f.inSelection = opts[0], opts[1], opts[2], opts[3]
			f.replacing = replacing
			if changed {
				f.stale = true
			}
			ed.update()
			return struct{}{}
		})
	})
	ui.Effect(func() {
		s := p.goText.Get()
		ui.Untrack(func() struct{} {
			if s != ed.goTo.text {
				ed.goTo.text = s
				ed.previewGoTo()
				ed.update()
			}
			return struct{}{}
		})
	})
	// A popover closed by a press outside it or Escape closes its part.
	ui.Effect(func() {
		open := p.compOpen.Get()
		ui.Untrack(func() struct{} {
			if !open && ed.complete.open() {
				ed.complete.close()
				ed.update()
			}
			return struct{}{}
		})
	})
	ui.Effect(func() {
		open := p.hoverOpen.Get()
		ui.Untrack(func() struct{} {
			if !open && ed.hover.shown {
				ed.closeHover()
				ed.update()
			}
			return struct{}{}
		})
	})
	ui.Effect(func() {
		open := p.popupOpen.Get()
		ui.Untrack(func() struct{} {
			if !open && ed.popup.shown {
				ed.closePopup()
				ed.update()
			}
			return struct{}{}
		})
	})

	// The bars over the text: in the editor, or, for a diff's side, over
	// what the diff shows over its sides (mountBarsIn).
	if !ed.barsLater {
		ed.mountBars(c)
	}
	tx := ed.texts
	// The anchors the popovers attach to: a box a DIP wide at the text.
	anchor := func() ui.Element { return ui.Box() }
	p.caretAnchor, p.hoverAnchor, p.popupAnchor = anchor(), anchor(), anchor()
	p.markTipText = ui.NewSignal("")
	p.markAnchor = anchor().Tooltip(p.markTipText)
	ui.Popover(p.caretAnchor, p.compOpen, func(panel ui.Element) {
		panel.Role(ui.RoleList).Label(tx.Completions()).Style(style.Cursor(style.CursorDefault))
		ui.Dynamic(func() {
			p.compGen.Get()
			render := ed.o.renderCompletions
			if render == nil {
				render = DefaultCompletions
			}
			ui.Untrack(func() struct{} {
				render(panel, &CompletionMenu{c: c, ed: ed})
				return struct{}{}
			})
		})
	}, ui.Placement{Side: ui.SideBottom, Align: style.Start, Offset: 2})
	ui.Popover(p.hoverAnchor, p.hoverOpen, func(panel ui.Element) {
		panel.Role(ui.RoleTooltip).OnHover(func(in bool) {
			ed.hover.over = in
			if in {
				ed.cancelHoverHide()
			} else if ed.hover.byPointer {
				ed.scheduleHoverHide()
			}
		})
		ui.Dynamic(func() {
			p.hoverGen.Get()
			render := ed.o.renderHover
			if render == nil {
				render = DefaultHover
			}
			ui.Untrack(func() struct{} {
				render(panel, &HoverCard{c: c, ed: ed})
				return struct{}{}
			})
		})
	}, ui.Placement{Side: ui.SideTop, Align: style.Start, Offset: 2})
	ui.Popover(p.popupAnchor, p.popupOpen, func(panel ui.Element) {
		p.popupPanel = panel
		panel.Focusable().Style(style.Cursor(style.CursorDefault))
		ui.Dynamic(func() {
			p.popupGen.Get()
			ui.Untrack(func() struct{} {
				if b := ed.popup.build; b != nil {
					b(panel)
				}
				return struct{}{}
			})
		})
	}, ui.Placement{Side: ui.SideBottom, Align: style.Start, Offset: 2})
}

// mountBars makes the find and go to line bars.
func (ed *editor) mountBars(c *ui.Context) {
	p := &ed.parts
	tx := ed.texts
	p.barPad = ui.NewSignal(ed.trackWidth() + 8)
	p.findBox = ui.Box().PassThrough(true).Style(style.Dynamic(func() style.Attr {
		return style.Of(style.Direction(style.Horizontal), style.Justify(style.End), style.Align(style.Start), style.Padding(6, p.barPad.Get(), 6, 4))
	})).Hidden(func() bool { return !p.findOpen.Get() })
	p.findBox.Children(func() {
		p.findBar = ui.Box().Role(ui.RoleGroup).Label(tx.Find()).Style(style.Cursor(style.CursorDefault)).
			OnPress(func(bool) {}).OnKey(ed.barKey)
		p.findBar.Children(func() {
			ui.Show(p.findOpen, func() {
				render := ed.o.renderFindBar
				if render == nil {
					render = DefaultFindBar
				}
				render(p.findBar, &FindBar{c: c, ed: ed})
			})
		})
	})
	p.goBox = ui.Box().PassThrough(true).Style(style.Direction(style.Horizontal), style.Justify(style.Center), style.Align(style.Start), style.Padding(6, 8)).
		Hidden(func() bool { return !p.goOpen.Get() })
	p.goBox.Children(func() {
		p.goBar = ui.Box().Role(ui.RoleDialog).Label(tx.GoToLine()).Style(style.Cursor(style.CursorDefault)).
			OnPress(func(bool) {}).OnKey(ed.barKey)
		p.goBar.Children(func() {
			ui.Show(p.goOpen, func() {
				render := ed.o.renderGoToLine
				if render == nil {
					render = DefaultGoToLine
				}
				render(p.goBar, &GoToLineBar{c: c, ed: ed})
			})
		})
	})
}

// mountBarsIn makes the bars in el, a diff's box over the side.
func (ed *editor) mountBarsIn(c *ui.Context, el ui.Element) {
	ed.barsIn = el
	el.Children(func() { ed.mountBars(c) })
}

// barKey takes the keys the bars' fields leave: Escape closes the bar,
// and the others stay in the bar rather than editing the text.
func (ed *editor) barKey(k ui.KeyEvent) bool {
	switch {
	case k.Key == ui.KeyEscape && k.Mods == 0:
		if ed.goTo.open {
			ed.goTo.close(ed)
		} else {
			ed.closeFind()
		}
		ed.update()
		return true
	case ed.findStepKey(k):
		return true
	}
	return false
}

// findStepKey goes through the matches with Cmd+G and Shift+Cmd+G (F3
// and Shift+F3 off macOS) while the find bar is open, and reports whether
// k was one of those.
func (ed *editor) findStepKey(k ui.KeyEvent) bool {
	if !ed.find.open {
		return false
	}
	d := 0
	if isMac() {
		switch {
		case k.Key == ui.KeyG && k.Mods == ui.Cmd:
			d = 1
		case k.Key == ui.KeyG && k.Mods == ui.Shift|ui.Cmd:
			d = -1
		}
	} else {
		switch {
		case k.Key == ui.KeyF3 && k.Mods == 0:
			d = 1
		case k.Key == ui.KeyF3 && k.Mods == ui.Shift:
			d = -1
		}
	}
	if d == 0 {
		return false
	}
	ed.find.step(ed, d)
	ed.update()
	return true
}

// closeFind closes the find bar, and gives the keyboard back to the text.
func (ed *editor) closeFind() {
	ed.find.open = false
	ed.revealAt = -1
	ed.refocus = true
}

// syncParts sets the parts' signals to the editor's state.
func (ed *editor) syncParts() {
	if ed.beforeParts != nil {
		// A diff's side: the sides share one find.
		ed.beforeParts()
	}
	p := &ed.parts
	if p.findOpen == nil {
		return
	}
	f := &ed.find
	reactive.Batch(func() {
		p.findOpen.Set(f.open && f.master == nil)
		p.replacing.Set(f.replacing && !ed.o.readOnly)
		p.query.Set(f.query)
		p.replacement.Set(f.replace)
		p.caseSens.Set(f.caseSens)
		p.wholeWord.Set(f.wholeWord)
		p.regex.Set(f.regex)
		p.inSel.Set(f.inSelection)
		if f.open {
			p.status.Set(f.status(ed.texts))
		}
		p.invalid.Set(f.err != nil)
		g := &ed.goTo
		p.goOpen.Set(g.open)
		p.goText.Set(g.text)
		if g.open {
			cur := posOf(ed.view.text, ed.primary().head)
			n := ed.view.text.LineCount()
			p.goStatus.Set(ed.texts.CurrentLine(cur.Line+1, n, cur.Col+1))
			p.goRange.Set(ed.texts.LineRange(n))
		}
		// What the list and the hover were filled with took its colors from
		// the theme: another fills them anew.
		themed := *ed.theme != ed.partsTheme
		ed.partsTheme = *ed.theme
		cc := &ed.complete
		open := cc.open() && ed.completing()
		if open && (themed || !p.compOpen.Peek() || cc.version != ed.partsCompVersion || cc.prefix != ed.partsCompPrefix || len(cc.filtered) != ed.partsCompN) {
			ed.partsCompVersion, ed.partsCompPrefix, ed.partsCompN = cc.version, cc.prefix, len(cc.filtered)
			p.compGen.Set(p.compGen.Peek() + 1)
		}
		p.compSel.Set(cc.selected)
		p.compOpen.Set(open)
		h := &ed.hover
		hopen := h.shown && (h.build != nil || h.text != "" || len(h.diags) > 0)
		if hopen && (themed || !p.hoverOpen.Peek()) {
			p.hoverGen.Set(p.hoverGen.Peek() + 1)
		}
		p.hoverOpen.Set(hopen)
		if ed.popup.shown && !p.popupOpen.Peek() {
			p.popupGen.Set(p.popupGen.Peek() + 1)
		}
		p.popupOpen.Set(ed.popup.shown)
	})
}

// updateParts shows what changed of the parts.
func (ed *editor) updateParts() { ed.syncParts() }

// placeParts places the parts in the editor's box, w×h: the find bar at
// its top right, go to line at its top middle, and the anchors of the
// popovers at the text they attach to.
func (ed *editor) placeParts(w, h float32) {
	p := &ed.parts
	if p.findOpen == nil {
		return
	}
	p.findSize.Set(findBarSize(w))
	if !p.findBox.Valid() {
		return
	}
	// The boxes of the bars over the part of the text that shows: all of
	// the editor, or what the window shows of one as high as its lines.
	top, vh := float32(0), h
	if ed.o.fitContent {
		top = float32(ed.shownY[0])
		vh = max(float32(ed.shownY[1]-ed.shownY[0]), 0)
	}
	p.barPad.Set(ed.trackWidth() + 8)
	if ed.find.open && ed.find.master == nil {
		p.findBox.Place(0, top, w, vh)
		if ed.find.focusQuery && p.queryIn != nil && p.queryIn.Valid() {
			// With the query selected, ready to type over, as
			// ui.FindBar's.
			ed.find.focusQuery = false
			p.queryIn.Focus()
			p.queryIn.SetTextSelection(0, utf8.RuneCountInString(ed.find.query))
		}
	} else {
		p.findBox.Place(0, 0, 0, 0)
	}
	if ed.goTo.open {
		p.goBox.Place(0, top, w, vh)
		if ed.goTo.focus && p.goIn.Valid() {
			ed.goTo.focus = false
			p.goIn.Focus()
		}
	} else {
		p.goBox.Place(0, 0, 0, 0)
	}
	at := func(a ui.Element, off int, open bool) {
		if !open {
			a.Place(-10, -10, 1, 1)
			return
		}
		cr, ok := ed.caretRect(off)
		if !ok {
			a.Place(-10, -10, 1, 1)
			return
		}
		a.Place(ed.textX+cr.X-ed.scrollX, float32(float64(cr.Y)-ed.scrollY), 1, cr.H)
	}
	// A popover whose text a fold hid has nothing to attach to: it
	// closes.
	if ed.popup.shown {
		if _, ok := ed.caretRect(ed.popup.at); !ok {
			ed.closePopup()
		}
	}
	if ed.complete.open() {
		if _, ok := ed.caretRect(ed.complete.at); !ok {
			ed.complete.close()
		}
	}
	if ed.hover.shown {
		if _, ok := ed.caretRect(ed.hover.start); !ok {
			ed.hover.close()
		}
	}
	ed.placeMarkTip()
	at(p.caretAnchor, ed.complete.at, ed.complete.open())
	at(p.hoverAnchor, ed.hover.start, ed.hover.shown)
	at(p.popupAnchor, ed.popup.at, ed.popup.shown)
	if ed.popup.shown && !ed.popup.focused && p.popupPanel.Valid() {
		ed.popup.focused = true
		p.popupPanel.Focus()
	}
}

// armHover waits for the pointer to rest on the text, for the hover.
func (ed *editor) armHover() {
	h := &ed.hover
	p := &ed.parts
	if !h.pending || ed.c == nil {
		return
	}
	if p.hoverAsked == h.restOff && p.hoverWait != nil {
		return
	}
	if p.hoverWait != nil {
		p.hoverWait()
	}
	delay := ed.o.hoverDelay
	if delay <= 0 {
		delay = defaultHoverDelay
	}
	off := h.restOff
	p.hoverAsked = off
	p.hoverWait = ed.c.After(delay, func() {
		p.hoverWait = nil
		if !h.pending || h.restOff != off || !ed.pointerIn || ed.gesture.active {
			return
		}
		h.pending = false
		ed.requestHover(off)
		h.byPointer = true
		ed.update()
	})
}

// scheduleHoverHide hides the hover a grace after the pointer left the
// text hovered, unless it goes into the hover.
func (ed *editor) scheduleHoverHide() {
	p := &ed.parts
	if ed.c == nil || p.hoverHide != nil {
		return
	}
	p.hoverHide = ed.c.After(hoverHideDelay, func() {
		p.hoverHide = nil
		if ed.hover.over || ed.hover.focused {
			return
		}
		ed.closeHover()
		ed.update()
	})
}

func (ed *editor) cancelHoverHide() {
	p := &ed.parts
	if p.hoverHide != nil {
		p.hoverHide()
		p.hoverHide = nil
	}
}

// FindBar is an editor's find bar, as RenderFindBar builds it: the query
// and its options, which the matches follow as they change, and what the
// bar does.
type FindBar struct {
	c  *ui.Context
	ed *editor
}

// Query and Replacement are the texts of the bar's fields, to bind inputs
// to, with QueryInput and ReplacementInput.
func (f *FindBar) Query() *ui.Signal[string]       { return f.ed.parts.query }
func (f *FindBar) Replacement() *ui.Signal[string] { return f.ed.parts.replacement }

// CaseSensitive, WholeWord, Regexp and InSelection are the options of the
// search, to bind toggles to: matching case, whole words only, the query
// as a regular expression (RE2, as package regexp's), and only within the
// selections there were as the option was turned on.
func (f *FindBar) CaseSensitive() *ui.Signal[bool] { return f.ed.parts.caseSens }
func (f *FindBar) WholeWord() *ui.Signal[bool]     { return f.ed.parts.wholeWord }
func (f *FindBar) Regexp() *ui.Signal[bool]        { return f.ed.parts.regex }
func (f *FindBar) InSelection() *ui.Signal[bool]   { return f.ed.parts.inSel }

// Replacing says whether the bar replaces too, as Cmd+Alt+F opens it;
// CanReplace reports that a read-only editor never does.
func (f *FindBar) Replacing() *ui.Signal[bool] { return f.ed.parts.replacing }
func (f *FindBar) CanReplace() bool            { return !f.ed.o.readOnly }

// Matches returns how many matches there are, and the index of the one
// selected, -1 without matches. In a split diff it counts both sides',
// the old side's first.
func (f *FindBar) Matches() (count, current int) {
	fd := &f.ed.find
	fd.search(f.ed)
	if fd.peer != nil {
		fd.peer.search(fd.peerEd)
		return fd.together()
	}
	if len(fd.matches) == 0 {
		return 0, -1
	}
	return len(fd.matches), fd.current
}

// Status says what was found, as "3 of 12", "No results", or "Invalid"
// for a regular expression that is not one; nothing without a query.
// Invalid is true while the query is a regular expression that is not.
func (f *FindBar) Status() *ui.Signal[string] { return f.ed.parts.status }
func (f *FindBar) Invalid() *ui.Signal[bool]  { return f.ed.parts.invalid }

// Size is how much of the default bar the editor's width leaves room
// for: 2 all of it, 1 all but the count, 0 the fields, the button showing
// or hiding the replacement and the close button.
func (f *FindBar) Size() *ui.Signal[int] { return f.ed.parts.findSize }

// Err is the error of a query that is not a valid regular expression.
func (f *FindBar) Err() error { return f.ed.find.err }

// Next and Previous select the next and previous match after the caret,
// round the ends; SelectAll selects every match, with a caret each, and
// closes the bar.
func (f *FindBar) Next()      { f.do(func() { f.ed.find.step(f.ed, 1) }) }
func (f *FindBar) Previous()  { f.do(func() { f.ed.find.step(f.ed, -1) }) }
func (f *FindBar) SelectAll() { f.do(func() { f.ed.find.selectAll(f.ed) }) }

// Replace replaces the match selected and selects the next; ReplaceAll
// replaces every match, as one step of undo. A regular expression's
// replacement expands $1 and ${name}.
func (f *FindBar) Replace()    { f.do(func() { f.ed.find.replaceOne(f.ed) }) }
func (f *FindBar) ReplaceAll() { f.do(func() { f.ed.find.replaceAll(f.ed) }) }

// Close closes the bar, and gives the keyboard back to the text.
func (f *FindBar) Close() { f.do(f.ed.closeFind) }

func (f *FindBar) do(fn func()) {
	f.ed.retry(func() bool { fn(); return true })
	f.ed.update()
}

// QueryInput makes in the field of the query: it takes the focus with
// the query selected as the bar opens, Enter goes to the next match,
// Shift+Enter to the previous, Alt+Enter selects them all, and Escape
// closes the bar. It returns in.
func (f *FindBar) QueryInput(in *ui.TextInputElement) *ui.TextInputElement {
	f.ed.parts.queryIn = in
	return in.OnSubmit(func() {
		mods := f.c.Modifiers()
		switch {
		case mods&ui.Shift != 0:
			f.Previous()
		case mods&ui.Alt != 0:
			f.SelectAll()
		default:
			f.Next()
		}
	})
}

// ReplacementInput makes in the field of the replacement: Enter replaces
// the match selected, Cmd+Enter all of them, and Escape closes the bar.
// It returns in.
func (f *FindBar) ReplacementInput(in *ui.TextInputElement) *ui.TextInputElement {
	return in.OnSubmit(func() {
		if f.c.Modifiers()&ui.Cmd != 0 {
			f.ReplaceAll()
			return
		}
		f.Replace()
	})
}

const (
	findBarReduced   = 520
	findBarCollapsed = 360
)

// findBarSize is how much of the default find bar an editor w wide shows.
func findBarSize(w float32) int {
	switch {
	case w < findBarCollapsed:
		return 0
	case w < findBarReduced:
		return 1
	}
	return 2
}

// The look of the editor's own parts.
var (
	// A bar gives way to a narrow editor too, as wide as the room it has
	// rather than as its field.
	partPanel = style.Of(
		style.MinWidth(0), style.Gap(4), style.Padding(6), style.Background(style.Palette.Surface), style.BorderWidth(1), style.BorderColor(style.Palette.Border),
		style.Radius(6), style.Shadow(style.BoxShadow{Y: 2, Blur: 8, Color: style.RGBA(0, 0, 0, 0.18)}),
	)
	// A field gives way to the bar's buttons in a narrow editor: they keep
	// their size, and it takes what room is left.
	partField  = style.Of(style.Width(220), style.MinWidth(0), style.MinHeight(24), style.Padding(3, 6), style.FontSize(12))
	partButton = style.Of(style.Padding(2, 6), style.MinHeight(22), style.FontSize(12))
	partToggle = style.Of(
		style.Padding(2, 5), style.MinHeight(22), style.FontSize(11),
		style.Checked(style.Background(style.Palette.Accent), style.TextColor(style.Palette.AccentText)),
	)
	partStatus = style.Of(style.FontSize(11), style.TextColor(style.Palette.TextMuted), style.MinWidth(64))
)

// themeRadius rounds a bar's corners by the window theme's Radius, as
// the controls in it are.
func themeRadius() style.Attr {
	c := ui.Current()
	return style.Radius(func() float32 { return max(c.Theme().Radius, 0) })
}

// DefaultFindBar fills bar with the editor's own find bar: the query and
// its options, the count of matches and the buttons going through them,
// and the replacement below it while replacing. In a narrow editor it
// leaves out the count, then all but the fields, the button showing or
// hiding the replacement and the close button.
func DefaultFindBar(bar ui.Element, f *FindBar) {
	tx := f.ed.texts
	bar.Style(partPanel, themeRadius())
	size := f.Size()
	button := func(label, tip string, fn func()) ui.Element {
		return ui.Button(label).Label(tip).Tooltip(tip).Style(partButton).OnClick(fn)
	}
	toggle := func(on *ui.Signal[bool], label, tip string) {
		ui.Button(label).Label(tip).Tooltip(tip).Style(partToggle).Checked(on).OnClick(func() { on.Set(!on.Peek()) })
	}
	ui.Row().Style(style.Gap(4)).Children(func() {
		in := f.QueryInput(ui.TextInput(f.Query()).Placeholder(tx.Find()))
		in.Label(tx.Find()).Style(style.Dynamic(func() style.Attr {
			s := partField
			if f.Invalid().Get() {
				s = style.Of(s, style.BorderColor(style.Palette.Danger))
			}
			return s
		}))
		ui.Show(func() bool { return size.Get() > 0 }, func() {
			toggle(f.CaseSensitive(), "Aa", tx.MatchCase())
			toggle(f.WholeWord(), "ab", tx.MatchWholeWord())
			toggle(f.Regexp(), ".*", tx.UseRegularExpression())
			toggle(f.InSelection(), "[ ]", tx.FindInSelection())
		})
		ui.Show(func() bool { return size.Get() > 1 }, func() {
			ui.Text(f.Status()).Style(partStatus).Role(ui.RoleStatus)
		})
		ui.Show(func() bool { return size.Get() > 0 }, func() {
			button("↑", tx.PreviousMatch(), f.Previous)
			button("↓", tx.NextMatch(), f.Next)
		})
		if f.CanReplace() {
			r := f.Replacing()
			button("⇄", tx.Replace(), func() { r.Set(!r.Peek()) })
		}
		button("✕", tx.Close(), f.Close)
	})
	ui.Show(f.Replacing(), func() {
		ui.Row().Style(style.Gap(4)).Children(func() {
			f.ReplacementInput(ui.TextInput(f.Replacement()).Placeholder(tx.Replace())).Label(tx.Replace()).Style(partField)
			ui.Show(func() bool { return size.Get() > 0 }, func() {
				button(tx.Replace(), tx.Replace(), f.Replace)
				button(tx.ReplaceAll(), tx.ReplaceAll(), f.ReplaceAll)
			})
		})
	})
}

// GoToLineBar is an editor's go to line bar, as RenderGoToLine builds it:
// line[:column], or +n and -n lines from the caret, which the editor
// scrolls to as it is typed, as Zed's.
type GoToLineBar struct {
	c  *ui.Context
	ed *editor
}

// Text is the text of the bar's field, to bind an input to, with Input.
func (g *GoToLineBar) Text() *ui.Signal[string] { return g.ed.parts.goText }

// Input makes in the bar's field: it takes the focus as the bar opens,
// Enter goes to the line, and Escape closes the bar where the editor
// was. It returns in.
func (g *GoToLineBar) Input(in *ui.TextInputElement) *ui.TextInputElement {
	g.ed.parts.goIn = in.Element
	return in.OnSubmit(g.Go)
}

// Cursor is where the newest caret is, and LineCount how many lines there
// are, as the bar tells.
func (g *GoToLineBar) Cursor() Pos    { return posOf(g.ed.view.text, g.ed.primary().head) }
func (g *GoToLineBar) LineCount() int { return g.ed.view.text.LineCount() }

// Status says where the caret is, as "Line 3 of 40, column 5", and Range
// what may be typed.
func (g *GoToLineBar) Status() *ui.Signal[string] { return g.ed.parts.goStatus }
func (g *GoToLineBar) Range() *ui.Signal[string]  { return g.ed.parts.goRange }

// Target is the line and column typed, from 0, and whether the text is
// one.
func (g *GoToLineBar) Target() (Pos, bool) {
	line, col, ok := g.ed.goTo.target(g.ed)
	return Pos{line, col}, ok
}

// Go moves the caret to the line typed and closes the bar; Close closes
// it where the editor was.
func (g *GoToLineBar) Go() {
	ed := g.ed
	if line, col, ok := ed.goTo.target(ed); ok {
		off := offsetOf(ed.view.text, Pos{line, col})
		ed.goTo.open = false
		ed.setSels([]sel{ed.newSel(off, off)}, revealCenter)
		ed.askRevealNow(off)
		ed.refocus = true
	}
	ed.update()
}
func (g *GoToLineBar) Close() {
	g.ed.goTo.close(g.ed)
	g.ed.update()
}

// DefaultGoToLine fills bar with the editor's own go to line bar: the
// field, and where the caret is.
func DefaultGoToLine(bar ui.Element, g *GoToLineBar) {
	tx := g.ed.texts
	bar.Style(partPanel, themeRadius(), style.Direction(style.Horizontal), style.Align(style.Center), style.Gap(8))
	g.Input(ui.TextInput(g.Text()).Placeholder(g.Range().Peek())).Label(tx.GoToLine()).Style(partField)
	ui.Text(g.Status()).Style(partStatus)
}

// previewGoTo scrolls to the line typed in the go to line bar.
func (ed *editor) previewGoTo() {
	g := &ed.goTo
	if !g.open {
		return
	}
	if line, col, ok := g.target(ed); ok && line != g.preview {
		g.preview = line
		if cr, ok := ed.caretRect(offsetOf(ed.view.text, Pos{line, col})); ok && !ed.o.fitContent {
			ed.setScroll(float64(cr.Y) - float64(ed.viewH-min(cr.H, ed.viewH))/2)
		}
	}
}

// CompletionMenu is an editor's list of completions, as
// RenderCompletions builds it: the completions matching the word typed,
// best first, and the one chosen, which the arrows move and Enter or Tab
// inserts.
type CompletionMenu struct {
	c  *ui.Context
	ed *editor
}

// Items returns the completions shown, best first.
func (m *CompletionMenu) Items() []Completion {
	cc := &m.ed.complete
	out := make([]Completion, len(cc.filtered))
	for i, idx := range cc.filtered {
		out[i] = cc.items[idx]
	}
	return out
}

// Selected is the index in Items of the completion chosen, which a
// binding reading it follows.
func (m *CompletionMenu) Selected() *ui.Signal[int] { return m.ed.parts.compSel }

// Prefix is the word typed, which the completions match.
func (m *CompletionMenu) Prefix() string { return m.ed.complete.prefix }

// Item makes the row of completion i of Items: checked while chosen, and
// inserting it when clicked. Style it and fill it as the row of a list.
func (m *CompletionMenu) Item(i int) ui.Element {
	cc := &m.ed.complete
	it := cc.items[cc.filtered[i]]
	sel := m.Selected()
	return ui.Box().Role(ui.RoleListItem).Label(it.Label).Checked(func() bool { return sel.Get() == i }).
		OnClick(func() { m.Choose(i) })
}

// Choose inserts completion i of Items in place of the word typed, and
// closes the list; Close closes it.
func (m *CompletionMenu) Choose(i int) {
	ed := m.ed
	if i >= 0 && i < len(ed.complete.filtered) {
		ed.complete.selected = i
		ed.retry(func() bool { return ed.acceptCompletion() })
		ed.refocus = true
		ed.update()
	}
}
func (m *CompletionMenu) Close() {
	m.ed.complete.close()
	m.ed.update()
}

// Font is the editor's font, LineHeight the height of its lines, and
// Theme its colors, to show code as the editor does: the list is built
// anew as the theme changes.
func (m *CompletionMenu) Font() Font          { return m.ed.view.font }
func (m *CompletionMenu) LineHeight() float32 { return m.ed.view.lineHeight }
func (m *CompletionMenu) Theme() *Theme       { return m.ed.theme }

// Icon returns a letter or symbol for a kind of completion, and Token the
// kind of token it is, whose color tints it, as the default list shows.
func (k CompletionKind) Icon() string {
	switch k {
	case CompletionKeyword:
		return "k"
	case CompletionFunction, CompletionMethod:
		return "ƒ"
	case CompletionVariable:
		return "x"
	case CompletionField:
		return "·"
	case CompletionType:
		return "T"
	case CompletionModule:
		return "{}"
	case CompletionConstant:
		return "π"
	case CompletionSnippet:
		return "⌘"
	}
	return "≡"
}

func (k CompletionKind) Token() TokenKind {
	switch k {
	case CompletionKeyword:
		return TokenKeyword
	case CompletionFunction, CompletionMethod:
		return TokenFunction
	case CompletionField:
		return TokenProperty
	case CompletionType, CompletionModule:
		return TokenType
	case CompletionConstant:
		return TokenConstant
	}
	return TokenText
}

// maxCompletionRows is how many completions the default list shows.
const maxCompletionRows = 50

// DefaultCompletions fills panel with the editor's own list of
// completions, as Zed's: each with its kind, label and detail, and the
// documentation of the one chosen below them.
func DefaultCompletions(panel ui.Element, m *CompletionMenu) {
	ct := m.Theme()
	font := m.Font()
	lh := m.LineHeight()
	panel.Style(style.Padding(4), style.MinWidth(240), style.MaxWidth(600))
	items := m.Items()
	row := style.Of(
		style.Direction(style.Horizontal), style.Align(style.Center), style.Gap(8), style.Padding(1, 6), style.Radius(4), style.Height(lh+2),
		style.Checked(style.Background(style.Palette.Selection)),
	)
	ui.ScrollView().Style(style.MaxHeight(lh*9 + 18)).Children(func() {
		for i, it := range items {
			if i >= maxCompletionRows {
				break
			}
			m.Item(i).Style(row).Children(func() {
				ui.Text(it.Kind.Icon()).Style(style.Font(font.Family), style.FontSize(font.Size-1), style.TextColor(ct.TokenColor(it.Kind.Token())), style.Width(16))
				ui.Text(it.Label).Style(style.Font(font.Family), style.FontSize(font.Size), style.TextColor(ct.Text), style.NoWrap(true))
				if it.Detail != "" {
					ui.Text(it.Detail).Style(style.FontSize(font.Size-1), style.TextColor(style.Palette.TextMuted), style.NoWrap(true), style.Grow(1), style.TextAlign(style.End))
				}
			})
		}
	})
	sel := m.Selected()
	ui.Dynamic(func() {
		s := sel.Get()
		if s >= 0 && s < len(items) && items[s].Documentation != "" {
			ui.Divider()
			ui.Text(items[s].Documentation).Style(style.FontSize(12), style.TextColor(style.Palette.TextMuted), style.MaxWidth(560), style.Padding(2, 6))
		}
	})
}

// HoverCard is what an editor shows of the text under the pointer, as
// RenderHover builds it: the diagnostics there, and what the app gave
// ShowHover.
type HoverCard struct {
	c  *ui.Context
	ed *editor
}

// Diagnostics are the diagnostics of the text hovered.
func (h *HoverCard) Diagnostics() []Diagnostic { return h.ed.hover.diags }

// Text is the text ShowHover gave, and Content makes what its function
// makes, when it gave one.
func (h *HoverCard) Text() string { return h.ed.hover.text }
func (h *HoverCard) Content() {
	if b := h.ed.hover.build; b != nil {
		b()
	}
}

// Range is the text hovered, from start to end.
func (h *HoverCard) Range() (start, end int) { return h.ed.hover.start, h.ed.hover.end }

// Font is the editor's font, and Theme its colors: the hover is built
// anew as the theme changes.
func (h *HoverCard) Font() Font    { return h.ed.view.font }
func (h *HoverCard) Theme() *Theme { return h.ed.theme }

// DefaultHover fills panel with the editor's own hover, as Zed's: the
// diagnostics with bars of their severity's color, then the text in the
// editor's font and what the app makes.
func DefaultHover(panel ui.Element, h *HoverCard) {
	ct := h.Theme()
	panel.Style(style.Padding(8), style.Gap(6), style.MaxWidth(600))
	for _, d := range h.Diagnostics() {
		ui.Row().Style(style.Gap(6), style.Align(style.Stretch)).Children(func() {
			ui.Box().Style(style.Width(3), style.Radius(1.5), style.Background(ct.SeverityColor(d.Severity)))
			msg := d.Message
			if d.Source != "" {
				msg += " (" + d.Source + ")"
			}
			ui.Text(msg).Style(style.FontSize(12))
		})
	}
	if text := h.Text(); text != "" {
		ui.Text(text).Style(style.Font(h.Font().Family), style.FontSize(h.Font().Size), style.TextColor(ct.Text)).Selectable()
	}
	h.Content()
}

// popup is what ShowPopup shows: the app's panel below the caret at an
// offset, which takes the keyboard while it is open.
type popup struct {
	shown bool
	at    int
	build func(panel ui.Element)
	// version is the text's as it opened: an edit closes it, as what it
	// listed, the usages of a word, are of the text before it.
	version uint64
	// focused says the panel was given the keyboard.
	focused bool
}

// ShowPopup shows a panel of the app's below the caret at offset, above
// the window's content, as the usages or the implementations of the word
// there a go to finds, to choose one from: build styles and fills the
// panel, once as it opens. The panel takes the keyboard as it opens, for
// its own keys, as the arrows moving through a list; Escape, a press
// outside it, an edit or ClosePopup closes it, and gives the keyboard
// back to the editor. Showing another replaces it.
func (st *State) ShowPopup(offset int, build func(panel ui.Element)) {
	st.ensure()
	p := &st.ed.popup
	offset = max(0, min(offset, st.ed.view.text.Len()))
	if p.shown {
		// Another: made anew.
		st.ed.parts.popupOpen.Set(false)
	}
	p.shown, p.at, p.build, p.version, p.focused = true, offset, build, st.ed.view.version, false
	st.ed.update()
}

// ClosePopup closes what ShowPopup shows, as a choice in it is made.
func (st *State) ClosePopup() {
	st.ensure()
	st.ed.closePopup()
	st.ed.update()
}

// PopupShown reports whether what ShowPopup shows is open.
func (st *State) PopupShown() bool { return st.ed.popup.shown }

func (ed *editor) closePopup() {
	if !ed.popup.shown {
		return
	}
	if ed.popup.focused {
		ed.refocus = true
	}
	ed.popup = popup{}
}

// hoverDelayOr returns the hover's delay.
func hoverDelayOr(d time.Duration) time.Duration {
	if d <= 0 {
		return defaultHoverDelay
	}
	return d
}

var _ = l10n.In

// mirror returns a signal of a part that mirrors the editor's state:
// syncParts writes it as the editor changes, which may be while a
// binding or a layout runs, so the write is one the graph expects.
func mirror[T comparable](v T) *ui.Signal[T] { return ui.NewSignal(v).OwnedWrite() }
