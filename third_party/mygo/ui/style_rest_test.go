package ui

import (
	"fmt"
	"testing"
	"time"

	"github.com/egoist/mygo/internal/platform"
	"github.com/egoist/mygo/style"
)

// TestStyleTableAtRest checks that a window whose content was made anew
// many times keeps, once idle, a style table near the styles its
// elements hold: it sweeps, packs the styles held low and gives back the
// table's free end (restStyles).
func TestStyleTableAtRest(t *testing.T) {
	const n = 200
	s := &pacedSurface{}
	gen := NewSignal(0)
	size := NewMemo(func() float32 { return 13 })
	ramp := style.Of(style.FontSize(size), style.LineHeight(1.4))
	h, frame, _ := pacedHost(t, s, func() {
		Column().Children(func() {
			Dynamic(func() {
				g := gen.Get()
				for i := range n {
					Text(fmt.Sprint(g, ".", i)).Style(ramp, style.TextColor(style.RGB(uint8(g), 0, 0)))
				}
			})
		})
	})
	s.h = h
	h.conn.Post = func(fn func()) { fn() }
	frame()
	busiest := 0
	for i := range 60 {
		gen.Set(i + 1)
		frame()
		busiest = max(busiest, len(h.e.styles.list))
	}
	// What the idle timer runs on the main thread, frameIdle after the
	// last frame.
	h.lastPresent = time.Time{}
	h.idle()
	tb := &h.e.styles
	inUse := len(tb.list) - len(tb.free)
	t.Logf("busiest %d slots; at rest %d (%d in use), cap %d", busiest, len(tb.list), inUse, cap(tb.list))
	if len(tb.list) > 2*inUse+64 {
		t.Errorf("at rest the table has %d slots for %d in use", len(tb.list), inUse)
	}
	if cap(tb.list) > 4*len(tb.list) {
		t.Errorf("at rest the table's array has %d slots for %d", cap(tb.list), len(tb.list))
	}
	if busiest < 2*len(tb.list) {
		t.Fatalf("the busiest table, %d slots, was not much over the table at rest, %d: the test shows nothing", busiest, len(tb.list))
	}
	// It draws on after: a slot made again past the cut keeps its
	// generation, and the window shows what was made last.
	gen.Set(1000)
	frame()
	want := fmt.Sprint(1000, ".", n-1)
	for _, a := range h.e.accessTree().Nodes {
		if a.Role == platform.RoleText && a.Label == want {
			return
		}
	}
	t.Errorf("after the rest, the window does not show %q", want)
}

// TestStyleRestWaitsForTheNextIdle checks that an idle that may not rest
// the style table, as one run under a modal's run loop while an event is
// handled, has the next idle rest it.
func TestStyleRestWaitsForTheNextIdle(t *testing.T) {
	o := newRemadeOutOfSight(t, 50)
	for g := range 30 {
		o.gen.Set(g + 1)
		o.event(platform.SurfaceEvent{Kind: platform.SurfaceFrame})
	}
	n := len(o.e.styles.list)
	o.idleArmed = false
	o.e.handling++
	o.lastPresent = time.Time{}
	o.idle()
	o.e.handling--
	if len(o.e.styles.list) != n {
		t.Fatalf("rested while handling an event: %d slots, was %d", len(o.e.styles.list), n)
	}
	if !o.idleArmed {
		t.Fatal("no idle waits to rest the table")
	}
	o.lastPresent = time.Time{}
	o.idle()
	if 2*len(o.e.styles.list) > n {
		t.Fatalf("the next idle did not rest: %d slots, was %d", len(o.e.styles.list), n)
	}
}
