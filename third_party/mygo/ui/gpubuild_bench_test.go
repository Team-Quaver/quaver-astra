package ui

import (
	"testing"
	"time"

	"github.com/egoist/mygo/internal/gpu"
	"github.com/egoist/mygo/internal/scene"
)

// BenchmarkTypeGrid600Build types into the input above 600 cells, and
// builds each frame's scene into GPU instances as a renderer does: compared
// with the last frame's (scene.Differ), the ops that did not change
// replayed from it (gpu.Builder.Differ), and with NoReplay all made anew.
// It reports the time each takes a frame, apart from typing's.
func BenchmarkTypeGrid600Build(b *testing.B) {
	for _, replay := range []bool{true, false} {
		name := "replay"
		if !replay {
			name = "whole"
		}
		b.Run(name, func(b *testing.B) {
			t := NewTester(gridCells(600), 1280, 800)
			t.Focus("Search")
			d := &scene.Differ{Reach: 2}
			bld := gpu.Builder{Classes: true, ClipSkip: true, Opaque: true, Differ: d, NoReplay: !replay}
			image := func(*scene.Image) uintptr { return 1 }
			var diffing, building time.Duration
			replayed := 0
			build := func() {
				s := t.scene()
				t0 := time.Now()
				d.Diff(s)
				t1 := time.Now()
				bld.Build(s, image)
				t2 := time.Now()
				d.Remember(s)
				diffing, building = diffing+t1.Sub(t0)+time.Since(t2), building+t2.Sub(t1)
				replayed += bld.Replayed
			}
			build()
			diffing, building, replayed = 0, 0, 0
			for i := 0; b.Loop(); i++ {
				if i%2 == 0 {
					t.Type("a")
				} else {
					t.Key(0, KeyBackspace)
				}
				build()
			}
			b.ReportMetric(float64(diffing.Nanoseconds())/float64(b.N), "diff-ns/op")
			b.ReportMetric(float64(building.Nanoseconds())/float64(b.N), "build-ns/op")
			b.ReportMetric(float64(replayed)/float64(b.N), "replayed/op")
			b.ReportMetric(float64(len(t.scene().Ops)), "ops")
		})
	}
}
