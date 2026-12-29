//go:build linux && !android && (amd64 || arm64 || loong64)

package gl

import (
	"fmt"
	"testing"

	"github.com/egoist/mygo/internal/gpu"
	"github.com/egoist/mygo/internal/gpu/gputest"
	"github.com/egoist/mygo/internal/scene"
)

// stretchLayerScene builds a scene matching Android's overscroll stretch layer:
// a sub-rectangle of a larger canvas texture (padded to layerStep multiples)
// stretched with a non-uniform scale inside a scroll view clip.
func stretchLayerScene(clipRadii [4]float32, nestedMask bool, borderPx float32, tint scene.Color, opacity float32) *scene.Scene {
	const (
		fw, fh = 320, 480
		vw, vh = 246, 420 // padded canvas is 256×448, leaving transparent padding
		cw, ch = 256, 448
		x0, y0 = 20, 30
	)
	canvas := scene.NewCanvas(cw, ch)
	cs := canvas.Scene
	cs.Reset(cw, ch, scene.Color{})
	cs.Ops = []scene.Op{
		{Kind: scene.OpFill, Rect: scene.Rect{W: vw, H: vh}, Color: scene.Color{R: 242, G: 244, B: 248, A: 255}},
		{Kind: scene.OpFill, Rect: scene.Rect{X: 12, Y: 16, W: vw - 24, H: 84}, Radii: scene.Uniform(14), Color: scene.Color{R: 52, G: 112, B: 224, A: 255}},
		{Kind: scene.OpFill, Rect: scene.Rect{X: 12, Y: 116, W: vw - 24, H: 84}, Radii: scene.Uniform(14), Color: scene.Color{R: 228, G: 92, B: 68, A: 255}},
		{Kind: scene.OpFill, Rect: scene.Rect{X: 12, Y: 216, W: vw - 24, H: 180}, Radii: scene.Uniform(14), Color: scene.Color{R: 46, G: 168, B: 112, A: 255}},
	}
	canvas.Changed()

	// Stretch around the box top-left (box is inset by -borderPx from inner).
	px, py := float32(x0)-borderPx, float32(y0)-borderPx
	m := scene.Translation(px, py).Mul(scene.Scaling(1, 1.09)).Mul(scene.Translation(-px, -py))

	s := &scene.Scene{Width: fw, Height: fh, Clear: scene.Color{R: 24, G: 26, B: 30, A: 255}, Canvases: []*scene.Image{canvas}, Images: []*scene.Image{canvas}}
	if nestedMask {
		s.Ops = append(s.Ops, scene.Op{Kind: scene.OpPushClip, Rect: scene.Rect{X: x0 - 4, Y: y0 - 4, W: vw + 8, H: vh + 8}, Radii: scene.Uniform(22)})
	}
	s.Ops = append(s.Ops,
		scene.Op{Kind: scene.OpPushClip, Rect: scene.Rect{X: x0, Y: y0, W: vw, H: vh}, Radii: clipRadii},
		scene.Op{
			Kind:      scene.OpImage,
			Rect:      scene.Rect{X: x0, Y: y0, W: vw, H: vh},
			ImageIdx:  1,
			Src:       scene.Rect{W: vw, H: vh},
			Color:     tint,
			Opacity:   opacity,
			Transform: m,
		},
		scene.Op{Kind: scene.OpPopClip},
	)
	if nestedMask {
		s.Ops = append(s.Ops, scene.Op{Kind: scene.OpPopClip})
	}
	return s
}

// transformedImagesScene exercises affine transformed OpImage variants:
// subpixel translation (slide layer), rotation + rounded corners, grayscale,
// negative scale (flipped), and mode-2 local-hard-clip over a masked parent.
func transformedImagesScene() *scene.Scene {
	const w, h = 64, 48
	pix := make([]byte, w*h*4)
	for y := range h {
		for x := range w {
			o := (y*w + x) * 4
			pix[o] = byte(x * 4)
			pix[o+1] = byte(y * 5)
			pix[o+2] = byte((x + y) * 2)
			pix[o+3] = 255
		}
	}
	img := scene.NewImageRGBA(w, h, pix)
	rot := scene.Translation(220, 80).Mul(scene.Rotation(18)).Mul(scene.Scaling(1.3, 0.9)).Mul(scene.Translation(-32, -24))
	flip := scene.Translation(40, 200).Mul(scene.Scaling(-1.5, 1.5)).Mul(scene.Translation(-40, -200))
	subpix := scene.Translation(12.35, 6.7)
	mode2M := scene.Translation(180, 170).Mul(scene.Scaling(1.2, 1.15))

	return &scene.Scene{
		Width:  360,
		Height: 280,
		Clear:  scene.Color{R: 20, G: 22, B: 26, A: 255},
		Images: []*scene.Image{img},
		Ops: []scene.Op{
			// Subpixel-translated image (like a router slide layer).
			{Kind: scene.OpImage, Rect: scene.Rect{X: 10, Y: 10, W: 90, H: 70}, ImageIdx: 1, Src: scene.Rect{W: w, H: h}, Transform: subpix},
			// Rotated, scaled, rounded, tinted, semi-transparent image.
			{Kind: scene.OpImage, Rect: scene.Rect{W: 96, H: 72}, Radii: scene.Uniform(12), ImageIdx: 1, Src: scene.Rect{W: w, H: h}, Color: scene.Color{R: 220, G: 240, B: 255, A: 230}, Opacity: 0.85, Transform: rot},
			// Grayscale scaled image inside rounded clip.
			{Kind: scene.OpPushClip, Rect: scene.Rect{X: 16, Y: 110, W: 110, H: 76}, Radii: scene.Uniform(14)},
			{Kind: scene.OpImage, Rect: scene.Rect{X: 16, Y: 110, W: 110, H: 76}, ImageIdx: 1, Src: scene.Rect{W: w, H: h}, Grayscale: true, Transform: scene.Translation(16, 110).Mul(scene.Scaling(1.15, 1.1)).Mul(scene.Translation(-16, -110))},
			{Kind: scene.OpPopClip},
			// Negatively scaled (flipped) image covering its square clip (exercises blit with flip).
			{Kind: scene.OpPushClip, Rect: scene.Rect{X: 40, Y: 200, W: 60, H: 40}},
			{Kind: scene.OpImage, Rect: scene.Rect{X: -40, Y: 200, W: 80, H: 40}, ImageIdx: 1, Src: scene.Rect{W: w, H: h}, Transform: flip},
			{Kind: scene.OpPopClip},
			// Mode-2 clip (local hard clip inside rounded parent mask) on transformed image.
			{Kind: scene.OpPushClip, Rect: scene.Rect{X: 160, Y: 150, W: 160, H: 100}, Radii: scene.Uniform(20)},
			{Kind: scene.OpPushClip, Rect: scene.Rect{X: 0, Y: 0, W: 90, H: 60}, Transform: mode2M},
			{Kind: scene.OpImage, Rect: scene.Rect{X: -10, Y: -10, W: 110, H: 80}, ImageIdx: 1, Src: scene.Rect{W: w, H: h}, Transform: mode2M},
			{Kind: scene.OpPopClip},
			{Kind: scene.OpPopClip},
		},
	}
}

// classIdentityCases are the scenes the specialized class shaders and opaque
// cores must draw identically to the general shader.
func classIdentityCases() []gputest.CullCase {
	cases := []gputest.CullCase{
		{Name: "opaque scene", Scene: gputest.OpaqueScene(900, 700)},
		{Name: "odd opaque scene", Scene: gputest.OpaqueScene(2049, 1031)},
		{Name: "odd window fills", Scene: gputest.FillScene(2049, 1031)},
		{Name: "reference scene", Scene: gputest.Scene()},
		{Name: "transformed scene", Scene: gputest.TransformedScene()},
		{Name: "perspective scene", Scene: gputest.PerspectiveScene()},
		{Name: "axis clip scene", Scene: gputest.AxisClipScene()},
		{Name: "continuous scene", Scene: gputest.ContinuousScene()},
		{Name: "card", Scene: gputest.BorderedCardScene(false)},
		{Name: "pixelated sprites", Scene: gputest.SpriteScene(320, 240, 1.5, 2, 30)},
		{Name: "boxes", Scene: gputest.BoxesScene(640, 400, 120, false)},
		{Name: "translated boxes", Scene: gputest.BoxesScene(640, 400, 120, true)},
		{Name: "rows", Scene: gputest.RowsScene(640, 400, 30)},
		{Name: "video", Scene: gputest.VideoScene()},
		{Name: "stretch layer square", Scene: stretchLayerScene([4]float32{}, false, 0, scene.Color{}, 1)},
		{Name: "stretch layer rounded", Scene: stretchLayerScene(scene.Uniform(18), false, 0, scene.Color{}, 1)},
		{Name: "stretch layer masked", Scene: stretchLayerScene(scene.Uniform(18), true, 0, scene.Color{}, 1)},
		{Name: "stretch layer tinted", Scene: stretchLayerScene([4]float32{}, false, 0, scene.Color{R: 230, G: 210, B: 255, A: 220}, 0.8)},
		{Name: "stretch layer bordered", Scene: stretchLayerScene([4]float32{}, false, 4, scene.Color{}, 1)},
		{Name: "transformed images", Scene: transformedImagesScene()},
	}
	cases = append(cases, gputest.CullCases()...)
	for _, c := range gputest.RingCases() {
		cases = append(cases, gputest.CullCase{Name: "ring " + c.Name, Scene: c.Scene})
	}
	for i, c := range gputest.ShadowCases() {
		cases = append(cases, gputest.CullCase{Name: fmt.Sprint("shadow case ", i), Scene: gputest.ShadowPanelScene(c)})
	}
	for _, c := range gputest.MaskedCases() {
		cases = append(cases, gputest.CullCase{Name: c.Name, Scene: c.Scene})
	}
	return cases
}

// diffStats returns how many bytes of a differ from b, by how much at most,
// and the pixels (x, y) and channels of the first few.
func diffStats(a, b []byte, width int) (n, most int, at []string) {
	for i := range a {
		d := int(a[i]) - int(b[i])
		if d == 0 {
			continue
		}
		n++
		most = max(most, d, -d)
		if len(at) < 4 {
			px := i / 4
			at = append(at, fmt.Sprintf("(%d,%d)c%d %d/%d", px%width, px/width, i%4, a[i], b[i]))
		}
	}
	return
}

// TestClassesDrawTheSamePixels draws every scene with specialized class
// shaders (joined, apart, and with opaque cores disabled) and requires the
// same pixels as the general shader, under both OpenGL 3.3 and OpenGL ES 3.0.
func TestClassesDrawTheSamePixels(t *testing.T) {
	cases := classIdentityCases()
	for _, api := range apis {
		t.Run(api.name, func(t *testing.T) {
			var seen [gpu.NumClasses]int
			opaqueCores := 0
			var seenBlit, seenBlitClip, seenXFImage bool
			for _, c := range cases {
				read := offscreen(t, api.es, c.Scene.Width, c.Scene.Height)
				r, err := New()
				if err != nil {
					t.Fatal(err)
				}
				exact := r.Software()
				r.b.NoClasses, r.b.Opaque = true, false
				if err := r.Render(c.Scene); err != nil {
					r.Release()
					t.Fatalf("%s general: %v", c.Name, err)
				}
				general := append([]byte(nil), read()...)

				variants := []struct {
					name   string
					opaque bool
					noJoin bool
				}{
					{"joined", true, false},
					{"apart", true, true},
					{"blended", false, false},
				}
				for _, v := range variants {
					r.b.NoClasses, r.b.Opaque, r.b.NoJoin = false, v.opaque, v.noJoin
					if err := r.Render(c.Scene); err != nil {
						r.Release()
						t.Fatalf("%s %s: %v", c.Name, v.name, err)
					}
					if v.name == "apart" {
						opaqueCores += r.b.OpaqueCores
						for _, bt := range r.b.Batches {
							if bt.Effect == nil {
								seen[bt.Class]++
							}
						}
					}
					pix := read()
					// Transformed BLIT_CLIP and XF_IMAGE interpolate frame coordinates
					// in the vertex shader and omit fwidth/frameOf, so Mesa's LLVM
					// compiler can round an exact .5 tie 1/255 apart from shader.glsl.
					strict := exact && r.xfImage == nil && r.blitClip == nil
					if n, most, at := diffStats(pix, general, c.Scene.Width); n != 0 && (strict || most > 1) {
						t.Errorf("%s, %s: %d bytes differ from the general shader's, by %d at most, at %v", c.Name, v.name, n, most, at)
					}
				}
				for cl, p := range r.classes {
					if p != nil && p.program == 0 {
						t.Errorf("%s: class shader %#x failed to compile", c.Name, cl)
					}
				}
				for _, p := range []*classProgram{r.opaque, r.blit, r.blitClip, r.xfImage} {
					if p != nil && p.program == 0 {
						t.Errorf("%s: specialized shader failed to compile", c.Name)
					}
				}
				if r.blit != nil && r.blit.program != 0 {
					seenBlit = true
				}
				if r.blitClip != nil && r.blitClip.program != 0 {
					seenBlitClip = true
				}
				if r.xfImage != nil && r.xfImage.program != 0 {
					seenXFImage = true
				}
				r.Release()
			}
			for cl := gpu.ClassPlain; cl < gpu.NumClasses; cl++ {
				if seen[cl] == 0 {
					t.Errorf("class %d was never exercised", cl)
				}
			}
			if opaqueCores == 0 {
				t.Error("no opaque cores were drawn")
			}
			if !seenBlit || !seenBlitClip || !seenXFImage {
				t.Errorf("specialized image shaders not all exercised: blit=%v blitClip=%v xfImage=%v", seenBlit, seenBlitClip, seenXFImage)
			}
		})
	}
}

// TestSpecializedImagesMatchCPU verifies that the BLIT, BLIT_CLIP, and XF_IMAGE
// shaders match the CPU reference renderer on stretch layers and affine
// transformed images under both OpenGL 3.3 and OpenGL ES 3.0.
func TestSpecializedImagesMatchCPU(t *testing.T) {
	scenes := []struct {
		name  string
		scene *scene.Scene
	}{
		{"stretch-square", stretchLayerScene([4]float32{}, false, 0, scene.Color{}, 1)},
		{"stretch-rounded", stretchLayerScene(scene.Uniform(18), false, 0, scene.Color{}, 1)},
		{"stretch-masked", stretchLayerScene(scene.Uniform(18), true, 0, scene.Color{}, 1)},
		{"stretch-tinted", stretchLayerScene([4]float32{}, false, 0, scene.Color{R: 230, G: 210, B: 255, A: 220}, 0.8)},
		{"stretch-bordered", stretchLayerScene([4]float32{}, false, 4, scene.Color{}, 1)},
		{"transformed-images", transformedImagesScene()},
	}
	for _, api := range apis {
		t.Run(api.name, func(t *testing.T) {
			for _, tc := range scenes {
				read := offscreen(t, api.es, tc.scene.Width, tc.scene.Height)
				r, err := New()
				if err != nil {
					t.Fatal(err)
				}
				if err := r.Render(tc.scene); err != nil {
					r.Release()
					t.Fatalf("%s: %v", tc.name, err)
				}
				gputest.Compare(t, "gl-"+tc.name, read(), tc.scene.Width*4, tc.scene)
				r.Release()
			}
		})
	}
}

// TestClassPrograms checks program selection, normalization, blending modes,
// and that every normalized class subset compiles and links cleanly under
// OpenGL 3.3 and OpenGL ES 3.0 (both with and without dual-source blending).
func TestClassPrograms(t *testing.T) {
	for _, api := range apis {
		t.Run(api.name, func(t *testing.T) {
			_ = offscreen(t, api.es, 16, 16)
			r, err := New()
			if err != nil {
				t.Fatal(err)
			}
			defer r.Release()

			// Opaque core selects the 1-line solid shader with blending off.
			prog, _, _, _, blend := r.batchProgram(&r.b, &gpu.Batch{Class: gpu.ClassPlain, Opaque: true})
			if r.opaque == nil || prog == 0 || prog != r.opaque.program || blend != blendNone {
				t.Fatalf("opaque plain batch: prog=%d opaque=%v blend=%v", prog, r.opaque, blend)
			}

			// Plain fill uses its specialized shader with single-source blending.
			plainProg, _, _, _, blend := r.batchProgram(&r.b, &gpu.Batch{Class: gpu.ClassPlain})
			if plainProg == 0 || plainProg == r.program || blend != blendOver {
				t.Fatalf("plain batch: prog=%d general=%d blend=%v", plainProg, r.program, blend)
			}
			if _, _, _, _, blend := r.batchProgram(&r.b, &gpu.Batch{Class: gpu.ClassPlain, Hole: true}); blend != blendHole {
				t.Fatalf("plain hole batch: blend=%v, want blendHole", blend)
			}

			// Subpixel uses dual-source blending when the context supports it.
			subProg, _, _, _, blend := r.batchProgram(&r.b, &gpu.Batch{Class: gpu.ClassSubpixel})
			wantSub := blendOver
			if r.dual {
				wantSub = blendOverDual
			}
			if subProg == 0 || subProg == r.program || blend != wantSub {
				t.Fatalf("subpixel batch: prog=%d general=%d blend=%v want=%v", subProg, r.program, blend, wantSub)
			}

			// General class uses the general program.
			genProg, _, _, _, blend := r.batchProgram(&r.b, &gpu.Batch{Class: gpu.ClassGeneral})
			wantGen := blendOver
			if r.dual {
				wantGen = blendOverDual
			}
			if genProg != r.program || blend != wantGen {
				t.Fatalf("general batch: prog=%d general=%d blend=%v want=%v", genProg, r.program, blend, wantGen)
			}

			// Plain|Fill normalizes to Fill.
			fillProg, _, _, _, _ := r.batchProgram(&r.b, &gpu.Batch{Class: gpu.ClassFill})
			bothProg, _, _, _, _ := r.batchProgram(&r.b, &gpu.Batch{Joined: 1<<gpu.ClassPlain | 1<<gpu.ClassFill})
			if fillProg == 0 || fillProg == r.program || bothProg != fillProg {
				t.Fatalf("Plain|Fill did not share Fill program: fill=%d both=%d general=%d", fillProg, bothProg, r.program)
			}

			// Specialized image programs select the leanest exact path and
			// fall back to general for perspective, pixelated, YUV, or NoClasses.
			sc := gpu.Scissor{Left: 0, Top: 0, Right: 200, Bottom: 400}
			baseImg := gpu.Instance{
				Rect:       [4]float32{0, 0, 200, 400},
				Color:      [4]float32{1, 1, 1, 1},
				UV:         [4]float32{0, 0, 1, 1},
				Clip:       [4]float32{0, 0, 200, 400},
				Params:     [4]float32{4, 0, 0, 1},
				Transform0: [4]float32{1, 0, 0, 1},
				Transform1: [4]float32{0, 1.08, 0, 0},
			}
			imgBatch := gpu.Batch{Start: 0, Count: 1, Scissor: sc, Image: uintptr(r.empty), Class: gpu.ClassGeneral}
			r.b.Instances = []gpu.Instance{baseImg}
			blitProg, _, _, _, blend := r.batchProgram(&r.b, &imgBatch)
			if r.blit == nil || blitProg == 0 || blitProg != r.blit.program || blend != blendOver {
				t.Fatalf("stretch blit batch: prog=%d blit=%v blend=%v", blitProg, r.blit, blend)
			}
			// Rounded clip routes to BLIT_CLIP.
			roundedImg := baseImg
			roundedImg.ClipRadii = [4]float32{12, 12, 12, 12}
			r.b.Instances = []gpu.Instance{roundedImg}
			blitClipProg, _, _, _, blend := r.batchProgram(&r.b, &imgBatch)
			if r.blitClip == nil || blitClipProg == 0 || blitClipProg != r.blitClip.program || blend != blendOver {
				t.Fatalf("rounded-clip stretch batch: prog=%d blitClip=%v blend=%v", blitClipProg, r.blitClip, blend)
			}
			// Rotated or partial-scissor transformed image routes to XF_IMAGE.
			rotImg := baseImg
			rotImg.Transform0 = [4]float32{0.9, -0.4, 10, 1}
			rotImg.Transform1 = [4]float32{0.4, 0.9, 10, 0}
			r.b.Instances = []gpu.Instance{rotImg}
			xfProg, _, _, _, blend := r.batchProgram(&r.b, &imgBatch)
			if r.xfImage == nil || xfProg == 0 || xfProg != r.xfImage.program || blend != blendOver {
				t.Fatalf("rotated image batch: prog=%d xfImage=%v blend=%v", xfProg, r.xfImage, blend)
			}
			// Perspective, pixelated transformed, and NoClasses fall back to general.
			perspImg := baseImg
			perspImg.Transform2 = [4]float32{0.001, 0, 0, 0}
			r.b.Instances = []gpu.Instance{perspImg}
			if p, _, _, _, _ := r.batchProgram(&r.b, &imgBatch); p != r.program {
				t.Fatalf("perspective image used prog=%d, want general %d", p, r.program)
			}
			pixImg := baseImg
			pixImg.Params[2] = 1
			r.b.Instances = []gpu.Instance{pixImg}
			if p, _, _, _, _ := r.batchProgram(&r.b, &imgBatch); p != r.program {
				t.Fatalf("pixelated transformed image used prog=%d, want general %d", p, r.program)
			}
			r.b.Instances = []gpu.Instance{baseImg}
			r.b.NoClasses = true
			if p, _, _, _, _ := r.batchProgram(&r.b, &imgBatch); p != r.program {
				t.Fatalf("NoClasses image used prog=%d, want general %d", p, r.program)
			}
			r.b.NoClasses = false
			r.b.Instances = nil

			// Every normalized non-empty subset of the 6 non-general classes
			// compiles and links cleanly.
			compiled := 0
			for cl := uint32(2); cl < 1<<gpu.NumClasses; cl += 2 {
				if normalizeClasses(cl) != cl {
					continue
				}
				p := r.classProgramFor(cl)
				if p.program == 0 {
					t.Errorf("class mask %#x failed to compile/link", cl)
				}
				compiled++
			}
			if compiled != 47 {
				t.Errorf("compiled %d normalized class subsets, want 47", compiled)
			}

			// Also verify GLES without dual-source blending compiles Subpixel cleanly.
			if api.es && r.dual {
				r2, err := New()
				if err != nil {
					t.Fatal(err)
				}
				defer r2.Release()
				r2.dual = false
				r2.header = r2.headerPlain
				p := r2.classProgramFor(1 << gpu.ClassSubpixel)
				if p.program == 0 || p.dual {
					t.Fatalf("non-dual GLES subpixel program: %+v", p)
				}
			}
		})
	}
}
