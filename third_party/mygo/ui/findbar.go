package ui

import (
	"github.com/egoist/mygo/internal/platform"
	"github.com/egoist/mygo/style"
)

// findLook is the look of find bars, made as the first of them is
// (lazy).
type findLook struct {
	findBarStyle    style.Attr
	findInputStyle  style.Attr
	findStatusStyle style.Attr
	findStepStyle   style.Attr
}

var findLookOf lazy[findLook]

func findLooks() *findLook {
	return findLookOf.get(func() findLook {
		return findLook{
			findBarStyle: style.Of(
				style.Direction(style.Horizontal), style.Align(style.Center), style.Gap(8), style.Padding(6, 12), style.NoShrink(true),
				style.Background(style.Palette.Surface),
			),
			findInputStyle:  style.Of(style.Grow(1), style.MinWidth(100), style.MaxWidth(360), style.Padding(6, 10, 6, 28)),
			findStatusStyle: style.Of(style.MinWidth(72), style.TextColor(style.Palette.TextMuted), style.NoWrap(true)),
			findStepStyle:   style.Of(buttonStyle.get(), style.Padding(6, 8)),
		}
	})
}

// FindBar shows a bar for finding text while open is true, as Safari's and
// Xcode's: a field of query, which takes the focus as the bar opens with
// the last query selected, how many matches there are, previous and next
// buttons choosing current among them, and Done. Enter in the field goes
// to the next match, Shift+Enter to the previous, as do Cmd+G and
// Shift+Cmd+G on macOS, F3 and Shift+F3 elsewhere, round the ends; Escape
// and Done close the bar. The app finds: matches counts the matches of
// query, which the bar follows, and the app shows match current, from 0,
// which the bar keeps below the count. Assistive technology hears the
// count as it changes.
//
//	ui.Shortcut(ui.Cmd, ui.KeyF, func() { finding.Set(true) })
//	found := ui.NewMemo(func() []int { return find(doc.Get(), query.Get()) })
//	ui.FindBar(finding, query, func() int { return len(found.Get()) }, match)
func FindBar(open *Signal[bool], query *Signal[string], matches func() int, current *Signal[int]) {
	c := cur()
	e := c.e
	f := c.formatsOf()
	Show(open, func() {
		bar := c.add(kindBox).baseStyle(findLooks().findBarStyle).Role(RoleToolbar).Label(func() string { return f.texts().Find() })
		count := NewMemo(matches)
		// current stays a match.
		Watch(func() [2]int { return [2]int{count.Get(), current.Get()} }, func(ni, _ [2]int) {
			if n, i := ni[0], ni[1]; i >= n && i > 0 || i < 0 {
				current.Set(max(0, min(i, n-1)))
			}
		})
		step := func(d int) {
			if n := count.Peek(); n > 0 {
				current.Set((current.Peek() + d + n) % n)
			}
		}
		next, prev := Key(KeyF3), Shift
		mods := Modifiers(0)
		if platform.MacKeys {
			next, mods = KeyG, Cmd
		}
		bar.Children(func() {
			Shortcut(mods, next, func() { step(1) })
			Shortcut(prev|mods, next, func() { step(-1) })
			in := TextInput(query)
			in.ed.search = true
			in.baseStyle(inputStyle.get(), findLooks().findInputStyle)
			in.Children(func() { magnifier(c) })
			in.Label(func() string { return f.texts().Find() })
			// The placeholder follows the app's language.
			in.Placeholder(func() string { return f.texts().Find() })
			in.OnSubmit(func() {
				if e.mods&Shift != 0 {
					step(-1)
				} else {
					step(1)
				}
			})
			// Opening the bar focuses its field, with what was found before
			// chosen, ready to type over.
			in.ed.anchor, in.ed.caret = 0, in.ed.n()
			in.Focus()
			Text(func() string {
				n := count.Get()
				switch {
				case query.Get() == "":
					return ""
				case n == 0:
					return f.texts().NoMatches()
				}
				return f.texts().Matches(current.Get()+1, n)
			}).Style(findLooks().findStatusStyle).Role(RoleStatus)
			for _, up := range []bool{true, false} {
				b := c.add(kindBox).baseStyle(findLooks().findStepStyle).Focusable().Role(RoleButton)
				b.Label(func() string {
					if up {
						return f.texts().Previous()
					}
					return f.texts().Next()
				})
				b.Disabled(func() bool { return count.Get() == 0 })
				b.OnClick(func() {
					if up {
						step(-1)
					} else {
						step(1)
					}
				})
				b.Children(func() {
					Box().Style(style.Width(12), style.Height(12), style.NoShrink(true)).Draw(func(p *Painter, r Rect) {
						cx, cy, d := r.X+r.W/2, r.Y+r.H/2, r.W/4
						var path Path
						if up {
							path.MoveTo(cx-d, cy+d/2).LineTo(cx, cy-d/2).LineTo(cx+d, cy+d/2)
						} else {
							path.MoveTo(cx-d, cy-d/2).LineTo(cx, cy+d/2).LineTo(cx+d, cy-d/2)
						}
						p.StrokePath(&path, 1.5, style.Palette.Text)
					})
				})
			}
			Button(func() string { return f.texts().Done() }).OnClick(func() { open.Set(false) })
		})
		Divider()
		bar.OnKey(func(k KeyEvent) bool {
			if k.Key == KeyEscape && k.Mods == 0 {
				open.Set(false)
				return true
			}
			return false
		})
	})
}
