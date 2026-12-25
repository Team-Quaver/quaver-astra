package scene

import (
	"image"
	"math/rand/v2"
	"runtime"
	"testing"
	"weak"
)

func TestAtlasSwitchSource(t *testing.T) {
	a, b := NewAtlas(1, 16, 16), NewAtlas(1, 16, 16)
	a.Put(0, 0, 1, 1, []byte{255}, 1)
	b.Put(0, 0, 1, 1, []byte{1}, 1)
	if _, full := b.Changes(a.Generation(), a.Version()); !full {
		t.Error("switching atlases at the same version needs a full upload")
	}
	a.Reset()
	if _, full := b.Changes(a.Generation(), a.Version()); !full {
		t.Error("a reset atlas must not take another atlas's generation")
	}
}

func TestAtlasZones(t *testing.T) {
	a := NewAtlas(1, 128, 128)
	lx, ly, ok := a.Alloc(10, 10)
	if !ok || lx != 0 || ly != 0 {
		t.Fatalf("lasting at %d,%d %v", lx, ly, ok)
	}
	tx, ty, ok := a.AllocTransient(10, 10)
	if !ok || tx != 0 || ty != 128-12 { // shelves round up to 4 rows
		t.Fatalf("transient at %d,%d %v", tx, ty, ok)
	}
	// The zones share the rows between them and never overlap.
	var lasting, transient []image.Rectangle
	for {
		x, y, ok := a.Alloc(20, 20)
		if !ok {
			break
		}
		lasting = append(lasting, image.Rect(x, y, x+21, y+21))
		x, y, ok = a.AllocTransient(20, 20)
		if !ok {
			break
		}
		transient = append(transient, image.Rect(x, y, x+21, y+21))
	}
	if len(lasting) == 0 || len(transient) == 0 {
		t.Fatalf("%d lasting, %d transient", len(lasting), len(transient))
	}
	for _, l := range lasting {
		for _, r := range transient {
			if l.Overlaps(r) {
				t.Fatalf("%v overlaps %v", l, r)
			}
		}
	}
	a.ResetTransient()
	if x, y, ok := a.AllocTransient(10, 10); !ok || x != tx || y != ty {
		t.Errorf("after ResetTransient at %d,%d %v, want %d,%d", x, y, ok, tx, ty)
	}
}

func TestAtlasPutClearsPadding(t *testing.T) {
	a := NewAtlas(1, 16, 16)
	x, y, _ := a.AllocTransient(3, 3)
	a.Put(x, y, 3, 3, []byte{9, 9, 9, 9, 9, 9, 9, 9, 9}, 3)
	a.ResetTransient()
	x, y, _ = a.AllocTransient(2, 2)
	a.Put(x, y, 2, 2, []byte{1, 1, 1, 1}, 2)
	for j := range 3 {
		for i := range 3 {
			want := byte(0)
			if i < 2 && j < 2 {
				want = 1
			}
			if got := a.Pix[(y+j)*a.W+x+i]; got != want {
				t.Errorf("pixel %d,%d is %d, want %d", i, j, got, want)
			}
		}
	}
	rects, full := a.Changes(a.Generation(), a.Version()-1)
	if full || len(rects) != 1 || rects[0] != image.Rect(x, y, x+3, y+3) {
		t.Errorf("changes %v %v", rects, full)
	}
}

func TestAtlasRepackAndGrow(t *testing.T) {
	a := NewAtlas(1, 64, 64)
	var rects []image.Rectangle
	for i := range 6 {
		w, h := 4+i, 6-i/2
		x, y, ok := a.Alloc(w, h)
		if !ok {
			t.Fatal("full")
		}
		pix := make([]byte, w*h)
		for k := range pix {
			pix[k] = byte(10*i + k%7)
		}
		a.Put(x, y, w, h, pix, w)
		rects = append(rects, image.Rect(x, y, x+w, y+h))
	}
	kept := []image.Rectangle{rects[1], rects[4], rects[5]}
	want := make([][]byte, len(kept))
	for i, r := range kept {
		for y := r.Min.Y; y < r.Max.Y; y++ {
			want[i] = append(want[i], a.Pix[y*a.W+r.Min.X:y*a.W+r.Max.X]...)
		}
	}
	check := func(what string, pos []image.Point) {
		t.Helper()
		for i, r := range kept {
			var got []byte
			for y := pos[i].Y; y < pos[i].Y+r.Dy(); y++ {
				got = append(got, a.Pix[y*a.W+pos[i].X:y*a.W+pos[i].X+r.Dx()]...)
			}
			if string(got) != string(want[i]) {
				t.Errorf("%s: rectangle %d holds %v, want %v", what, i, got, want[i])
			}
		}
	}
	var pos []image.Point
	for _, side := range []int{64, 32} {
		gen := a.Generation()
		var ok bool
		pos, ok = a.Repack(kept, side, side)
		if !ok || a.Generation() == gen || a.W != side || a.H != side || cap(a.Pix) != side*side {
			t.Fatalf("Repack: %v, generation %d, %d×%d, %d bytes", ok, a.Generation(), a.W, a.H, cap(a.Pix))
		}
		check("repacked", pos)
		for i, p := range pos {
			kept[i] = kept[i].Add(p.Sub(kept[i].Min))
		}
	}
	if _, y, ok := a.AllocTransient(4, 4); !ok || y+4 >= a.H {
		t.Errorf("transient shelf after shrinking at %d, ok %v", y, ok)
	}
	if _, ok := a.Repack(kept, 8, 8); ok {
		t.Error("Repack placed a rectangle wider than the smaller atlas")
	}
	check("after a failed repack", pos)
	if !a.Grow() || a.W != 64 || a.H != 64 {
		t.Fatalf("Grow: %dx%d", a.W, a.H)
	}
	check("grown", pos)
	if _, _, ok := a.Alloc(40, 40); !ok {
		t.Error("no room after growing")
	}
}

func TestAtlasResetToShrinksAndInvalidates(t *testing.T) {
	a := NewAtlas(4, 1, 1)
	for a.W < 256 {
		a.Grow()
	}
	x, y, ok := a.Alloc(8, 8)
	if !ok {
		t.Fatal("cannot allocate in grown atlas")
	}
	a.Put(x, y, 1, 1, []byte{1, 2, 3, 4}, 4)
	oldGen, oldVer := a.Generation(), a.Version()
	oldPix := weak.Make(&a.Pix[0])

	a.ResetTo(1, 1)
	runtime.GC()
	if oldPix.Value() != nil {
		t.Error("ResetTo retained the larger pixel buffer")
	}
	if a.W != 1 || a.H != 1 || len(a.Pix) != 4 {
		t.Fatalf("size %dx%d (%d bytes), want 1x1 (4 bytes)", a.W, a.H, len(a.Pix))
	}
	if a.Generation() == oldGen {
		t.Error("ResetTo did not advance the generation")
	}
	if a.Version() <= oldVer {
		t.Errorf("version %d did not advance past %d", a.Version(), oldVer)
	}
	if _, full := a.Changes(oldGen, oldVer); !full {
		t.Error("Changes did not ask for a full upload after ResetTo")
	}
	a.Grow()
	a.Grow()
	before := a.Version()
	x, y, ok = a.Alloc(2, 2)
	if !ok || x != 0 || y != 0 {
		t.Fatalf("alloc after ResetTo+Grow: %d,%d %v", x, y, ok)
	}
	a.Put(x, y, 2, 2, make([]byte, 16), 8)
	rects, full := a.Changes(a.Generation(), before)
	if full || len(rects) != 1 || rects[0] != image.Rect(0, 0, 3, 3) {
		t.Errorf("changes after Put: %v full=%v", rects, full)
	}
	runtime.KeepAlive(a)
}

func TestAtlasTallNarrowSharingAndSubShelfSplit(t *testing.T) {
	// Tall thin masks of distinct heights must fit in a single 512×512 atlas
	// in any order, in both lasting and transient zones, without wasting a
	// full-width shelf per height.
	perms := [][3]image.Point{
		{{4, 504}, {4, 379}, {4, 254}},
		{{4, 504}, {4, 254}, {4, 379}},
		{{4, 379}, {4, 504}, {4, 254}},
		{{4, 379}, {4, 254}, {4, 504}},
		{{4, 254}, {4, 504}, {4, 379}},
		{{4, 254}, {4, 379}, {4, 504}},
	}
	for _, transient := range []bool{false, true} {
		for pi, perm := range perms {
			a := NewAtlas(1, 512, 512)
			var placed []image.Rectangle
			for _, sz := range perm {
				var x, y int
				var ok bool
				if transient {
					x, y, ok = a.AllocTransient(sz.X, sz.Y)
				} else {
					x, y, ok = a.Alloc(sz.X, sz.Y)
				}
				if !ok {
					t.Fatalf("transient=%v perm %d: failed to place %v in 512×512", transient, pi, sz)
				}
				r := image.Rect(x, y, x+sz.X+1, y+sz.Y+1)
				if !r.In(image.Rect(0, 0, a.W, a.H)) {
					t.Fatalf("transient=%v perm %d: %v outside atlas", transient, pi, r)
				}
				for _, prev := range placed {
					if r.Overlaps(prev) {
						t.Fatalf("transient=%v perm %d: %v overlaps %v", transient, pi, r, prev)
					}
				}
				placed = append(placed, r)
			}
			// Short glyphs must still pack into the unused right side of the
			// tall shelf via horizontal sub-shelf splitting.
			for i := range 200 {
				var x, y int
				var ok bool
				if transient {
					x, y, ok = a.AllocTransient(16, 22)
				} else {
					x, y, ok = a.Alloc(16, 22)
				}
				if !ok {
					t.Fatalf("transient=%v perm %d: glyph %d did not fit beside tall rules", transient, pi, i)
				}
				r := image.Rect(x, y, x+17, y+23)
				for _, prev := range placed {
					if r.Overlaps(prev) {
						t.Fatalf("transient=%v perm %d: glyph %d %v overlaps %v", transient, pi, i, r, prev)
					}
				}
				placed = append(placed, r)
			}
		}
	}

	// CanPack matches Repack + Alloc + AllocTransient on both sorted and unsorted kept inputs.
	keptUnsorted := []image.Point{{16, 22}, {4, 504}, {16, 22}, {4, 379}}
	if !CanPack(512, 512, keptUnsorted, []image.Point{{4, 254}}, nil) {
		t.Error("CanPack rejected tall narrow masks + glyphs that fit in 512×512")
	}
	// Four 260-wide masks exceed 512 height even though their area is < 50% of 512×512.
	wide := []image.Point{{260, 170}, {260, 135}, {260, 105}, {260, 80}}
	if CanPack(512, 512, nil, nil, wide) {
		t.Error("CanPack accepted 4 wide masks whose shelves exceed 512 height")
	}
	if !CanPack(1024, 1024, nil, nil, wide) {
		t.Error("CanPack rejected 4 wide masks in 1024×1024")
	}

	// Medium-aspect bitmaps (50×150, pw*4 > ph) must not waste a 567-tall rule
	// shelf by entering it directly; they open appropriately sized shelves and
	// split the tall shelf's unused right side into multiple rows.
	a := NewAtlas(1, 1024, 1024)
	if _, _, ok := a.Alloc(4, 504); !ok {
		t.Fatal("failed to allocate tall rule")
	}
	fitted := 0
	for range 100 {
		if _, _, ok := a.Alloc(50, 150); ok {
			fitted++
		}
	}
	if fitted < 90 {
		t.Errorf("only %d of 100 50×150 bitmaps fit beside a 4×504 rule in 1024×1024, want >= 90", fitted)
	}
}

func TestAtlasMixedStressNoOverlap(t *testing.T) {
	type entry struct {
		r   image.Rectangle // unpadded bitmap rect
		val byte
	}
	checkAll := func(t *testing.T, a *Atlas, lasting, transient []entry) {
		t.Helper()
		bounds := image.Rect(0, 0, a.W, a.H)
		all := make([]entry, 0, len(lasting)+len(transient))
		all = append(all, lasting...)
		all = append(all, transient...)
		for i, e := range all {
			padded := image.Rect(e.r.Min.X, e.r.Min.Y, e.r.Max.X+1, e.r.Max.Y+1)
			if !padded.In(bounds) {
				t.Fatalf("entry %d %v outside %v", i, padded, bounds)
			}
			for j := i + 1; j < len(all); j++ {
				pj := image.Rect(all[j].r.Min.X, all[j].r.Min.Y, all[j].r.Max.X+1, all[j].r.Max.Y+1)
				if padded.Overlaps(pj) {
					t.Fatalf("entries %d (%v) and %d (%v) overlap", i, padded, j, pj)
				}
			}
			for y := e.r.Min.Y; y < e.r.Max.Y; y++ {
				for x := e.r.Min.X; x < e.r.Max.X; x++ {
					if got := a.Pix[y*a.W+x]; got != e.val {
						t.Fatalf("entry %d pixel (%d,%d) = %d, want %d", i, x, y, got, e.val)
					}
				}
			}
		}
	}

	rnd := rand.New(rand.NewPCG(4393, 7))
	a := NewAtlas(1, 256, 256)
	var lasting, transient []entry
	nextVal := byte(1)
	randSize := func() (int, int) {
		switch rnd.IntN(4) {
		case 0: // tall narrow
			return 1 + rnd.IntN(12), 40 + rnd.IntN(220)
		case 1: // glyph-like
			return 4 + rnd.IntN(20), 6 + rnd.IntN(24)
		case 2: // wide short
			return 40 + rnd.IntN(160), 2 + rnd.IntN(16)
		default: // square/medium
			return 16 + rnd.IntN(64), 16 + rnd.IntN(64)
		}
	}
	for step := range 400 {
		w, h := randSize()
		val := nextVal
		nextVal++
		if nextVal == 0 {
			nextVal = 1
		}
		isTrans := rnd.IntN(2) == 0
		var x, y int
		var ok bool
		if isTrans {
			x, y, ok = a.AllocTransient(w, h)
		} else {
			x, y, ok = a.Alloc(w, h)
		}
		if ok {
			pix := make([]byte, w*h)
			for i := range pix {
				pix[i] = val
			}
			a.Put(x, y, w, h, pix, w)
			e := entry{r: image.Rect(x, y, x+w, y+h), val: val}
			if isTrans {
				transient = append(transient, e)
			} else {
				lasting = append(lasting, e)
			}
		} else if step%3 == 0 && a.W < 1024 {
			a.Grow()
			transient = transient[:0]
		} else if step%3 == 1 && len(lasting) > 0 {
			// Keep half of lasting entries and repack.
			kept := lasting[:0]
			rects := make([]image.Rectangle, 0, len(lasting))
			for i, e := range lasting {
				if i%2 == 0 {
					kept = append(kept, e)
					rects = append(rects, e.r)
				}
			}
			if pos, repacked := a.Repack(rects, a.W, a.H); repacked {
				for i, p := range pos {
					kept[i].r = kept[i].r.Add(p.Sub(kept[i].r.Min))
				}
				lasting = kept
				transient = transient[:0]
			}
		} else {
			a.ResetTransient()
			transient = transient[:0]
		}
		if step%25 == 0 {
			checkAll(t, a, lasting, transient)
		}
	}
	checkAll(t, a, lasting, transient)
}

func TestOwnedAtlasWithTallNarrowMasks(t *testing.T) {
	src := NewAtlas(1, 1024, 1024)
	var s Scene
	s.MaskAtlas = src
	sizes := []image.Point{
		{4, 504}, {4, 379}, {4, 254}, {4, 200}, {4, 150}, {4, 100},
		{16, 22}, {14, 20}, {18, 24}, {12, 18},
	}
	for i, sz := range sizes {
		x, y, ok := src.Alloc(sz.X, sz.Y)
		if !ok {
			t.Fatalf("src alloc %d (%v) failed", i, sz)
		}
		pix := make([]byte, sz.X*sz.Y)
		val := byte(10 + i)
		for k := range pix {
			pix[k] = val
		}
		src.Put(x, y, sz.X, sz.Y, pix, sz.X)
		s.Glyphs = append(s.Glyphs, Glyph{U: uint16(x), V: uint16(y), UW: uint16(sz.X), VH: uint16(sz.Y)})
	}
	var owned Owned
	if !s.Own(&owned) {
		t.Fatal("Scene.Own failed")
	}
	// The five tallest narrow masks (504..150, within 4× of shelf height 567)
	// share shelf 0 instead of opening five separate full-width shelves (~1821 px).
	for i := range 5 {
		if s.Glyphs[i].V != 0 {
			t.Errorf("tall narrow mask %d (%v) placed at y=%d, want shared shelf y=0", i, sizes[i], s.Glyphs[i].V)
		}
	}
	if owned.Mask.H > 800 {
		t.Errorf("owned mask atlas grew to %dx%d; tall narrow masks should share shelves", owned.Mask.W, owned.Mask.H)
	}
	for i, g := range s.Glyphs {
		want := byte(10 + i)
		for dy := range int(g.VH) {
			for dx := range int(g.UW) {
				if got := owned.Mask.Pix[(int(g.V)+dy)*owned.Mask.W+int(g.U)+dx]; got != want {
					t.Fatalf("glyph %d pixel (%d,%d) = %d, want %d", i, dx, dy, got, want)
				}
			}
		}
	}
}
