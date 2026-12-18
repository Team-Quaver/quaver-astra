//go:build linux && !android && (amd64 || arm64 || loong64)

package gl

import (
	"fmt"
	"testing"

	"github.com/egoist/mygo/internal/gpu"
	"github.com/egoist/mygo/internal/gpu/gputest"
)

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
					if n, most, at := diffStats(pix, general, c.Scene.Width); n != 0 && (exact || most > 1) {
						t.Errorf("%s, %s: %d bytes differ from the general shader's, by %d at most, at %v", c.Name, v.name, n, most, at)
					}
				}
				for cl, p := range r.classes {
					if p != nil && p.program == 0 {
						t.Errorf("%s: class shader %#x failed to compile", c.Name, cl)
					}
				}
				if r.opaque != nil && r.opaque.program == 0 {
					t.Errorf("%s: opaque shader failed to compile", c.Name)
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
			prog, _, _, _, blend := r.batchProgram(&gpu.Batch{Class: gpu.ClassPlain, Opaque: true})
			if r.opaque == nil || prog == 0 || prog != r.opaque.program || blend != blendNone {
				t.Fatalf("opaque plain batch: prog=%d opaque=%v blend=%v", prog, r.opaque, blend)
			}

			// Plain fill uses its specialized shader with single-source blending.
			plainProg, _, _, _, blend := r.batchProgram(&gpu.Batch{Class: gpu.ClassPlain})
			if plainProg == 0 || plainProg == r.program || blend != blendOver {
				t.Fatalf("plain batch: prog=%d general=%d blend=%v", plainProg, r.program, blend)
			}
			if _, _, _, _, blend := r.batchProgram(&gpu.Batch{Class: gpu.ClassPlain, Hole: true}); blend != blendHole {
				t.Fatalf("plain hole batch: blend=%v, want blendHole", blend)
			}

			// Subpixel uses dual-source blending when the context supports it.
			subProg, _, _, _, blend := r.batchProgram(&gpu.Batch{Class: gpu.ClassSubpixel})
			wantSub := blendOver
			if r.dual {
				wantSub = blendOverDual
			}
			if subProg == 0 || subProg == r.program || blend != wantSub {
				t.Fatalf("subpixel batch: prog=%d general=%d blend=%v want=%v", subProg, r.program, blend, wantSub)
			}

			// General class uses the general program.
			genProg, _, _, _, blend := r.batchProgram(&gpu.Batch{Class: gpu.ClassGeneral})
			wantGen := blendOver
			if r.dual {
				wantGen = blendOverDual
			}
			if genProg != r.program || blend != wantGen {
				t.Fatalf("general batch: prog=%d general=%d blend=%v want=%v", genProg, r.program, blend, wantGen)
			}

			// Plain|Fill normalizes to Fill.
			fillProg, _, _, _, _ := r.batchProgram(&gpu.Batch{Class: gpu.ClassFill})
			bothProg, _, _, _, _ := r.batchProgram(&gpu.Batch{Joined: 1<<gpu.ClassPlain | 1<<gpu.ClassFill})
			if fillProg == 0 || fillProg == r.program || bothProg != fillProg {
				t.Fatalf("Plain|Fill did not share Fill program: fill=%d both=%d general=%d", fillProg, bothProg, r.program)
			}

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
