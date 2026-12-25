package ui

import (
	"slices"
	"testing"

	"github.com/egoist/mygo/internal/platform"
	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/transfer"
)

func checkReactiveClean(t *testing.T, tt *Tester) {
	t.Helper()
	if u := tt.Untracked(); len(u) != 0 {
		t.Errorf("untracked reads: %v", u)
	}
	if s := tt.StaticEffects(); len(s) != 0 {
		t.Errorf("static effects: %v", s)
	}
	if w := tt.OwnedWrites(); len(w) != 0 {
		t.Errorf("owned writes: %v", w)
	}
}

func TestFileDragHoverWithoutDropTarget(t *testing.T) {
	hovered := NewSignal(false)
	calls := 0
	tt := NewTester(func() {
		Box().
			Style(style.Width(100), style.Height(100), style.Dynamic(func() style.Attr {
				if hovered.Get() {
					return style.Background(style.RGB(200, 0, 0))
				}
				return style.Attr{}
			})).
			OnFileDragHover(func(over bool) {
				calls++
				hovered.Set(over)
			})
	}, 200, 200)

	if tt.e.event(platform.SurfaceEvent{Kind: platform.FileDragOver, X: 20, Y: 20}) {
		t.Fatal("observing file hover accepted the drag")
	}
	if !hovered.Peek() || calls != 1 || !tt.FrameRequested() {
		t.Fatalf("entering observed element: hovered=%v calls=%d frameRequested=%v", hovered.Peek(), calls, tt.FrameRequested())
	}
	tt.Frame()
	if tt.FrameRequested() {
		t.Fatal("entering hover did not settle in one frame")
	}
	if tt.e.event(platform.SurfaceEvent{Kind: platform.FileDragOver, X: 30, Y: 30}) || calls != 1 || tt.FrameRequested() {
		t.Fatalf("motion inside same element: calls=%d frameRequested=%v", calls, tt.FrameRequested())
	}
	if tt.e.event(platform.SurfaceEvent{Kind: platform.FileDragLeave}) || hovered.Peek() || calls != 2 || !tt.FrameRequested() {
		t.Fatalf("drag leave: hovered=%v calls=%d frameRequested=%v", hovered.Peek(), calls, tt.FrameRequested())
	}
	tt.Frame()
	if tt.FrameRequested() {
		t.Fatal("leaving hover did not settle in one frame")
	}
	if tt.DragFiles(Point{20, 20}) || !hovered.Peek() {
		t.Fatal("the unclaimed drag did not hover on reentry")
	}
	if tt.DropFiles(Point{20, 20}, "/tmp/a") || hovered.Peek() {
		t.Fatal("the unclaimed drop was accepted or left hover behind")
	}
	checkReactiveClean(t, tt)
}

func TestFileDragHoverInsideDropTarget(t *testing.T) {
	var hovered [2]bool
	var dropped []string
	var order []string
	tt := NewTester(func() {
		Row().Style(style.Width(200), style.Height(100)).
			OnFileDrop(func(files []string) { dropped = append(dropped, files...) }).
			Children(func() {
				for i := range hovered {
					Box().Style(style.Width(100), style.Height(100)).OnFileDragHover(func(over bool) {
						hovered[i] = over
						if over {
							order = append(order, string(rune('0'+i))+"+")
						} else {
							order = append(order, string(rune('0'+i))+"-")
						}
					})
				}
			})
	}, 200, 200)

	if !tt.DragFiles(Point{20, 20}) || hovered != [2]bool{true, false} {
		t.Fatalf("hover over the first child is %v", hovered)
	}
	if !tt.e.event(platform.SurfaceEvent{Kind: platform.FileDragOver, X: 120, Y: 20}) {
		t.Fatal("moving between children changed drop acceptance")
	}
	if hovered != [2]bool{false, true} {
		t.Fatalf("hover over the second child is %v", hovered)
	}
	if !slices.Equal(order, []string{"0+", "0-", "1+"}) {
		t.Fatalf("transition order %v, want [0+ 0- 1+]", order)
	}
	if !tt.DropFiles(Point{120, 20}, "/tmp/a") || !slices.Equal(dropped, []string{"/tmp/a"}) || hovered != [2]bool{} {
		t.Fatalf("files delivered to the parent %q, hover after drop %v", dropped, hovered)
	}
	checkReactiveClean(t, tt)
}

func TestFileDragHoverRevealsDropTarget(t *testing.T) {
	revealed := NewSignal(false)
	var dropped []string
	tt := NewTester(func() {
		Column().
			Style(style.Height(100), style.Dynamic(func() style.Attr {
				if revealed.Get() {
					return style.Width(100)
				}
				return style.Width(12)
			})).
			OnFileDragHover(revealed.Set).
			Children(func() {
				Show(revealed, func() {
					Box().Style(style.Width(style.Fill), style.Height(style.Fill)).
						OnFileDrop(func(files []string) { dropped = append(dropped, files...) })
				})
			})
	}, 200, 200)

	if tt.DragFiles(Point{6, 20}) || !revealed.Peek() {
		t.Fatal("the initial drag accepted files or failed to reveal the target")
	}
	if tt.FrameRequested() {
		t.Fatal("revealing the drawer did not settle in one frame")
	}
	if !tt.DropFiles(Point{80, 20}, "/tmp/a") || !slices.Equal(dropped, []string{"/tmp/a"}) || revealed.Peek() {
		t.Fatalf("revealed target got files %q, still revealed %v", dropped, revealed.Peek())
	}
	checkReactiveClean(t, tt)
}

func TestFileDragHoverRevealsTypedDropTarget(t *testing.T) {
	revealed := NewSignal(false)
	var drops []transfer.Drop
	data := transfer.New(transfer.NewItem(transfer.Bytes(transfer.FileList, []byte("file:///tmp/a"))))
	options := transfer.DropOptions{Formats: []transfer.Format{transfer.FileList}, Operations: transfer.Copy}
	tt := NewTester(func() {
		Column().
			Style(style.Height(100), style.Dynamic(func() style.Attr {
				if revealed.Get() {
					return style.Width(100)
				}
				return style.Width(12)
			})).
			OnFileDragHover(revealed.Set).
			Children(func() {
				Show(revealed, func() {
					Box().Style(style.Width(style.Fill), style.Height(style.Fill)).
						OnDataDrop(options, func(d transfer.Drop) { drops = append(drops, d) })
				})
			})
	}, 200, 200)

	d := &platform.DataDragEvent{Offer: transfer.Offer{Formats: data.Formats(), Operations: transfer.Copy}, Data: data}
	if tcDataEvent(tt, platform.DataDragOver, Point{6, 20}, d) || !revealed.Peek() || !d.TrackHover {
		t.Fatalf("initial hover: revealed=%v trackHover=%v", revealed.Peek(), d.TrackHover)
	}
	if !tcDataEvent(tt, platform.DataDragOver, Point{80, 20}, d) || !revealed.Peek() {
		t.Fatalf("expanded drawer did not accept typed file drag: revealed=%v", revealed.Peek())
	}
	if !tcDataEvent(tt, platform.DataDrop, Point{80, 20}, d) || len(drops) != 1 || revealed.Peek() || tt.FrameRequested() {
		t.Fatalf("typed drop on revealed target: drops=%d revealed=%v frameRequested=%v", len(drops), revealed.Peek(), tt.FrameRequested())
	}
	checkReactiveClean(t, tt)
}

func TestFileDragHoverWithTypedDrop(t *testing.T) {
	hovered := false
	var drops []transfer.Drop
	reads := 0
	const payload = "file:///tmp/a"
	data := transfer.New(transfer.NewItem(transfer.Lazy(transfer.FileList, func() ([]byte, error) {
		reads++
		return []byte(payload), nil
	})))
	options := transfer.DropOptions{Formats: []transfer.Format{transfer.FileList}, Operations: transfer.Move}
	tt := NewTester(func() {
		Box().Style(style.Width(150), style.Height(100)).
			OnFileDragHover(func(over bool) { hovered = over }).
			Children(func() {
				Box().Style(style.Width(100), style.Height(100)).
					OnDataDrop(options, func(d transfer.Drop) { drops = append(drops, d) })
			})
	}, 200, 200)

	over := platform.SurfaceEvent{Kind: platform.DataDragOver, X: 20, Y: 20}
	over.Drag = &platform.DataDragEvent{Offer: transfer.Offer{Formats: []transfer.Format{transfer.Text}, Operations: transfer.Move}}
	if tt.send(over) || hovered || over.Drag.TrackHover {
		t.Fatal("a text offer hovered as files, was tracked, or was accepted")
	}
	over.Drag = &platform.DataDragEvent{Offer: transfer.Offer{Formats: data.Formats(), Operations: transfer.Move}, Data: data}
	if !tt.send(over) || !hovered || !over.Drag.TrackHover || over.Drag.Operation != transfer.Move || reads != 0 {
		t.Fatalf("file hover %v, track %v, negotiated operation %v, provider reads %d", hovered, over.Drag.TrackHover, over.Drag.Operation, reads)
	}
	tt.send(platform.SurfaceEvent{Kind: platform.DataDragLeave})
	if hovered || reads != 0 {
		t.Fatalf("hover after leave %v, provider reads %d", hovered, reads)
	}
	if !tt.send(over) || !hovered {
		t.Fatal("the typed file offer did not hover on reentry")
	}
	over.Kind = platform.DataDrop
	if !tt.send(over) || hovered || len(drops) != 1 || drops[0].Operation != transfer.Move || reads != 1 {
		t.Fatalf("typed drops %v, hover after drop %v, provider reads %d", drops, hovered, reads)
	}
	got, err := drops[0].Data.Read(transfer.FileList)
	if err != nil || string(got) != payload {
		t.Fatalf("dropped file representation %q, error %v", got, err)
	}

	over.Kind, over.X = platform.DataDragOver, 125
	over.Drag = &platform.DataDragEvent{HasFiles: true, Offer: transfer.Offer{Formats: []transfer.Format{transfer.URIList}, Operations: transfer.Copy}}
	if tt.send(over) || !hovered || !over.Drag.TrackHover || over.Drag.Operation != transfer.None || len(over.Drag.Formats) != 0 {
		t.Fatalf("unclaimed native file offer hovered %v, track %v, operation %v, requested formats %v", hovered, over.Drag.TrackHover, over.Drag.Operation, over.Drag.Formats)
	}
	checkReactiveClean(t, tt)
}

func TestFileDragHoverFollowsClippingAndDisabled(t *testing.T) {
	hovered := NewSignal(false)
	disabled := NewSignal(false)
	width := NewSignal(float32(50))
	tt := NewTester(func() {
		Box().
			Style(style.Height(100), style.Overflow(style.Clip), style.Dynamic(func() style.Attr {
				return style.Width(style.Px(width.Get()))
			})).
			Disabled(disabled).
			Children(func() {
				Box().
					Style(style.Position(style.Absolute), style.Left(0), style.Top(0), style.Width(100), style.Height(100), style.Dynamic(func() style.Attr {
						if hovered.Get() {
							return style.Background(style.RGB(200, 0, 0))
						}
						return style.Attr{}
					})).
					OnFileDragHover(hovered.Set)
			})
	}, 200, 200)

	if tt.DragFiles(Point{80, 20}) || hovered.Peek() {
		t.Fatal("the clipped part of the element hovered or accepted files")
	}
	width.Set(100)
	tt.Frame()
	if !hovered.Peek() || tt.FrameRequested() {
		t.Fatalf("revealing the element under the stationary drag did not settle with hover: hovered=%v frameRequested=%v", hovered.Peek(), tt.FrameRequested())
	}
	if px := tt.Image().RGBAAt(80, 20); px.R != 200 || px.G != 0 || px.B != 0 {
		t.Fatalf("revealed hover did not paint in the same frame: got %v", px)
	}
	disabled.Set(true)
	tt.Frame()
	if hovered.Peek() || tt.FrameRequested() {
		t.Fatalf("a descendant of a disabled element hovered: hovered=%v frameRequested=%v", hovered.Peek(), tt.FrameRequested())
	}
	disabled.Set(false)
	tt.Frame()
	if !hovered.Peek() || tt.FrameRequested() {
		t.Fatalf("reenabling the element did not restore hover under the stationary drag: hovered=%v frameRequested=%v", hovered.Peek(), tt.FrameRequested())
	}
	width.Set(50)
	tt.Frame()
	if hovered.Peek() || tt.FrameRequested() {
		t.Fatalf("clipping the element hid it but left its hover: hovered=%v frameRequested=%v", hovered.Peek(), tt.FrameRequested())
	}
	checkReactiveClean(t, tt)
}

func TestFileDragHoverFollowsContentZoom(t *testing.T) {
	hovered := NewSignal(false)
	var ctx *Context
	tt := NewTester(func() {
		ctx = Current()
		Box().Style(style.Width(50), style.Height(50)).OnFileDragHover(hovered.Set)
	}, 200, 200)

	if tt.DragFiles(Point{80, 20}) || hovered.Peek() {
		t.Fatal("the drag outside the box hovered or accepted files")
	}
	handle(func() { ctx.SetZoom(2) })
	tt.Frame()
	if !hovered.Peek() || tt.FrameRequested() {
		t.Fatalf("zooming the box under the stationary drag did not restore hover: hovered=%v frameRequested=%v", hovered.Peek(), tt.FrameRequested())
	}
	handle(func() { ctx.SetZoom(1) })
	tt.Frame()
	if hovered.Peek() || tt.FrameRequested() {
		t.Fatalf("unzooming the box left hover behind: hovered=%v frameRequested=%v", hovered.Peek(), tt.FrameRequested())
	}
	checkReactiveClean(t, tt)
}

func TestFileDragHoverDoesNotResumeAnUntrackedDrag(t *testing.T) {
	observing := NewSignal(true)
	hovered := NewSignal(false)
	tt := NewTester(func() {
		Show(observing, func() {
			Box().Style(style.Width(style.Fill), style.Height(style.Fill)).OnFileDragHover(hovered.Set)
		})
	}, 100, 100)

	observing.Set(false)
	tt.Frame()
	drag := &platform.DataDragEvent{HasFiles: true}
	if tt.send(platform.SurfaceEvent{Kind: platform.DataDragOver, X: 30, Y: 30, Drag: drag}) || drag.TrackHover {
		t.Fatal("a file offer was accepted or tracked without an observer")
	}
	// The desktop window handler can also forward the legacy file event.
	// With neither an observer nor a destination, a backend can omit leave.
	tt.DragFiles(Point{30, 30})
	observing.Set(true)
	tt.Frame()
	if hovered.Peek() {
		t.Fatal("the new observer picked up a drag for which leave was not tracked")
	}
	checkReactiveClean(t, tt)
}

func TestFileDragHoverPassThroughOcclusionAndUnregister(t *testing.T) {
	coverPass := NewSignal(false)
	bottomHovered, coverHovered := NewSignal(false), NewSignal(false)
	var bottom Element
	tt := NewTester(func() {
		ZStack().Style(style.Width(100), style.Height(100)).Children(func() {
			Box().Ref(&bottom).Style(style.Width(100), style.Height(100)).OnFileDragHover(bottomHovered.Set)
			Box().Style(style.Width(100), style.Height(100)).PassThrough(coverPass).OnFileDragHover(coverHovered.Set)
		})
	}, 200, 200)

	if tt.DragFiles(Point{50, 50}) || !coverHovered.Peek() || bottomHovered.Peek() {
		t.Fatalf("covered element hovered: cover=%v bottom=%v", coverHovered.Peek(), bottomHovered.Peek())
	}
	coverPass.Set(true)
	tt.Frame()
	if coverHovered.Peek() || !bottomHovered.Peek() {
		t.Fatalf("PassThrough did not pass file drag hover through: cover=%v bottom=%v", coverHovered.Peek(), bottomHovered.Peek())
	}
	// Unregistering with nil stops further callbacks cleanly.
	bottom.OnFileDragHover(nil)
	tt.DragFilesOut()
	if !bottomHovered.Peek() {
		t.Fatal("unregistered observer still ran callback")
	}
	checkReactiveClean(t, tt)
}
