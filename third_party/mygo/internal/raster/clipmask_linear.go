package raster

import (
	"image"
	"math"

	"github.com/egoist/mygo/internal/scene"
)

// linearClipMask draws stacks of rectangular clips and horizontal or
// vertical gradients. A translating gradient changes the frame-space
// mask, but its coverage still separates into an X and a Y factor.
// Evaluate each factor once per column or row instead of sampling every
// gradient and every clip again for each pixel of the mask.
func linearClipMask(dst *scene.Image, clips []scene.ClipShape, area image.Rectangle) bool {
	if area.Empty() {
		return false
	}
	hasGradient, horizontal := false, false
	for _, c := range clips {
		if _, _, moves := c.Transform.Translation(); c.Transform.Set && !moves || c.Radii != [4]float32{} || c.Mask != nil || c.Rect.Empty() {
			return false
		}
		switch c.Paint {
		case scene.PaintSolid:
		case scene.PaintLinear, scene.PaintOklab, scene.PaintLinearStops, scene.PaintLinearStopsOklab:
			g := c.Gradient
			if g[0] != g[2] && g[1] != g[3] {
				return false
			}
			hasGradient = true
			horizontal = horizontal || g[0] != g[2]
		default:
			return false
		}
	}
	if !hasGradient {
		return false
	}

	axes := make([]linearClip, len(clips))
	fullLeft, fullRight := area.Min.X, area.Max.X
	for i := range clips {
		c := &clips[i]
		x, y, _ := c.Transform.Translation()
		axes[i] = linearClip{rect: c.Rect, x: x, y: y, mask: newClipMasking(c), moved: c.Transform.Set,
			masked: c.Paint != scene.PaintSolid, horizontal: c.Gradient[0] != c.Gradient[2]}
		fullLeft = max(fullLeft, int(math.Ceil(float64(c.Rect.X+x))))
		fullRight = min(fullRight, int(math.Floor(float64(c.Rect.X+c.Rect.W+x))))
	}

	weights := make([]float32, area.Dx())
	for i := range weights {
		x := float32(area.Min.X+i) + 0.5
		a := float32(1)
		for j := range axes {
			c := &axes[j]
			a *= linearClipCoverage(x, c.rect.X, c.rect.W, c.x, c.moved)
			if c.masked && c.horizontal {
				a *= c.mask.at(x-c.x, 0)
			}
		}
		weights[i] = a
	}
	fullLeft = min(max(fullLeft-area.Min.X, 0), len(weights))
	fullRight = min(max(fullRight-area.Min.X, fullLeft), len(weights))

	stride := 4 * len(weights)
	last := float32(-1)
	for i := range area.Dy() {
		y := float32(area.Min.Y+i) + 0.5
		a := float32(1)
		for j := range axes {
			c := &axes[j]
			a *= linearClipCoverage(y, c.rect.Y, c.rect.H, c.y, c.moved)
			if c.masked && !c.horizontal {
				a *= c.mask.at(0, y-c.y)
			}
		}
		row := dst.Pix[i*stride:][:stride]
		switch {
		case a == last:
			copy(row, dst.Pix[(i-1)*stride:i*stride])
		case a == 0:
			clear(row)
		case horizontal:
			writeLinearClip(row, weights, a)
		default:
			writeLinearClip(row[:4*fullLeft], weights[:fullLeft], a)
			fillAlpha(row[4*fullLeft:4*fullRight], to8(a))
			writeLinearClip(row[4*fullRight:], weights[fullRight:], a)
		}
		last = a
	}
	return true
}

type linearClip struct {
	rect                      scene.Rect
	x, y                      float32
	mask                      clipMasking
	masked, horizontal, moved bool
}

// linearClipCoverage matches the exact pixel overlap of untransformed
// rectangles and the four samples per axis of transformedCoverage.
func linearClipCoverage(center, start, size, shift float32, moved bool) float32 {
	at := center - shift
	end := start + size
	overlap := max(0, min(at+0.5, end)-max(at-0.5, start))
	if !moved || overlap == 0 || at-0.5 >= start && at+0.5 <= end {
		return overlap
	}
	n := 0
	for i := range 4 {
		x := center + (float32(i)+0.5)/4 - 0.5 - shift
		if abs(x-(start+size*0.5)) <= size*0.5 {
			n++
		}
	}
	return float32(n) / 4
}

func writeLinearClip(row []byte, weights []float32, a float32) {
	for i, w := range weights {
		row[4*i], row[4*i+1], row[4*i+2], row[4*i+3] = 0, 0, 0, to8(a*w)
	}
}
