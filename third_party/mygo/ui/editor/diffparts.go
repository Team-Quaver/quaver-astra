package editor

import (
	"github.com/egoist/mygo/internal/l10n"
	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

// The parts of a diff viewer around its lines, as Pierre's diffs render
// them: the separators of unchanged lines and of a patch's hunks, the
// actions on a change, and the button on the gutter. The viewer places
// each, and a render function of the DiffState styles and fills it
// (RenderSeparator and the others), else the viewer's own look
// (DefaultSeparator and the others).

// DiffSeparator is a separator of a diff, as RenderSeparator builds it:
// unchanged lines collapsed between changes, which it expands, or the
// header of a patch's hunk.
type DiffSeparator struct {
	// Lines is how many unchanged lines it collapses, 0 for a header.
	Lines int
	// Step is how many lines ExpandUp and ExpandDown show, the
	// DiffState's ExpansionLines.
	Step int
	// First and Last report that it is before the first change, or after
	// the last, which expand one way only: up toward the change, or down
	// from it.
	First, Last bool
	// Header is the header of a patch's hunk (SetPatch), as
	// "@@ -12,7 +12,8 @@ func main", for a separator of no lines.
	Header string
	// Blank is set for the half over the new side of a separator of a
	// split view with Connectors, where each side has its own: it shows
	// the bar alone, the old side's half the text and the buttons.
	Blank bool

	d     *DiffState
	a     int // the old line its gap starts at
	theme *Theme
	font  Font
	// oldWidth is the old side's width in a split view, which a header's
	// text keeps to, as the separator spans the new side too; 0 in a
	// unified view.
	oldWidth float32
}

// ExpandUp shows Step more of its lines, those right above the change
// below it; ExpandDown those right below the change above it; ExpandAll
// all of them.
func (s *DiffSeparator) ExpandUp()   { s.d.expand(s.a, -1, false) }
func (s *DiffSeparator) ExpandDown() { s.d.expand(s.a, 1, false) }
func (s *DiffSeparator) ExpandAll()  { s.d.expand(s.a, 1, true) }

// Font is the viewer's font, and Theme its colors.
func (s *DiffSeparator) Font() Font    { return s.font }
func (s *DiffSeparator) Theme() *Theme { return s.theme }

// DefaultSeparator builds the viewer's own separator into sep, as
// Pierre's: a bar with chevrons expanding the lines up and down, or all
// of them when they are few, and "N unmodified lines", which expands them
// all; or a hunk's header. Shift expands all the lines from any button.
func DefaultSeparator(sep ui.Element, s *DiffSeparator) {
	c := ui.Current()
	tx := l10n.In(c.Locale())
	ct := s.Theme()
	const pad = 4
	sep.Style(style.Padding(pad))
	bar := ui.Row().Style(
		style.Grow(1), style.Height(style.Fill), style.Align(style.Center), style.Gap(4), style.Padding(0, 12), style.Radius(6),
		style.Background(ct.tint(mixLab(ct.baseBackground(), ct.Text, 0.06))),
	)
	bar.Children(func() {
		if s.Blank {
			return
		}
		if s.Lines == 0 {
			st := style.Of(style.Font(s.Font().Family), style.FontSize(s.Font().Size-1), style.TextColor(style.Palette.TextMuted), style.SingleLine(true))
			if s.oldWidth > 0 {
				// Cut at the line between the sides.
				st = style.Of(st, style.MaxWidth(max(s.oldWidth-pad-24, 1)))
			}
			ui.Text(s.Header).Style(st)
			return
		}
		expand := func(fn func()) func() {
			return func() {
				if c.Modifiers()&ui.Shift != 0 {
					s.ExpandAll()
					return
				}
				fn()
			}
		}
		chevron := func(dir int, label string, fn func()) {
			ui.Box().Label(label).Tooltip(label).Style(
				style.Width(20), style.Height(20), style.Radius(4), style.Cursor(style.CursorPointer),
				style.Hover(style.Background(ct.Text.Alpha(0.08))),
			).OnClick(expand(fn)).Draw(func(p *ui.Painter, r ui.Rect) {
				cx, cy, d := r.X+r.W/2, r.Y+r.H/2, float32(3.5)
				col := p.Theme().TextMuted
				switch dir {
				case 1:
					polyline(p, []ui.Point{{X: cx - d, Y: cy - d/2}, {X: cx, Y: cy + d/2}, {X: cx + d, Y: cy - d/2}}, 1.5, col)
				case -1:
					polyline(p, []ui.Point{{X: cx - d, Y: cy + d/2}, {X: cx, Y: cy - d/2}, {X: cx + d, Y: cy + d/2}}, 1.5, col)
				default:
					polyline(p, []ui.Point{{X: cx - d, Y: cy - 2}, {X: cx, Y: cy - 2 - d}, {X: cx + d, Y: cy - 2}}, 1.5, col)
					polyline(p, []ui.Point{{X: cx - d, Y: cy + 2}, {X: cx, Y: cy + 2 + d}, {X: cx + d, Y: cy + 2}}, 1.5, col)
				}
			})
		}
		switch {
		case s.First:
			chevron(-1, tx.ExpandUp(), s.ExpandUp)
		case s.Last:
			chevron(1, tx.ExpandDown(), s.ExpandDown)
		case s.Lines <= s.Step:
			chevron(0, tx.ExpandAll(), s.ExpandAll)
		default:
			chevron(1, tx.ExpandDown(), s.ExpandDown)
			chevron(-1, tx.ExpandUp(), s.ExpandUp)
		}
		label := tx.UnmodifiedLines(s.Lines)
		ui.Box().Label(tx.Expand(label)).Style(style.Padding(2, 4), style.Radius(4), style.Cursor(style.CursorPointer)).
			OnClick(s.ExpandAll).Children(func() {
			ui.Text(label).Style(style.FontSize(s.Font().Size-1), style.TextColor(style.Palette.TextMuted))
		})
	})
}

// buildSeparators places the separators in view across the viewer, both
// sides of a split one, over the room the lines leave them, and builds
// them.

// DiffHunkActions are the actions on a change of a diff, as
// RenderHunkActions builds them: reverting it, or keeping it.
type DiffHunkActions struct {
	// Index is the change's, in Hunks, and Hunk the change.
	Index int
	Hunk  DiffHunk

	d *DiffState
}

// Revert puts the change's old lines back in New; Keep makes its new
// lines Old's, so that it is no longer a change.
func (a *DiffHunkActions) Revert() { a.d.Revert(a.Index) }
func (a *DiffHunkActions) Keep()   { a.d.Accept(a.Index) }

// DefaultHunkActions builds the viewer's own actions into bar: Revert and
// Keep buttons.
func DefaultHunkActions(bar ui.Element, a *DiffHunkActions) {
	lh := a.d.eds[1].view.lineHeight
	tx := l10n.In(ui.Current().Locale())
	bar.Style(style.Direction(style.Horizontal), style.Gap(4))
	for _, act := range []struct {
		label string
		fn    func()
	}{{tx.Revert(), a.Revert}, {tx.Keep(), a.Keep}} {
		ui.Button(act.label).Label(tx.HunkAction(act.label)).
			Style(style.Padding(0, 8), style.Height(lh-4), style.MinHeight(lh-4), style.FontSize(11)).OnClick(act.fn)
	}
}

// DefaultGutterButton builds the viewer's own gutter button into btn: a
// + on the accent color.
func DefaultGutterButton(btn ui.Element, r DiffLineRange) {
	btn.Style(style.Radius(4), style.Background(style.Palette.Accent)).Label(l10n.In(ui.Current().Locale()).Line(r.Start + 1))
	btn.Draw(func(p *ui.Painter, r ui.Rect) {
		t := p.Theme()
		cx, cy := r.X+r.W/2, r.Y+r.H/2
		p.Line(cx-4, cy, cx+4, cy, 1.5, t.AccentText)
		p.Line(cx, cy-4, cx, cy+4, 1.5, t.AccentText)
	})
}
