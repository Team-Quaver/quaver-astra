package ui

import (
	"errors"
	"slices"
	"testing"
	"time"

	"github.com/egoist/mygo/internal/platform"
	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/transfer"
)

// tcBeginDataDrag presses at (10, 10) and moves far enough to drag.
func tcBeginDataDrag(tt *Tester) {
	tt.Press(Point{10, 10}, 0)
	tt.MoveTo(Point{20, 20})
}

// tcDataEvent sends an event of a drag of data at p, and returns what
// the content answered.
func tcDataEvent(tt *Tester, kind platform.SurfaceEventKind, p Point, d *platform.DataDragEvent) bool {
	return tt.send(platform.SurfaceEvent{Kind: kind, X: float64(p.X), Y: float64(p.Y), Drag: d})
}

// A drag of data between windows agrees on the operation the source
// suggests without reading the data, which is read once dropped, in the
// format the target asks for alone; the source's press is no click.
func TestNativeDataDropNegotiatesAndReadsOnDrop(t *testing.T) {
	var got []transfer.Drop
	var results []transfer.Result
	over := false
	calls, clicks := 0, 0
	custom := transfer.Format("application/vnd.mygo.test+json")
	data := transfer.New(transfer.NewItem(transfer.Bytes(transfer.Text, []byte("fallback")),
		transfer.Lazy(custom, func() ([]byte, error) { calls++; return []byte(`{"id":7}`), nil })))
	source := NewTester(func() {
		Box().Style(style.Width(100), style.Height(50)).OnClick(func() { clicks++ }).
			DragData(data, transfer.DragOptions{Operations: transfer.Copy | transfer.Move, Done: func(r transfer.Result) { results = append(results, r) }})
	}, 200, 200)
	opts := transfer.DropOptions{Formats: []transfer.Format{custom}, Operations: transfer.Copy | transfer.Move}
	target := NewTester(func() {
		Box().Style(style.Width(100), style.Height(100)).
			OnDataDrop(opts, func(d transfer.Drop) { got = append(got, d) }).
			OnDataDragOver(func(_ transfer.Offer, o bool) { over = o })
	}, 200, 200)
	tcBeginDataDrag(source)
	dd := source.DataDrag()
	if dd == nil || calls != 0 || dd.Options.Preview == nil {
		t.Fatal("the source read its data at once, or has no picture")
	}
	d := &platform.DataDragEvent{Offer: transfer.Offer{Formats: data.Formats(), Operations: transfer.Copy | transfer.Move, Suggested: transfer.Move}}
	if !tcDataEvent(target, platform.DataDragOver, Point{10, 10}, d) || !over || calls != 0 || d.Operation != transfer.Move {
		t.Fatalf("over %v, read %d times, operation %v", over, calls, d.Operation)
	}
	d.Data = dd.Data
	if !tcDataEvent(target, platform.DataDrop, Point{10, 10}, d) {
		t.Fatal("the drop was refused")
	}
	source.Release(Point{20, 20})
	source.FinishDataDrag(transfer.Result{Operation: d.Operation})
	if len(got) != 1 || got[0].Operation != transfer.Move || calls != 1 || over || clicks != 0 || len(results) != 1 {
		t.Fatalf("drops %v, read %d times, results %v, clicks %d, over %v", got, calls, results, clicks, over)
	}
	if !slices.Equal(got[0].Data.Formats(), []transfer.Format{custom}) {
		t.Fatal("the format not asked for was read")
	}
	target.Frame()
	if len(got) != 1 {
		t.Fatal("dropped twice")
	}
}

// A value dragged into another window of the app, as data too, drops
// there as the same Go value.
func TestNativeTypedDropKeepsGoValue(t *testing.T) {
	type named struct{ Name string }
	value := &named{"same object"}
	var got *named
	over := false
	source := NewTester(func() {
		Box().Style(style.Width(80), style.Height(40)).Drag(value).DragData(transfer.TextData(value.Name))
	}, 200, 200)
	target := NewTester(func() {
		Box().Style(style.Width(100), style.Height(100)).
			OnDrop(func(v *named, _ Point) { got = v }).
			OnDragOver(func(_ *named, o bool) { over = o })
	}, 200, 200)
	tcBeginDataDrag(source)
	dd := source.DataDrag()
	if dd == nil {
		t.Fatal("no drag of data")
	}
	d := &platform.DataDragEvent{Offer: transfer.Offer{Formats: []transfer.Format{transfer.Text}, Operations: transfer.Copy}, Local: dd.Local}
	if !tcDataEvent(target, platform.DataDragOver, Point{5, 5}, d) || !over {
		t.Fatal("the target does not take the value")
	}
	if !tcDataEvent(target, platform.DataDrop, Point{5, 5}, d) || got != value {
		t.Fatalf("dropped %p, want %p", got, value)
	}
	source.FinishDataDrag(transfer.Result{Operation: d.Operation})
}

// Escape, or the source going, gives the system's drag up, once.
func TestNativeDragCancellationAndSourceRemoval(t *testing.T) {
	for _, remove := range []bool{false, true} {
		t.Run(map[bool]string{false: "escape", true: "source removal"}[remove], func(t *testing.T) {
			show := NewSignal(true)
			var results []transfer.Result
			tt := NewTester(func() {
				Show(show, func() {
					Box().Style(style.Width(80), style.Height(40)).
						DragData(transfer.TextData("a"), transfer.DragOptions{Done: func(r transfer.Result) { results = append(results, r) }})
				})
			}, 200, 200)
			tcBeginDataDrag(tt)
			if tt.DataDrag() == nil {
				t.Fatal("no drag of data")
			}
			if remove {
				show.Set(false)
				tt.Frame()
			} else {
				tt.Key(0, KeyEscape)
			}
			tt.Release(Point{80, 80})
			tt.FinishDataDrag(transfer.Result{Operation: transfer.Copy})
			if len(results) != 1 || !results[0].Canceled || tt.DataDrag() != nil {
				t.Fatalf("results %+v", results)
			}
			if d, ok := tt.e.gesture.(*dragger); ok && d.active != nil {
				t.Fatal("the drag goes on")
			}
		})
	}
}

// Closing the window gives its system's drag up, once.
func TestNativeDragCloseCancels(t *testing.T) {
	var results []transfer.Result
	tt := NewTester(func() {
		Box().Style(style.Width(80), style.Height(40)).
			DragData(transfer.TextData("draft"), transfer.DragOptions{Done: func(r transfer.Result) { results = append(results, r) }})
	}, 200, 200)
	tcBeginDataDrag(tt)
	if tt.DataDrag() == nil {
		t.Fatal("no drag of data")
	}
	tt.e.close()
	if len(results) != 1 || !results[0].Canceled || tt.DataDrag() != nil {
		t.Fatalf("closing the window: results %+v", results)
	}
	tt.e.close()
	if len(results) != 1 {
		t.Fatalf("closing twice: results %+v", results)
	}
}

// A value dragged as data too in its own window comes back as the
// system's drag over it: near an edge of a scroll container the container
// scrolls a step a frame while the pointer stands still, the target under
// it follows, and the value drops on the row under it, without reading
// the data.
func TestNativeDragEdgeScrollSameWindow(t *testing.T) {
	s := NewScrollState()
	reads := 0
	gotRow, got := -1, ""
	var over []int
	data := transfer.New(transfer.NewItem(transfer.Lazy(transfer.Text, func() ([]byte, error) {
		reads++
		return []byte("payload"), nil
	})))
	tt := NewTester(func() {
		ScrollView().TrackScroll(s).Style(style.Width(style.Fill), style.Height(style.Fill), style.Padding(0)).Children(func() {
			for i := range 100 {
				Box().Style(style.Width(200), style.Height(40), style.NoShrink(true)).
					Drag("payload").DragData(data).
					OnDrop(func(v string, _ Point) { gotRow, got = i, v }).
					OnDragOver(func(_ string, on bool) {
						if on {
							over = append(over, i)
						}
					})
			}
		})
	}, 200, 200)
	tcBeginDataDrag(tt)
	dd := tt.DataDrag()
	if dd == nil {
		t.Fatal("no drag of data")
	}
	d := &platform.DataDragEvent{Offer: transfer.Offer{Formats: data.Formats(), Operations: transfer.Copy}, Data: data, Local: dd.Local}
	at := Point{50, 199}
	tcDataEvent(tt, platform.DataDragOver, at, d)
	y := s.Y()
	for range 8 {
		tt.Advance(16 * time.Millisecond)
		if s.Y() <= y {
			t.Fatalf("held near the bottom, it scrolled from %v to %v", y, s.Y())
		}
		y = s.Y()
	}
	last := over[len(over)-1]
	if last < 5 || reads != 0 {
		t.Fatalf("over row %d, read %d times", last, reads)
	}
	if !tcDataEvent(tt, platform.DataDrop, at, d) || gotRow != last || got != "payload" || reads != 0 {
		t.Fatalf("dropped %q on row %d, want row %d; read %d times", got, gotRow, last, reads)
	}
	tt.Release(at)
	tt.FinishDataDrag(transfer.Result{Operation: transfer.Copy})
	y = s.Y()
	tt.Advance(100 * time.Millisecond)
	if s.Y() != y {
		t.Fatal("it scrolled on after the drop")
	}
}

// The system's drag over its own window scrolls it near an edge, over
// what takes none of it too, and stops away from the edge, as it leaves,
// at the end of the content and as Escape gives the drag up.
func TestNativeDragEdgeScrollStops(t *testing.T) {
	s := NewScrollState()
	tt := NewTester(func() {
		ScrollView().TrackScroll(s).Style(style.Width(style.Fill), style.Height(style.Fill), style.Padding(0)).Children(func() {
			Box().Style(style.Width(200), style.Height(40), style.NoShrink(true)).Drag("payload").DragData(transfer.TextData("payload"))
			// It takes pictures, not the text dragged.
			Box().Style(style.Width(200), style.Height(1000), style.NoShrink(true)).
				OnDataDrop(transfer.DropOptions{Formats: []transfer.Format{transfer.PNG}}, func(transfer.Drop) {})
		})
	}, 200, 200)
	tcBeginDataDrag(tt)
	if tt.DataDrag() == nil {
		t.Fatal("no drag of data")
	}
	s.ScrollTo(0, 200)
	tt.Advance(100 * time.Millisecond)
	if s.Y() != 200 {
		t.Fatalf("the source scrolled to %v without the drag over it", s.Y())
	}
	d := &platform.DataDragEvent{Offer: transfer.Offer{Formats: []transfer.Format{transfer.Text}, Operations: transfer.Copy}}
	tcDataEvent(tt, platform.DataDragOver, Point{50, 1}, d)
	tt.Advance(16 * time.Millisecond)
	if s.Y() >= 200 {
		t.Fatal("near the top it did not scroll up")
	}
	// edging says it scrolls for the drag a step a frame.
	edging := func() bool { dr := tt.e.madeDrops(); return dr != nil && dr.scrolling != nil }
	for _, ev := range []platform.SurfaceEvent{
		{Kind: platform.DataDragOver, X: 50, Y: 100, Drag: d},
		{Kind: platform.DataDragLeave},
	} {
		tt.send(ev)
		y := s.Y()
		tt.Advance(100 * time.Millisecond)
		if s.Y() != y || edging() {
			t.Fatalf("event %v: it scrolled on from %v to %v", ev.Kind, y, s.Y())
		}
	}
	// Leaving from an edge, the source's drag going on.
	tcDataEvent(tt, platform.DataDragOver, Point{50, 199}, d)
	tt.Advance(16 * time.Millisecond)
	tt.send(platform.SurfaceEvent{Kind: platform.DataDragLeave})
	y := s.Y()
	tt.Advance(100 * time.Millisecond)
	if s.Y() != y || tt.DataDrag() == nil || edging() {
		t.Fatalf("leaving from the edge: it scrolled from %v to %v", y, s.Y())
	}
	// At the end, it settles.
	tcDataEvent(tt, platform.DataDragOver, Point{50, 199}, d)
	for range 200 {
		tt.Frame()
	}
	y = s.Y()
	tt.Advance(100 * time.Millisecond)
	if s.Y() != y || edging() {
		t.Fatalf("at the end it scrolled on from %v to %v", y, s.Y())
	}
	// Escape gives the drag up, and its scrolling.
	tcDataEvent(tt, platform.DataDragOver, Point{50, 1}, d)
	tt.Key(0, KeyEscape)
	y = s.Y()
	tt.Advance(100 * time.Millisecond)
	if s.Y() != y || tt.DataDrag() != nil || edging() {
		t.Fatalf("after Escape it scrolled from %v to %v", y, s.Y())
	}
}

// An element taking data refuses formats and operations it does not take,
// takes none while disabled, and data that fails to read drops nothing.
func TestNativeDestinationRejectsMismatchDisabledAndFailedData(t *testing.T) {
	disabled := NewSignal(false)
	drops := 0
	tt := NewTester(func() {
		Box().Style(style.Width(100), style.Height(100)).Disabled(disabled).
			OnDataDrop(transfer.DropOptions{Formats: []transfer.Format{transfer.Text}, Operations: transfer.Copy}, func(transfer.Drop) { drops++ })
	}, 200, 200)
	for _, offer := range []transfer.Offer{
		{Formats: []transfer.Format{transfer.PNG}, Operations: transfer.Copy},
		{Formats: []transfer.Format{transfer.Text}, Operations: transfer.Move},
	} {
		d := &platform.DataDragEvent{Offer: offer}
		if tcDataEvent(tt, platform.DataDragOver, Point{10, 10}, d) || d.Operation != transfer.None {
			t.Fatalf("took %+v", offer)
		}
	}
	disabled.Set(true)
	tt.Frame()
	d := &platform.DataDragEvent{Offer: transfer.Offer{Formats: []transfer.Format{transfer.Text}, Operations: transfer.Copy}}
	if tcDataEvent(tt, platform.DataDragOver, Point{10, 10}, d) {
		t.Fatal("a disabled element took data")
	}
	disabled.Set(false)
	tt.Frame()
	d.Data = transfer.New(transfer.NewItem(transfer.Lazy(transfer.Text, func() ([]byte, error) { return nil, errors.New("failed") })))
	if tcDataEvent(tt, platform.DataDrop, Point{10, 10}, d) || d.Operation != transfer.None || drops != 0 {
		t.Fatal("data that failed to read was dropped")
	}
}

// The paths of files dragged in reach OnDataDragOver as the system offers
// them, in a copy of their own: neither the driver's slice nor what an
// element's handler does to its offer changes what the next element hears.
func TestDataDragOverOffersFiles(t *testing.T) {
	type heard struct {
		files []string
		over  bool
	}
	var a, b []heard
	opts := transfer.DropOptions{Formats: []transfer.Format{transfer.FileList}, Operations: transfer.Copy}
	tt := NewTester(func() {
		Row().Children(func() {
			Box().Style(style.Width(100), style.Height(100)).OnDataDrop(opts, func(transfer.Drop) {}).
				OnDataDragOver(func(o transfer.Offer, over bool) {
					a = append(a, heard{slices.Clone(o.Files), over})
					if len(o.Files) > 0 {
						o.Files[0] = "changed by a"
					}
				})
			Box().Style(style.Width(100), style.Height(100)).OnDataDrop(opts, func(transfer.Drop) {}).
				OnDataDragOver(func(o transfer.Offer, over bool) { b = append(b, heard{slices.Clone(o.Files), over}) })
		})
	}, 200, 100)
	files := []string{"/tmp/a.png", "/tmp/b.pdf"}
	d := &platform.DataDragEvent{Offer: transfer.Offer{Formats: []transfer.Format{transfer.FileList}, Files: files, Operations: transfer.Copy}}
	if !tcDataEvent(tt, platform.DataDragOver, Point{10, 10}, d) {
		t.Fatal("the files were refused")
	}
	files[1] = "changed by the driver"
	tt.Frame()
	if !tcDataEvent(tt, platform.DataDragOver, Point{150, 10}, d) {
		t.Fatal("the second element refused the files")
	}
	tt.Frame()
	want := []string{"/tmp/a.png", "/tmp/b.pdf"}
	if len(a) != 2 || !slices.Equal(a[0].files, want) || !a[0].over || a[1].over {
		t.Fatalf("a heard %v", a)
	}
	if len(b) != 1 || !slices.Equal(b[0].files, []string{"/tmp/a.png", "changed by the driver"}) || !b[0].over {
		t.Fatalf("b heard %v", b)
	}
	if !slices.Equal(d.Offer.Files, []string{"/tmp/a.png", "changed by the driver"}) {
		t.Fatalf("the driver's files are %v", d.Offer.Files)
	}
	tt.send(platform.SurfaceEvent{Kind: platform.DataDragLeave})
	tt.Frame()
	if len(b) != 2 || b[1].over {
		t.Fatalf("b heard %v after the drag left", b)
	}
}

// OnDropOperation chooses Move or Copy for typed drops, refuses invalid targets
// without falling through to ancestor OnDrop or same-element OnDataDrop, and
// syncs modifiers held during native drags to Context.Modifiers.
func TestOnDropOperationAndNativeDragModifiers(t *testing.T) {
	type fileDrag string
	var dropped []string
	var dataDrops int
	var over []bool
	var seenMods []Modifiers
	var c *Context
	tt := NewTester(func() {
		c = Current()
		Box().Style(style.Width(200), style.Height(200)).
			OnDrop(func(v fileDrag, _ Point) { dropped = append(dropped, "parent:"+string(v)) }).
			Children(func() {
				Box().Style(style.Width(100), style.Height(100)).
					OnDropOperation(func(v fileDrag, offer transfer.Offer) transfer.Operation {
						if v == "self" {
							return transfer.None
						}
						if offer.Suggested == transfer.Copy && offer.Operations&transfer.Copy != 0 {
							return transfer.Copy
						}
						if offer.Operations&transfer.Move != 0 {
							return transfer.Move
						}
						return transfer.Copy
					}).
					OnDragOver(func(_ fileDrag, in bool) {
						over = append(over, in)
						if in {
							seenMods = append(seenMods, c.Modifiers())
						}
					}).
					OnDrop(func(v fileDrag, _ Point) {
						seenMods = append(seenMods, c.Modifiers())
						dropped = append(dropped, "child:"+string(v))
					}).
					OnDataDrop(transfer.DropOptions{Formats: []transfer.Format{transfer.Text}}, func(transfer.Drop) { dataDrops++ })
			})
	}, 200, 200)

	// Refused typed value does not bubble to parent OnDrop or fall through to OnDataDrop.
	d := &platform.DataDragEvent{
		Offer: transfer.Offer{Formats: []transfer.Format{transfer.Text}, Operations: transfer.Copy | transfer.Move},
		Local: fileDrag("self"),
	}
	if tcDataEvent(tt, platform.DataDragOver, Point{20, 20}, d) || !d.Refused || d.Operation != transfer.None {
		t.Fatalf("refused hover: refused=%v op=%v", d.Refused, d.Operation)
	}
	if tcDataEvent(tt, platform.DataDrop, Point{20, 20}, d) || len(dropped) != 0 || dataDrops != 0 {
		t.Fatalf("refused drop fell through: dropped=%v dataDrops=%d", dropped, dataDrops)
	}

	// Valid value defaults to Move, switches to Copy with modifier, and updates Context.Modifiers.
	d = &platform.DataDragEvent{
		Offer: transfer.Offer{Formats: []transfer.Format{transfer.Text}, Operations: transfer.Copy | transfer.Move},
		Local: fileDrag("other"),
	}
	if !tcDataEvent(tt, platform.DataDragOver, Point{20, 20}, d) || d.Operation != transfer.Move {
		t.Fatalf("default move over: op=%v", d.Operation)
	}
	d.Offer.Suggested = transfer.Copy
	if !tt.send(platform.SurfaceEvent{Kind: platform.DataDragOver, X: 20, Y: 20, Mods: platform.ModAlt, Drag: d}) || d.Operation != transfer.Copy {
		t.Fatalf("copy over with Alt: op=%v", d.Operation)
	}
	if c.Modifiers() != Alt {
		t.Fatalf("Context.Modifiers() during native drag = %v; want Alt", c.Modifiers())
	}
	if !tt.send(platform.SurfaceEvent{Kind: platform.DataDrop, X: 20, Y: 20, Mods: platform.ModAlt, Drag: d}) || d.Operation != transfer.Copy {
		t.Fatalf("copy drop with Alt: op=%v", d.Operation)
	}
	if len(dropped) != 1 || dropped[0] != "child:other" || dataDrops != 0 {
		t.Fatalf("dropped=%v dataDrops=%d", dropped, dataDrops)
	}
	if len(seenMods) < 2 || seenMods[0] != 0 || seenMods[len(seenMods)-1] != Alt {
		t.Fatalf("seenMods=%v; want [0 Alt]", seenMods)
	}
}

// In-window Drag respects OnDropOperation and re-evaluates when modifiers change
// without moving the pointer.
func TestInWindowDragOnDropOperationAndModifiers(t *testing.T) {
	type item string
	var over []bool
	var dropped []item
	copyMod := Ctrl
	if macOS {
		copyMod = Alt
	}
	tt := NewTester(func() {
		Column().Style(style.Gap(20), style.Padding(20)).Children(func() {
			Box().Label("Src").Style(style.Width(100), style.Height(40)).Drag(item("same-dir"))
			Box().Label("Dst").Style(style.Width(200), style.Height(100)).
				OnDropOperation(func(v item, offer transfer.Offer) transfer.Operation {
					if v == "same-dir" && offer.Suggested != transfer.Copy {
						return transfer.None
					}
					return transfer.Copy
				}).
				OnDragOver(func(_ item, in bool) { over = append(over, in) }).
				OnDrop(func(v item, _ Point) { dropped = append(dropped, v) })
		})
	}, 400, 400)

	src, _ := tt.Find("Src")
	dst, _ := tt.Find("Dst")
	tt.Press(Point{src.X + 10, src.Y + 10}, 0)
	tt.MoveTo(Point{src.X + 30, src.Y + 30})
	tt.MoveTo(Point{dst.X + 20, dst.Y + 20})
	if len(over) != 0 {
		t.Fatalf("refused without copy modifier: over=%v", over)
	}
	// Holding copy modifier without moving pointer re-evaluates OnDropOperation.
	tt.HoldModifiers(copyMod)
	if len(over) != 1 || !over[0] {
		t.Fatalf("after holding copy modifier: over=%v; want [true]", over)
	}
	tt.Release(Point{dst.X + 20, dst.Y + 20})
	if len(dropped) != 1 || dropped[0] != "same-dir" {
		t.Fatalf("dropped=%v; want [same-dir]", dropped)
	}
}

// Dropping onto an unfocused window exposes held modifiers inside the drop
// handler and resets Context.Modifiers() afterwards so they do not stick.
func TestUnfocusedNativeDropResetsModifiers(t *testing.T) {
	type fileDrag string
	var c *Context
	var dropMods Modifiers
	tt := NewTester(func() {
		c = Current()
		Box().Style(style.Width(200), style.Height(200)).
			OnDrop(func(_ fileDrag, _ Point) { dropMods = c.Modifiers() })
	}, 200, 200)

	tt.send(platform.SurfaceEvent{Kind: platform.SurfaceBlur})
	d := &platform.DataDragEvent{
		Offer: transfer.Offer{Formats: []transfer.Format{transfer.Text}, Operations: transfer.Copy},
		Local: fileDrag("a"),
	}
	if !tt.send(platform.SurfaceEvent{Kind: platform.DataDragOver, X: 20, Y: 20, Mods: platform.ModAlt, Drag: d}) {
		t.Fatal("over not accepted")
	}
	if c.Modifiers() != Alt {
		t.Fatalf("during over: Modifiers() = %v; want Alt", c.Modifiers())
	}
	tt.send(platform.SurfaceEvent{Kind: platform.DataDragLeave, Drag: &platform.DataDragEvent{}})
	if c.Modifiers() != 0 {
		t.Fatalf("after leave while unfocused: Modifiers() = %v; want 0", c.Modifiers())
	}
	if !tt.send(platform.SurfaceEvent{Kind: platform.DataDrop, X: 20, Y: 20, Mods: platform.ModAlt, Drag: d}) {
		t.Fatal("drop not accepted")
	}
	if dropMods != Alt {
		t.Fatalf("inside drop handler: Modifiers() = %v; want Alt", dropMods)
	}
	if c.Modifiers() != 0 {
		t.Fatalf("after drop while unfocused: Modifiers() = %v; want 0", c.Modifiers())
	}
}
