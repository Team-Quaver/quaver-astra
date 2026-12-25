package ui

import (
	"testing"

	"github.com/egoist/mygo/internal/gpu"
	"github.com/egoist/mygo/internal/scene"
	"github.com/egoist/mygo/style"
)

// A fill that Painter.Transform only moves reaches the GPU renderers as a
// plain fill, folded into its rectangle, not as a transformed one
// (ClassGeneral), which draws ~10× slower: package ui calls
// scene.FoldTranslations wherever it makes a translation, as 0.11 did
// (#2237). Test by @lee-sihun.
func TestTranslatedDrawFolds(t *testing.T) {
	tt := NewTester(func() {
		Box().Style(style.Width(100), style.Height(100)).Draw(func(p *Painter, r Rect) {
			p.Transform(Translation(10, 10), func() {
				p.Fill(Rect{X: r.X, Y: r.Y, W: 40, H: 40}, style.RGB(200, 30, 30), 0)
			})
		})
	}, 200, 200)
	tt.Frame()
	var gb gpu.Builder
	gb.NoCull = true
	gb.Build(tt.scene(), func(img *scene.Image) uintptr { return uintptr(img.ID()) })
	if len(gb.Instances) == 0 {
		t.Fatal("nothing drawn")
	}
	for _, in := range gb.Instances {
		if in.Transform0[3] > 0.5 {
			t.Errorf("translated fill drawn transformed (ClassGeneral), not folded: rect %v transform %v; %s", in.Rect, in.Transform0, gb.Summary())
		}
	}
}
