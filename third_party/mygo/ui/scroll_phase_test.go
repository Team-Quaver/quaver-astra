package ui

import (
	"testing"

	"github.com/egoist/mygo/style"
)

// TestScrollPhase plays a touchpad's gesture with Tester.SendScroll over a
// reader that turns its pages as the fingers lift: it follows them from
// ScrollBegan, turns the page if they went far enough as they lift
// (ScrollEnded), and springs back if not, or if the gesture was canceled.
// The momentum after the lift, and a wheel, have no phase.
func TestScrollPhase(t *testing.T) {
	var (
		events []ScrollEvent
		drag   float32 // how far the fingers moved the page
		page   int
	)
	tt := NewTester(func() {
		Column().Style(style.Width(style.Fill), style.Height(style.Fill)).Children(func() {
			Box().Style(style.Height(20))
			Box().Style(style.Width(300), style.Height(200)).OnScroll(func(ev ScrollEvent) bool {
				events = append(events, ev)
				switch ev.Phase {
				case ScrollBegan:
					drag = ev.DX
				case ScrollMoved:
					drag += ev.DX
				case ScrollEnded:
					if drag > 100 {
						page++
					}
					drag = 0
				case ScrollCanceled:
					drag = 0
				}
				return ev.Phase != ScrollNoPhase
			})
		})
	}, 300, 300)
	at := Point{150, 120}
	gesture := func(end ScrollPhase, dxs ...float32) {
		t.Helper()
		events = nil
		tt.SendScroll(at, ScrollEvent{Precise: true, Phase: ScrollBegan})
		for _, dx := range dxs {
			tt.SendScroll(at, ScrollEvent{DX: dx, Precise: true, Phase: ScrollMoved})
		}
		tt.SendScroll(at, ScrollEvent{Precise: true, Phase: end})
		if len(events) != len(dxs)+2 {
			t.Fatalf("the element heard %d scrolls of a gesture of %d", len(events), len(dxs)+2)
		}
		if events[1].Y != 100 || events[1].X != 150 {
			t.Errorf("a scroll at %v is at %v, %v in the element, want 150, 100", at, events[1].X, events[1].Y)
		}
	}
	gesture(ScrollEnded, 40, 40)
	if page != 0 || drag != 0 {
		t.Errorf("a short swipe: page %d, drag %v, want the page back where it was", page, drag)
	}
	gesture(ScrollEnded, 60, 60)
	if page != 1 {
		t.Errorf("a long swipe: page %d, want 1", page)
	}
	gesture(ScrollCanceled, 80, 80)
	if page != 1 || drag != 0 {
		t.Errorf("a canceled swipe: page %d, drag %v, want 1, 0", page, drag)
	}

	events = nil
	tt.SendScroll(at, ScrollEvent{DY: 30, Precise: true, Momentum: true})
	tt.Wheel(at, 0, 40, false, 0)
	if len(events) != 2 || events[0].Phase != ScrollNoPhase || !events[0].Momentum || events[1].Phase != ScrollNoPhase || events[1].Precise {
		t.Errorf("momentum and a wheel = %+v, want both without a phase", events)
	}
}
