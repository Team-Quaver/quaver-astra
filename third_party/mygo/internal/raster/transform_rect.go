package raster

import "github.com/egoist/mygo/internal/scene"

// axisRectSamples is used only after ruling out projective transforms.
// Keep extreme coordinates and very thin boxes on the distance path: for
// an ordinary box, squaring a positive edge distance cannot round to zero.
func axisRectSamples(s *shape, inv scene.Affine, reach float32) bool {
	const limit = 1 << 24
	return inv.B == 0 && inv.C == 0 && !s.continuous && s.radii == [4]float32{} &&
		reach > 0 && reach <= limit &&
		s.r.W >= 1.0/1024 && s.r.W <= limit && s.r.H >= 1.0/1024 && s.r.H <= limit &&
		abs(s.r.X) <= limit && abs(s.r.Y) <= limit &&
		abs(inv.A) <= limit && abs(inv.D) <= limit && abs(inv.X) <= limit && abs(inv.Y) <= limit
}

// axisRectCoverage takes the same 4×4 samples as transformedCoverage.
// For this box and map, each point is inside exactly when its X and Y
// samples are inside. Counting those separately is enough.
func (c *transformedCover) axisRectCoverage(x, y, lx, ly float32) float32 {
	r, inv := c.s.r, c.inv
	d := scene.SDRoundRect(r, [4]float32{}, lx, ly)
	if d < -c.axisReach {
		return 1
	}
	if d > c.axisReach {
		return 0
	}

	hx, hy := r.W/2, r.H/2
	nx, ny := 0, 0
	const samples = 4
	for i := range samples {
		t := (float32(i) + 0.5) / samples
		xx, yy := x+t-0.5, y+t-0.5
		// Keep Affine.Point's arithmetic, even where B and C are zero.
		px, py := inv.A*xx+inv.C*y+inv.X, inv.B*x+inv.D*yy+inv.Y
		if abs(px-r.X-hx) <= hx {
			nx++
		}
		if abs(py-r.Y-hy) <= hy {
			ny++
		}
	}
	return float32(nx*ny) / (samples * samples)
}
