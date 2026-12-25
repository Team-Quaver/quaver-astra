package glass

import (
	"bytes"
	"testing"
	"time"

	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

// Both runs have the same tint when sampled. Only the second changes
// tint in flight, so a fresh tween would jump to its target.
func TestInteractiveGlassTint(t *testing.T) {
	for _, action := range []string{"press", "hover", "release", "reduced"} {
		t.Run(action, func(t *testing.T) {
			render := func(change bool) ([]byte, []byte) {
				target := style.RGB(30, 80, 230)
				tint := ui.NewSignal(target)
				if change {
					tint.Set(style.RGB(220, 30, 40))
				}
				var box ui.Element
				tt := ui.NewTesterWith(func() {
					box = ui.ButtonBase().Style(at(12, 12, 80, 36, 10)).OnClick(func() {})
					if action == "hover" {
						box.Material(&Glass{Interactive: true, Tint: tint.Peek()})
					} else {
						box.MaterialFunc(func() ui.Material { return Glass{Interactive: true, Tint: tint.Get()} })
					}
				}, 120, 64, ui.TesterOptions{ReduceMotion: action == "reduced"})
				defer tt.Close()
				tt.SetScale(2)
				tt.Advance(time.Second)
				pt := ui.Point{X: 40, Y: 25}
				if action == "hover" {
					tt.MoveTo(pt)
				} else {
					tt.Press(pt, 0)
				}
				if action == "release" {
					tt.Advance(time.Second)
					tt.ReleaseButton(pt, 0)
				}
				tt.Advance(16 * time.Millisecond)
				if change {
					if action == "hover" {
						box.Material(&Glass{Interactive: true, Tint: target})
					} else {
						tint.Set(target)
					}
				}
				tt.Frame()
				mid := bytes.Clone(tt.Image().Pix)
				tt.Advance(time.Second)
				return mid, bytes.Clone(tt.Image().Pix)
			}
			a, b := render(false)
			c, d := render(true)
			if !bytes.Equal(a, c) || !bytes.Equal(b, d) {
				t.Fatal("changing tint interrupted motion or left the wrong tint")
			}
			if bytes.Equal(a, b) != (action == "reduced") {
				t.Fatal("unexpected motion in control")
			}
		})
	}
}

func TestInteractiveGlassUpdateBoundaries(t *testing.T) {
	spec := Glass{Interactive: true}
	a := spec.AttachMaterial(ui.Element{}).(*interactive)
	b := spec.AttachMaterial(ui.Element{}).(*interactive)
	a.grow.v = .3
	next := Glass{Interactive: true, Tint: style.RGB(120, 50, 10)}
	if !a.UpdateMaterial(ui.Element{}, next) || a.grow.v != .3 || a.Tint != next.Tint || b.grow.v != 0 || b.Tint == a.Tint {
		t.Fatal("state was lost or shared")
	}
	for _, m := range []ui.Material{nil, Blur{}, Glass{}, Glass{Interactive: true, Native: true}} {
		if a.UpdateMaterial(ui.Element{}, m) {
			t.Fatalf("reused for %+v", m)
		}
	}
}
