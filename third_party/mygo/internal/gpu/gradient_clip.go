package gpu

import "github.com/egoist/mygo/internal/scene"

// prepareLinearClip supplies the gradient of a rectangular clip as a
// one-pixel-wide (or one-pixel-high) mask. The shader still clips to the
// exact rectangle, so movement across the gradient needs neither new
// mask pixels nor a texture upload. Motion along the gradient may change
// its samples, but only one row or column has to be rasterized.
func (b *Builder) prepareLinearClip(in *Instance, m scene.Affine, c *clip) bool {
	dx, dy, moves := m.Translation()
	// A transformed drawing takes the shader's sampled clip path.
	// Its pixel coverage agrees with exact rectangle coverage only
	// when the clip's edges are on whole pixels.
	if m.Set && (!moves || !integerClip(c.rect)) {
		return false
	}
	if !c.gradientTried {
		c.gradientTried = true
		b.linearClipTexture(c)
	}
	if c.gradientTexture == 0 {
		return false
	}
	b.preparedMask = c.gradientTexture
	in.Clip = rect(c.rect)
	in.Clip[0], in.Clip[1] = in.Clip[0]-dx, in.Clip[1]-dy
	in.ClipRadii = c.gradientArea
	in.Transform1[3] = 2
	return true
}

func (b *Builder) linearClipTexture(c *clip) {
	s := c.shape
	if !c.masks || s.Transform.Set || c.radii != [4]float32{} || s.Mask != nil {
		return
	}
	switch s.Paint {
	case scene.PaintLinear, scene.PaintOklab, scene.PaintLinearStops, scene.PaintLinearStopsOklab:
	default:
		return
	}
	vertical := s.Gradient[0] == s.Gradient[2]
	if !vertical && s.Gradient[1] != s.Gradient[3] {
		return
	}
	full := c.scissor
	pixels := scene.Rect{X: float32(full.Left), Y: float32(full.Top),
		W: float32(full.Right - full.Left), H: float32(full.Bottom - full.Top)}
	for i := range b.stack[:len(b.stack)-1] {
		parent := &b.stack[i]
		if parent.masks || parent.moved || !clipOpaqueWithin(parent, pixels) {
			return
		}
	}

	// Reserve a separate cache slot from a normal mask of this clip:
	// a differently transformed drawing inside it may still need one.
	strip := clip{scissor: full, maskSlot: -2 - c.maskSlot}
	if vertical {
		strip.scissor.Left, strip.scissor.Right = 0, 1
		s.Rect = scene.Rect{Y: pixels.Y, W: 1, H: pixels.H}
		s.Gradient[0], s.Gradient[2] = 0, 0
	} else {
		strip.scissor.Top, strip.scissor.Bottom = 0, 1
		s.Rect = scene.Rect{X: pixels.X, W: pixels.W, H: 1}
		s.Gradient[1], s.Gradient[3] = 0, 0
	}
	c.gradientTexture = b.clipTexture(&strip, []scene.ClipShape{s})
	if c.gradientTexture == 0 {
		return
	}
	c.gradientArea = areaRect(strip.maskArea)
	if vertical {
		c.gradientArea[0], c.gradientArea[2] = pixels.X, pixels.W
	} else {
		c.gradientArea[1], c.gradientArea[3] = pixels.Y, pixels.H
	}
}
