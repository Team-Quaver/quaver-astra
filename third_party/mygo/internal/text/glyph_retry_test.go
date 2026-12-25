package text

import "testing"

// Like a platform rasterizer that lends its pixels until the next call.
type scratchEngine struct {
	stubEngine
	color bool
	drawn int
	pix   [20 * 20 * 4]byte
}

func (e *scratchEngine) glyph(_ *Font, id uint32, _, _ float32, _ Shade, _ bool) bitmap {
	e.drawn++
	pix := e.pix[:20*20]
	if e.color {
		pix = e.pix[:]
	}
	for i := range pix {
		pix[i] = byte(id + uint32(i))
	}
	return bitmap{w: 20, h: 20, pix: pix, color: e.color}
}

func TestAtlasRetryReusesGlyphs(t *testing.T) {
	t.Parallel()
	for _, color := range []bool{false, true} {
		s := newSystem()
		e := &scratchEngine{color: color}
		s.eng = e
		f := e.font(Style{})
		const n = 300
		paintPage(s, f, 0, n)
		if s.rooms != 1 || s.Full() || e.drawn != n {
			t.Errorf("color %v: %d retries, full %v, %d engine calls for %d glyphs", color, s.rooms, s.Full(), e.drawn, n)
		}
		a := s.MaskAtlas
		if color {
			a = s.ColorAtlas
		}
		for id := range uint32(n) {
			g := s.Glyph(f, id, 1, 0, 0, false, true)
			if !g.OK || g.Colored != color {
				t.Fatalf("color %v: glyph %d = %+v", color, id, g)
			}
			for y := range 20 {
				start := ((int(g.Y)+y)*a.W + int(g.X)) * a.BPP
				for x, p := range a.Pix[start : start+20*a.BPP] {
					if p != byte(int(id)+y*20*a.BPP+x) {
						t.Fatalf("color %v: glyph %d lost its pixels", color, id)
					}
				}
			}
		}
	}
}

func TestAtlasRetryBudget(t *testing.T) {
	t.Parallel()
	for _, color := range []bool{false, true} {
		s := newSystem()
		e := &squareEngine{color: color}
		s.eng = e
		f := e.font(Style{})
		s.BeginFrame()
		const n = 1400
		for id := range uint32(n) {
			s.Glyph(f, id, 1, 0, 0, false, true)
		}
		size := 20 * 20
		if color {
			size *= 4
		}
		kept := min(1024, (512<<10)/size)
		missed := len(s.outGlyphs)
		if missed <= kept || len(s.retryGlyphs) != kept || s.retryBytes != kept*size {
			t.Fatalf("color %v: kept %d of %d misses, %d bytes", color, len(s.retryGlyphs), missed, s.retryBytes)
		}
		s.MakeRoom()
		for id := range uint32(n) {
			if !s.Glyph(f, id, 1, 0, 0, false, true).OK {
				t.Fatalf("glyph %d still missing", id)
			}
		}
		if e.drawn != n+missed-kept {
			t.Errorf("color %v: drew %d glyphs, want %d", color, e.drawn, n+missed-kept)
		}
		s.EndFrame()
		if s.retryGlyphs != nil || s.retryBytes != 0 {
			t.Fatal("retry storage survived EndFrame")
		}
	}
}

func TestAtlasRetryAbandoned(t *testing.T) {
	t.Parallel()
	s := newSystem()
	e := &squareEngine{color: true}
	s.eng = e
	f := e.font(Style{})
	s.BeginFrame()
	s.Glyph(f, 0, 1, 0, 0, false, true)
	s.Glyph(f, 1, 1, 0, 0, false, true)
	if len(s.retryGlyphs) != 1 {
		t.Fatal("expected one glyph left out")
	}
	s.EndFrame() // no repaint
	s.BeginFrame()
	s.Glyph(f, 1, 1, 0, 0, false, true)
	if e.drawn != 3 {
		t.Fatal("used a bitmap from an abandoned frame")
	}
	s.EndFrame()
}
