package gpu

import "github.com/egoist/mygo/internal/scene"

// TextureSize returns the size of the texture holding an image of w×h
// pixels on a GPU whose textures are at most limit pixels a side: the
// image's own, or, past the limit, the largest that keeps its aspect
// ratio, which TexturePixels scales the image down to. An image larger
// than the GPU takes then shows, a little softer, rather than not at all
// or, on Metal, aborting the process (#3343), as Flutter's renderer
// scales such images down as it decodes them.
func TextureSize(w, h, limit int) (int, int) {
	if w <= limit && h <= limit {
		return w, h
	}
	if w >= h {
		return limit, max(1, int(int64(h)*int64(limit)/int64(w)))
	}
	return max(1, int(int64(w)*int64(limit)/int64(h))), limit
}

// TexturePixels returns the pixels of img to upload into a tw×th
// texture, as TextureSize gives: its own, or scaled down to fit
// (ScalePixels), or nil where it has none.
func TexturePixels(img *scene.Image, tw, th int) []byte {
	pix := img.Pixels()
	if pix == nil || tw == img.W && th == img.H {
		return pix
	}
	return ScalePixels(pix, img.W, img.H, tw, th)
}

// ScalePixels scales pix, premultiplied RGBA rows of a w×h bitmap, down to
// tw×th, no larger, each pixel the average of the box of pixels it
// covers.
func ScalePixels(pix []byte, w, h, tw, th int) []byte {
	out := make([]byte, 4*tw*th)
	sums := make([]uint64, 4*tw)
	for ty := range th {
		y0, y1 := ty*h/th, (ty+1)*h/th
		clear(sums)
		for y := y0; y < y1; y++ {
			row := pix[4*y*w : 4*(y+1)*w]
			for tx := range tw {
				x0, x1 := tx*w/tw, (tx+1)*w/tw
				s := sums[4*tx : 4*tx+4 : 4*tx+4]
				for x := x0; x < x1; x++ {
					p := row[4*x : 4*x+4 : 4*x+4]
					s[0] += uint64(p[0])
					s[1] += uint64(p[1])
					s[2] += uint64(p[2])
					s[3] += uint64(p[3])
				}
			}
		}
		dst := out[4*ty*tw:]
		for tx := range tw {
			n := uint64((y1 - y0) * ((tx+1)*w/tw - tx*w/tw))
			for c := range 4 {
				dst[4*tx+c] = byte((sums[4*tx+c] + n/2) / n)
			}
		}
	}
	return out
}
