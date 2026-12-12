package main

import (
	"fmt"
	"time"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

// tileMatch is the identity a tile of the transitions' demo shares with
// its detail view.
type tileMatch struct{ i int }

var (
	track = s.Of(s.Width(300), s.Height(90), s.Radius(12), s.BorderWidth(1), s.BorderColor(s.Palette.Border), s.Overflow(s.Clip))
	card  = s.Of(s.Position(s.Absolute), s.Left(12), s.Top(15), s.Width(96), s.Height(60), s.Align(s.Center), s.Justify(s.Center),
		s.Radius(10), s.Background(s.Palette.Accent), s.TextColor(s.Palette.AccentText), s.FontSize(12), s.FontWeight(s.Bold),
		s.Cursor(s.CursorGrab))
	lifted = s.Of(s.Scale(1.06), s.Cursor(s.CursorGrabbing))
	lift   = &ui.Transition{Animation: ui.Snappy, Pose: true}

	flipStage = s.Of(s.Width(220), s.Height(130))
	flipFace  = s.Of(s.Position(s.Absolute), s.Left(0), s.Top(0), s.Right(0), s.Bottom(0), s.Align(s.Center), s.Justify(s.Center),
		s.Radius(14), s.Cursor(s.CursorPointer), s.FontWeight(s.Bold), s.BackfaceHidden(true),
		ui.Animate(&ui.Transition{Animation: ui.Animation{Spring: ui.SpringOptions{Duration: 600 * time.Millisecond, Bounce: 0.15}}, Pose: true}))
	flipFront = s.Of(flipFace, s.Background(s.Palette.Surface), s.BorderWidth(1), s.BorderColor(s.Palette.Border))
	flipBack  = s.Of(flipFace, s.Background(s.Palette.Accent), s.TextColor(s.Palette.AccentText))

	tileStage  = s.Of(s.Width(300), s.Height(190), s.Radius(12), s.BorderWidth(1), s.BorderColor(s.Palette.Border), s.Overflow(s.Clip), s.Padding(12))
	tileRow    = s.Of(s.Direction(s.Horizontal), s.Gap(12))
	tileOpen   = s.Gap(10)
	tileSpring = ui.Animation{Spring: ui.SpringOptions{Duration: 450 * time.Millisecond, Bounce: 0.12}}
)

func init() {
	// A card thrown by the pointer, which a spring lands on the side the
	// throw carries it to; a click sends it to the other side.
	styles := []ui.Animation{ui.Smooth, ui.Snappy, ui.Bouncy}
	demo("motion", func() {
		style, thrown, dragging := ui.NewSignal(1), ui.NewSignal(ui.Point{}), ui.NewSignal(false)
		const travel = 180
		ui.Segmented(style, "Smooth", "Snappy", "Bouncy").Label("Spring")
		ui.Box().Style(track).Children(func() {
			ui.Dynamic(func() {
				ui.Box().Label("Card").Role(ui.RoleButton).Focusable().Style(s.Dynamic(func() s.Attr {
					if dragging.Get() {
						return s.Of(card, lifted, ui.Animate(lift))
					}
					return s.Of(card, ui.Animate(lift))
				})).Draggable(thrown, ui.DraggableOptions{
					Axis:      s.Horizontal,
					Bounds:    &ui.Rect{W: travel},
					Snap:      ui.Nearest(ui.Point{}, ui.Point{X: travel}),
					Animation: styles[style.Get()],
					Dragging:  dragging,
				}).OnClick(func() {
					thrown.Set(ui.Point{X: travel - thrown.Peek().X})
				}).Children(func() {
					ui.Text("Throw me")
				})
			})
		})
		status("Drag and let go, or click")
	})

	// A card turning over in 3D.
	demo("transforms", func() {
		flipped := ui.NewSignal(false)
		turn := func(face s.Attr, by float32) func() s.Attr {
			return func() s.Attr {
				t := by
				if flipped.Get() {
					t += 180
				}
				return s.Of(face, s.Pose(s.Transform{RotateY: t, Perspective: 800}))
			}
		}
		flip := func() { flipped.Set(!flipped.Peek()) }
		ui.Box().Style(flipStage).Children(func() {
			ui.Column().Label("Front").Role(ui.RoleButton).Style(s.Dynamic(turn(flipFront, 0))).OnClick(flip).Children(func() {
				ui.Text("Front")
			})
			ui.Column().Label("Back").Role(ui.RoleButton).Style(s.Dynamic(turn(flipBack, 180))).OnClick(flip).Children(func() {
				ui.Text("Back")
			})
		})
		status("Click the card")
	})

	// Tiles opening into a detail view from where they were.
	colors := []s.Color{s.Hex("#2563eb"), s.Hex("#16a34a"), s.Hex("#d97706")}
	moves := make([]*ui.Transition, len(colors))
	for i := range colors {
		moves[i] = &ui.Transition{Animation: tileSpring, Match: tileMatch{i}}
	}
	demo("transitions", func() {
		open := ui.NewSignal(0)
		ui.Column().Style(tileStage).Children(func() {
			ui.Show(func() bool { return open.Get() == 0 }, func() {
				ui.Row().Style(tileRow).Children(func() {
					for i, col := range colors {
						ui.Box().Label(fmt.Sprintf("Tile %d", i+1)).Role(ui.RoleButton).
							Style(s.Width(64), s.Height(64), s.Radius(12), s.Background(col), s.Cursor(s.CursorPointer), ui.Animate(moves[i])).
							OnClick(func() { open.Set(i + 1) })
					}
				})
			}, func() {
				ui.Dynamic(func() {
					i := open.Get() - 1
					if i < 0 {
						return
					}
					ui.Column().Style(tileOpen).Children(func() {
						ui.Box().Style(s.Width(276), s.Height(116), s.Radius(16), s.Background(colors[i]), ui.Animate(moves[i]))
						ui.Row().Style(row).Children(func() {
							ui.Text(fmt.Sprintf("Tile %d", i+1)).Style(bold, grow)
							ui.Button("Back").OnClick(func() { open.Set(0) })
						})
					})
				})
			})
		})
		status("Click a tile")
	})
}
