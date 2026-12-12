package gpu

import (
	"testing"

	"github.com/egoist/mygo/internal/gpu/gputest"
	"github.com/egoist/mygo/internal/scene"
)

// BenchmarkBuildSprites turns the scene of a 2D game's frame at 1920×1080
// into instances: tiles 3 times as large under 300 sprites, all of one
// sheet, which make one draw call.
func BenchmarkBuildSprites(b *testing.B) { benchBuild(b, 3, 3, 300) }

// BenchmarkBuildSpritesZoomedOut is the same game zoomed out to tiles 1.5
// times as large, under 1,000 sprites: about 7,000 instances.
func BenchmarkBuildSpritesZoomedOut(b *testing.B) { benchBuild(b, 1.5, 3, 1000) }

func benchBuild(b *testing.B, scale float32, layers, sprites int) {
	s := gputest.SpriteScene(1920, 1080, scale, layers, sprites)
	var bld Builder
	image := func(*scene.Image) uintptr { return 1 }
	for b.Loop() {
		bld.Build(s, image)
	}
	b.ReportMetric(float64(len(bld.Instances)), "instances")
	b.ReportMetric(float64(len(bld.Batches)), "batches")
}

// BenchmarkBuildTranslatedBoxes turns 600 rounded boxes casting shadows,
// each under a translation, into instances, the translations folded into
// them (BenchmarkBuildTranslatedBoxesUnfolded: under their transforms).
func BenchmarkBuildTranslatedBoxes(b *testing.B) { benchBuildBoxes(b, true, false) }

func BenchmarkBuildTranslatedBoxesUnfolded(b *testing.B) { benchBuildBoxes(b, true, true) }

// BenchmarkBuildBoxes turns the same boxes placed without transforms into
// instances.
func BenchmarkBuildBoxes(b *testing.B) { benchBuildBoxes(b, false, false) }

func benchBuildBoxes(b *testing.B, translated, noFold bool) {
	s := gputest.BoxesScene(1280, 800, 600, translated)
	bld := Builder{Classes: true, ClipSkip: true, NoFold: noFold}
	image := func(*scene.Image) uintptr { return 1 }
	for b.Loop() {
		bld.Build(s, image)
	}
	b.ReportMetric(float64(len(bld.Instances)), "instances")
	b.ReportMetric(float64(len(bld.Batches)), "batches")
}

// BenchmarkDiffRows compares a frame of a list of 200 rows at 3456×2000
// with the last (scene.Differ), as Metal's renderer does before drawing
// what changed: unchanged, and with one row's badge changing color, and
// BenchmarkBuildRows builds it, for comparison.
func BenchmarkDiffRows(b *testing.B) {
	for _, change := range []bool{false, true} {
		name := "unchanged"
		if change {
			name = "one_row"
		}
		b.Run(name, func(b *testing.B) {
			s := gputest.RowsScene(3456, 2000, 200)
			d := scene.Differ{Reach: 2}
			d.Diff(s)
			d.Remember(s)
			for i := 0; b.Loop(); i++ {
				if change {
					s.Ops[len(s.Ops)/2].Color.R = byte(i)
				}
				d.Diff(s)
				d.Remember(s)
			}
			b.ReportMetric(float64(len(s.Ops)), "ops")
			b.ReportMetric(float64(len(s.Glyphs)), "glyphs")
		})
	}
}

func BenchmarkBuildRows(b *testing.B) {
	s := gputest.RowsScene(3456, 2000, 200)
	bld := Builder{Classes: true, ClipSkip: true, Opaque: true}
	image := func(*scene.Image) uintptr { return 1 }
	for b.Loop() {
		bld.Build(s, image)
	}
	b.ReportMetric(float64(len(bld.Instances)), "instances")
}

// BenchmarkPartialRows draws the frames of the 200 rows in which one
// row's badge changes color, in part: how many of their batches meet the
// part by their scissor rectangles, and how many draw in it
// (BoundBatches), each a draw call.
func BenchmarkPartialRows(b *testing.B) {
	s := gputest.RowsScene(3456, 2000, 200)
	bld := Builder{Classes: true, ClipSkip: true, Opaque: true}
	image := func(*scene.Image) uintptr { return 1 }
	d := scene.Differ{Reach: 2}
	d.Diff(s)
	d.Remember(s)
	var part Part
	scissored, drawn := 0, 0
	for i := 0; b.Loop(); i++ {
		s.Ops[len(s.Ops)/2].Color.R = byte(i)
		damage, _ := d.Diff(s)
		bld.Build(s, image)
		if !part.Set(damage, s.Width, s.Height, nil) {
			b.Fatal("drawn whole")
		}
		bld.BoundBatches(d.Bounds())
		for k, bt := range bld.Batches {
			for _, a := range part.Rects {
				if !bt.Scissor.Intersect(a).Empty() {
					scissored++
				}
				if !bld.Within(k, bt.Scissor).Intersect(a).Empty() {
					drawn++
				}
			}
		}
		d.Remember(s)
	}
	b.ReportMetric(float64(len(bld.Batches)), "batches")
	b.ReportMetric(float64(scissored)/float64(b.N), "scissored/op")
	b.ReportMetric(float64(drawn)/float64(b.N), "drawn/op")
}

// BenchmarkBuildRowsChanged builds the frames of the 200 rows in which one
// row's badge changes color, as a renderer does: compared with the last
// (scene.Differ), the ops that did not change replayed (Builder.Differ),
// and with NoReplay built whole.
func BenchmarkBuildRowsChanged(b *testing.B) {
	for _, replay := range []bool{true, false} {
		name := "replay"
		if !replay {
			name = "whole"
		}
		b.Run(name, func(b *testing.B) {
			s := gputest.RowsScene(3456, 2000, 200)
			d := &scene.Differ{Reach: 2}
			bld := Builder{Classes: true, ClipSkip: true, Opaque: true, Differ: d, NoReplay: !replay}
			image := func(*scene.Image) uintptr { return 1 }
			for i := 0; b.Loop(); i++ {
				s.Ops[len(s.Ops)/2].Color.R = byte(i)
				d.Diff(s)
				bld.Build(s, image)
				d.Remember(s)
			}
			b.ReportMetric(float64(bld.Replayed), "replayed")
			b.ReportMetric(float64(len(s.Ops)), "ops")
		})
	}
}
