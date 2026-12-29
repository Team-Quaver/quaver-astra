package ui

import (
	"fmt"
	"testing"

	"github.com/egoist/mygo/style"
)

// A list as high as its rows is given the height it was measured at less what
// the paddings around it lose to rounding: a hair lower is not shrunk to the
// room it has, and it grows as its rows turn out taller than estimated.
func TestListGrowsWhateverThePaddingsRound(t *testing.T) {
	for _, pad := range []float32{0, 0.1, 7.3, 12, 14.7, 33.3} {
		for _, estimate := range []float32{19.6, 21, 22.4, 18.2} {
			t.Run(fmt.Sprint(pad, "/", estimate), func(t *testing.T) {
				rows := ints(13)
				tt := NewTester(func() {
					ScrollView().Style(style.Width(style.Fill), style.Height(style.Fill)).Children(func() {
						Column().Style(style.Padding(pad+0.7), style.NoShrink(true)).Children(func() {
							Box().Style(style.Height(41.31))
							Column().Style(style.Padding(pad)).Children(func() {
								Column().Style(style.Padding(12, 14)).Children(func() {
									List(rows, self, func(i int, _ ListRow) {
										Box().Style(style.Height(50))
									}).EstimatedRowHeight(estimate).Label("list")
								})
							})
						})
					})
				}, 400, 300)
				defer tt.Close()
				tt.Frame()
				got, ok := tt.Find("list")
				if !ok {
					t.Fatal("no list")
				}
				if got.H < 13*50-0.5 {
					t.Errorf("the list is %v high, want %v", got.H, 13*50)
				}
			})
		}
	}
}
