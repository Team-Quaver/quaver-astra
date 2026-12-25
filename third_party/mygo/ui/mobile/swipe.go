package mobile

import (
	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

// SwipeAction is a button a SwipeRow reveals.
type SwipeAction struct {
	Label string
	// Icon, when set, shows above the label, as Mail's swipe actions.
	Icon *ui.SVG
	// Color is its background, the theme's Danger for one that is
	// Destructive, or else its Accent, when not set.
	Color       style.Color
	Destructive bool
	OnTap       func()
}

// SwipeOptions are the actions a SwipeRow reveals.
type SwipeOptions struct {
	Leading, Trailing []SwipeAction
	// Rounded draws each action as a rounded tile, a little apart from
	// the next and from the row's edges, as iOS 26's Mail does; else they
	// fill the row's height edge to edge.
	Rounded bool
}

// SwipeState is how a SwipeRow rests, for the app to close it: its zero
// value is a closed row.
type SwipeState struct {
	rest *ui.Signal[float32] // how far toward its end: over 0, Leading shows
}

func (s *SwipeState) offset() *ui.Signal[float32] {
	if s.rest == nil {
		s.rest = ui.NewSignal[float32](0)
	}
	return s.rest
}

// Close puts the row back, hiding its actions.
func (s *SwipeState) Close() { s.offset().Set(0) }

// Open reports whether the row shows its actions.
func (s *SwipeState) Open() bool { return s.offset().Get() != 0 }

const swipeActionWidth = 80

// swipeTileInset is the room around a Rounded action's tile.
const swipeTileInset = 6

// SwipeRow shows content that a finger swipes aside to reveal actions
// behind it, as UITableView's swipe actions: Trailing as it goes left,
// Leading as it goes right, and the other way around right to left. A
// finger going down the list scrolls the list instead. s keeps how it
// rests, nil for the row's own.
//
//	mobile.SwipeRow(nil, mobile.SwipeOptions{
//		Trailing: []mobile.SwipeAction{{Label: "Delete", Destructive: true, OnTap: func() { app.remove(id) }}},
//	}, func() { ui.Text(title) })
func SwipeRow(s *SwipeState, o SwipeOptions, content func()) ui.Element {
	c := ui.Current()
	if s == nil {
		s = &SwipeState{}
	}
	rest := s.offset()
	// How far the face opens: over the actions, and over the room around
	// Rounded tiles, which keeps the first apart from the face too.
	width := func(list []SwipeAction) float32 {
		if len(list) == 0 {
			return 0
		}
		w := float32(len(list)) * swipeActionWidth
		if o.Rounded {
			w += swipeTileInset
		}
		return w
	}
	trailing, leading := width(o.Trailing), width(o.Leading)
	box := ui.Box().BaseStyle(style.Width(style.Fill), style.Overflow(style.Clip))
	d := newDrag(c, style.Horizontal)
	// The actions show only while the face is off its rest: dragged, or
	// resting open. At rest they would sit behind the face, whose edges an
	// over-scrolling list scales, and a line of the actions' color shows
	// through them (#2931); without them, a row at rest also spares
	// building its actions in every frame.
	off := ui.NewMemo(func() bool { return d.dragging.Get() || rest.Get() != 0 })
	box.Children(func() {
		// Made anew as the direction turns, as a PageView's pages.
		ui.Dynamic(func() {
			// side is which way the row's end is: 1 for the right, -1 for the
			// left right to left.
			side := float32(1)
			if c.Direction() == ui.RightToLeft {
				side = -1
			}
			ui.Show(off, func() {
				actions := func(list []SwipeAction, end bool) {
					if len(list) == 0 {
						return
					}
					// Closing, they leave as the face slides back over them:
					// clipped away toward the row's edge with the face's
					// spring, so they stay under it until it is back.
					st := style.Of(style.Direction(style.Horizontal), style.Position(style.Absolute), style.Top(0), style.Bottom(0), style.Align(style.Stretch))
					if end {
						st = style.Of(st, style.InsetEnd(0))
					} else {
						st = style.Of(st, style.InsetStart(0))
					}
					if end == (side > 0) { // at the right
						st = style.Of(st, style.Exit(style.ClipInset(style.Inset{Left: 100, Percent: true})))
					} else {
						st = style.Of(st, style.Exit(style.ClipInset(style.Inset{Right: 100, Percent: true})))
					}
					if o.Rounded {
						st = style.Of(st, style.Padding(swipeTileInset, swipeTileInset/2))
					}
					ui.Row().Style(st, ui.Animate(coverTransition())).Children(func() {
						for _, a := range list {
							bg := a.Color
							if !bg.IsSet() {
								bg = style.Palette.Accent
								if a.Destructive {
									bg = style.Palette.Danger
								}
							}
							dir, size := style.Horizontal, float32(14)
							if a.Icon != nil {
								dir, size = style.Vertical, 12.5
							}
							shape := style.Of(style.Width(swipeActionWidth))
							if o.Rounded {
								shape = style.Of(style.Width(swipeActionWidth-swipeTileInset), style.Margin(0, swipeTileInset/2), style.Radius(14))
							}
							ui.Row().Style(style.Direction(dir), style.Gap(4), shape, style.Align(style.Center), style.Justify(style.Center), style.Background(bg)).
								Role(ui.RoleButton).Label(a.Label).OnClick(func() {
								s.Close()
								if a.OnTap != nil {
									a.OnTap()
								}
							}).Children(func() {
								if a.Icon != nil {
									ui.Icon(a.Icon).Style(style.Width(22), style.Height(22), style.TextColor(style.RGB(255, 255, 255)))
								}
								ui.Text(a.Label).Style(style.TextColor(style.RGB(255, 255, 255)), style.FontSize(size), style.TextAlign(style.Center))
							})
						}
					})
				}
				actions(o.Leading, false)
				actions(o.Trailing, true)
			})
			// The content, over them.
			face := ui.Box().Style(style.Dynamic(func() style.Attr {
				return style.Of(style.Width(style.Fill), style.Background(style.Palette.Background),
					style.X(side*rest.Get()+d.at.Get()), style.Scale(1), ui.Animate(d.transition()))
			}))
			d.on(face).OnClick(func() {
				// A tap on the content of an open row closes it.
				if !d.moved && rest.Peek() != 0 {
					s.Close()
				}
			})
			d.bounds = func() (float32, float32) {
				before, after := trailing+rest.Peek(), leading-rest.Peek()
				if side < 0 {
					return -after, before
				}
				return -before, after
			}
			d.release = func(pos, velocity float32) {
				to := rest.Peek() + side*(pos+throw(velocity))
				points := []float32{0}
				if trailing > 0 {
					points = append(points, -trailing)
				}
				if leading > 0 {
					points = append(points, leading)
				}
				rest.Set(points[nearest(to, points)])
			}
			face.Children(func() {
				// Untrack so theme or signal reads inside content do not
				// remake the row; only its own direction does.
				ui.Untrack(func() struct{} { content(); return struct{}{} })
			})
		})
	})
	return box
}

// cover is how a SwipeRow's actions leave as its face closes over them:
// with the face's spring (settleTransition), clipped from the face's side.
var cover *ui.Transition

func coverTransition() *ui.Transition {
	if cover == nil {
		cover = &ui.Transition{Animation: ui.Snappy, ClipInset: true}
	}
	return cover
}
