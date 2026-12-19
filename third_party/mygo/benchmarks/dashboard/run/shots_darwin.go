package main

import (
	"fmt"
	"image"
	"image/png"
	"os"
	"os/exec"
)

// capture saves a window, without its shadow, as the window server shows it.
func capture(id int, path string) error {
	out, err := exec.Command("screencapture", "-x", "-o", "-t", "png", fmt.Sprintf("-l%d", id), path).CombinedOutput()
	if err != nil {
		return fmt.Errorf("%v: %s", err, out)
	}
	return nil
}

// content returns the window's content, h points high, in a capture: the
// bottom of it, under the title bar, and its scale.
func content(path string, h float64) (image.Image, image.Rectangle, int, error) {
	f, err := os.Open(path)
	if err != nil {
		return nil, image.Rectangle{}, 0, err
	}
	defer f.Close()
	img, err := png.Decode(f)
	if err != nil {
		return nil, image.Rectangle{}, 0, err
	}
	b := img.Bounds()
	scale := b.Dx() / windowW
	if scale < 1 {
		return nil, image.Rectangle{}, 0, fmt.Errorf("a capture %dx%d is narrower than the window", b.Dx(), b.Dy())
	}
	r := image.Rect(b.Min.X, b.Max.Y-int(h)*scale, b.Max.X, b.Max.Y)
	return img, r, scale, nil
}

// Layout is gui-bench's layout check on a capture: the spec's colors at its
// points, within a tolerance for the display's color space.
type Layout struct {
	Checked int      `json:"checked"`
	Failed  []string `json:"failed,omitempty"`
	// DiffVs is, against each other framework's capture of the same
	// scenario and size, the share of the content's pixels that differ by
	// more than 48 in a channel (text antialiasing and font differences
	// make some).
	DiffVs map[string]float64 `json:"diffVs,omitempty"`
}

const checkTolerance = 14

func checkLayout(path string, checks [][3]float64, h float64) *Layout {
	l := &Layout{}
	img, r, scale, err := content(path, h)
	if err != nil {
		l.Failed = append(l.Failed, err.Error())
		return l
	}
	for _, c := range checks {
		x, y, want := int(c[0]), int(c[1]), uint32(c[2])
		cr, cg, cb, _ := img.At(r.Min.X+x*scale+scale/2, r.Min.Y+y*scale+scale/2).RGBA()
		got := [3]int{int(cr >> 8), int(cg >> 8), int(cb >> 8)}
		w := [3]int{int(want >> 16), int(want >> 8 & 0xff), int(want & 0xff)}
		l.Checked++
		for i := range 3 {
			if d := got[i] - w[i]; d > checkTolerance || d < -checkTolerance {
				l.Failed = append(l.Failed, fmt.Sprintf("(%d,%d) is #%02x%02x%02x, not #%06x", x, y, got[0], got[1], got[2], want))
				break
			}
		}
	}
	return l
}

// differ returns the share of the content pixels of two captures, of
// contents ha and hb high, that differ by more than 48 in a channel: the
// top of the shorter's height.
func differ(a, b string, ha, hb float64) (float64, error) {
	ia, ra, sa, err := content(a, ha)
	if err != nil {
		return 0, err
	}
	ib, rb, sb, err := content(b, hb)
	if err != nil {
		return 0, err
	}
	if sa != sb {
		return 0, fmt.Errorf("scales %d and %d", sa, sb)
	}
	n, diff := 0, 0
	for y := 0; y < min(ra.Dy(), rb.Dy()); y += 2 {
		for x := 0; x < ra.Dx(); x += 2 {
			r1, g1, b1, _ := ia.At(ra.Min.X+x, ra.Min.Y+y).RGBA()
			r2, g2, b2, _ := ib.At(rb.Min.X+x, rb.Min.Y+y).RGBA()
			n++
			if far(r1, r2) || far(g1, g2) || far(b1, b2) {
				diff++
			}
		}
	}
	return float64(diff) / float64(n), nil
}

func far(a, b uint32) bool {
	d := int(a>>8) - int(b>>8)
	return d > 48 || d < -48
}
