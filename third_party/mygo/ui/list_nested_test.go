package ui

import (
	"fmt"
	"math"
	"testing"

	"github.com/egoist/mygo/style"
)

// A list as high as its rows inside another list's row measures its rows
// during the outer list's layout, which marks the outer list dirtyWindow
// for a second pass. Clearing dirtyWindow at the end of virtual.layout
// dropped that mark and left the inner list stuck at its estimated height.
func TestNestedListGrowsToMeasuredHeight(t *testing.T) {
	cases := []struct {
		name      string
		openFirst bool
		innerRows int
		rowH      float32
		maxH      float32
		wantH     float32
	}{
		{
			name:      "mounted open taller than estimate",
			openFirst: true,
			innerRows: 1,
			rowH:      120,
			maxH:      200,
			wantH:     120,
		},
		{
			name:      "opened later via collapsible",
			openFirst: false,
			innerRows: 1,
			rowH:      120,
			maxH:      200,
			wantH:     120,
		},
		{
			name:      "clamped at MaxHeight",
			openFirst: false,
			innerRows: 1,
			rowH:      360,
			maxH:      200,
			wantH:     200,
		},
		{
			name:      "shrinks below initial estimate",
			openFirst: false,
			innerRows: 10,
			rowH:      10,
			maxH:      200,
			wantH:     100,
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			open := NewSignal(tc.openFirst)
			outerItems := []int{0, 1}
			innerItems := ints(tc.innerRows)

			tt := NewTester(func() {
				List(outerItems, self, func(i int, _ ListRow) {
					if i == 1 {
						Box().Label("after").Style(style.Height(20))
						return
					}
					Column().Children(func() {
						co := CollapsibleBase(open)
						co.Trigger.Label("toggle").Style(style.Height(20))
						co.Panel(func(_ Element) {
							List(innerItems, self, func(j int, _ ListRow) {
								Box().Label(fmt.Sprint("inner-", j)).Style(style.Height(tc.rowH))
							}).Label("inner-list").Style(style.MaxHeight(tc.maxH), style.NoShrink(true))
						})
					})
				}).Style(style.Width(300), style.Height(400))
			}, 300, 400)

			if !tc.openFirst {
				open.Set(true)
				tt.Frame()
			}

			got, ok := tt.Find("inner-list")
			if !ok {
				t.Fatal("inner list not found")
			}
			if math.Abs(float64(got.H-tc.wantH)) > 0.5 {
				t.Fatalf("inner list height = %v, want %v", got.H, tc.wantH)
			}
			after, ok := tt.Find("after")
			if !ok {
				t.Fatal("outer row after nested list not found")
			}
			if after.Y < got.Y+tc.wantH-0.5 {
				t.Fatalf("outer row after = y:%v overlaps inner list bottom %v", after.Y, got.Y+tc.wantH)
			}
			if tt.FrameRequested() {
				t.Fatal("layout did not settle after resizing nested list")
			}
		})
	}
}

type growingPlacer struct {
	h      float32
	placed bool
}

func (p *growingPlacer) ContentSize() (float32, float32) {
	if !p.placed {
		return 0, 24
	}
	return 0, p.h
}

func (p *growingPlacer) Place(w, h float32) {
	p.placed = true
}

// A hug-height Placer nested inside a List's row also marks the outer list
// dirtyWindow when Place discovers its true height.
func TestNestedPlacerGrowsInsideList(t *testing.T) {
	outerItems := []int{0, 1}
	pl := &growingPlacer{h: 120}

	tt := NewTester(func() {
		List(outerItems, self, func(i int, _ ListRow) {
			if i == 1 {
				Box().Label("after").Style(style.Height(20))
				return
			}
			el := Box().Label("inner-placer").Style(style.MaxHeight(200), style.NoShrink(true))
			el.Placer(pl)
		}).Style(style.Width(300), style.Height(400))
	}, 300, 400)

	got, ok := tt.Find("inner-placer")
	if !ok {
		t.Fatal("inner placer not found")
	}
	if math.Abs(float64(got.H-120)) > 0.5 {
		t.Fatalf("inner placer height = %v, want 120", got.H)
	}
	after, ok := tt.Find("after")
	if !ok {
		t.Fatal("outer row after nested placer not found")
	}
	if after.Y < got.Y+120-0.5 {
		t.Fatalf("outer row after = y:%v overlaps inner placer bottom %v", after.Y, got.Y+120)
	}
	if tt.FrameRequested() {
		t.Fatal("layout did not settle after resizing nested placer")
	}
}
