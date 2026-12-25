package markdown

import (
	"github.com/egoist/mygo/internal/l10n"
	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"github.com/egoist/mygo/ui/markdown/parser"
)

// EnableFrontmatter reads YAML or TOML front matter and shows it as a
// collapsed block of highlighted code, opened by its header. It keeps
// Extensions, parser.Default when they are zero, and Block can still make
// the block instead. Call it when setting up the options, before a view
// is made.
//
// parser.ExtFrontmatter alone reads the metadata and hides the block,
// which Block can still make. Only callers of EnableFrontmatter link the
// block.
func (o *Options) EnableFrontmatter() {
	if o.Extensions == 0 {
		o.Extensions = parser.Default
	}
	o.Extensions |= parser.ExtFrontmatter
	o.frontmatter = (*viewState).frontmatter
}

// chevronTurn is how the arrow of the block of front matter turns open.
var chevronTurn = &ui.Transition{Animation: ui.Smooth, Pose: true}

// frontmatter makes the block of front matter of row r: a box as a code
// block's, whose header opens and closes the metadata below it.
func (st *viewState) frontmatter(r *blockRow) {
	c := st.c
	th := &st.th
	if st.fmOpen == nil {
		st.fmOpen = ui.NewSignal(false)
	}
	open := st.fmOpen
	b := st.doc.Block(r.i)
	cb := &CodeBlockView{Language: b.Info(), Info: b.Info(), st: st, r: r, cs: r.code}
	tx := l10n.In(c.Locale())
	box := ui.Column().Style(style.Background(th.CodeBlockBackground), style.BorderWidth(1), style.BorderColor(th.CodeBlockBorder),
		style.Radius(th.CodeBlockRadius), style.Overflow(style.Clip)).Role(ui.RoleGroup).Label(tx.FrontMatter())
	box.Children(func() {
		p := ui.CollapsibleBase(open)
		p.Trigger.Label(tx.FrontMatter()).Style(
			style.Direction(style.Horizontal), style.Align(style.Center), style.Gap(th.em(0.4)),
			style.Padding(th.em(0.45), th.em(0.6), th.em(0.45), th.em(th.CodeBlockPadding)-th.em(0.2)),
			style.Hover(style.Background(style.Palette.SurfaceHover)),
		).Children(func() {
			chevron(th, open)
			ui.Text(tx.FrontMatter()).Style(style.FontSize(th.em(0.8)), style.NoWrap(true)).Unselectable()
		})
		// Nothing while closed.
		p.Panel(func(panel ui.Element) {
			panel.Style(style.BorderColor(th.CodeBlockBorder), style.BorderWidth(1, 0, 0, 0))
			cb.Body()
		})
	})
}

// chevron makes the arrow of a disclosure, as ui.Collapsible's: pointing
// along the line, right, or left right to left, and down while open.
func chevron(th *Theme, open *ui.Signal[bool]) {
	size := th.em(1)
	// Made anew as the direction turns, as the app's language changes.
	ui.Dynamic(func() {
		side := float32(1)
		if ui.Current().Direction() == ui.RightToLeft {
			side = -1
		}
		ui.Box().Style(style.Dynamic(func() style.Attr {
			s := style.Of(style.Width(size), style.Height(size), style.NoShrink(true), ui.Animate(chevronTurn))
			if open.Get() {
				s = style.Of(s, style.Rotate(side*90))
			}
			return s
		})).Draw(func(p *ui.Painter, r ui.Rect) {
			cx, cy, d := r.X+r.W/2, r.Y+r.H/2, r.W/8
			var path ui.Path
			path.MoveTo(cx-side*d, cy-2*d)
			path.LineTo(cx+side*d, cy)
			path.LineTo(cx-side*d, cy+2*d)
			p.StrokePath(&path, 1.5, th.Muted)
		})
	})
}
