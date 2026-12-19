//go:build windows && (amd64 || arm64)

package windows

import (
	"testing"
	"unsafe"

	"github.com/egoist/mygo/internal/platform"
)

func TestIMECaretPixels(t *testing.T) {
	for _, tt := range []struct {
		caret platform.RectF
		dpi   int
		at    point
		h     int32
	}{
		{platform.RectF{X: 5.75, Y: -5.75, H: 12.5}, 120, point{7, -7}, 16},
		{platform.RectF{X: -3, Y: 3, H: 1.6}, 144, point{-5, 5}, 2},
		{platform.RectF{X: 0.5, Y: -0.5, H: 0.25}, 96, point{1, -1}, 1},
		{platform.RectF{}, 144, point{}, 1},
	} {
		if at, h := imeCaretPixels(tt.caret, tt.dpi); at != tt.at || h != tt.h {
			t.Errorf("imeCaretPixels(%+v, %d) = %+v, %d, want %+v, %d", tt.caret, tt.dpi, at, h, tt.at, tt.h)
		}
	}
}

func TestIMECandidateMask(t *testing.T) {
	for _, tt := range []struct{ open, want uint32 }{
		{0, 0b0001},
		{0b0001, 0b0001},
		{0b1000, 0b1001},
		{0b0110, 0b0111},
		{0b1111, 0b1111},
		{0xfffffff4, 0b0101},
	} {
		if got := imeCandidateMask(tt.open); got != tt.want {
			t.Errorf("imeCandidateMask(%#x) = %#x, want %#x", tt.open, got, tt.want)
		}
	}
}

func TestIMECursor(t *testing.T) {
	for _, tt := range []struct {
		raw          uintptr
		length, want int
	}{
		{0, 6, 0},
		{3, 6, 3},
		{6, 6, 6},
		{8, 6, 6},
		{3, 0, 0},
		{0xffffffff, 6, 0}, // IMM_ERROR_NODATA as a zero-extended LONG
		{0xfffffffe, 6, 0}, // IMM_ERROR_GENERAL as a zero-extended LONG
		{^uintptr(0), 6, 0},
	} {
		if got := imeCursor(tt.raw, tt.length); got != tt.want {
			t.Errorf("imeCursor(%#x, %d) = %d, want %d", tt.raw, tt.length, got, tt.want)
		}
	}
}

func TestIMECharPositionLayout(t *testing.T) {
	var p imeCharPosition
	if size, align := unsafe.Sizeof(p), unsafe.Alignof(p); size != 36 || align != 4 {
		t.Errorf("IMECHARPOSITION has size %d and alignment %d, want 36 and 4", size, align)
	}
	if offsets := [...]uintptr{unsafe.Offsetof(p.Size), unsafe.Offsetof(p.CharPos), unsafe.Offsetof(p.At), unsafe.Offsetof(p.LineHeight), unsafe.Offsetof(p.Document)}; offsets != [...]uintptr{0, 4, 8, 16, 20} {
		t.Errorf("IMECHARPOSITION field offsets are %v, want [0 4 8 16 20]", offsets)
	}
}

func TestIMECharPositionFill(t *testing.T) {
	for _, tt := range []struct {
		bounds platform.RectF
		dpi    int
		origin point
		client rect
		want   imeCharPosition
	}{
		{platform.RectF{X: 5.75, Y: -5.75, H: 12.5}, 120, point{-200, 100}, rect{0, 0, 300, 80},
			imeCharPosition{36, 2, point{-193, 93}, 16, rect{-200, 100, 100, 180}}},
		{platform.RectF{X: -3, Y: 3}, 144, point{10, -20}, rect{0, 0, 250, 100},
			imeCharPosition{36, 2, point{5, -15}, 1, rect{10, -20, 260, 80}}},
	} {
		p := imeCharPosition{Size: 36, CharPos: 2}
		p.fill(tt.bounds, tt.dpi, tt.origin, tt.client)
		if p != tt.want {
			t.Errorf("IMECHARPOSITION for %+v at %d DPI = %+v, want %+v", tt.bounds, tt.dpi, p, tt.want)
		}
	}
}

type imeBoundsClient struct {
	platform.TextInputClient
	marked, queried bool
	bounds          platform.RectF
	rangeQueried    platform.TextRange
}

func (c *imeBoundsClient) MarkedRange() (platform.TextRange, bool) {
	return platform.TextRange{Start: 10, End: 15}, c.marked
}

func (c *imeBoundsClient) BoundsForRange(r platform.TextRange) (platform.RectF, platform.TextRange, bool) {
	c.queried, c.rangeQueried = true, r
	return c.bounds, r, c.bounds != (platform.RectF{})
}

func TestIMECharBounds(t *testing.T) {
	caret := platform.RectF{X: 11, Y: 8, H: 18}
	char := platform.RectF{X: -2, Y: 5, H: 16}
	for _, tt := range []struct {
		name   string
		client *imeBoundsClient
		offset uint32
		at     int
		want   platform.RectF
	}{
		{"no client", nil, 2, 0, caret},
		{"no marked text", &imeBoundsClient{}, 2, 0, caret},
		{"character in marked text", &imeBoundsClient{marked: true, bounds: char}, 2, 12, char},
		{"offset past marked text", &imeBoundsClient{marked: true, bounds: char}, 20, 15, char},
		{"no character bounds", &imeBoundsClient{marked: true}, 2, 12, caret},
	} {
		s := surface{caret: caret}
		if tt.client != nil {
			s.input.Client = tt.client
		}
		if got, ok := s.imeCharBounds(tt.offset); got != tt.want || !ok {
			t.Errorf("%s: imeCharBounds = %+v, %v, want %+v, true", tt.name, got, ok, tt.want)
		}
		if c := tt.client; c != nil && (c.queried != (tt.at != 0) || c.rangeQueried != (platform.TextRange{Start: tt.at, End: tt.at})) {
			t.Errorf("%s: BoundsForRange called = %v, range %+v, want position %d", tt.name, c.queried, c.rangeQueried, tt.at)
		}
	}
}

func TestIMEPositionUnavailable(t *testing.T) {
	for _, tt := range []struct {
		name string
		p    *imeCharPosition
	}{
		{"nil", nil},
		{"too small", &imeCharPosition{Size: 35}},
		{"no caret", &imeCharPosition{Size: 36}},
	} {
		var s surface
		if ret := s.imePosition(tt.p); ret != 0 {
			t.Errorf("%s: imePosition = %d, want 0", tt.name, ret)
		}
	}
}
