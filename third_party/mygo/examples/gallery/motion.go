package main

import (
	"fmt"
	"math/rand/v2"
	"slices"
	"time"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

// motionItem is an item of the Motion page's list.
type motionItem struct {
	id   int
	name string
}

var (
	motionColors = []s.Color{s.Hex("#2563eb"), s.Hex("#16a34a"), s.Hex("#d97706"), s.Hex("#db2777"), s.Hex("#7c3aed")}
	// itemMotion moves an item where the list puts it, and fades and
	// slides it in and out as it comes and goes.
	itemMotion = &ui.Transition{Animation: ui.Snappy, Position: true, Opacity: true, Pose: true}
	itemRow    = s.Of(s.Direction(s.Horizontal), s.Padding(8, 10), s.Gap(10), s.Align(s.Center), s.Background(s.Palette.Background),
		ui.Animate(itemMotion), s.Enter(s.Opacity(0), s.X(-16)), s.Exit(s.Opacity(0), s.X(16)))
	itemsBox   = s.Of(s.Radius(8), s.BorderWidth(1), s.BorderColor(s.Palette.Border), s.Overflow(s.Clip), s.MinHeight(40))
	dot        = s.Of(s.Width(10), s.Height(10), s.Radius(5))
	panelStage = s.Of(s.Direction(s.Horizontal), s.Height(120), s.Radius(8), s.BorderWidth(1), s.BorderColor(s.Palette.Border), s.Overflow(s.Clip))
	// The panel clips what it holds as its width goes to nothing: what it
	// holds keeps its width and padding, and slides under the clip.
	panelOpen = s.Of(s.Width(170), s.NoShrink(true), s.Background(s.Palette.Surface), s.Overflow(s.Clip),
		ui.Animate(&ui.Transition{Animation: ui.Smooth, Size: true}))
	panelShut  = s.Of(panelOpen, s.Width(0))
	panelInner = s.Of(s.Width(170), s.NoShrink(true), s.Padding(10), s.Gap(8))
	counter    = s.Of(s.FontSize(32), s.FontWeight(s.Bold), s.Width(80), s.TextAlign(s.Center))
	tile       = s.Of(s.Width(56), s.Height(40), s.Radius(8), ui.Animate(&ui.Transition{Animation: ui.Snappy, Pose: true, Shadow: true}),
		s.Hover(s.Y(-4), s.Scale(1.05), s.Shadow(s.BoxShadow{Y: 6, Blur: 12, Color: s.RGBA(0, 0, 0, 0.2)})))
)

// The cards thrown, the tiles flying into a detail view, and the card
// turning over.
var (
	flingTrack = s.Of(s.Height(110), s.Radius(10), s.BorderWidth(1), s.BorderColor(s.Palette.Border), s.Overflow(s.Clip))
	flingCard  = s.Of(s.Position(s.Absolute), s.Left(16), s.Top(24), s.Width(90), s.Height(60), s.Radius(10), s.Background(s.Palette.Accent),
		s.Align(s.Center), s.Justify(s.Center), s.Cursor(s.CursorGrab), ui.Animate(&ui.Transition{Animation: ui.Snappy, Pose: true}))
	flingLifted  = s.Of(flingCard, s.Scale(1.06), s.Cursor(s.CursorGrabbing))
	flingSprings = []ui.Animation{ui.Smooth, ui.Snappy, ui.Bouncy}
	onAccent     = s.Of(s.FontSize(12), s.FontWeight(s.Bold), s.TextColor(s.Palette.AccentText))

	tileSpring = ui.Animation{Spring: ui.SpringOptions{Duration: 450 * time.Millisecond, Bounce: 0.12}}
	tileStage  = s.Of(s.Height(190), s.Radius(10), s.BorderWidth(1), s.BorderColor(s.Palette.Border), s.Overflow(s.Clip))
	tileFade   = &ui.Transition{Animation: tileSpring}
	tilesView  = s.Of(s.Position(s.Absolute), s.Left(0), s.Top(0), s.Right(0), s.Bottom(0), s.Direction(s.Horizontal), s.Padding(12), s.Gap(12),
		ui.Animate(tileFade), s.Enter(s.Opacity(0)), s.Exit(s.Opacity(0)))
	detailView   = s.Of(tilesView, s.Direction(s.Vertical), s.Gap(10))
	tileMorph    = ui.ContentTransition{Morph: true, Animation: tileSpring}
	tileNames    = []string{"Ocean", "Forest", "Desert"}
	tileHeadings = []string{"Ocean at dusk", "Forest in the rain", "Desert at noon"}

	flipStage    = s.Of(s.Height(150), s.Align(s.Center), s.Justify(s.Center))
	flipCard     = s.Of(s.Width(200), s.Height(120))
	heart        = s.Of(s.Width(28), s.Height(28), s.Radius(14), s.Background(s.Hex("#e11d48")))
	timelineLane = s.Of(s.Height(44), s.Padding(6), s.Radius(8), s.Background(s.Palette.Surface))
	block        = s.Of(s.Width(32), s.Height(32), s.Radius(6), s.Background(s.Palette.Accent))
	flipTurn     = &ui.Transition{Animation: ui.Animation{Spring: ui.SpringOptions{Duration: 600 * time.Millisecond, Bounce: 0.15}}, Pose: true}
	flipFront    = s.Of(s.Position(s.Absolute), s.Left(0), s.Top(0), s.Right(0), s.Bottom(0), s.Align(s.Center), s.Justify(s.Center), s.Gap(4), s.Radius(14),
		s.Background(s.Palette.Surface), s.BorderWidth(1), s.BorderColor(s.Palette.Border), s.Shadow(s.BoxShadow{Y: 4, Blur: 16, Color: s.RGBA(0, 0, 0, 0.12)}),
		s.BackfaceHidden(true), ui.Animate(flipTurn), s.Cursor(s.CursorPointer))
	flipBack = s.Of(flipFront, s.Background(s.Palette.Accent), s.BorderWidth(0))
)

// tileMatch and tileTitle are what a tile and its title share with the
// detail view (Transition.Match).
type (
	tileMatch struct{ i int }
	tileTitle struct{ i int }
)

// shared returns the transition of what tile i shares with its detail
// view: it flies from one to the other.
func shared(id any) *ui.Transition {
	return &ui.Transition{Animation: tileSpring, Match: id, Fly: true}
}

func (g *gallery) motion() {
	ui.Text("Transitions move elements where the layout puts them, and in and out as they come and go, in frames that only paint.").Style(muted)
	columns(func() {
		card("A list that moves", func() {
			items := ui.NewSignalFunc([]motionItem{{1, "Item 1"}, {2, "Item 2"}, {3, "Item 3"}}, nil)
			next := 3
			ui.Row().Style(row).Children(func() {
				ui.Button("Add").OnClick(func() {
					next++
					is := slices.Clone(items.Peek())
					at := rand.IntN(len(is) + 1)
					items.Set(slices.Insert(is, at, motionItem{next, fmt.Sprintf("Item %d", next)}))
				})
				ui.Button("Shuffle").Disabled(func() bool { return len(items.Get()) < 2 }).OnClick(func() {
					is := slices.Clone(items.Peek())
					rand.Shuffle(len(is), func(i, j int) { is[i], is[j] = is[j], is[i] })
					items.Set(is)
				})
				ui.Button("Sort").Disabled(func() bool { return len(items.Get()) < 2 }).OnClick(func() {
					is := slices.Clone(items.Peek())
					slices.SortFunc(is, func(a, b motionItem) int { return a.id - b.id })
					items.Set(is)
				})
			})
			ui.Column().Style(itemsBox).Children(func() {
				ui.For(items, func(it motionItem) int { return it.id }, func(it motionItem) {
					ui.Row().Style(itemRow).Children(func() {
						ui.Box().Style(dot, s.Background(motionColors[it.id%len(motionColors)]))
						ui.Text(it.name).Style(grow)
						ui.Button("Remove").Label("Remove " + it.name).OnClick(func() {
							items.Set(slices.DeleteFunc(slices.Clone(items.Peek()), func(o motionItem) bool { return o.id == it.id }))
						})
					})
				})
			})
			ui.Show(func() bool { return len(items.Get()) == 0 }, func() { ui.Text("No items: add some.").Style(muted) })
		})
	},
		func() {
			card("A panel that opens", func() {
				open := ui.NewSignal(true)
				ui.Button("Toggle the panel").OnClick(func() { open.Set(!open.Peek()) })
				ui.Row().Style(panelStage).Children(func() {
					ui.Column().Style(s.Dynamic(func() s.Attr {
						if open.Get() {
							return panelOpen
						}
						return panelShut
					})).Children(func() {
						ui.Column().Style(panelInner).Children(func() {
							for _, p := range pages[:3] {
								ui.Row().Style(row).Children(func() {
									ui.Icon(pageIcons[p]).Style(s.FontSize(18), s.NoShrink(true))
									ui.Text(p).Style(oneLine)
								})
							}
						})
					})
					ui.Column().Style(s.Grow(1), s.Padding(12)).Children(func() {
						ui.Text("The content beside the panel.").Style(muted)
					})
				})
			})
		},
		func() {
			card("Counters and lifts", func() {
				ui.Text("Digits roll as they change, and tiles lift as the pointer rests on them, in frames that only paint.").Style(small)
				n := ui.NewSignal(0)
				ui.Row().Style(row, s.Gap(16)).Children(func() {
					ui.Button("−").Label("Count down").OnClick(func() { n.Update(dec) })
					ui.Textf("%d", n).Style(counter).ContentTransition(ui.ContentTransition{Numeric: true})
					ui.Button("+").Label("Count up").OnClick(func() { n.Update(inc) })
				})
				ui.Row().Style(row, s.Gap(10)).Children(func() {
					for _, col := range motionColors {
						ui.Box().Style(tile, s.Background(col))
					}
				})
			})
		},
		func() {
			card("Flings that land", func() {
				ui.Text("Throw the card (Draggable): a spring takes over at the pointer's velocity, to the side the throw carries it to.").Style(small)
				kind := ui.NewSignal(0)
				ui.Segmented(kind, "Smooth", "Snappy", "Bouncy").Label("Spring").Style(s.AlignSelf(s.Start))
				const travel = 200
				offset := ui.NewSignal(ui.Point{})
				ui.Box().Style(flingTrack).Children(func() {
					ui.Dynamic(func() {
						dragging := ui.NewSignal(false)
						ui.Row().Style(s.Dynamic(func() s.Attr {
							if dragging.Get() {
								return flingLifted
							}
							return flingCard
						})).Draggable(offset, ui.DraggableOptions{
							Axis:      s.Horizontal,
							Bounds:    &ui.Rect{W: travel},
							Snap:      ui.Nearest(ui.Point{}, ui.Point{X: travel}),
							Animation: flingSprings[kind.Get()],
							Dragging:  dragging,
						}).Children(func() { ui.Text("Throw me").Style(onAccent) })
					})
				})
			})
		},
		func() {
			card("Magic Move", func() {
				ui.Text("A tile flies into its detail view from where it was, its title morphing into the heading, as the rest fades.").Style(small)
				open := ui.NewSignal(-1)
				ui.Box().Style(tileStage).Children(func() {
					ui.Dynamic(func() {
						i := open.Get()
						if i < 0 {
							ui.Row().Style(tilesView).Children(func() {
								for i, col := range motionColors[:3] {
									ui.Column().Style(s.Width(80), s.Height(80), s.Padding(8), s.Justify(s.End), s.Radius(12), s.Background(col),
										s.Cursor(s.CursorPointer), ui.Animate(shared(tileMatch{i}))).
										Role(ui.RoleButton).Label(tileNames[i]).OnClick(func() { open.Set(i) }).Children(func() {
										ui.Text(tileNames[i]).Style(s.FontSize(12), s.FontWeight(s.Bold), s.TextColor(s.RGB(255, 255, 255)),
											ui.Animate(shared(tileTitle{i}))).ContentTransition(tileMorph)
									})
								}
							})
							return
						}
						ui.Column().Style(detailView).Children(func() {
							ui.Box().Style(s.Height(110), s.Radius(16), s.Background(motionColors[i]), ui.Animate(shared(tileMatch{i})))
							ui.Row().Style(row, s.Gap(10)).Children(func() {
								ui.Text(tileHeadings[i]).Style(s.FontSize(18), s.FontWeight(s.Bold), s.Grow(1), ui.Animate(shared(tileTitle{i}))).
									ContentTransition(tileMorph)
								ui.Button("Close").OnClick(func() { open.Set(-1) })
							})
						})
					})
				})
			})
		},
		func() {
			card("Cards that turn over", func() {
				ui.Text("Turned in 3D and seen in perspective, each face hides while it is turned away.").Style(small)
				flipped := ui.NewSignal(false)
				turn := func(face s.Attr, back float32) func() s.Attr {
					return func() s.Attr {
						t := back
						if flipped.Get() {
							t += 180
						}
						return s.Of(face, s.Pose(s.Transform{RotateY: t, Perspective: 800}))
					}
				}
				flip := func() { flipped.Set(!flipped.Peek()) }
				ui.Box().Style(flipStage).Children(func() {
					ui.Box().Style(flipCard).Children(func() {
						ui.Column().Style(s.Dynamic(turn(flipFront, 0))).OnClick(flip).Children(func() {
							ui.Text("Front").Style(s.FontWeight(s.Bold))
							ui.Text("Click to turn over").Style(small)
						})
						ui.Column().Style(s.Dynamic(turn(flipBack, 180))).OnClick(flip).Children(func() {
							ui.Text("Back").Style(s.FontWeight(s.Bold), s.TextColor(s.Palette.AccentText))
						})
					})
				})
			})
		},
		func() {
			card("Morphing text and icons", func() {
				ui.Text("Characters move to where the new text has them, and icons replace each other, in frames that only paint.").Style(small)
				playing := ui.NewSignal(false)
				ui.Row().Style(row, s.Gap(12)).Children(func() {
					ui.Button("").Label("Play").OnClick(func() { playing.Set(!playing.Peek()) }).Children(func() {
						ui.Icon(func() *ui.SVG {
							if playing.Get() {
								return pauseIcon
							}
							return playIcon
						}).ContentTransition(ui.ContentTransition{Animation: ui.Snappy})
					})
					ui.Text(func() string {
						if playing.Get() {
							return "Now playing: Ocean at dusk"
						}
						return "Paused at dusk"
					}).Style(s.FontSize(16), s.FontWeight(s.Bold)).ContentTransition(tileMorph)
				})
			})
		},
		func() {
			card("Keyframes", func() {
				ui.Text("A sequence of keyframes pulses the heart; a timeline places tweens one after another, and plays them forward and back.").Style(small)
				beats := []ui.Keyframe{
					{At: 0, Value: 1},
					{At: 150 * time.Millisecond, Value: 1.35, Ease: ui.EaseOut},
					{At: 300 * time.Millisecond, Value: 0.9, Ease: ui.EaseInOut},
					{At: 450 * time.Millisecond, Value: 1, Ease: ui.EaseInOut},
				}
				pulse := ui.Keyframes(beats)
				ui.Row().Style(row, s.Gap(12)).Children(func() {
					ui.Box().Label("Heart").Style(s.Dynamic(func() s.Attr {
						return s.Of(heart, s.Scale(pulse.Get()))
					}))
					ui.Button("Beat").OnClick(func() { pulse.Play(beats) })
				})
				tl := ui.NewTimeline(ui.TimelineOptions{Paused: true})
				x := tl.Tween(ui.Tween{From: 0, To: 160, Duration: 600 * time.Millisecond, Ease: ui.EaseInOut})
				spin := tl.Tween(ui.Tween{From: 0, To: 180, Duration: 400 * time.Millisecond}, ui.AfterPrevious(-200*time.Millisecond))
				fade := tl.Tween(ui.Tween{From: 1, To: 0.35, Duration: 300 * time.Millisecond})
				ui.Box().Style(timelineLane).Children(func() {
					ui.Box().Label("Block").Style(s.Dynamic(func() s.Attr {
						return s.Of(block, s.X(x.Get()), s.Rotate(spin.Get()), s.Opacity(fade.Get()))
					}))
				})
				ui.Row().Style(row).Children(func() {
					ui.Button("Play").OnClick(tl.Restart)
					ui.Button("Reverse").OnClick(tl.Reverse)
				})
			})
		},
	)
}
