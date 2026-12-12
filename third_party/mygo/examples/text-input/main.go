// A custom text field built from MyGo's text-input and layout primitives.
// Run with: go run ./examples/text-input
package main

import (
	"fmt"
	"log"
	"unicode/utf8"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/internal/platform"
	"github.com/egoist/mygo/internal/text"
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

// pad is the room around the text inside the field.
const pad = 12

var fieldFont = s.FontSize(18)

// field is application-owned state. A larger editor can substitute its own
// buffer, selections, range attributes and history without changing the API.
type field struct {
	text      string
	selection ui.TextInputSelection
	marked    *ui.TextInputRange
	layout    *text.Layout
	bounds    text.Boundaries
	// el is the field's element, painted again as the text or the
	// selection changes; pressing whether the pointer drags a selection.
	el       ui.Element
	pressing bool
	// value is the text, for what shows it elsewhere (its count).
	value *ui.Signal[string]
}

func newField(s string) *field {
	f := &field{text: s, value: ui.NewSignal(s)}
	end := ui.UTF16Len(s)
	f.selection = ui.TextInputSelection{Range: ui.TextInputRange{Start: end, End: end}}
	f.shape()
	return f
}

func (f *field) shape() {
	f.layout = ui.ShapeText(f.text, fieldFont, 0)
	f.bounds.Reset(f.layout.Runes)
}

// changed paints the field again after an edit or a move of the caret.
func (f *field) changed() {
	f.value.Set(f.text)
	f.el.Repaint()
}

// rune and unit convert between the UTF-16 offsets of the system's text
// services and the runes of the layout.
func (f *field) rune(unit int) int {
	return utf8.RuneCountInString(f.text[:ui.UTF16ByteOffset(f.text, unit)])
}
func (f *field) unit(r int) int {
	r = max(0, min(r, len(f.layout.Runes)))
	return ui.UTF16Len(string(f.layout.Runes[:r]))
}

func (f *field) TextForRange(r ui.TextInputRange) (string, ui.TextInputRange) {
	a, z := ui.UTF16ByteOffset(f.text, r.Start), ui.UTF16ByteOffset(f.text, r.End)
	return f.text[a:z], ui.TextInputRange{Start: ui.UTF16Len(f.text[:a]), End: ui.UTF16Len(f.text[:z])}
}
func (f *field) Selection() ui.TextInputSelection { return f.selection }
func (f *field) MarkedRange() (ui.TextInputRange, bool) {
	if f.marked != nil {
		return *f.marked, true
	}
	return ui.TextInputRange{}, false
}
func (f *field) target(r *ui.TextInputRange) ui.TextInputRange {
	if r != nil {
		return *r
	}
	if f.marked != nil {
		return *f.marked
	}
	return f.selection.Range
}
func (f *field) ReplaceText(r *ui.TextInputRange, s string) {
	wanted := f.target(r)
	a, z := ui.UTF16ByteOffset(f.text, wanted.Start), ui.UTF16ByteOffset(f.text, wanted.End)
	f.text = f.text[:a] + s + f.text[z:]
	end := wanted.Start + ui.UTF16Len(s)
	f.selection = ui.TextInputSelection{Range: ui.TextInputRange{Start: end, End: end}}
	f.marked = nil
	f.shape()
	f.changed()
}
func (f *field) SetMarkedText(r *ui.TextInputRange, s string, selected ui.TextInputRange) {
	wanted := f.target(r)
	f.ReplaceText(&wanted, s)
	mark := ui.TextInputRange{Start: wanted.Start, End: wanted.Start + ui.UTF16Len(s)}
	f.marked = &mark
	f.selection = ui.TextInputSelection{Range: ui.TextInputRange{Start: mark.Start + selected.Start, End: mark.Start + selected.End}}
	f.changed()
}
func (f *field) UnmarkText() { f.marked = nil; f.changed() }
func (f *field) BoundsForRange(r ui.TextInputRange) (ui.Rect, ui.TextInputRange, bool) {
	x, y, h := f.layout.Caret(f.rune(r.Start))
	b := ui.Rect{X: x, Y: y, W: 1, H: h}
	if r.Start != r.End {
		if rects := f.layout.Selection(f.rune(r.Start), f.rune(r.End)); len(rects) > 0 {
			b = ui.Rect(rects[0])
		}
	}
	b.X += pad
	b.Y += pad
	return b, r, true
}
func (f *field) IndexForPoint(p ui.Point) (int, bool) {
	return f.unit(f.layout.IndexAt(p.X-pad, p.Y-pad)), true
}

// Command takes the Edit menu's commands while the field has the focus.
func (f *field) Command(name string, run bool) bool {
	switch name {
	case "selectAll", "paste":
	case "copy", "cut", "delete":
		if f.selection.Range.Start == f.selection.Range.End {
			return false
		}
	default:
		return false
	}
	if !run {
		return true
	}
	switch name {
	case "selectAll":
		f.selection = ui.TextInputSelection{Range: ui.TextInputRange{End: ui.UTF16Len(f.text)}}
		f.changed()
	case "copy", "cut":
		s, _ := f.TextForRange(f.selection.Range)
		mygo.Clipboard.WriteText(s)
		if name == "cut" {
			f.ReplaceText(nil, "")
		}
	case "paste":
		f.ReplaceText(nil, mygo.Clipboard.ReadText())
	case "delete":
		f.ReplaceText(nil, "")
	}
	return true
}

func (f *field) move(to int, extend bool) {
	defer f.changed()
	if !extend {
		f.selection = ui.TextInputSelection{Range: ui.TextInputRange{Start: to, End: to}}
		return
	}
	anchor := f.selection.Range.Start
	if f.selection.Reversed {
		anchor = f.selection.Range.End
	}
	f.selection = ui.TextInputSelection{Range: ui.TextInputRange{Start: min(anchor, to), End: max(anchor, to)}, Reversed: to < anchor}
}

func (f *field) pointer(ev ui.PointerEvent) {
	switch ev.Kind {
	case ui.PointerPress:
		to, _ := f.IndexForPoint(ui.Point{X: ev.X, Y: ev.Y})
		f.move(to, ev.Mods&ui.Shift != 0)
		f.pressing = true
	case ui.PointerMove:
		if f.pressing {
			to, _ := f.IndexForPoint(ui.Point{X: ev.X, Y: ev.Y})
			f.move(to, true)
		}
	case ui.PointerRelease, ui.PointerCancel:
		f.pressing = false
	}
}

func (f *field) key(ev ui.KeyEvent) bool {
	shift := ev.Mods&ui.Shift != 0
	if ev.Mods&^ui.Shift == ui.Cmd {
		switch ev.Key {
		case ui.KeyA:
			return f.Command("selectAll", true)
		case ui.KeyC:
			return f.Command("copy", true)
		case ui.KeyX:
			return f.Command("cut", true)
		case ui.KeyV:
			return f.Command("paste", true)
		}
	}
	r := f.selection.Range
	switch ev.Key {
	case ui.KeyHome:
		f.move(0, shift)
	case ui.KeyEnd:
		f.move(ui.UTF16Len(f.text), shift)
	case ui.KeyLeft, ui.KeyRight:
		caret := f.selection.Caret()
		if !shift && r.Start != r.End {
			caret = r.Start
			if ev.Key == ui.KeyRight {
				caret = r.End
			}
		} else if ev.Key == ui.KeyLeft {
			caret = f.unit(f.bounds.PrevGrapheme(f.rune(caret)))
		} else {
			caret = f.unit(f.bounds.NextGrapheme(f.rune(caret)))
		}
		f.move(caret, shift)
	case ui.KeyBackspace, ui.KeyDelete:
		if r.Start == r.End {
			next := f.unit(f.bounds.PrevGrapheme(f.rune(r.Start)))
			if ev.Key == ui.KeyDelete {
				next = f.unit(f.bounds.NextGrapheme(f.rune(r.End)))
			}
			r = ui.TextInputRange{Start: min(next, r.Start), End: max(next, r.End)}
		}
		f.ReplaceText(&r, "")
	default:
		return false
	}
	return true
}

var (
	page  = s.Of(s.Width(s.Fill), s.Height(s.Fill), s.Padding(24), s.Gap(12))
	title = s.Of(s.FontSize(22), s.FontWeight(s.Bold))
	muted = s.TextColor(s.Palette.TextMuted)
	box   = s.Of(s.Height(60), s.Background(s.Palette.Surface), s.BorderWidth(1), s.BorderColor(s.Palette.Border), s.Radius(6),
		s.Cursor(s.CursorText), s.Focused(s.BorderColor(s.Palette.Focus)))
)

func (f *field) view() {
	ui.Column().Style(page).Children(func() {
		ui.Text("Application-owned text input").Style(title)
		ui.Text("Click, type, compose with your input method, select with Shift, and use the Edit menu.").Style(muted)
		f.el = ui.Box().Style(box).Label("Custom text field").Role(ui.RoleTextField).
			Access(func(n *platform.AccessNode) { n.Value = f.text }).
			TextInputClient(f).OnKey(f.key).OnPointer(f.pointer).Draw(f.draw)
		f.el.Focus()
		ui.Text(func() string { return fmt.Sprintf("%d characters", utf8.RuneCountInString(f.value.Get())) }).Style(muted)
		ui.Text("Storage, navigation, clipboard policy and rendering belong to this example; the primitive supplies native text services.").Style(muted)
	})
}

// draw paints the selection, the text and the caret.
func (f *field) draw(p *ui.Painter, r ui.Rect) {
	t := p.Theme()
	for _, b := range f.layout.Selection(f.rune(f.selection.Range.Start), f.rune(f.selection.Range.End)) {
		p.Fill(ui.Rect{X: r.X + pad + b.X, Y: r.Y + pad + b.Y, W: b.W, H: b.H}, t.Selection, 0)
	}
	p.Text(f.layout, r.X+pad, r.Y+pad, t.Text)
	if f.selection.Range.Start == f.selection.Range.End && f.el.Focused() {
		x, y, h := f.layout.Caret(f.rune(f.selection.Caret()))
		p.Fill(ui.Rect{X: r.X + pad + x, Y: r.Y + pad + y, W: 1.5, H: h}, t.Accent, 0)
	}
}

func main() {
	f := newField("Type here: é, 😀, العربية, עברית")
	mygo.App.WhenReady(func() {
		mygo.App.SetMenu(mygo.NewMenu([]*mygo.MenuItem{{Role: mygo.RoleAppMenu}, {Role: mygo.RoleEditMenu}}))
		mygo.NewWindow(mygo.WindowOptions{Title: "Text input primitive", Width: 760, Height: 240, Content: ui.View(f.view)})
	})
	if err := mygo.App.Run(); err != nil {
		log.Fatal(err)
	}
}
