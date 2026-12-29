//go:build windows && (amd64 || arm64)

package text

import (
	"encoding/binary"
	"runtime"
	"slices"
	"testing"
	"unsafe"

	"golang.org/x/image/font/gofont/gomono"
	"golang.org/x/image/font/gofont/goregular"
)

// Each engine's in-memory loader reads a font's data where the app keeps
// it, through the owner register gives it (fontData), rather than copying
// it: a copy an engine, as each Tester's has, grew a test process by a
// large font's size a Tester (#1902). DirectWrite holds the owner of the
// data it does not copy, once more for each engine, and each engine still
// lays out with the font. Go Mono is monospaced, so "iiiiiiii" is as wide
// as "mmmmmmmm" only in it.
func TestDWriteRegisterKeepsFontDataInPlace(t *testing.T) {
	const family = "MyGo Test Owned Mono"
	data := slices.Clone(gomono.TTF) // on the heap, which register pins
	monospaced := func(s *System) bool {
		width := func(text string) float32 {
			return s.Layout(Params{Text: text, Style: Style{Size: 20, Family: family}}).Lines[0].Width
		}
		i, m := width("iiiiiiii"), width("mmmmmmmm")
		return i > m-0.5 && i < m+0.5
	}
	var systems []*System
	for i := range 3 {
		s := newSystem()
		if i == 0 {
			s.mu.Lock()
			added := s.engine().(*dwrite).factory5 != 0
			s.mu.Unlock()
			if !added {
				t.Skip("no IDWriteFactory5 (Windows 10 version 1703)")
			}
		}
		before := fontData.owner.refs.Load()
		if err := s.RegisterFont(data, family); err != nil {
			t.Fatal(err)
		}
		if got := fontData.owner.refs.Load(); got <= before {
			t.Errorf("engine %d: DirectWrite holds the owner of the font's data %d times, as before registering it: it copied the data", i+1, got)
		}
		if !monospaced(s) {
			t.Errorf("engine %d: text does not use the registered font", i+1)
		}
		systems = append(systems, s)
	}
	pinnedFonts.mu.Lock()
	pinned := pinnedFonts.pinned[&data[0]]
	pinnedFonts.mu.Unlock()
	if !pinned {
		t.Error("the font's data is not pinned")
	}
	runtime.KeepAlive(systems)
}

func TestLightenMergesOffsetBitmaps(t *testing.T) {
	a := bitmap{left: 1, top: 2, w: 2, h: 1, pix: []byte{100, 200}}
	b := bitmap{left: 2, top: 2, w: 2, h: 2, pix: []byte{150, 50, 10, 250}}
	got := lighten(a, b)
	if got.left != 1 || got.top != 2 || got.w != 3 || got.h != 2 {
		t.Fatalf("bounds = (%d,%d %dx%d), want (1,2 3x2)", got.left, got.top, got.w, got.h)
	}
	want := []byte{100, 200, 50, 0, 10, 250}
	if !slices.Equal(got.pix, want) {
		t.Errorf("pix = %v, want %v", got.pix, want)
	}
	if empty := lighten(bitmap{}, a); !slices.Equal(empty.pix, a.pix) {
		t.Errorf("lighten(empty, a) = %v, want %v", empty.pix, a.pix)
	}
	if none := lighten(bitmap{}, bitmap{}); none.pix != nil {
		t.Errorf("lighten(empty, empty) = %v, want empty", none.pix)
	}
	// Subpixel (4 bytes/pixel) union keeps per-channel maxima.
	sa := bitmap{left: 0, top: 0, w: 1, h: 1, subpixel: true, pix: []byte{10, 200, 30, 255}}
	sb := bitmap{left: 0, top: 0, w: 1, h: 1, subpixel: true, pix: []byte{80, 100, 90, 255}}
	sg := lighten(sa, sb)
	if want := []byte{80, 200, 90, 255}; !slices.Equal(sg.pix, want) {
		t.Errorf("subpixel pix = %v, want %v", sg.pix, want)
	}
}

func TestDilateBitmapMatchesShiftedLighten(t *testing.T) {
	src := bitmap{left: 3, top: -4, w: 2, h: 2, pix: []byte{10, 80, 200, 40}}
	for _, tc := range []struct{ dx, dy int }{{0, 0}, {2, 0}, {0, 2}, {2, 3}} {
		got := dilateBitmap(src, tc.dx, tc.dy)
		var shifted []bitmap
		for ky := range tc.dy + 1 {
			for kx := range tc.dx + 1 {
				m := src
				m.left += kx
				m.top += ky
				shifted = append(shifted, m)
			}
		}
		want := lighten(shifted...)
		if got.left != want.left || got.top != want.top || got.w != want.w || got.h != want.h || !slices.Equal(got.pix, want.pix) {
			t.Errorf("dilate(%d,%d) = (%d,%d %dx%d %v), want (%d,%d %dx%d %v)",
				tc.dx, tc.dy, got.left, got.top, got.w, got.h, got.pix,
				want.left, want.top, want.w, want.h, want.pix)
		}
	}
	// Subpixel dilation preserves all 4 channels per pixel.
	sub := bitmap{left: 1, top: 1, w: 2, h: 1, subpixel: true, pix: []byte{10, 200, 30, 80, 90, 50, 120, 87}}
	got := dilateBitmap(sub, 1, 1)
	if got.left != 1 || got.top != 1 || got.w != 3 || got.h != 2 || !got.subpixel {
		t.Fatalf("subpixel dilate bounds = (%d,%d %dx%d subpixel=%v)", got.left, got.top, got.w, got.h, got.subpixel)
	}
	wantRow := []byte{10, 200, 30, 80, 90, 200, 120, 87, 90, 50, 120, 87}
	wantPix := append(slices.Clone(wantRow), wantRow...)
	if !slices.Equal(got.pix, wantPix) {
		t.Errorf("subpixel dilate pix = %v, want %v", got.pix, wantPix)
	}
}

// makeOverlapTTF builds a minimal valid single-weight TrueType font whose
// "+" glyph (U+002B) is formed by two overlapping clockwise rectangles
// (vertical bar and horizontal bar of equal width), matching the
// overlapping-contour outlines of static fonts instanced from variable fonts.
func makeOverlapTTF(family string) []byte {
	const upem = 1000
	be16 := binary.BigEndian.PutUint16
	be32 := binary.BigEndian.PutUint32
	u16 := func(v int16) uint16 { return uint16(v) }

	pts := [][2]int16{
		{440, 100}, {440, 700}, {560, 700}, {560, 100},
		{200, 340}, {200, 460}, {800, 460}, {800, 340},
	}
	var glyf []byte
	add16 := func(v int16) {
		var b [2]byte
		be16(b[:], uint16(v))
		glyf = append(glyf, b[:]...)
	}
	add16(2)   // numberOfContours
	add16(200) // xMin
	add16(100) // yMin
	add16(800) // xMax
	add16(700) // yMax
	add16(3)   // endPtsOfContours[0]
	add16(7)   // endPtsOfContours[1]
	add16(0)   // instructionLength
	for range pts {
		glyf = append(glyf, 0x01) // on-curve, 16-bit dx and dy
	}
	var prevX int16
	for _, p := range pts {
		add16(p[0] - prevX)
		prevX = p[0]
	}
	var prevY int16
	for _, p := range pts {
		add16(p[1] - prevY)
		prevY = p[1]
	}
	for len(glyf)%4 != 0 {
		glyf = append(glyf, 0)
	}

	loca := make([]byte, 6)
	be16(loca[4:], uint16(len(glyf)/2))

	head := make([]byte, 54)
	be32(head[0:], 0x00010000)
	be32(head[4:], 0x00010000)
	be32(head[12:], 0x5F0F3CF5)
	be16(head[16:], 0x0003)
	be16(head[18:], upem)
	be16(head[36:], 200)
	be16(head[38:], 100)
	be16(head[40:], 800)
	be16(head[42:], 700)
	be16(head[46:], 8)
	be16(head[48:], 2)

	hhea := make([]byte, 36)
	be32(hhea[0:], 0x00010000)
	be16(hhea[4:], 800)
	be16(hhea[6:], u16(-200))
	be16(hhea[10:], 1000)
	be16(hhea[18:], 1)
	be16(hhea[34:], 2)

	hmtx := make([]byte, 8)
	be16(hmtx[0:], 500)
	be16(hmtx[4:], 1000)
	be16(hmtx[6:], 200)

	maxp := make([]byte, 32)
	be32(maxp[0:], 0x00010000)
	be16(maxp[4:], 2)
	be16(maxp[6:], 8)
	be16(maxp[8:], 2)

	os2 := make([]byte, 96)
	be16(os2[0:], 4)
	be16(os2[2:], 1000)
	be16(os2[4:], 400)
	be16(os2[6:], 5)
	be16(os2[62:], 0x0040)
	be16(os2[64:], 0x002B)
	be16(os2[66:], 0x002B)
	be16(os2[68:], 800)
	be16(os2[70:], u16(-200))
	be16(os2[74:], 800)
	be16(os2[76:], 200)
	be16(os2[86:], 500)
	be16(os2[88:], 700)

	post := make([]byte, 32)
	be32(post[0:], 0x00030000)

	sub := make([]byte, 32)
	be16(sub[0:], 4)
	be16(sub[2:], 32)
	be16(sub[6:], 4)
	be16(sub[8:], 4)
	be16(sub[10:], 1)
	be16(sub[14:], 0x002B)
	be16(sub[16:], 0xFFFF)
	be16(sub[20:], 0x002B)
	be16(sub[22:], 0xFFFF)
	be16(sub[24:], u16(1-0x002B))
	be16(sub[26:], 1)
	cmap := make([]byte, 12+len(sub))
	be16(cmap[2:], 1)
	be16(cmap[4:], 3)
	be16(cmap[6:], 1)
	be32(cmap[8:], 12)
	copy(cmap[12:], sub)

	utf16be := func(s string) []byte {
		out := make([]byte, 2*len(s))
		for i, r := range s {
			be16(out[2*i:], uint16(r))
		}
		return out
	}
	recs := []struct {
		id  uint16
		str []byte
	}{
		{1, utf16be(family)},
		{2, utf16be("Regular")},
		{4, utf16be(family)},
		{6, utf16be("OverlapTest-Regular")},
	}
	hdrLen := 6 + 12*len(recs)
	var strData []byte
	name := make([]byte, hdrLen)
	be16(name[2:], uint16(len(recs)))
	be16(name[4:], uint16(hdrLen))
	for i, r := range recs {
		off := 6 + 12*i
		be16(name[off+0:], 3)
		be16(name[off+2:], 1)
		be16(name[off+4:], 0x0409)
		be16(name[off+6:], r.id)
		be16(name[off+8:], uint16(len(r.str)))
		be16(name[off+10:], uint16(len(strData)))
		strData = append(strData, r.str...)
	}
	name = append(name, strData...)

	tables := []struct {
		tag  string
		data []byte
	}{
		{"OS/2", os2},
		{"cmap", cmap},
		{"glyf", glyf},
		{"head", head},
		{"hhea", hhea},
		{"hmtx", hmtx},
		{"loca", loca},
		{"maxp", maxp},
		{"name", name},
		{"post", post},
	}
	n := len(tables)
	out := make([]byte, 12+16*n)
	be32(out[0:], 0x00010000)
	be16(out[4:], uint16(n))
	be16(out[6:], 128)
	be16(out[8:], 3)
	be16(out[10:], uint16(16*n-128))
	checksum := func(b []byte) uint32 {
		var sum uint32
		for i := 0; i < len(b); i += 4 {
			var v uint32
			for j := 0; j < 4 && i+j < len(b); j++ {
				v |= uint32(b[i+j]) << (24 - 8*j)
			}
			sum += v
		}
		return sum
	}
	headOff := 0
	for i, tb := range tables {
		for len(out)%4 != 0 {
			out = append(out, 0)
		}
		off := len(out)
		if tb.tag == "head" {
			headOff = off
		}
		rec := 12 + 16*i
		copy(out[rec:], tb.tag)
		be32(out[rec+4:], checksum(tb.data))
		be32(out[rec+8:], uint32(off))
		be32(out[rec+12:], uint32(len(tb.data)))
		out = append(out, tb.data...)
	}
	for len(out)%4 != 0 {
		out = append(out, 0)
	}
	be32(out[headOff+8:], 0xB1B0AFBA-checksum(out))
	return out
}

// simulatedBoldFace returns a copy of face with DWRITE_FONT_SIMULATIONS_BOLD
// set via IDWriteFontFace5, or 0 before Windows 10 1803.
func simulatedBoldFace(face uintptr) uintptr {
	f5 := queryInterface(face, &iidIDWriteFontFace5)
	if f5 == 0 {
		return 0
	}
	defer release(f5)
	n := uint32(call(f5, face5GetFontAxisValueCount))
	values := make([]axisValue, max(n, 1))
	var res, sim uintptr
	if !failed(call(f5, face5GetFontAxisValues, uintptr(unsafe.Pointer(&values[0])), uintptr(n))) &&
		!failed(call(f5, face5GetFontResource, uintptr(unsafe.Pointer(&res)))) && res != 0 {
		if failed(call(res, resourceCreateFontFace, simulationBold, uintptr(unsafe.Pointer(&values[0])), uintptr(n), uintptr(unsafe.Pointer(&sim)))) {
			sim = 0
		}
		release(res)
	}
	return sim
}

func TestDWriteSimulatedBoldOverlap(t *testing.T) {
	const family = "MyGo Test Overlap Bold"
	s := newSystem()
	s.mu.Lock()
	e := s.engine().(*dwrite)
	hasF5 := e.factory5 != 0
	s.mu.Unlock()
	if !hasF5 {
		t.Skip("no IDWriteFactory5 (Windows 10 version 1703)")
	}
	if err := s.RegisterFont(makeOverlapTTF(family), family); err != nil {
		t.Fatal(err)
	}
	if err := s.RegisterFont(goregular.TTF, "MyGo Test Single Regular"); err != nil {
		t.Fatal(err)
	}

	colSum := func(b bitmap, x int) int {
		sum := 0
		for y := range b.h {
			sum += int(b.pix[y*b.w+x])
		}
		return sum
	}
	rowSum := func(b bitmap, y int) int {
		sum := 0
		for x := range b.w {
			sum += int(b.pix[y*b.w+x])
		}
		return sum
	}

	for _, size := range []float32{24, 120} {
		regLay := s.Layout(Params{Text: "+", Style: Style{Family: family, Size: size, Weight: 400}})
		rg := regLay.Lines[0].Glyphs[0]

		s.mu.Lock()
		simFace := simulatedBoldFace(rg.Font.native)
		if simFace == 0 {
			s.mu.Unlock()
			t.Skip("no IDWriteFontFace5 (Windows 10 version 1803)")
		}
		boldFont := e.fontOf(simFace, size, false, false)
		release(simFace)

		if call(boldFont.native, faceGetSimulations)&simulationBold == 0 {
			s.mu.Unlock()
			t.Fatalf("size %.0f: expected DWRITE_FONT_SIMULATIONS_BOLD on simulated bold face", size)
		}
		plain := e.plainFace(boldFont.native)
		if plain == 0 {
			s.mu.Unlock()
			t.Fatalf("size %.0f: plainFace returned 0 for simulated bold face", size)
		}
		if call(plain, faceGetSimulations)&simulationBold != 0 {
			s.mu.Unlock()
			t.Fatalf("size %.0f: plainFace kept DWRITE_FONT_SIMULATIONS_BOLD", size)
		}
		if e.plainFace(rg.Font.native) != 0 {
			s.mu.Unlock()
			t.Fatalf("size %.0f: regular face unexpectedly returned a plainFace", size)
		}

		regBmp := e.glyph(rg.Font, rg.ID, 1, 0, 0, false)
		boldBmp := e.glyph(boldFont, rg.ID, 1, 0, 0, false)
		mode, gridFit := e.mode(boldFont, 1)
		idx := uint16(rg.ID)
		var adv float32
		simRun := dwGlyphRun{fontFace: boldFont.native, fontEmSize: size, glyphCount: 1, glyphIndices: &idx, glyphAdvances: &adv}
		rawDWrite := e.rasterize(&simRun, 0, 0, mode, gridFit, false)
		plainRun := dwGlyphRun{fontFace: plain, fontEmSize: size, glyphCount: 1, glyphIndices: &idx, glyphAdvances: &adv}

		// Verify integer-pixel shift invariance on real DirectWrite for dilateBitmap.
		if size == 120 {
			y0 := -size / 100
			gotDil := dilateBitmap(e.rasterize(&plainRun, 0.25, y0, mode, gridFit, false), 1, 1)
			wantDil := lighten(
				e.rasterize(&plainRun, 0.25, y0, mode, gridFit, false),
				e.rasterize(&plainRun, 1.25, y0, mode, gridFit, false),
				e.rasterize(&plainRun, 0.25, y0+1, mode, gridFit, false),
				e.rasterize(&plainRun, 1.25, y0+1, mode, gridFit, false),
			)
			if gotDil.left != wantDil.left || gotDil.top != wantDil.top || gotDil.w != wantDil.w || gotDil.h != wantDil.h || !slices.Equal(gotDil.pix, wantDil.pix) {
				s.mu.Unlock()
				t.Fatalf("dilateBitmap(1,1) diverged from integer-shifted DirectWrite rasterizations")
			}
		}

		// Verify subpixel and unhinted paths produce solid centers.
		subBmp := e.glyph(boldFont, rg.ID, 1, 0, 0, true)
		unhintedBmp := e.unhintedGlyph(boldFont, rg.ID, 1.5, 0.3, 0, false)
		s.mu.Unlock()

		if boldBmp.w == 0 || boldBmp.h == 0 || subBmp.w == 0 || unhintedBmp.w == 0 {
			t.Fatalf("size %.0f: got empty bold bitmap", size)
		}

		// Horizontal arm (left quarter of the "+") and vertical arm (top quarter)
		// must both thicken relative to regular.
		regH := colSum(regBmp, regBmp.w/4)
		boldH := colSum(boldBmp, boldBmp.w/4)
		regV := rowSum(regBmp, regBmp.h/4)
		boldV := rowSum(boldBmp, boldBmp.h/4)
		rawH := colSum(rawDWrite, rawDWrite.w/4)
		rawV := rowSum(rawDWrite, rawDWrite.h/4)
		t.Logf("size %.0f: H-arm coverage reg=%d embolden=%d rawDWrite=%d | V-arm coverage reg=%d embolden=%d rawDWrite=%d",
			size, regH, boldH, rawH, regV, boldV, rawV)
		if boldH <= regH {
			t.Errorf("size %.0f: horizontal arm did not thicken (reg=%d, bold=%d)", size, regH, boldH)
		}
		if boldV <= regV {
			t.Errorf("size %.0f: vertical arm did not thicken (reg=%d, bold=%d)", size, regV, boldV)
		}

		// Center intersection of the two overlapping rectangles must stay fully solid (255).
		cx, cy := boldBmp.w/2, boldBmp.h/2
		if got := boldBmp.pix[cy*boldBmp.w+cx]; got != 255 {
			t.Errorf("size %.0f: bold overlap center pixel = %d, want 255", size, got)
		}
		if rawDWrite.w > 0 && rawDWrite.h > 0 {
			t.Logf("size %.0f: raw DirectWrite simulated bold center pixel = %d", size, rawDWrite.pix[(rawDWrite.h/2)*rawDWrite.w+rawDWrite.w/2])
		}
		if got := unhintedBmp.pix[(unhintedBmp.h/2)*unhintedBmp.w+unhintedBmp.w/2]; got != 255 {
			t.Errorf("size %.0f: unhinted bold overlap center pixel = %d, want 255", size, got)
		}

		// At large size (t > 1), strokes must remain a single contiguous band with no split/ghosting.
		if size == 120 {
			x := boldBmp.w / 4
			seenInk, seenGap := false, false
			for y := range boldBmp.h {
				v := boldBmp.pix[y*boldBmp.w+x]
				if v > 0 {
					if seenGap {
						t.Errorf("size %.0f: horizontal arm split into multiple bands at x=%d y=%d", size, x, y)
						break
					}
					seenInk = true
				} else if seenInk {
					seenGap = true
				}
			}
		}
	}

	// Verify a real font ("H" in Go Regular) with simulated bold thickens in
	// both directions without dropping pixels.
	regH := s.Layout(Params{Text: "H", Style: Style{Family: "MyGo Test Single Regular", Size: 16, Weight: 400}}).Lines[0].Glyphs[0]
	s.mu.Lock()
	simH := simulatedBoldFace(regH.Font.native)
	boldHFont := e.fontOf(simH, 16, false, false)
	release(simH)
	regHBmp := e.glyph(regH.Font, regH.ID, 1, 0, 0, false)
	boldHBmp := e.glyph(boldHFont, regH.ID, 1, 0, 0, false)
	s.mu.Unlock()
	if colSum(boldHBmp, boldHBmp.w/2) <= colSum(regHBmp, regHBmp.w/2) {
		t.Errorf("Go Regular bold H crossbar did not thicken (reg=%d, bold=%d)",
			colSum(regHBmp, regHBmp.w/2), colSum(boldHBmp, boldHBmp.w/2))
	}
	if rowSum(boldHBmp, boldHBmp.h/4) <= rowSum(regHBmp, regHBmp.h/4) {
		t.Errorf("Go Regular bold H stems did not thicken (reg=%d, bold=%d)",
			rowSum(regHBmp, regHBmp.h/4), rowSum(boldHBmp, boldHBmp.h/4))
	}

	// Also exercise the end-to-end Layout -> DWRITE_FONT_SIMULATIONS_BOLD path
	// on a built-in single-weight Windows system font at a size where
	// DirectWrite recommends symmetric (vertical + horizontal) antialiasing.
	for _, sysFam := range []string{"Lucida Console", "Impact", "Sylfaen", "MS Gothic", "SimSun"} {
		s.mu.Lock()
		has := e.hasSystem(sysFam)
		s.mu.Unlock()
		if !has {
			continue
		}
		regSys := s.Layout(Params{Text: "H", Style: Style{Family: sysFam, Size: 24, Weight: 400}}).Lines[0].Glyphs[0]
		boldSys := s.Layout(Params{Text: "H", Style: Style{Family: sysFam, Size: 24, Weight: 700}}).Lines[0].Glyphs[0]
		s.mu.Lock()
		sim := call(boldSys.Font.native, faceGetSimulations)
		mode, _ := e.mode(boldSys.Font, 1)
		if sim&simulationBold == 0 || (mode != renderingModeNaturalSymmetric && mode != renderingModeDownsampled) {
			s.mu.Unlock()
			continue
		}
		regSysBmp := e.glyph(regSys.Font, regSys.ID, 1, 0, 0, false)
		boldSysBmp := e.glyph(boldSys.Font, boldSys.ID, 1, 0, 0, false)
		s.mu.Unlock()
		t.Logf("system %s (mode=%d): crossbar reg=%d bold=%d | stems reg=%d bold=%d",
			sysFam, mode, colSum(regSysBmp, regSysBmp.w/2), colSum(boldSysBmp, boldSysBmp.w/2),
			rowSum(regSysBmp, regSysBmp.h/4), rowSum(boldSysBmp, boldSysBmp.h/4))
		if colSum(boldSysBmp, boldSysBmp.w/2) <= colSum(regSysBmp, regSysBmp.w/2) {
			t.Errorf("%s bold H crossbar did not thicken (reg=%d, bold=%d)",
				sysFam, colSum(regSysBmp, regSysBmp.w/2), colSum(boldSysBmp, boldSysBmp.w/2))
		}
		if rowSum(boldSysBmp, boldSysBmp.h/4) <= rowSum(regSysBmp, regSysBmp.h/4) {
			t.Errorf("%s bold H stems did not thicken (reg=%d, bold=%d)",
				sysFam, rowSum(regSysBmp, regSysBmp.h/4), rowSum(boldSysBmp, boldSysBmp.h/4))
		}
		break
	}

	// Verify forgetFonts releases and clears cached plain faces.
	s.mu.Lock()
	if len(e.plain) == 0 {
		s.mu.Unlock()
		t.Fatal("expected e.plain cache to contain simulated bold face")
	}
	e.forgetFonts()
	remaining := len(e.plain)
	s.mu.Unlock()
	if remaining != 0 {
		t.Errorf("forgetFonts left %d entries in e.plain", remaining)
	}
}
