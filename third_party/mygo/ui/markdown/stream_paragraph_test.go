package markdown

import (
	"strconv"
	"strings"
	"testing"

	"github.com/egoist/mygo/ui"
)

// BenchmarkStreamParagraph appends five runes per frame. Give each
// batch a new prefix so a previous batch cannot satisfy the layout cache.
func BenchmarkStreamParagraph(b *testing.B) {
	for _, tc := range []struct {
		name, phrase string
		repeats      int
	}{
		{"short", "订单详情", 1},
		{"Chinese", "订单发货之前，用户可以在订单详情页面修改收货地址和联系方式。", 36},
		{"English", "Before dispatch you can change the shipping address on the order details page. ", 36},
		{"longMixed", "订单状态为 pending 时，用户可以通过 App 修改收货地址和联系方式。", 72},
		{"mixed", "订单状态为 pending 时，用户可以通过 App 修改收货地址和联系方式。", 36},
	} {
		b.Run(tc.name, func(b *testing.B) {
			base := strings.Repeat(tc.phrase, tc.repeats)
			tail := []rune(strings.Repeat(tc.phrase, 100))
			text := ui.NewSignal(base)
			tt := ui.NewTester(func() {
				ui.Column().Style(scroller).Children(func() { Stream(text, false, &Options{Reveal: &Reveal{Unit: AtOnce}}) })
			}, 800, 650)
			tt.Frame()
			batch := 64
			if tc.name == "short" {
				batch = 10
			}
			b.ReportAllocs()
			for i := 0; b.Loop(); i++ {
				text.Set(strconv.Itoa(i/batch) + base + string(tail[:5*(i%batch+1)]))
				tt.Frame()
			}
		})
	}
}
