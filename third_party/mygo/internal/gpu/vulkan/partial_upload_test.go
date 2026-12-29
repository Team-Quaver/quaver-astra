//go:build linux && !android && (amd64 || arm64 || loong64)

package vulkan

import (
	"bytes"
	"fmt"
	"image"
	"math"
	"testing"

	"github.com/egoist/mygo/internal/gpu"
	"github.com/egoist/mygo/internal/gpu/gputest"
	"github.com/egoist/mygo/internal/scene"
)

// TestPlanPartialInstancesUnit exercises planPartialInstances without needing a
// GPU device: batch-level culling, op-level culling inside merged batches,
// sub-op instance culling on large OpGlyphs runs, span coalescing, transformed
// instance preservation, and empty-result handling.
func TestPlanPartialInstancesUnit(t *testing.T) {
	s, caretIdx := makeDenseScene(640, 480, 12, 8, 120)
	var r Renderer
	r.diff.Reach = 2
	r.b.Classes, r.b.Opaque = true, true
	// Two diffs so Differ has valid Bounds().
	r.diff.Diff(s)
	r.diff.Remember(s)
	s.Ops[caretIdx].Color.A = 0
	damage, known := r.diff.Diff(s)
	if !known || len(damage) == 0 {
		t.Fatalf("expected known non-empty damage, got known=%v len=%d", known, len(damage))
	}
	r.b.Build(s, func(*scene.Image) uintptr { return 0 })
	r.b.BoundBatches(r.diff.Bounds())
	r.pipes = make([]uintptr, len(r.b.Batches))
	for i := range r.pipes {
		r.pipes[i] = 1
	}

	var part gpu.Part
	if !part.Set(damage, s.Width, s.Height, nil) {
		t.Fatal("expected partial redraw")
	}
	total := r.planPartialInstances(s, &r.drawState, part.Rects)
	if total <= 0 {
		t.Fatalf("expected at least background + caret instances, got %d", total)
	}
	if int(total)*5 >= len(r.b.Instances) {
		t.Fatalf("planPartialInstances kept too many instances: %d of %d", total, len(r.b.Instances))
	}
	// Verify batch draws sum to total and stay contiguous from 0.
	var sum int32
	for i, dr := range r.scratch.draws {
		if dr.count < 0 {
			t.Fatalf("batch %d negative count %d", i, dr.count)
		}
		if dr.count > 0 && dr.first != sum {
			t.Fatalf("batch %d first=%d want %d", i, dr.first, sum)
		}
		sum += dr.count
	}
	if sum != total {
		t.Fatalf("batch draw sum %d != total %d", sum, total)
	}
	var spanSum int32
	for i, sp := range r.scratch.spans {
		if sp.lo < 0 || sp.hi <= sp.lo || int(sp.hi) > len(r.b.Instances) {
			t.Fatalf("invalid span %d: %+v (len=%d)", i, sp, len(r.b.Instances))
		}
		if i > 0 && sp.lo <= r.scratch.spans[i-1].hi {
			t.Fatalf("uncoalesced/overlapping spans %d: %+v then %+v", i, r.scratch.spans[i-1], sp)
		}
		spanSum += sp.hi - sp.lo
	}
	if spanSum != total {
		t.Fatalf("span sum %d != total %d", spanSum, total)
	}

	// Transformed instance must always pass instMeets conservatively.
	xf := gpu.Instance{Rect: [4]float32{9999, 9999, 10, 10}, Transform0: [4]float32{1, 0, 0, 1}}
	if !instMeets(&xf, []gpu.Scissor{{Left: 0, Top: 0, Right: 20, Bottom: 20}}) {
		t.Error("transformed instance was culled by instMeets")
	}
	// Shadow reach (3*sigma+2) must be honored by instMeets.
	sh := gpu.Instance{Rect: [4]float32{50, 50, 10, 10}, Params: [4]float32{1, 0, 10, 1}} // reach = 32 -> x0=18
	if !instMeets(&sh, []gpu.Scissor{{Left: 0, Top: 0, Right: 20, Bottom: 60}}) {
		t.Error("shadow blur reach was culled by instMeets")
	}
	if instMeets(&sh, []gpu.Scissor{{Left: 0, Top: 0, Right: 10, Bottom: 60}}) {
		t.Error("far shadow outside reach should not match instMeets")
	}
	if meetsRect(image.Rectangle{}, []gpu.Scissor{{Right: 100, Bottom: 100}}) {
		t.Error("empty rectangle should not match meetsRect")
	}
}

// makeDenseScene creates a realistic w×h UI scene with:
//   - an opaque background,
//   - a grid of small fills and short OpGlyphs runs (which joinLast merges into
//     a few large ClassGeneral batches spanning the frame),
//   - a single large OpGlyphs run spanning many lines (testing sub-op instance
//     filtering above partialInstFilterThreshold),
//   - an outer shadow and a transformed fill,
//   - a blinking caret op at the end (returned as caretIdx).
func makeDenseScene(w, h, rows, cols, paraGlyphs int) (s *scene.Scene, caretIdx int) {
	s = &scene.Scene{
		Width:     w,
		Height:    h,
		Clear:     scene.Color{R: 18, G: 20, B: 26, A: 255},
		MaskAtlas: scene.NewAtlas(1, 256, 256),
	}
	ax, ay, _ := s.MaskAtlas.Alloc(12, 14)
	pix := make([]byte, 12*14)
	for i := range pix {
		pix[i] = byte(80 + (i*17)%176)
	}
	s.MaskAtlas.Put(ax, ay, 12, 14, pix, 12)

	// Background panel.
	s.Ops = append(s.Ops, scene.Op{
		Kind:  scene.OpFill,
		Rect:  scene.Rect{X: 0, Y: 0, W: float32(w), H: float32(h)},
		Color: scene.Color{R: 22, G: 25, B: 32, A: 255},
	})

	// Grid of rows × cols cells (each cell: pill fill + 3-glyph run).
	cellW := float32(w-40) / float32(cols)
	cellH := float32(h-180) / float32(rows)
	for r := range rows {
		for c := range cols {
			x := 20 + float32(c)*cellW
			y := 20 + float32(r)*cellH
			s.Ops = append(s.Ops, scene.Op{
				Kind:  scene.OpFill,
				Rect:  scene.Rect{X: x, Y: y, W: max(cellW-4, 4), H: max(cellH-3, 4)},
				Radii: scene.Uniform(3),
				Color: scene.Color{R: byte(35 + (r*7)%40), G: byte(40 + (c*11)%40), B: 56, A: 255},
			})
			gStart := int32(len(s.Glyphs))
			for g := range 3 {
				s.Glyphs = append(s.Glyphs, scene.Glyph{
					X: x + 4 + float32(g)*10, Y: y + 2, W: 8, H: 12,
					U: uint16(ax), V: uint16(ay), UW: 8, VH: 12,
					Color: scene.Color{R: 220, G: 225, B: 235, A: 255},
				})
			}
			s.Ops = append(s.Ops, scene.Op{Kind: scene.OpGlyphs, Start: gStart, End: int32(len(s.Glyphs))})
		}
	}

	// Single large OpGlyphs paragraph along the bottom band.
	if paraGlyphs > 0 {
		gStart := int32(len(s.Glyphs))
		perLine := max((w-40)/10, 1)
		for i := range paraGlyphs {
			gx := float32(20 + (i%perLine)*10)
			gy := float32(h-150) + float32((i/perLine)*16)
			if gy+14 >= float32(h-10) {
				gy = float32(h - 30)
			}
			s.Glyphs = append(s.Glyphs, scene.Glyph{
				X: gx, Y: gy, W: 8, H: 12,
				U: uint16(ax), V: uint16(ay), UW: 8, VH: 12,
				Color: scene.Color{R: 180, G: 210, B: 245, A: 255},
			})
		}
		s.Ops = append(s.Ops, scene.Op{Kind: scene.OpGlyphs, Start: gStart, End: int32(len(s.Glyphs))})
	}

	// Outer drop shadow and rotated fill to exercise conservative bounds.
	s.Ops = append(s.Ops,
		scene.Op{
			Kind:  scene.OpShadow,
			Rect:  scene.Rect{X: 30, Y: 30, W: 60, H: 30},
			Radii: scene.Uniform(6),
			Blur:  8,
			Color: scene.Color{R: 0, G: 0, B: 0, A: 140},
		},
		scene.Op{
			Kind:  scene.OpFill,
			Rect:  scene.Rect{X: -12, Y: -12, W: 24, H: 24},
			Color: scene.Color{R: 230, G: 140, B: 60, A: 255},
			Transform: scene.Affine{
				A: float32(math.Cos(math.Pi / 6)), B: float32(math.Sin(math.Pi / 6)),
				C: -float32(math.Sin(math.Pi / 6)), D: float32(math.Cos(math.Pi / 6)),
				X: float32(w - 60), Y: 50, Set: true,
			},
		},
	)

	// Blinking caret over the bottom paragraph.
	caretIdx = len(s.Ops)
	s.Ops = append(s.Ops, scene.Op{
		Kind:  scene.OpFill,
		Rect:  scene.Rect{X: 48, Y: float32(h - 150), W: 2, H: 16},
		Color: scene.Color{R: 255, G: 255, B: 255, A: 255},
	})
	return s, caretIdx
}

// makeMultiPaneScene creates a w×h scene split into independent clipped panes
// with separate image textures (producing many batches), plus a mutable
// indicator fill in pane 0 (returned as indicatorIdx).
func makeMultiPaneScene(w, h, panesX, panesY, itemsPerPane int) (s *scene.Scene, indicatorIdx int) {
	s = &scene.Scene{
		Width:     w,
		Height:    h,
		Clear:     scene.Color{R: 16, G: 18, B: 24, A: 255},
		MaskAtlas: scene.NewAtlas(1, 128, 128),
	}
	ax, ay, _ := s.MaskAtlas.Alloc(10, 12)
	s.MaskAtlas.Put(ax, ay, 10, 12, bytes.Repeat([]byte{220}, 10*12), 10)

	pw := float32(w) / float32(panesX)
	ph := float32(h) / float32(panesY)
	for py := range panesY {
		for px := range panesX {
			x0, y0 := float32(px)*pw, float32(py)*ph
			img := scene.NewImageRGBA(4, 4, bytes.Repeat([]byte{byte(40 + px*30), byte(50 + py*30), 120, 255}, 16))
			imgIdx := s.AddImage(img)
			s.Ops = append(s.Ops,
				scene.Op{Kind: scene.OpPushClip, Rect: scene.Rect{X: x0 + 2, Y: y0 + 2, W: pw - 4, H: ph - 4}},
				scene.Op{Kind: scene.OpImage, Rect: scene.Rect{X: x0 + 4, Y: y0 + 4, W: pw - 8, H: ph - 8}, ImageIdx: imgIdx, Src: scene.Rect{W: 4, H: 4}},
			)
			for i := range itemsPerPane {
				ix := x0 + 8 + float32((i%8)*18)
				iy := y0 + 8 + float32((i/8)*14)
				if iy+10 >= y0+ph-4 {
					iy = y0 + ph - 16
				}
				s.Ops = append(s.Ops, scene.Op{
					Kind:  scene.OpFill,
					Rect:  scene.Rect{X: ix, Y: iy, W: 14, H: 10},
					Radii: scene.Uniform(2),
					Color: scene.Color{R: byte(80 + i*3), G: 130, B: 200, A: 255},
				})
				gStart := int32(len(s.Glyphs))
				s.Glyphs = append(s.Glyphs, scene.Glyph{
					X: ix + 2, Y: iy, W: 8, H: 10,
					U: uint16(ax), V: uint16(ay), UW: 8, VH: 10,
					Color: scene.Color{R: 240, G: 240, B: 245, A: 255},
				})
				s.Ops = append(s.Ops, scene.Op{Kind: scene.OpGlyphs, Start: gStart, End: int32(len(s.Glyphs))})
			}
			if px == 0 && py == 0 {
				indicatorIdx = len(s.Ops)
				s.Ops = append(s.Ops, scene.Op{
					Kind:  scene.OpFill,
					Rect:  scene.Rect{X: x0 + 10, Y: y0 + 10, W: 16, H: 16},
					Radii: scene.Uniform(8),
					Color: scene.Color{R: 60, G: 220, B: 110, A: 255},
				})
			}
			s.Ops = append(s.Ops, scene.Op{Kind: scene.OpPopClip})
		}
	}
	return s, indicatorIdx
}

// TestPartialUploadPacksOnlyMeetingInstances verifies that on partial frames
// Vulkan uploads and draws only instances intersecting the damage rectangles,
// while matching whole-frame renders byte-for-byte across:
//   - merged ClassGeneral batches (op-level culling),
//   - single large OpGlyphs runs (sub-op instance culling),
//   - multi-pane clipped/image scenes (batch-level culling),
//   - backdrop effects and op deletion over bare clear color.
func TestPartialUploadPacksOnlyMeetingInstances(t *testing.T) {
	if noPartial {
		t.Skip("MYGO_PARTIAL=0")
	}

	t.Run("dense-merged-and-large-glyphs", func(t *testing.T) {
		o := offscreen(t)
		r := o.r
		s, caretIdx := makeDenseScene(640, 480, 20, 12, 300)
		fxIdx := len(s.Effects)
		s.Effects = append(s.Effects, scene.EffectOp{Effect: gputest.LensEffect, Blur: 4})
		s.Ops = append(s.Ops, scene.Op{
			Kind:  scene.OpEffect,
			Rect:  scene.Rect{X: 460, Y: 180, W: 80, H: 60},
			Radii: scene.Uniform(10),
			Start: int32(fxIdx),
		})
		cornerIdx := len(s.Ops)
		s.Ops = append(s.Ops, scene.Op{
			Kind:  scene.OpFill,
			Rect:  scene.Rect{X: 600, Y: 20, W: 14, H: 14},
			Radii: scene.Uniform(4),
			Color: scene.Color{R: 80, G: 200, B: 255, A: 255},
		})

		var maxPartialUploaded, totalBuilt int
		partial := partialFrames(t, o, s, false, 10, func(step int) string {
			if r.redrew == redrewPart {
				totalBuilt = len(r.b.Instances)
				if r.uploadedInstances > maxPartialUploaded {
					maxPartialUploaded = r.uploadedInstances
				}
			}
			switch {
			case step < 6:
				s.Ops[caretIdx].Color.A = byte(255 * (step % 2))
				return fmt.Sprintf("caret %d", step)
			case step < 8:
				s.Ops[caretIdx].Color.A = byte(255 * (step % 2))
				s.Ops[cornerIdx].Color.R += 40
				return fmt.Sprintf("two-corners %d", step)
			default:
				s.Ops[caretIdx].Color.A = 255
				s.Ops[10].Color.R += 50
				s.Ops[cornerIdx].Rect = scene.Rect{X: 480, Y: 200, W: 20, H: 20}
				return fmt.Sprintf("backdrop-touch %d", step)
			}
		})
		if r.redrew == redrewPart && r.uploadedInstances > maxPartialUploaded {
			maxPartialUploaded = r.uploadedInstances
		}
		if partial < 5 {
			t.Fatalf("only %d partial frames, want >= 5", partial)
		}
		if totalBuilt < 1000 {
			t.Fatalf("expected dense scene (>1000 instances), got %d", totalBuilt)
		}
		if maxPartialUploaded*5 >= totalBuilt {
			t.Fatalf("partial upload did not cull instances: uploaded %d of %d", maxPartialUploaded, totalBuilt)
		}
		t.Logf("dense scene: built=%d instances, max partial uploaded=%d (%.1f%%)", totalBuilt, maxPartialUploaded, 100*float64(maxPartialUploaded)/float64(totalBuilt))
	})

	t.Run("multi-pane-batch-cull", func(t *testing.T) {
		o := offscreen(t)
		r := o.r
		s, indIdx := makeMultiPaneScene(640, 480, 4, 4, 32)
		var minUploaded, totalBuilt int
		partial := partialFrames(t, o, s, false, 7, func(step int) string {
			if r.redrew == redrewPart {
				totalBuilt = len(r.b.Instances)
				if minUploaded == 0 || r.uploadedInstances < minUploaded {
					minUploaded = r.uploadedInstances
				}
			}
			s.Ops[indIdx].Color.R = byte(40 + step*30)
			return fmt.Sprintf("pane0-indicator %d", step)
		})
		if r.redrew == redrewPart && (minUploaded == 0 || r.uploadedInstances < minUploaded) {
			minUploaded = r.uploadedInstances
			totalBuilt = len(r.b.Instances)
		}
		if partial < 3 {
			t.Fatalf("only %d partial frames, want >= 3", partial)
		}
		if minUploaded*10 >= totalBuilt {
			t.Fatalf("multi-pane partial upload too large: uploaded %d of %d", minUploaded, totalBuilt)
		}
		t.Logf("multi-pane scene: built=%d instances, partial uploaded=%d (%.1f%%)", totalBuilt, minUploaded, 100*float64(minUploaded)/float64(totalBuilt))
	})

	t.Run("delete-leaves-bare-clear", func(t *testing.T) {
		o := offscreen(t)
		r := o.r
		s := &scene.Scene{
			Width:  256,
			Height: 256,
			Clear:  scene.Color{R: 30, G: 60, B: 90, A: 255},
			Ops: []scene.Op{
				{Kind: scene.OpFill, Rect: scene.Rect{X: 200, Y: 200, W: 30, H: 30}, Color: scene.Color{R: 255, A: 255}},
				{Kind: scene.OpFill, Rect: scene.Rect{X: 10, Y: 10, W: 20, H: 20}, Color: scene.Color{G: 255, A: 255}},
			},
		}
		sawZero := false
		partialFrames(t, o, s, false, 6, func(step int) string {
			if r.redrew == redrewPart && r.uploadedInstances == 0 {
				sawZero = true
			}
			if step == 3 {
				s.Ops = s.Ops[:1]
				return "delete-isolated-op"
			}
			return fmt.Sprintf("steady %d", step)
		})
		if r.redrew == redrewPart && r.uploadedInstances == 0 {
			sawZero = true
		}
		if !sawZero {
			t.Fatalf("deleting isolated op over bare clear did not hit 0-instance partial upload")
		}
	})
}

// BenchmarkPartialUpload measures real Vulkan GPU partial-frame redraw cost
// (3 rotating targets, as in a window's DMA-BUF swapchain) on large scenes.
// Each iteration stamps Frame/KeptFrom/Kept just as ui.Engine does on
// incremental frames so Differ.Diff and gpu.Builder.tryPatch run at steady-state
// cost rather than rescanning every op.
func BenchmarkPartialUpload(b *testing.B) {
	keptRuns := func(n int, dirty ...int) []scene.KeptRun {
		var runs []scene.KeptRun
		at := 0
		for _, idx := range dirty {
			if idx > at {
				runs = append(runs, scene.KeptRun{At: int32(at), From: int32(at), N: int32(idx - at)})
			}
			at = idx + 1
		}
		if at < n {
			runs = append(runs, scene.KeptRun{At: int32(at), From: int32(at), N: int32(n - at)})
		}
		return runs
	}

	run := func(b *testing.B, name string, s *scene.Scene, kept []scene.KeptRun, mutate func(step int)) {
		b.Run(name, func(b *testing.B) {
			o := offscreen(b)
			r := o.r
			r.useFormat()
			r.forgetFrames()
			var targets [3]*vkImage
			for i := range targets {
				im, err := r.newImage(s.Width, s.Height, r.cur.format, imageUsageColor|imageUsageSampled|imageUsageTransferSrc)
				if err != nil {
					b.Fatal(err)
				}
				targets[i] = im
			}
			defer func() {
				r.waitAll()
				for _, im := range targets {
					r.destroyImage(im)
				}
			}()
			var frame uint64 = 1
			for step := range 9 {
				mutate(step)
				s.Frame = frame
				if step > 0 {
					s.KeptFrom = frame - 1
					s.Kept = kept
				} else {
					s.KeptFrom = 0
					s.Kept = nil
				}
				frame++
				damage, known := r.diff.Diff(s)
				if err := r.drawFrame(s, damage, known, targets[step%3], nil); err != nil {
					b.Fatal(err)
				}
			}
			r.waitAll()

			var totalUploaded, totalBuilt int64
			b.ResetTimer()
			b.ReportAllocs()
			for i := range b.N {
				mutate(i + 10)
				s.Frame = frame
				s.KeptFrom = frame - 1
				s.Kept = kept
				frame++
				damage, known := r.diff.Diff(s)
				if err := r.drawFrame(s, damage, known, targets[i%3], nil); err != nil {
					b.Fatal(err)
				}
				totalUploaded += int64(r.uploadedInstances)
				totalBuilt += int64(len(r.b.Instances))
			}
			r.waitAll()
			b.StopTimer()
			if b.N > 0 {
				up := float64(totalUploaded) / float64(b.N)
				built := float64(totalBuilt) / float64(b.N)
				b.ReportMetric(up, "inst_up/op")
				b.ReportMetric(built, "inst_total/op")
				b.ReportMetric(up*float64(gpu.InstanceSize)/1024, "KB_up/op")
			}
		})
	}

	{
		s, caretIdx := makeDenseScene(1280, 800, 40, 20, 600)
		s.Ops[caretIdx].Color.A = 254 // translucent caret so tryPatch hits in place
		run(b, "CaretBlink_Dense4000", s, keptRuns(len(s.Ops), caretIdx), func(step int) {
			s.Ops[caretIdx].Color.A = byte(1 + 253*(step%2))
		})
	}
	{
		s, caretIdx := makeDenseScene(1280, 800, 60, 40, 2000)
		s.Ops[caretIdx].Color.A = 254
		run(b, "CaretBlink_Dense12000", s, keptRuns(len(s.Ops), caretIdx), func(step int) {
			s.Ops[caretIdx].Color.A = byte(1 + 253*(step%2))
		})
	}
	{
		s, caretIdx := makeDenseScene(1280, 800, 40, 20, 600)
		s.Ops[caretIdx].Color.A = 254
		dirty := []int{caretIdx}
		var dots [7]int
		for i := range dots {
			dots[i] = len(s.Ops)
			dirty = append(dirty, dots[i])
			s.Ops = append(s.Ops, scene.Op{
				Kind:  scene.OpFill,
				Rect:  scene.Rect{X: float32(80 + i*160), Y: float32(30 + (i%3)*180), W: 12, H: 12},
				Radii: scene.Uniform(4),
				Color: scene.Color{R: 60, G: 190, B: 255, A: 254},
			})
		}
		run(b, "EightRects_Dense4000", s, keptRuns(len(s.Ops), dirty...), func(step int) {
			s.Ops[caretIdx].Color.A = byte(1 + 253*(step%2))
			for i, idx := range dots {
				s.Ops[idx].Color.R = byte(40 + (step*37+i*29)%200)
			}
		})
	}
	{
		s, caretIdx := makeDenseScene(1280, 800, 1, 1, 4000)
		s.Ops[caretIdx].Color.A = 254
		run(b, "SingleOpGlyphs_4000", s, keptRuns(len(s.Ops), caretIdx), func(step int) {
			s.Ops[caretIdx].Color.A = byte(1 + 253*(step%2))
		})
	}
	{
		s, indIdx := makeMultiPaneScene(1280, 800, 4, 4, 120)
		run(b, "MultiPane16_4000", s, keptRuns(len(s.Ops), indIdx), func(step int) {
			s.Ops[indIdx].Color.R = byte(40 + (step*37)%200)
		})
	}
}
