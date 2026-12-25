package mobile

import (
	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

// RowOptions are what a ListRow shows.
type RowOptions struct {
	Title, Subtitle string
	// Leading and Trailing make what goes at its ends.
	Leading, Trailing func()
	// Disclosure shows that it goes somewhere: a chevron on Cupertino.
	Disclosure bool
}

// ListRow shows a row of a list, of a height a finger can tap:
// UITableViewCell's on Cupertino and Material's list item on Material,
// with its look of being pressed. OnClick hears its taps; one that has it
// takes Focusable too, for a keyboard to reach it.
func ListRow(o RowOptions) ui.Element {
	minH := float32(44)
	if Current() == Material {
		minH = 56
	}
	label := o.Title
	if o.Subtitle != "" {
		label += ", " + o.Subtitle // screen readers read the row as one
	}
	row := ui.Row().BaseStyle(style.Direction(style.Horizontal), style.Align(style.Center), style.Width(style.Fill), style.MinHeight(minH),
		style.Padding(10, 16), style.Gap(12), pressStyle()).Role(ui.RoleButton).Label(label).FocusRingOffset(insideRing)
	row.Children(func() {
		if o.Leading != nil {
			o.Leading()
		}
		ui.Column().Style(style.Grow(1), style.Gap(2)).Children(func() {
			ui.Text(o.Title)
			if o.Subtitle != "" {
				ui.Text(o.Subtitle).Style(style.FontSize(14), style.TextColor(style.Palette.TextMuted))
			}
		})
		if o.Trailing != nil {
			o.Trailing()
		}
		if o.Disclosure && Current() == Cupertino {
			ui.Text("›").Style(style.FontSize(20), style.TextColor(style.Palette.TextMuted))
		}
	})
	return press(row)
}

// Section shows rows together under a header: UITableView's inset grouped
// style on Cupertino, with a line between them; on Material, a heading
// over the list.
func Section(header string, rows func()) ui.Element {
	cupertino := Current() == Cupertino
	col := ui.Column().BaseStyle(style.Width(style.Fill), style.Gap(6))
	if cupertino {
		col.Style(style.Padding(0, 16))
	}
	col.Children(func() {
		if header != "" {
			st := style.Of(style.FontSize(13), style.TextColor(style.Palette.TextMuted))
			if !cupertino {
				st = style.Of(st, style.Padding(0, 16))
			}
			ui.Text(header).Style(st)
		}
		body := ui.Column().BaseStyle(style.Width(style.Fill))
		if cupertino {
			body.Style(style.Background(style.Palette.Surface), style.Radius(10), style.Overflow(style.Clip))
		}
		body.Children(rows)
	})
	return col
}
