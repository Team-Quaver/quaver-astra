package lottie

import (
	"fmt"
	"image"
	"image/draw"
	"image/png"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

// Real Lottie files draw as lottie-ios draws them: frames of the files in
// testdata/reference (see NOTICE.md there) against lottie-ios's own
// snapshots of them, at its size, scale and frames. Antialiasing differs
// between the two, so a frame matches when 99% of its pixels do, which is
// stricter than lottie-ios's own snapshot tests (precision 0.985).
func TestMatchesReferenceRenders(t *testing.T) {
	files, err := filepath.Glob("testdata/reference/*.json")
	if err != nil || len(files) == 0 {
		t.Fatalf("no reference files: %v", err)
	}
	for _, file := range files {
		name := strings.TrimSuffix(filepath.Base(file), ".json")
		t.Run(name, func(t *testing.T) {
			data, err := os.ReadFile(file)
			if err != nil {
				t.Fatal(err)
			}
			a, err := Load(data)
			if err != nil {
				t.Fatal(err)
			}
			for _, percent := range []int{25, 50, 75} {
				want := referenceRender(t, fmt.Sprintf("testdata/reference/%s-%d.png", name, percent))
				frame := a.inPoint + float32(percent)/100*(a.outPoint-a.inPoint)
				got := renderReference(a, want.Bounds().Dx(), want.Bounds().Dy(), frame)
				if share := matchingShare(got, want, 24); share < 0.99 {
					t.Errorf("%d%% (frame %v): %.4f of the pixels match lottie-ios's, want at least 0.99", percent, frame, share)
				}
			}
		})
	}
}

// referenceRender reads a PNG of lottie-ios, over white.
func referenceRender(t *testing.T, path string) *image.RGBA {
	t.Helper()
	f, err := os.Open(path)
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	src, err := png.Decode(f)
	if err != nil {
		t.Fatal(err)
	}
	b := src.Bounds()
	out := image.NewRGBA(image.Rect(0, 0, b.Dx(), b.Dy()))
	draw.Draw(out, out.Bounds(), image.White, image.Point{}, draw.Src)
	draw.Draw(out, out.Bounds(), src, b.Min, draw.Over)
	return out
}

// renderReference draws a at frame on white into w×h pixels, at 2 pixels
// a DIP, as lottie-ios's snapshots are.
func renderReference(a *Animation, w, h int, frame float32) *image.RGBA {
	renderMu.Lock()
	defer renderMu.Unlock()
	img := ui.Render(func() {
		ui.Box().Style(style.Width(float32(w)/2), style.Height(float32(h)/2), style.Background(style.RGB(255, 255, 255))).Draw(func(p *ui.Painter, r ui.Rect) {
			a.drawAt(p, r, frame)
		})
	}, (w+1)/2, (h+1)/2, 2)
	out := image.NewRGBA(image.Rect(0, 0, w, h))
	draw.Draw(out, out.Bounds(), img, img.Bounds().Min, draw.Src)
	return out
}

// matchingShare returns the share of the pixels of a and b whose channels
// differ by at most tol.
func matchingShare(a, b *image.RGBA, tol int) float64 {
	n, same := 0, 0
	for y := range a.Bounds().Dy() {
		for x := range a.Bounds().Dx() {
			p, q := a.RGBAAt(x, y), b.RGBAAt(x, y)
			n++
			d := max(absDiff(p.R, q.R), absDiff(p.G, q.G), absDiff(p.B, q.B))
			if d <= tol {
				same++
			}
		}
	}
	return float64(same) / float64(n)
}

func absDiff(a, b uint8) int {
	if a > b {
		return int(a - b)
	}
	return int(b - a)
}
