//go:build darwin && !ios

package e2e

import (
	"testing"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/internal/darwin"
	"github.com/egoist/mygo/internal/wait"
)

func TestTrafficLightPositionAfterNativeLayout(t *testing.T) {
	for _, tc := range []struct {
		name  string
		panel bool
	}{{"window", false}, {"panel", true}} {
		t.Run(tc.name, func(t *testing.T) {
			w := newWindow(t, mygo.WindowOptions{
				Width: 400, Height: 240, Hidden: true, Panel: tc.panel,
				TitleBarStyle: mygo.TitleBarHidden, TrafficLightPosition: &mygo.Point{X: 18, Y: 19},
			})
			positions := func() (points [3][2]float64) {
				for i := range points {
					points[i][0], points[i][1] = darwin.TestWindowButtonPosition(w.NativeHandle(), uintptr(i))
				}
				return points
			}
			var before, after [3][2]float64
			mygo.RunOnMain(func() {
				before = positions()
				darwin.TestRelayoutTitlebar(w.NativeHandle())
			})
			if before[0] != [2]float64{18, 19} {
				t.Fatalf("close button at %v, want (18, 19)", before[0])
			}
			// Back in place once AppKit's layout is over, before the
			// window draws again.
			if !wait.Poll(func() bool {
				mygo.RunOnMain(func() { after = positions() })
				return after == before
			}) {
				t.Errorf("native title bar layout moved window buttons: before %v, after %v; want all three buttons to stay in place", before, after)
			}
		})
	}
}
