// Package gpu turns scenes into what the GPU renderers draw: one instanced
// quad per operation, for a shader that computes rounded rectangles,
// borders, gradients, stripes, shadows and atlas coverage itself, in
// batches that share a scissor rectangle and an image. Every renderer
// (d3d11, metal, gl) draws the same instances, the way internal/raster
// draws scenes on the CPU.
//
// An effect (scene.Effect) draws with a pipeline of its own, made from
// its shader, in a batch of its own. One reading its backdrop has its
// batch start after a Backdrop step, which renderers take between
// batches: they read the backdrop's area of what they drew so far,
// average it over squares (the pass "down") into a texture, blur that
// along rows into another and along columns back (the pass "blur"),
// keeping 8 bits a channel, and bind it for the batch (the shaders'
// backdrop texture), as internal/raster computes it.
//
// The shaders write a second color for blending, the source's alpha for
// each channel: the alpha of the color for everything but subpixel
// glyphs, whose subpixels cover each channel by its own. Renderers blend
// with dual-source blending: the destination times one minus the second
// color, plus the first.
//
// A hole (scene.OpHole) is an opaque fill in a batch of its own, which
// renderers blend with none of the source: the destination times one
// minus the second color, its coverage, which leaves it transparent.
package gpu

import (
	"fmt"
	"image"
	"math"
	"slices"
	"strings"
	"sync/atomic"
	"unsafe"

	"github.com/egoist/mygo/internal/scene"
)

// GoBytes returns the Go declaration of a variable name holding b, as
// code compiled ahead of time is generated.
func GoBytes(name string, b []byte) string {
	var sb strings.Builder
	fmt.Fprintf(&sb, "var %s = []byte{", name)
	for i, c := range b {
		if i%16 == 0 {
			sb.WriteString("\n\t")
		}
		fmt.Fprintf(&sb, "0x%02x, ", c)
	}
	sb.WriteString("\n}\n")
	return sb.String()
}

// Instance is the data of one quad, in device pixels, as the shaders read
// it: thirteen float4s.
type Instance struct {
	// Rect is x, y, width, height; Radii the corners' radii (top-left,
	// top-right, bottom-right, bottom-left), negative for continuous
	// corners (scene.Corners), which only Metal's shader draws, or a
	// glyph's gamma ratios
	// (scene.TextParams); Inner those of a border's inner edge, or of the
	// box casting a shadow, or a glyph's contrast and thin boost in Inner[0]
	// and Inner[1].
	Rect, Radii, Inner [4]float32
	// Color and Color2 (a gradient's end) and Border are straight RGBA;
	// Color tints an image (white for none).
	Color, Color2, Border [4]float32
	// Grad holds a gradient's start and end points, or the stripes' unit
	// vector across them, width and period; UV the texture rectangle,
	// normalized, a fill's border widths (top, right, bottom, left), or
	// the box casting a shadow, which shows only outside it (none when
	// empty).
	//
	// An effect has its parameters (scene.EffectOp.Params) in Inner,
	// Color, Color2, Border and Grad, and in UV where its backdrop's area
	// starts in the frame and its size in texels.
	Grad, UV [4]float32
	// Clip and ClipRadii are the innermost clip, which the shader cuts.
	Clip, ClipRadii [4]float32
	// Params is the kind (0 fill, 1 shadow, 2 mask glyph, 3 color glyph, 4
	// image, 5 subpixel glyph, 6 effect); 1 for a dashed border, a
	// grayscale image or an inner shadow, whose box is in Rect and Radii
	// and the hole it leaves in UV and Inner (none when empty); the
	// shadow's sigma (0 for none), the paint (scene.Paint), 1 for an image
	// sampled at its nearest texel, or the size of the squares an effect's
	// backdrop averages; and the opacity.
	Params [4]float32
	// Transform rows map local pixels to the frame. Transform0.w enables
	// transformed antialiasing, Transform1.w selects how the clip applies: 0
	// the clip rectangle cut by the shader, 1 a cached clip mask, 2 a hard
	// clip over a masked one, and 3 none, as the builder found the clip's
	// rectangle to hold the whole quad with room for the antialiasing (see
	// markFill): the shaders then skip computing it.
	// Transform2 holds the projective row's g and h, the frame point of
	// local (x, y) being Transform0's and Transform1's dot products with
	// (x, y, 1) over g*x + h*y + 1, or g*x + h*y - 1 when Transform2.z is
	// 1 (scene.Affine.Behind): shaders interpolate in perspective.
	Transform0, Transform1, Transform2 [4]float32
}

// BackdropImage is the image of a shader of package ui/shader that holds
// its backdrop, when it reads it (internal/shader.BackdropImage):
// renderers bind their backdrop's texture in its place.
const BackdropImage = 2

// InstanceSize is the size of an Instance in bytes.
const InstanceSize = int(unsafe.Sizeof(Instance{}))

// Scissor is a scissor rectangle in device pixels, the layout of a
// Direct3D RECT.
type Scissor struct{ Left, Top, Right, Bottom int32 }

// Empty reports whether the rectangle has no pixels.
func (s Scissor) Empty() bool { return s.Right <= s.Left || s.Bottom <= s.Top }

// Batch is a run of instances that draw with the same scissor rectangle
// and image.
type Batch struct {
	Start, Count int
	Scissor      Scissor
	// Image is the renderer's texture of the batch's image, or 0, and
	// Chroma, for a video frame in NV12 (scene.SurfaceNV12), the texture of
	// its chroma, whose luma Image is: the shaders sample it as their
	// image's second plane (texture 3), and convert what they sample with
	// the matrix the instance says (ImageYUV).
	Image, Chroma uintptr
	// ClipMask is a cached nested clip texture, sampled in frame coordinates.
	ClipMask uintptr
	// Effect is the effect of the batch's one instance, drawn with a
	// pipeline of its own, and Backdrop, unless 0, 1 + the index in
	// Builder.Backdrops of its backdrop, which the renderer reads before
	// drawing it.
	Effect   *scene.Effect
	Backdrop int
	// Shader is the effect's op, for a shader's (Effect.Shader), and
	// Textures the renderer's textures of its images, 0 for none.
	Shader   *scene.EffectOp
	Textures [4]uintptr
	// Uniforms are the words of the shader's uniforms the batch draws
	// with: the op's, or its wide ones for a wide gamut (Wide).
	Uniforms []uint32
	// Hole tells that the batch's instances make their shapes transparent
	// (scene.OpHole): renderers blend them with a source factor of zero.
	Hole bool
	// Opaque tells that every fragment the batch's instances draw within
	// its scissor rectangle is opaque, with coverage exactly 1 (the cores of
	// opaque fills, see addOpaque): renderers may draw it without blending,
	// which writes the same bytes, and which lets a tile-based GPU
	// discard whatever it drew under them before shading it.
	Opaque bool
	// Class is the paths of the shader that the batch's instances need
	// (see Class), and Continuous whether any of them has continuous
	// corners, in its shape or in the clip the shader cuts; renderers that do
	// not specialize their shader ignore them.
	Class      Class
	Continuous bool
	// Joined, for a batch of ClassGeneral that joined small batches of
	// other classes (see joinLast), has a bit (1 << Class) for each
	// class among them: a renderer may draw it with a shader holding
	// only their paths, which draws the same pixels. 0 is every path.
	Joined uint32
}

// Class says which paths of the fragment shader a batch's instances take.
// Renderers specialize their shader for it (Metal's function constants, a
// #define of GLSL, a macro of HLSL): the general shader holds the code of
// every path, and registers for the heaviest, so the plain fills most of a
// window is made of ran at a fraction of the speed it has without the rest.
// A batch holds instances of one class.
type Class uint8

const (
	// ClassGeneral is the whole shader; transformed instances, effects and
	// anything else use it.
	ClassGeneral Class = iota
	// ClassPlain is fills that are solid, at opacity 1, without a border, not
	// transformed.
	ClassPlain
	// ClassFill is the other fills (gradients, stripes, borders, dashes), not
	// transformed.
	ClassFill
	// ClassShadow is shadows, ClassGlyph solid mask glyphs, ClassSubpixel
	// solid subpixel glyphs and ClassImage images and color glyphs, not
	// transformed.
	ClassShadow
	ClassGlyph
	ClassSubpixel
	ClassImage
	// NumClasses is how many classes there are.
	NumClasses
)

// classOf returns the class of an instance prepared for its clip, and whether
// it has continuous corners (negative radii) that the shader draws, which
// the general class always has the code for.
func classOf(in *Instance) (Class, bool) {
	if in.Transform0[3] > 0.5 {
		return ClassGeneral, false
	}
	neg := func(r [4]float32) bool { return r[0] < 0 || r[1] < 0 || r[2] < 0 || r[3] < 0 }
	// The shader cuts the clip itself unless a mask or the builder does.
	continuous := in.Transform1[3] == 0 && neg(in.ClipRadii)
	switch in.Params[0] {
	case 0:
		continuous = continuous || neg(in.Radii) || neg(in.Inner)
		// Plain fills take the shader's own path (see its kPlain), for which
		// the opacity is 1: at another the compiler fuses the product of
		// the specialized function differently, and a result at a rounding
		// tie differs by a level.
		if in.Params[2] < 0.5 && in.Params[3] == 1 && !(in.UV[0] > 0 || in.UV[1] > 0 || in.UV[2] > 0 || in.UV[3] > 0) {
			return ClassPlain, continuous
		}
		return ClassFill, continuous
	case 1:
		return ClassShadow, continuous || neg(in.Radii) || neg(in.Inner)
	case 2:
		if in.Params[2] > 0.5 {
			return ClassGeneral, false
		}
		return ClassGlyph, continuous
	case 3:
		return ClassImage, continuous
	case 4:
		return ClassImage, continuous || neg(in.Radii)
	case 5:
		if in.Params[2] > 0.5 {
			return ClassGeneral, false
		}
		return ClassSubpixel, continuous
	}
	return ClassGeneral, false
}

// Builder builds the instances and batches of scenes, reusing its memory
// from frame to frame.
type Builder struct {
	Instances []Instance
	Batches   []Batch
	Backdrops []scene.Backdrop
	// Stops holds the stops of the gradients the instances draw with
	// (scene.Stop), two RGBA texels of 32-bit floats each, StopsWidth to
	// a row: the color, straight sRGB, then its place and its color in
	// Oklab. An instance painting with stops has the first's index and
	// how many in Color2.
	Stops []float32
	// BlurredImage, unless nil, returns the texture of an image's area
	// blurred as bk says (scene.ImageBlur), bk.Size() texels, rows going
	// down, which the renderer computes before the frame's pass: the
	// image's texture averaged over squares, blurred along rows and along
	// columns (ImageDownPass, ImageBlurPass). Without it, images draw
	// unblurred.
	BlurredImage func(img *scene.Image, bk scene.Backdrop) uintptr
	// Wide draws the colors of scenes outside the sRGB gamut
	// (Scene.Wide), for a target that keeps them, as Metal's float16
	// drawables do; without it, their nearest sRGB colors.
	Wide bool
	// NoShadowSplit draws every shadow as one instance, for comparison tests.
	NoShadowSplit bool
	// NoRingSplit draws every border-only fill as one instance (see
	// addFill), for tests that compare the two.
	NoRingSplit bool
	// NoCornerSplit draws every shape with continuous corners as one
	// instance (see addCorners), for tests that compare the two.
	NoCornerSplit bool
	cutCorners    func(b *Builder, in Instance, image uintptr, m scene.Affine)
	// contClips tells that the renderer's shader cuts a clip with
	// continuous corners (SplitCorners), which analyticClip may then
	// leave to it rather than to a mask.
	contClips bool
	// bands are the bands planBands planned last, and bandsTry its scratch.
	bands, bandsTry []band
	// NoClasses puts every batch in ClassGeneral, for tests and
	// measurements that compare the specialized shaders with the general one.
	NoClasses bool
	// Classes separates batches for renderers with specialized fragment shaders
	// (Metal's and Direct3D 11's).
	Classes bool
	// GeneralClasses has a bit (1 << Class) for each class that draws with the
	// general shader, for tests that find which specialized one differs.
	GeneralClasses uint32
	// Opaque lets large opaque fills be drawn as an opaque core with blended
	// edges around it (see addOpaque), which a renderer sets that gains from
	// drawing the cores without blending (Metal's tile-based GPUs: hidden
	// surfaces are discarded): the others would only draw more calls for the
	// same pixels. Tests and measurements switch it to compare the two.
	Opaque bool
	// NoCull draws every op, even those that later opaque fills cover whole
	// (see planCull), for tests that compare the two.
	NoCull bool
	// GeneralFill makes the shaders take their general path for every fill,
	// and NoClipSkip makes them compute the clip's coverage where it is 1
	// (see markFill), for tests and measurements that compare them.
	GeneralFill, NoClipSkip bool
	// ClipSkip enables the clip-coverage flag understood by the Metal shader.
	ClipSkip bool
	// NoShareClips keeps each clip's scissor rectangle for the batches of
	// what it holds, where sharedScissor would give them the frame's, for
	// tests and measurements that compare the two.
	NoShareClips bool
	// NoJoin keeps the batches of each class apart, however small (see
	// joinLast), for tests and measurements that compare the two.
	NoJoin bool
	// NoFold draws the ops that only translate under their transforms (see
	// scene.TranslationFolder), for tests that compare the two.
	NoFold bool
	// OpStart holds, for each op of the scene built, the index of its
	// first instance in Instances, and then their number: the instances of
	// op i are those from OpStart[i] to OpStart[i+1].
	OpStart []int32
	// Culled is how many ops the last Build left out as covered.
	Culled, OpaqueCores int
	// Differ, unless nil, is the Differ the scenes Build is given were
	// compared with last (scene.Differ.Diff), and remembered once drawn:
	// Build then takes the instances of the ops it finds the same as the
	// last frame's from that frame (replay.go). NoReplay makes them anew,
	// for tests and measurements that compare; Replayed is how many ops
	// the last Build replayed.
	Differ   *scene.Differ
	NoReplay bool
	Replayed int
	rp       replay
	// batchBounds are where each batch of the last Build draws, once
	// BoundBatches found it.
	batchBounds    []Scissor
	fold           scene.TranslationFolder
	opaque         bool
	joinSmall      bool    // whether the last batch joinLast saw covers few pixels (joinArea)
	joinPlain      bool    // whether the last batch may join Plain with Glyph or Subpixel (joinGlyphArea)
	batchArea      float32 // summed quad area of the tail batch, capped past joinGlyphArea
	batchAreaExact bool    // true when batchArea was summed in exact sequential instance order
	batchAreaValid bool    // false after Effect/Hole batch appends
	havePlan       bool    // true when b.plan[i].occ holds occluderOf(s, &s.Ops[i], cur)
	curMatchClipID int32   // lastClips index already verified equal to current clipCtx, or -1
	culled         []bool
	plan           []cullInfo
	planStack      []clip
	split          bool
	splitScissor   Scissor
	stack          []clip
	// encloses tells, for each op of the scene, that it pushes a clip with
	// an op or glyph inside it that a transform does more than move
	// (scene.Reshaped).
	encloses []bool
	// cuts tells, for each op of the scene, that it pushes a clip that
	// reaches into the rounded corners of a clip around it
	// (scene.ClipCorners), which the scissor rectangles don't cut.
	cuts         []bool
	corners      scene.ClipCorners
	pushes       []int
	clipShapes   []scene.ClipShape
	maskShapes   []scene.ClipShape
	maskSlots    []clipMaskSlot
	sharedMasks  bool
	maskUsed     int
	frame        uint64
	imageTexture func(*scene.Image) uintptr
	preparedMask uintptr
	// Chroma, unless nil, returns the texture of the chroma of an image
	// showing a frame in NV12 (scene.SurfaceNV12), after the image's
	// texture, its luma, was asked for: renderers that sample such frames
	// set it. Without it, or where it returns 0, the image draws from its
	// pixels in RGBA, as other images do.
	Chroma func(*scene.Image) uintptr
	// chroma is the chroma texture of the image an instance being added
	// draws, for its batch.
	chroma uintptr
}

// ImageYUV is the code an image instance's Params[1] holds for a frame of
// NV12, plus its matrix (scene.YUVMatrix), plus ImageYUVGray for one in
// grayscale: the shaders sample its chroma from texture 3 and convert.
// Params[1] is otherwise 1 for grayscale, or 0.
const (
	ImageYUV     = 2
	ImageYUVGray = 8
)

// Pass is what a pass computing a backdrop reads, the layout of the
// shaders' Pass: down reads the area from Origin to Limit, frame pixels,
// at their place less Shift in its source, and averages squares of Down
// pixels a side; blur reads texels up to Limit, Radius of them each way
// along Dir, weighted by a Gaussian of standard deviation Sigma.
type Pass struct {
	Origin, Limit, Shift, Dir [2]int32
	Down, Radius              int32
	Sigma                     float32
	// Mode is PassClear for passes reading an image to blur (scene.Op's
	// Blur), and PassUnflipped for those of OpenGL reading an image whose
	// rows go down.
	Mode int32
}

// Modes of passes (Pass.Mode).
const (
	// PassClear reads what lies beyond the area (down) or the texels
	// (blur) as transparent, where it would repeat the last ones.
	PassClear = 1 << iota
	// PassUnflipped tells OpenGL's pass down that its source's rows go
	// down, as an image uploaded: its row y is y less Shift.y.
	PassUnflipped
)

// ImageDownPass returns the pass averaging the squares of an image's
// area that bk blurs (scene.ImageBlur), reading its texture's texels
// where they are, transparent beyond the area.
func ImageDownPass(bk scene.Backdrop) Pass {
	p := DownPass(bk, [2]int32{})
	p.Mode = PassClear
	return p
}

// ImageBlurPass returns the pass blurring the texels of an image's blur
// along rows (dir 1, 0) or columns (0, 1), transparent beyond them.
func ImageBlurPass(bk scene.Backdrop, dir [2]int32) Pass {
	p := BlurPass(bk, dir)
	p.Mode = PassClear
	return p
}

// StopsWidth is how many texels a row of the texture of a frame's stops
// holds (Builder.Stops).
const StopsWidth = 1024

// DownPass returns the pass averaging the squares of bk's area, whose
// frame pixel (x, y) is at (x, y) less shift in the texture it reads.
func DownPass(bk scene.Backdrop, shift [2]int32) Pass {
	return Pass{
		Origin: [2]int32{int32(bk.Area.Min.X), int32(bk.Area.Min.Y)},
		Limit:  [2]int32{int32(bk.Area.Max.X - 1), int32(bk.Area.Max.Y - 1)},
		Shift:  shift,
		Down:   int32(bk.Down),
	}
}

// BlurPass returns the pass blurring bk's texels along rows (dir 1, 0)
// or columns (0, 1).
func BlurPass(bk scene.Backdrop, dir [2]int32) Pass {
	w, h := bk.Size()
	return Pass{Limit: [2]int32{int32(w - 1), int32(h - 1)}, Dir: dir, Radius: int32(bk.Radius), Sigma: bk.Sigma}
}

// BackdropSize returns how large the textures of the backdrops of the
// last scene built must be, in texels: as the largest.
func (b *Builder) BackdropSize() (w, h int) {
	for _, bk := range b.Backdrops {
		bw, bh := bk.Size()
		w, h = max(w, bw), max(h, bh)
	}
	return w, h
}

type clip struct {
	rect    scene.Rect
	radii   [4]float32
	bounds  scene.Rect
	scissor Scissor
	shape   scene.ClipShape
	// moved tells that this clip or one it is nested in is transformed,
	// which the scissor rectangles don't follow, and masks that this clip
	// or one it is nested in is masked by a gradient or an image
	// (scene.ClipShape.Masks), which the shaders don't evaluate.
	moved, masks bool
	masked       bool
	maskSlot     int
	maskTexture  uintptr
	// maskArea are the frame pixels the clip's mask covers, with
	// maskTexture.
	maskArea image.Rectangle
	// A rectangular axial gradient may use a one-dimensional texture.
	gradientTexture uintptr
	gradientArea    [4]float32
	gradientTried   bool
	// scaled and scaledRect are the transform and rectangle a clip was
	// pushed with when its shape folds a scale into its rectangle
	// (scene.MovedClipOp): drawing under the same transform shares them.
	scaled     scene.Affine
	scaledRect scene.Rect
	// clipID indexes replay.clips (or replay.planClips during planCull).
	clipID int32
}

// pushed returns the clip that op (an OpPushClip) of s makes within top,
// without a mask slot or texture.
func (b *Builder) pushed(s *scene.Scene, top *clip, op *scene.Op, i int) clip {
	shape := scene.ClipShapeOf(op, s.Stops, s.Images)
	rect, transform := shape.Rect, shape.Transform
	bounds := top.bounds.Intersect(transform.Bounds(rect))
	// The innermost clip shapes its edges in the shader, the others cut
	// with the scissor rectangle; a clip masked by a gradient or an image,
	// and those inside it, with a mask of the clips, as a clip reaching
	// into the rounded corners of one around it, which is then masked too
	// (markEnclosing).
	c := clip{rect: rect, radii: scene.Corners(rect, shape.Radii, shape.Continuous), bounds: bounds, shape: shape, maskSlot: -1}
	if !transform.Set && op.Transform.Set {
		if _, _, moved := op.Transform.Translation(); !moved {
			c.scaled, c.scaledRect = op.Transform, op.Rect
		}
	}
	c.moved = top.moved || transform.Set
	c.masks = top.masks || shape.Masks()
	c.masked = c.moved || c.masks || b.cuts[i] || b.encloses[i] && (top.masked || c.radii != [4]float32{})
	if bounds.W > 0 && bounds.H > 0 {
		c.scissor = Scissor{int32(math.Floor(float64(bounds.X))), int32(math.Floor(float64(bounds.Y))),
			int32(math.Ceil(float64(bounds.X + bounds.W))), int32(math.Ceil(float64(bounds.Y + bounds.H)))}
	}
	return c
}

// Build turns a scene directly into GPU instances, retaining local geometry
// and composing transforms in the vertex shader. Nested affine clips use
// cached masks; stationary clipping never rasterizes again as content moves.
// A clip is masked only when it is transformed, nested in a transformed
// clip, rounded (or masked) with content inside that a transform scales,
// turns, skews or shows in perspective, or reaches into the rounded
// corners of a clip around it: the others, and those holding content
// only moved, cut in the shader as in a scene without transforms.
func (b *Builder) Build(s *scene.Scene, image func(*scene.Image) uintptr) *scene.Scene {
	folded := false
	if !b.NoFold && !b.canSkipFold(s) {
		fs := b.fold.Fold(s)
		folded = fs != s
		s = fs
	}
	b.imageTexture = image
	b.maskUsed = 0
	if !b.sharedMasks {
		b.frame++
	}
	if b.tryPatch(s, folded) {
		b.imageTexture = nil
		return s
	}
	b.clipShapes = b.clipShapes[:0]
	b.startReplay(s)
	b.rp.lastFolded = folded
	b.markEnclosing(s)
	b.Replayed = 0
	b.Batches = b.Batches[:0]
	b.batchBounds = b.batchBounds[:0]
	b.Backdrops = b.Backdrops[:0]
	b.Stops = b.Stops[:0]
	b.OpaqueCores = 0
	b.joinSmall, b.joinPlain = false, false
	b.batchArea, b.batchAreaExact, b.batchAreaValid = 0, true, true
	b.curMatchClipID = -1
	everything := scene.Rect{X: -1e6, Y: -1e6, W: 2e6, H: 2e6}
	rootClip := clip{rect: everything, bounds: scene.Rect{W: float32(s.Width), H: float32(s.Height)},
		scissor: Scissor{0, 0, int32(s.Width), int32(s.Height)}}
	b.stack = append(b.stack[:0], rootClip)
	if b.rp.recording {
		b.rp.clips = append(b.rp.clips[:0], clipCtx{rootClip.rect, rootClip.radii, rootClip.scissor})
	}
	b.planCull(s)
	b.OpStart = b.OpStart[:0]
	for i := 0; i < len(s.Ops); i++ {
		if b.rp.valid {
			// A run of ops as they were, replayed at once.
			if n := b.replayRun(s, i); n > 0 {
				i += n - 1
				continue
			}
		}
		op := &s.Ops[i]
		b.OpStart = append(b.OpStart, int32(len(b.Instances)))
		if b.rp.recording {
			b.rp.curOpRunBase = int32(len(b.rp.runs))
			b.rp.opRun = append(b.rp.opRun, b.rp.curOpRunBase)
			b.rp.ops = append(b.rp.ops, opRecord{cores: int32(b.OpaqueCores)})
			if op.Kind == scene.OpImage || op.Kind == scene.OpEffect || op.Kind == scene.OpHole || op.Paint.HasStops() {
				b.rp.hasNonReplayable = true
			}
		}
		if b.culled[i] {
			continue
		}
		if b.rp.recording && b.recordOp(i, op, &b.stack[len(b.stack)-1]) {
			continue
		}
		switch op.Kind {
		case scene.OpPushClip:
			c := b.pushed(s, &b.stack[len(b.stack)-1], op, i)
			if c.masked {
				c.maskSlot = b.maskUsed
				b.maskUsed++
			}
			if b.rp.recording {
				b.rp.hasClips = true
				if c.masked {
					b.rp.hasNonReplayable = true
				}
				c.clipID = int32(len(b.rp.clips))
				b.rp.clips = append(b.rp.clips, clipCtx{c.rect, c.radii, c.scissor})
			}
			b.curMatchClipID = -1
			b.clipShapes = append(b.clipShapes, c.shape)
			b.stack = append(b.stack, c)
		case scene.OpPopClip:
			if len(b.stack) > 1 {
				b.stack = b.stack[:len(b.stack)-1]
				b.clipShapes = b.clipShapes[:len(b.clipShapes)-1]
				b.curMatchClipID = -1
			}
		case scene.OpFill, scene.OpShadow, scene.OpGlyphs:
			b.emitDrawOp(s, i, op)
		case scene.OpEffect:
			if !op.Rect.Empty() && int(op.Start) < len(s.Effects) && s.Effects[op.Start].Effect != nil {
				b.addEffect(s, op)
			}
		case scene.OpHole:
			if !op.Rect.Empty() {
				b.addHole(op)
			}
		case scene.OpImage:
			img := s.ImageOf(op)
			if img == nil || op.Rect.Empty() || img.W == 0 || img.H == 0 {
				continue
			}
			src := op.Src
			iwInt, ihInt := img.W, img.H
			var tex uintptr
			// A video frame sampled as its planes draws unblurred: the
			// passes blurring an image read its texture as RGBA.
			yuv := img.Surface != nil && img.Surface.Format == scene.SurfaceNV12 && b.Chroma != nil
			if op.Blur > 0 && b.BlurredImage != nil && !yuv {
				// The image's area blurred, which the op samples.
				bk := scene.ImageBlur(scene.ImageArea(op.Src, img.W, img.H), op.Blur)
				w, h := bk.Size()
				if w <= 0 || h <= 0 {
					continue
				}
				tex = b.BlurredImage(img, bk)
				src, iwInt, ihInt = bk.ImageSrc(op.Src), w, h
			} else {
				tex = image(img)
			}
			if tex == 0 {
				continue
			}
			gray, nearest := float32(0), float32(0)
			if op.Grayscale {
				gray = 1
			}
			b.chroma = 0
			if yuv {
				if b.chroma = b.Chroma(img); b.chroma != 0 {
					gray = ImageYUV + float32(img.Surface.Matrix) + ImageYUVGray*gray
				}
			}
			if op.Pixelated {
				nearest = 1
			}
			tint := [4]float32{1, 1, 1, 1}
			if op.Color != (scene.Color{}) {
				tint = straight(op.Color)
			}
			var uv [4]float32
			iw, ih := float32(iwInt), float32(ihInt)
			if iwInt > 0 && ihInt > 0 && iwInt&(iwInt-1) == 0 && ihInt&(ihInt-1) == 0 {
				invW, invH := 1/iw, 1/ih
				uv = [4]float32{src.X * invW, src.Y * invH, (src.X + src.W) * invW, (src.Y + src.H) * invH}
			} else {
				uv = [4]float32{src.X / iw, src.Y / ih, (src.X + src.W) / iw, (src.Y + src.H) / ih}
			}
			radii := scene.Corners(op.Rect, op.Radii, op.Continuous)
			cur := &b.stack[len(b.stack)-1]
			if !op.Transform.Set && !cur.masked && (b.cutCorners == nil || b.NoCornerSplit || !continuous(radii)) {
				b.preparedMask = 0
				if !cur.scissor.Empty() && op.Rect.W > 0 && op.Rect.H > 0 {
					n := len(b.Instances)
					b.Instances = slices.Grow(b.Instances, 1)[:n+1]
					in := &b.Instances[n]
					in.Rect = [4]float32{op.Rect.X, op.Rect.Y, op.Rect.W, op.Rect.H}
					in.Radii = radii
					in.Inner = [4]float32{}
					in.Color = tint
					in.Color2 = [4]float32{}
					in.Border = [4]float32{}
					in.Grad = [4]float32{}
					in.UV = uv
					in.Clip = [4]float32{cur.rect.X, cur.rect.Y, cur.rect.W, cur.rect.H}
					in.ClipRadii = cur.radii
					in.Params = [4]float32{4, gray, nearest, opacity(op.Opacity)}
					in.Transform0 = [4]float32{1, 0, 0, 0}
					in.Transform1 = [4]float32{0, 1, 0, 0}
					in.Transform2 = [4]float32{}
					var class Class
					var cont bool
					if b.Classes && !b.NoClasses {
						if b.GeneralClasses&(1<<ClassImage) == 0 {
							class = ClassImage
							cont = continuous(cur.radii) || continuous(radii)
						}
					}
					sc := b.batchScissor(cur)
					if sc != b.stack[0].scissor && !b.split && !b.NoShareClips {
						sc = b.sharedScissor(in, op.Transform, sc)
					}
					area := (op.Rect.W + 2) * (op.Rect.H + 2)
					fresh, steady, key := b.batchRunArea(n, 1, tex, sc, class, cont, area, true)
					if b.rp.recording {
						runIdx := b.recordMetaRun(instMeta{image: tex, chroma: b.chroma, sc: sc, class: class, continuous: cont, opaque: b.opaque}, 1, area, true, fresh)
						if fresh {
							b.noteSteady(runIdx, int32(n), steady, key)
						}
					}
				}
			} else {
				in := Instance{
					Rect:   rect(op.Rect),
					Radii:  radii,
					Color:  tint,
					UV:     uv,
					Params: [4]float32{4, gray, nearest, opacity(op.Opacity)},
				}
				b.addCutPtr(&in, tex, op.Transform)
			}
			b.chroma = 0
		}
	}

	b.OpStart = append(b.OpStart, int32(len(b.Instances)))
	b.endReplay()
	b.joinLast()
	if !b.sharedMasks {
		b.dropIdleMasks(idleMaskBytes)
	}
	b.imageTexture = nil
	return s
}

// emitDrawOp emits instances and batch runs for an OpFill, OpShadow, or OpGlyphs.
func (b *Builder) emitDrawOp(s *scene.Scene, i int, op *scene.Op) {
	switch op.Kind {
	case scene.OpFill:
		if op.Rect.Empty() {
			return
		}
		bw := op.Border
		if op.BorderColor.A == 0 {
			bw = [4]float32{}
		}
		radii := scene.Corners(op.Rect, op.Radii, op.Continuous)
		var inner [4]float32
		if scene.HasBorder(bw) {
			_, inner = scene.InnerRadii(op.Rect, radii, bw)
		}
		dashed := float32(0)
		if op.Dashed {
			dashed = 1
		}
		if op.BorderPaint {
			// Its gradient paints the border.
			dashed += 2
		}
		w := b.wideOf(s, op.Wide)
		c2 := wideColor(w, scene.WideColor2, op.Color2)
		if op.Paint.HasStops() {
			c2 = b.addStops(s, op)
		}
		in := Instance{
			Rect: rect(op.Rect), Radii: radii, Inner: inner,
			Color: wideColor(w, scene.WideColor, op.Color), Color2: c2, Border: wideColor(w, scene.WideBorder, op.BorderColor), Grad: op.Gradient,
			UV:     bw,
			Params: [4]float32{0, dashed, float32(op.Paint), opacity(op.Opacity)},
		}
		b.addFill(s, &in, op, i)
	case scene.OpShadow:
		if op.Inset {
			// The box in Rect, the hole in UV and Inner, which an
			// inner shadow's 1 in Params[1] tells.
			if op.Cast.Empty() {
				return
			}
			sigma := op.Blur / 2
			if sigma < 0.5 {
				sigma = 0
			}
			in := Instance{
				Rect: rect(op.Cast), Radii: scene.Corners(op.Cast, op.CastRadii, op.Continuous),
				Color: wideColor(b.wideOf(s, op.Wide), scene.WideColor, op.Color), Params: [4]float32{1, 1, sigma, opacity(op.Opacity)},
			}
			if !op.Rect.Empty() {
				in.UV, in.Inner = rect(op.Rect), scene.Corners(op.Rect, op.Radii, op.Continuous)
			}
			b.addPtr(&in, 0, op.Transform)
			return
		}
		if op.Rect.Empty() {
			return
		}
		sigma := op.Blur / 2
		if sigma < 0.5 {
			sigma = 0
		}
		in := Instance{
			Rect: rect(op.Rect), Radii: scene.Corners(op.Rect, op.Radii, op.Continuous),
			Color: wideColor(b.wideOf(s, op.Wide), scene.WideColor, op.Color), Params: [4]float32{1, 0, sigma, opacity(op.Opacity)},
		}
		if !op.Cast.Empty() {
			in.UV, in.Inner = rect(op.Cast), scene.Corners(op.Cast, op.CastRadii, op.Continuous)
		}
		b.addShadow(&in, op, sigma)
	case scene.OpGlyphs:
		grad := op.Paint == scene.PaintLinear || op.Paint == scene.PaintOklab || op.Paint.HasStops()
		var c1, c2 [4]float32
		if grad {
			w := b.wideOf(s, op.Wide)
			c1, c2 = wideColor(w, scene.WideColor, op.Color), wideColor(w, scene.WideColor2, op.Color2)
			if op.Paint.HasStops() {
				c2 = b.addStops(s, op)
			}
		}
		if op.Start >= op.End {
			return
		}
		maskAtlas, colorAtlas := s.MaskAtlas, s.ColorAtlas
		var maskAW, maskAH, maskInvW, maskInvH float32
		var maskPow2 bool
		if maskAtlas != nil {
			maskAW, maskAH = float32(maskAtlas.W), float32(maskAtlas.H)
			if maskAtlas.W > 0 && maskAtlas.H > 0 && maskAtlas.W&(maskAtlas.W-1) == 0 && maskAtlas.H&(maskAtlas.H-1) == 0 {
				maskPow2 = true
				maskInvW, maskInvH = 1/maskAW, 1/maskAH
			}
		}
		var colorAW, colorAH, colorInvW, colorInvH float32
		var colorPow2 bool
		if colorAtlas != nil {
			colorAW, colorAH = float32(colorAtlas.W), float32(colorAtlas.H)
			if colorAtlas.W > 0 && colorAtlas.H > 0 && colorAtlas.W&(colorAtlas.W-1) == 0 && colorAtlas.H&(colorAtlas.H-1) == 0 {
				colorPow2 = true
				colorInvW, colorInvH = 1/colorAW, 1/colorAH
			}
		}
		baseText := s.Text
		// The glyphs without transforms of their own are under the
		// op's, in the same clip: what prepare finds of those, it
		// finds once (plain), for each glyph the same.
		var plain Instance
		var plainMask uintptr
		var plainScissor Scissor
		var maskClass, colorClass, subpixelClass Class
		var maskCont, colorCont, subpixelCont bool
		var fixedScissor, clipCanShare bool
		prepared, plainOK := false, false
		frame := b.stack[0].scissor
		var runStart, runCount int
		var runSc Scissor
		var runClass Class
		var runCont bool
		var runArea float32
		flushRun := func() {
			if runCount == 0 {
				return
			}
			b.preparedMask = plainMask
			fresh, steady, key := b.batchRunArea(runStart, runCount, 0, runSc, runClass, runCont, runArea, true)
			if b.rp.recording {
				runIdx := b.recordMetaRun(instMeta{mask: plainMask, sc: runSc, class: runClass, continuous: runCont, opaque: b.opaque}, runCount, runArea, true, fresh)
				if fresh {
					b.noteSteady(runIdx, int32(runStart), steady, key)
				}
			}
			runCount = 0
		}
		b.Instances = slices.Grow(b.Instances, int(op.End-op.Start))
		opWide := b.Wide
		opGrad := op.Gradient
		opPaint := float32(op.Paint)
		opAlpha := opacity(op.Opacity)
		hasGlyphXF := len(s.GlyphTransforms) > 0
		for gi := op.Start; gi < op.End; gi++ {
			g := &s.Glyphs[gi]
			var a *scene.Atlas
			var kind, aw, ah, invW, invH float32
			var pow2 bool
			var class Class
			var cont bool
			contrast := float32(0)
			if !g.Shape {
				contrast = baseText.Contrast
			}
			switch {
			case g.Colored:
				a, kind = colorAtlas, 3
				aw, ah, invW, invH, pow2 = colorAW, colorAH, colorInvW, colorInvH, colorPow2
				class, cont = colorClass, colorCont
			case g.Subpixel:
				a, kind = colorAtlas, 5
				if !g.Shape {
					contrast = baseText.SubpixelContrast
				}
				aw, ah, invW, invH, pow2 = colorAW, colorAH, colorInvW, colorInvH, colorPow2
				class, cont = subpixelClass, subpixelCont
			default:
				a, kind = maskAtlas, 2
				aw, ah, invW, invH, pow2 = maskAW, maskAH, maskInvW, maskInvH, maskPow2
				class, cont = maskClass, maskCont
			}
			if a == nil {
				continue
			}
			boost := float32(0)
			if g.Thin && !g.Shape {
				boost = scene.ThinBoost
			}
			if hasGlyphXF && g.TransformIdx != 0 {
				if gm := s.GlyphTransform(g); gm.Set {
					flushRun()
					var in Instance
					b.glyphInstance(&in, s, op, g, kind, contrast, boost, aw, ah, grad, c1, c2)
					b.addPtr(&in, 0, op.Transform.Mul(gm))
					continue
				}
			}
			if !prepared {
				prepared = true
				cur := &b.stack[len(b.stack)-1]
				plain.Rect = [4]float32{0, 0, 1, 1}
				plainOK = b.prepare(&plain, op.Transform, cur)
				plainMask, plainScissor = b.preparedMask, b.batchScissor(cur)
				plainCont := plain.Transform1[3] == 0 && continuous(plain.ClipRadii)
				resolveClass := func(c Class, ct bool) (Class, bool) {
					if !b.Classes || b.NoClasses || op.Transform.Set || b.GeneralClasses&(1<<c) != 0 {
						return ClassGeneral, false
					}
					return c, ct
				}
				if grad {
					maskClass, maskCont = ClassGeneral, false
					subpixelClass, subpixelCont = ClassGeneral, false
				} else {
					maskClass, maskCont = resolveClass(ClassGlyph, plainCont)
					subpixelClass, subpixelCont = resolveClass(ClassSubpixel, plainCont)
				}
				colorClass, colorCont = resolveClass(ClassImage, plainCont)
				switch {
				case g.Colored:
					class, cont = colorClass, colorCont
				case g.Subpixel:
					class, cont = subpixelClass, subpixelCont
				default:
					class, cont = maskClass, maskCont
				}
				fixedScissor = plainScissor == frame || b.split || b.NoShareClips || plainMask != 0 || plain.Transform1[3] == 1 || plain.Transform1[3] == 2
				if !fixedScissor && !op.Transform.Set {
					c := plain.Clip
					clipCanShare = !continuous(plain.ClipRadii) && c[2] > 0 && c[3] > 0 &&
						float64(c[0]) >= float64(plainScissor.Left) && float64(c[1]) >= float64(plainScissor.Top) &&
						float64(c[0])+float64(c[2]) <= float64(plainScissor.Right) && float64(c[1])+float64(c[3]) <= float64(plainScissor.Bottom)
				}
			}
			if !plainOK || g.UW == 0 || g.VH == 0 {
				continue
			}
			n := len(b.Instances)
			b.Instances = b.Instances[:n+1]
			in := &b.Instances[n]
			rx, ry := round32(g.X), round32(g.Y)
			uw, vh := float32(g.UW), float32(g.VH)
			in.Rect = [4]float32{rx, ry, uw, vh}
			if g.Shape {
				in.Radii = [4]float32{}
			} else {
				in.Radii = baseText.GammaRatios
			}
			in.Inner = [4]float32{contrast, boost, 0, 0}
			if pow2 {
				in.UV = [4]float32{float32(g.U) * invW, float32(g.V) * invH, float32(g.U+g.UW) * invW, float32(g.V+g.VH) * invH}
			} else {
				in.UV = [4]float32{float32(g.U) / aw, float32(g.V) / ah, float32(g.U+g.UW) / aw, float32(g.V+g.VH) / ah}
			}
			if grad && !g.Colored {
				in.Color, in.Color2, in.Border, in.Grad = c1, c2, [4]float32{}, opGrad
				in.Params = [4]float32{kind, 0, opPaint, opAlpha}
			} else {
				if opWide && g.Wide != 0 && int(g.Wide) <= len(s.Wide) {
					in.Color = s.Wide[g.Wide-1].Color
				} else {
					in.Color = straight(g.Color)
				}
				in.Color2, in.Border, in.Grad = [4]float32{}, [4]float32{}, [4]float32{}
				in.Params = [4]float32{kind, 0, 0, 1}
			}
			in.Transform0, in.Transform1, in.Transform2 = plain.Transform0, plain.Transform1, plain.Transform2
			in.Clip, in.ClipRadii = plain.Clip, plain.ClipRadii
			sc := plainScissor
			if !fixedScissor {
				if !op.Transform.Set && rx >= -1e6 && ry >= -1e6 && rx+uw <= 1e6 && ry+vh <= 1e6 {
					ix, iy := int32(rx), int32(ry)
					quad := Scissor{ix, iy, ix + int32(g.UW), iy + int32(g.VH)}.intersect(frame)
					if quad.intersect(plainScissor) == quad {
						sc = frame
					} else if clipCanShare && quad.area()-quad.intersect(plainScissor).area() <= shareMax {
						sc = frame
					}
				} else {
					b.preparedMask = plainMask
					sc = b.sharedScissor(in, op.Transform, plainScissor)
				}
			}
			gArea := (uw + 2) * (vh + 2)
			if runCount > 0 && runSc == sc && runClass == class && runCont == cont {
				runCount++
				if runArea <= joinGlyphArea {
					runArea += gArea
				}
			} else {
				flushRun()
				runStart, runCount, runSc, runClass, runCont, runArea = n, 1, sc, class, cont, gArea
			}
		}
		flushRun()
	}
}

// glyphInstance makes in, zero, the instance of glyph g of op, of s,
// drawn from an atlas aw×ah texels large as kind says, before prepare.
func (b *Builder) glyphInstance(in *Instance, s *scene.Scene, op *scene.Op, g *scene.Glyph, kind, contrast, boost, aw, ah float32, grad bool, c1, c2 [4]float32) {
	*in = Instance{
		Rect:   [4]float32{round32(g.X), round32(g.Y), float32(g.UW), float32(g.VH)},
		Radii:  s.Text.Of(g).GammaRatios,
		Inner:  [4]float32{contrast, boost},
		UV:     [4]float32{float32(g.U) / aw, float32(g.V) / ah, float32(g.U+g.UW) / aw, float32(g.V+g.VH) / ah},
		Color:  straight(g.Color),
		Params: [4]float32{kind, 0, 0, 1},
	}
	if w := b.wideOf(s, g.Wide); w != nil {
		in.Color = w.Color
	}
	if grad && !g.Colored {
		in.Color, in.Color2, in.Grad = c1, c2, op.Gradient
		in.Params[2], in.Params[3] = float32(op.Paint), opacity(op.Opacity)
	}
}

// joinArea is the most pixels a batch may cover for joinLast to join it
// with its neighbors of other classes. On an M5 a draw call costs about 1.1 µs
// of the CPU and 0.1 µs of the GPU, and a plain fill drawn with the shader of
// joined classes costs the GPU 0.02 ns a pixel more with glyphs or shadows,
// 0.04 with other fills and 0.075 with the general shader: at this many
// pixels, the worst of them costs what the call it saves does.
const joinArea = 128 * 128

// joinGlyphArea is the most pixels of plain fills joinLast joins with glyphs
// or subpixel glyphs into their two-class shader (Plain|Glyph or
// Plain|Subpixel), where glyphs pay nothing extra and plain fills pay about
// 0.02 ns a pixel (1.2 µs / 0.02 ns ≈ 60,000 px²).
const joinGlyphArea = 4 * joinArea

// joinLast joins the last batch, which no instance joins any more, into the
// one before it when they differ only in their class and each batch they
// were made of covers few pixels (joinArea), or when joining plain fills of
// at most joinGlyphArea pixels with glyphs or subpixel glyphs into their
// two-class shader: one batch of the general class, Joined holding their
// classes. Scenes that interleave classes op by op (each box a shadow then
// its fill, each row a fill then its label, a transcript of pills and
// paragraphs) would otherwise draw a call per run, which costs the CPU more
// than drawing their pixels with a shader of two classes costs the GPU.
// Batches covering more keep their class, and their shader specialized for it.
func (b *Builder) joinLast() {
	n := len(b.Batches)
	if n == 0 || !b.Classes || b.NoClasses || b.NoJoin {
		return
	}
	bt := &b.Batches[n-1]
	if bt.Effect != nil || bt.Hole {
		b.joinSmall, b.joinPlain = false, false
		return
	}
	btClass := bt.Classes()
	limit := float32(joinArea)
	if btClass == 1<<ClassPlain {
		limit = joinGlyphArea
	}
	area := b.batchArea
	needExact := !b.batchAreaValid
	if !needExact && !b.batchAreaExact {
		if !(area < joinArea*0.98 || area > joinArea*1.02) ||
			(btClass == 1<<ClassPlain && !(area < joinGlyphArea*0.98 || area > joinGlyphArea*1.02)) {
			needExact = true
		}
	}
	if needExact {
		// The pixels of its quads (as the vertex shader grows them), at most.
		area = 0
		insts := b.Instances[bt.Start : bt.Start+bt.Count]
		for i := range insts {
			in := &insts[i]
			e := float32(1)
			if in.Params[0] == 1 {
				e += 3 * in.Params[2]
			}
			if area += (in.Rect[2] + 2*e) * (in.Rect[3] + 2*e); area > limit {
				break
			}
		}
	}
	small := area <= joinArea
	plainGlyph := btClass == 1<<ClassGlyph || btClass == 1<<ClassSubpixel || (btClass == 1<<ClassPlain && area <= joinGlyphArea)
	if last := &b.Batches[max(n-2, 0)]; n > 1 && last.Scissor == bt.Scissor &&
		last.ClipMask == bt.ClipMask && last.Opaque == bt.Opaque && last.Effect == nil && !last.Hole &&
		(last.Image == 0 || bt.Image == 0 || last.Image == bt.Image) {
		j := last.Classes() | btClass
		isPlainGlyph := j == 1<<ClassPlain|1<<ClassGlyph || j == 1<<ClassPlain|1<<ClassSubpixel
		if (b.joinSmall && small) || (b.joinPlain && plainGlyph && isPlainGlyph) {
			if j != 1<<last.Class {
				last.Class, last.Joined = ClassGeneral, j
				if j&1 != 0 {
					last.Joined = 0 // a general batch among them: every path
				}
			}
			last.Count += bt.Count
			last.Continuous = last.Continuous || bt.Continuous
			last.Image |= bt.Image
			last.Chroma |= bt.Chroma
			b.Batches = b.Batches[:n-1]
			b.joinSmall = b.joinSmall && small
			b.joinPlain = b.joinPlain && plainGlyph && isPlainGlyph
			return
		}
	}
	b.joinSmall = small
	b.joinPlain = plainGlyph
}

// Classes returns the classes of the instances of b, a bit (1 << Class) for
// each (see Joined).
func (b *Batch) Classes() uint32 {
	if b.Joined != 0 {
		return b.Joined
	}
	return 1 << b.Class
}

// addStops adds the stops of op's gradient to b.Stops, at most
// scene.MaxStops of them, and returns the instance's Color2 pointing at
// them: the first's index and how many.
func (b *Builder) addStops(s *scene.Scene, op *scene.Op) [4]float32 {
	a, e := int(op.Stops[0]), int(op.Stops[1])
	if a < 0 || e > len(s.Stops) || a >= e {
		return [4]float32{}
	}
	e = min(e, a+scene.MaxStops)
	first := len(b.Stops) / 8
	for _, st := range s.Stops[a:e] {
		lab := scene.Oklab(st.Color)
		c := st.Color
		b.Stops = append(b.Stops, float32(c.R)/255, float32(c.G)/255, float32(c.B)/255, float32(c.A)/255,
			st.At, lab[0], lab[1], lab[2])
	}
	return [4]float32{float32(first), float32(e - a), 0, 0}
}

// StopsSize returns how large the texture of the frame's stops must be,
// in texels, for Stops: StopsWidth across, or 0 by 0 for none.
func (b *Builder) StopsSize() (w, h int) {
	n := len(b.Stops) / 4
	if n == 0 {
		return 0, 0
	}
	return StopsWidth, (n + StopsWidth - 1) / StopsWidth
}

// markEnclosing sets b.encloses and b.cuts for the ops of s.
func (b *Builder) markEnclosing(s *scene.Scene) {
	n := len(s.Ops)
	b.encloses = slices.Grow(b.encloses[:0], n)[:n]
	b.cuts = slices.Grow(b.cuts[:0], n)[:n]
	b.pushes = b.pushes[:0]
	b.corners.Reset()
	rp := &b.rp
	recording := rp.recording
	valid := rp.valid
	var reshaped, lastReshaped []uint8
	if recording {
		reshaped = slices.Grow(rp.reshaped[:0], n)[:n]
		clear(reshaped)
		rp.reshaped = reshaped
		lastReshaped = rp.lastReshaped
	}
	differ := b.Differ
	for i := range s.Ops {
		op := &s.Ops[i]
		if op.Kind == scene.OpPopClip {
			if np := len(b.pushes); np > 0 {
				b.pushes = b.pushes[:np-1]
			}
			b.corners.Pop()
			continue
		}
		if op.Kind == scene.OpPushClip {
			b.encloses[i] = false
			b.cuts[i] = false
		}
		// The shaders cut the innermost clip in the frame's coordinates,
		// whatever transform the drawing has, and the clips around it with
		// the scissor rectangle; their masks keep the rounded ones' corners
		// for drawing that is scaled, turned, skewed or in perspective
		// (zoomed content filling a card). Drawing or a clip only moved,
		// as a label by a fraction of a pixel, which glyphs are not folded
		// by, is cut as drawing that is not: no mask around it (#1002).
		if j := len(b.pushes) - 1; j >= 0 && !b.encloses[b.pushes[j]] {
			var isReshaped bool
			switch op.Kind {
			case scene.OpFill, scene.OpShadow, scene.OpImage, scene.OpHole:
				if op.Transform.Set {
					m := op.Transform
					isReshaped = !(m.A == 1 && m.B == 0 && m.C == 0 && m.D == 1 && m.G == 0 && m.H == 0)
				}
				if recording {
					if isReshaped {
						reshaped[i] = 2
					} else {
						reshaped[i] = 1
					}
				}
			case scene.OpGlyphs:
				if valid {
					if last, ok := differ.Unchanged(i); ok && last < len(lastReshaped) && lastReshaped[last] != 0 {
						isReshaped = lastReshaped[last] == 2
						reshaped[i] = lastReshaped[last]
						break
					}
				}
				isReshaped = scene.Reshaped(s, op)
				if recording {
					if isReshaped {
						reshaped[i] = 2
					} else {
						reshaped[i] = 1
					}
				}
			default:
				isReshaped = scene.Reshaped(s, op)
			}
			if isReshaped {
				// Every clip open around it encloses it, from the innermost out to
				// the first already marked, whose own are.
				for ; j >= 0 && !b.encloses[b.pushes[j]]; j-- {
					b.encloses[b.pushes[j]] = true
				}
			}
		}
		if op.Kind == scene.OpPushClip {
			// A clip reaching into the rounded corners of one around it
			// (#1418), which the scissor rectangles don't cut: what it
			// holds is cut with a mask of the clips, a rectangle's being
			// that of the clip it is in, so the clips around it are
			// masked as for drawing transformed.
			if b.corners.Push(op) >= 0 {
				b.cuts[i] = true
				for j := len(b.pushes) - 1; j >= 0 && !b.encloses[b.pushes[j]]; j-- {
					b.encloses[b.pushes[j]] = true
				}
			}
			b.pushes = append(b.pushes, i)
		}
	}
}

// Release frees the retained clipping resources and instance buffers.
func (b *Builder) Release() { *b = Builder{} }

// ShareMasks borrows from's clip mask cache for an offscreen Build pass on the
// same frame so canvas layers reuse clip masks already rasterized by the main
// scene (and vice versa). Call ReturnMasks after Build completes.
func (b *Builder) ShareMasks(from *Builder) {
	b.maskSlots = from.maskSlots
	b.frame = from.frame + 1
	b.sharedMasks = true
}

// ReturnMasks returns the borrowed clip mask cache to to after Build.
func (b *Builder) ReturnMasks(to *Builder) {
	to.maskSlots = b.maskSlots
	b.maskSlots = nil
	b.sharedMasks = false
}

// addPtr appends an instance within the current clip, starting a batch when
// the scissor rectangle or the image changes, or after an effect's.
func (b *Builder) addPtr(in *Instance, image uintptr, m scene.Affine) {
	cur := &b.stack[len(b.stack)-1]
	if !m.Set && !cur.masked {
		b.preparedMask = 0
		if cur.scissor.Empty() || in.Rect[2] <= 0 || in.Rect[3] <= 0 {
			return
		}
		in.Transform0 = [4]float32{1, 0, 0, 0}
		in.Transform1 = [4]float32{0, 1, 0, 0}
		in.Transform2 = [4]float32{}
		in.Clip = [4]float32{cur.rect.X, cur.rect.Y, cur.rect.W, cur.rect.H}
		in.ClipRadii = cur.radii
	} else if !b.prepare(in, m, cur) {
		return
	}
	if in.Params[0] == 0 {
		b.markFill(in, m, cur)
	}
	var class Class
	var cont bool
	if b.Classes && !b.NoClasses {
		class, cont = b.classOf(in)
	}
	sc := b.batchScissor(cur)
	if sc != b.stack[0].scissor && !b.split && !b.NoShareClips && b.preparedMask == 0 && in.Transform1[3] != 1 && in.Transform1[3] != 2 {
		sc = b.sharedScissor(in, m, sc)
	}
	e := float32(1)
	if in.Params[0] == 1 {
		e += 3 * in.Params[2]
	}
	area := (in.Rect[2] + 2*e) * (in.Rect[3] + 2*e)
	start := len(b.Instances)
	b.Instances = append(b.Instances, *in)
	fresh, steady, key := b.batchRunArea(start, 1, image, sc, class, cont, area, true)
	if b.rp.recording {
		runIdx := b.recordMetaRun(instMeta{image: image, chroma: b.chroma, mask: b.preparedMask, sc: sc, class: class, continuous: cont, opaque: b.opaque}, 1, area, true, fresh)
		if fresh {
			b.noteSteady(runIdx, int32(start), steady, key)
		}
	}
}

// batchRunArea puts the count instances from start, which share identical batch
// metadata and have summed quad area, into the tail batch or a new batch.
func (b *Builder) batchRunArea(start, count int, image uintptr, sc Scissor, class Class, continuous bool, area float32, exact bool) (fresh, steady bool, key steadyKey) {
	n := len(b.Batches)
	if n > 0 {
		last := &b.Batches[n-1]
		if last.Scissor == sc && last.Effect == nil && !last.Hole &&
			last.Opaque == b.opaque && last.ClipMask == b.preparedMask && last.Class == class &&
			!(image != 0 && last.Image != 0 && last.Image != image) &&
			!(class == ClassGeneral && b.Classes && !b.NoClasses && (image != 0) != (last.Image != 0)) {
			// Instances with and without continuous corners share a batch, with the
			// code of those that need more.
			last.Continuous = last.Continuous || continuous
			if b.batchAreaValid && b.batchArea <= joinGlyphArea {
				if count == 1 {
					b.batchArea += area
				} else if b.batchArea == 0 {
					b.batchArea, b.batchAreaExact = area, exact
				} else {
					b.batchArea += area
					b.batchAreaExact = false
				}
			}
			if image != 0 {
				last.Image = image
				last.Chroma = b.chroma
			}
			last.Count += count
			return false, false, steadyKey{}
		}
	}
	var beforeKey steadyKey
	hadPrev := b.rp.recording && n >= 2 && b.Batches[n-2].Effect == nil && !b.Batches[n-2].Hole
	if hadPrev {
		beforeKey = steadyKeyOf(&b.Batches[n-2], b.joinSmall, b.joinPlain)
	}
	b.joinLast()
	if hadPrev && len(b.Batches) == n-1 && steadyKeyOf(&b.Batches[n-2], b.joinSmall, b.joinPlain) == beforeKey {
		steady, key = true, beforeKey
	}
	b.Batches = append(b.Batches, Batch{Start: start, Count: count, Scissor: sc, Image: image, Chroma: b.chroma, ClipMask: b.preparedMask, Opaque: b.opaque, Class: class, Continuous: continuous})
	if image == 0 {
		b.Batches[len(b.Batches)-1].Chroma = 0
	}
	b.batchArea, b.batchAreaExact, b.batchAreaValid = area, exact, true
	return true, steady, key
}

// plainFill is the shaders' second path for fills, for most of the ones a
// window draws: solid, not transformed and without a border. They then
// compute no gradient, border, dash or transform, which the general path
// does for any kind of fill, and for none the same value (the pixels are
// identical). Instances tell by their fields, as the shaders test them (an
// unset transform, solid paint, no border widths).
//
// markFill sets, for fills not transformed within a clip that is a plain
// rectangle holding the whole quad (with room for the antialiasing around
// it), Transform1.w to 3: the clip then covers every fragment by 1, and the
// shaders skip computing it. With GeneralFill it makes a plain fill take the
// general path, by giving it a border width of a hair, which with a
// transparent border color leaves the pixels as they were.
func (b *Builder) markFill(in *Instance, m scene.Affine, cur *clip) {
	if m.Set {
		return
	}
	if b.GeneralFill && in.Params[2] == float32(scene.PaintSolid) && in.UV == [4]float32{} {
		in.UV = [4]float32{1e-6, 0, 0, 0}
	}
	if !b.ClipSkip || b.NoClipSkip || in.Transform1[3] != 0 || cur.masked || cur.radii != [4]float32{} {
		return
	}
	c, r := cur.rect, scene.Rect{X: in.Rect[0], Y: in.Rect[1], W: in.Rect[2], H: in.Rect[3]}
	const room = 3 // the quad's pixel of antialiasing, and a pixel's reach
	if c.X <= r.X-room && c.Y <= r.Y-room && c.X+c.W >= r.X+r.W+room && c.Y+c.H >= r.Y+r.H+room {
		in.Transform1[3] = 3
	}
}

// shadowSplitMin is the area, in pixels, below which a shadow is not split
// around its caster: a draw call costs more than shading so few fragments.
const shadowSplitMin = 4096

// shadowCore returns the pixels that the box casting a shadow certainly
// covers whole: its rectangle less the corner curves and the antialiased
// edge. A shadow shows only outside its caster, so the shaders write nothing
// there (the coverage of the caster is 1, and the shadow is multiplied by
// what it leaves).
func shadowCore(cast scene.Rect, radii [4]float32, continuous bool) Scissor {
	var corner float32
	for _, r := range radii {
		if r < 0 {
			r = -r
		}
		if r > corner {
			corner = r
		}
	}
	if continuous {
		corner *= 1.7 // where the curves end, see ContCorner
	}
	m := corner + 2
	return Scissor{
		Left:   int32(math.Ceil(float64(cast.X + m))),
		Top:    int32(math.Ceil(float64(cast.Y + m))),
		Right:  int32(math.Floor(float64(cast.X + cast.W - m))),
		Bottom: int32(math.Floor(float64(cast.Y + cast.H - m))),
	}
}

func (s Scissor) intersect(o Scissor) Scissor {
	return Scissor{max(s.Left, o.Left), max(s.Top, o.Top), min(s.Right, o.Right), min(s.Bottom, o.Bottom)}
}

func (s Scissor) area() int64 {
	if s.Empty() {
		return 0
	}
	return int64(s.Right-s.Left) * int64(s.Bottom-s.Top)
}

// addShadow appends the instance of a shadow. A large shadow of a box
// (Cast) is drawn as several instances around that box, each with a
// scissor rectangle of its own (in bands of rows where its corners are
// round, planBands, else around its core), so that the renderers shade no
// fragment inside it, where the shadow is multiplied by zero and the
// pixels are the same either way. A shadow of a box that fills the window
// would otherwise shade, with its blur, all of it, once for each layer of
// an elevation.
func (b *Builder) addShadow(in *Instance, op *scene.Op, sigma float32) {
	cur := &b.stack[len(b.stack)-1]
	if b.NoShadowSplit || op.Cast.Empty() || op.Transform.Set || cur.scissor.Empty() {
		b.addCutPtr(in, 0, op.Transform)
		return
	}
	reach := 3*sigma + 1 // what the vertex shader grows the quad by; shadowSupport bounds it
	quad := Scissor{
		Left: int32(math.Floor(float64(op.Rect.X - reach))), Top: int32(math.Floor(float64(op.Rect.Y - reach))),
		Right: int32(math.Ceil(float64(op.Rect.X + op.Rect.W + reach))), Bottom: int32(math.Ceil(float64(op.Rect.Y + op.Rect.H + reach))),
	}.intersect(cur.scissor)
	if !op.Continuous {
		// In bands that follow round corners (bands.go).
		cast := [1]rounded{{op.Cast, in.Inner}}
		if !b.planBands(quad, nil, cast[:]) {
			b.addCutPtr(in, 0, op.Transform)
			return
		}
		b.addBands(*in, op.Transform)
		return
	}
	core := shadowCore(op.Cast, in.Inner, true)
	if !worthSplitting(core, quad) {
		b.addCutPtr(in, 0, op.Transform)
		return
	}
	b.addAround(in, op.Transform, core)
}

// addAround appends in as up to four instances around core, each with a
// scissor rectangle of its own: they tile the current clip's scissor
// rectangle less core, whatever the renderer's quad is (core must lie inside
// the quad). The pixels are the same as drawing it whole, for an instance
// that leaves the destination as it is within core. Each is cut into corners
// and their twin (addCut).
func (b *Builder) addAround(in *Instance, m scene.Affine, core Scissor) {
	cur := &b.stack[len(b.stack)-1]
	whole := cur.scissor
	hole := core.intersect(whole)
	strips := [4]Scissor{
		{whole.Left, whole.Top, whole.Right, hole.Top},
		{whole.Left, hole.Bottom, whole.Right, whole.Bottom},
		{whole.Left, hole.Top, hole.Left, hole.Bottom},
		{hole.Right, hole.Top, whole.Right, hole.Bottom},
	}
	defer b.scissorBatches(Scissor{}, false)
	for _, st := range strips {
		if st.Empty() {
			continue
		}
		b.scissorBatches(st, true)
		b.addCutPtr(in, 0, m)
	}
}

// scissorBatches makes the batches that add makes from now on scissored to sc,
// within the clip's scissor rectangle, or, when on is false, to the clip's.
// The clip's own scissor rectangle stays as it is: for a masked clip it is also
// the area of the clip's mask and the mapping the shader samples it by.
func (b *Builder) scissorBatches(sc Scissor, on bool) { b.split, b.splitScissor = on, sc }

// batchScissor returns the scissor rectangle of the batch that add starts or
// extends within the clip cur.
func (b *Builder) batchScissor(cur *clip) Scissor {
	if b.split {
		return b.splitScissor
	}
	return cur.scissor
}

// shareMax is the most pixels, in the frame, that an instance's quad may
// reach beyond its clip's scissor rectangle for sharedScissor to draw it
// with the frame's: as shadowSplitMin, about what a draw call costs.
const shareMax = shadowSplitMin

// sharedScissor returns the scissor rectangle of the batch of in, an
// instance prepared within the current clip under m: sc, its clip's, or
// the frame's, when sc would cut nothing that the shader doesn't. A batch
// ends where its scissor rectangle changes,
// and each clip's is its own, so nested clips (a cell, its caption and its
// value, in each of the cells of a card) would draw a call each, and
// interleaved with what lies between them, a call per op (#3404). The
// shaders cut the clip they are given, in.Clip, and the scissor rectangle
// the clips around it; a clip that is not masked and lies within those
// around it, as an inner clip usually does, leaves its scissor rectangle
// nothing to cut. In the frame's scissor rectangle the pixels are then the
// same: a square or circular corner (as a rectangle, sdRoundRect) covers
// nothing of a pixel beyond its rectangle's, which the clip's scissor
// rectangle holds, while continuous ones (contCoverage) antialias by a
// gradient that reaches a little farther. A mask (Transform1.w 1 or 2) cuts
// by its texture, within its area. The frame's rectangle has the GPU
// shade the fragments of the quad beyond the clip's too, at no coverage:
// only where they are few (shareMax), as a label's within its row, not a
// list's content scrolled in its viewport.
//
// Whatever the clips, an instance not transformed whose quad lies within
// sc has nothing of it cut by sc either (#4134): a row's label within the
// row, which a scrolled list's viewport cuts, so that its clip reaches out
// of the scissor rectangle the viewport gives it.
func (b *Builder) sharedScissor(in *Instance, m scene.Affine, sc Scissor) Scissor {
	frame := b.stack[0].scissor
	if sc == frame || b.split || b.NoShareClips || b.preparedMask != 0 || in.Transform1[3] == 1 || in.Transform1[3] == 2 {
		return sc
	}
	// The pixels of the quad, as the vertex shader grows it, and those a
	// transform's pixel of reach adds.
	e := float32(0)
	if k := in.Params[0]; k < 0.5 || k > 5.5 {
		e = 1
	} else if k < 1.5 {
		e = 3*in.Params[2] + 1
	}
	r := m.Bounds(scene.Rect{X: in.Rect[0] - e, Y: in.Rect[1] - e, W: in.Rect[2] + 2*e, H: in.Rect[3] + 2*e})
	if m.Set {
		r = scene.Rect{X: r.X - 2, Y: r.Y - 2, W: r.W + 4, H: r.H + 4}
	}
	quad := Scissor{int32(math.Floor(float64(max(r.X, -1e6)))), int32(math.Floor(float64(max(r.Y, -1e6)))),
		int32(math.Ceil(float64(min(r.X+r.W, 1e6)))), int32(math.Ceil(float64(min(r.Y+r.H, 1e6))))}.intersect(frame)
	if !m.Set && quad.intersect(sc) == quad {
		return frame
	}
	if continuous(in.ClipRadii) {
		return sc
	}
	c := in.Clip
	if c[2] <= 0 || c[3] <= 0 || float64(c[0]) < float64(sc.Left) || float64(c[1]) < float64(sc.Top) ||
		float64(c[0])+float64(c[2]) > float64(sc.Right) || float64(c[1])+float64(c[3]) > float64(sc.Bottom) {
		return sc
	}
	if quad.area()-quad.intersect(sc).area() > shareMax {
		return sc
	}
	return frame
}

// opaqueMin is the area, in pixels, below which a fill is not drawn as an
// opaque core with edges around it: a draw call costs more than the
// overdraw it saves.
const opaqueMin = 16384

// addOpaque appends the instance of an opaque fill as one instance in a
// batch of opaque cores, scissored to core (what occluderOf finds the fill to
// paint with its own opaque color, coverage 1 and alpha 1: blending leaves
// nothing of the destination there, so renderers write the shader's color as
// it is), and as up to four blended pieces around it, for the antialiased
// edge and the corners. The pixels are the same as drawing it whole.
func (b *Builder) addOpaque(in *Instance, m scene.Affine, core Scissor) {
	b.scissorBatches(core, true)
	b.opaque = true
	b.addCutPtr(in, 0, m)
	b.scissorBatches(Scissor{}, false)
	b.opaque = false
	b.OpaqueCores++
	b.addAround(in, m, core)
}

// worthSplitting reports whether drawing around core, a draw call for each
// side, beats shading it: core within the quad is large, and a fair part of
// the quad.
func worthSplitting(core, quad Scissor) bool {
	hole := core.intersect(quad)
	a := hole.area()
	return a >= shadowSplitMin && 4*a >= quad.area()
}

// ringCore returns the pixels that a fill of the rectangle r with corner
// radii (negative when continuous, as in Instance) and border widths bw
// (top, right, bottom, left) certainly covers whole, and whose inner edge
// does too: the outer shape's coverage and the inner one's are both 1, so
// the border's coverage, their difference, is 0 there.
func ringCore(r scene.Rect, radii, bw [4]float32, continuous bool) Scissor {
	inner, innerRadii := scene.InnerRadii(r, radii, bw)
	if inner.W <= 0 || inner.H <= 0 {
		return Scissor{}
	}
	return shadowCore(r, radii, continuous).intersect(shadowCore(inner, innerRadii, continuous))
}

// singleSideBorderQuad trims quad to the single non-zero side of a border-only
// fill when only one of bw (top, right, bottom, left) is positive: on the
// three zero-width sides the outer and inner edges coincide and the inner
// corner radii are never larger than the outer ones, so outer - inner coverage
// is 0 there. Without trimming, planBands emits a bandMargin strip along each
// zero-width side (up to three empty draw calls per header divider).
func singleSideBorderQuad(quad Scissor, r scene.Rect, radii, bw [4]float32) Scissor {
	side := -1
	for i, w := range bw {
		if w > 0 {
			if side >= 0 {
				return quad
			}
			side = i
		}
	}
	switch side {
	case 0: // top
		reach := max(bw[0], radii[0], radii[1]) + bandMargin
		quad.Bottom = min(quad.Bottom, int32(math.Ceil(float64(r.Y+reach))))
	case 1: // right
		reach := max(bw[1], radii[1], radii[2]) + bandMargin
		quad.Left = max(quad.Left, int32(math.Floor(float64(r.X+r.W-reach))))
	case 2: // bottom
		reach := max(bw[2], radii[2], radii[3]) + bandMargin
		quad.Top = max(quad.Top, int32(math.Floor(float64(r.Y+r.H-reach))))
	case 3: // left
		reach := max(bw[3], radii[0], radii[3]) + bandMargin
		quad.Right = min(quad.Right, int32(math.Ceil(float64(r.X+reach))))
	}
	return quad
}

// addFill appends the instance of a fill. A fill that draws only its border
// (a transparent solid color, a border of some width: focus rings, outlines,
// card borders around window-sized panels, and circles) is drawn as
// several instances around the core inside its border, as addShadow does,
// so that the renderers shade no fragment where the shader writes exactly
// nothing: the outer and inner coverages are both 1 there, the border's is
// their difference, and the color is transparent. Where its corners are
// round, it is drawn in bands of rows that leave out what lies outside its
// outer edge too, where both coverages are 0 (planBands). Without it a 2
// pixel ring around a 5 Mpx panel shaded the whole panel, twice over,
// through the general path. The pixels are identical.
//
// An opaque fill with a large core is drawn as that core, in a batch
// renderers draw without blending, and blended pieces around it (addOpaque).
func (b *Builder) addFill(s *scene.Scene, in *Instance, op *scene.Op, opIdx int) {
	cur := &b.stack[len(b.stack)-1]
	if b.Opaque && in.Color[3] == 1 && !op.Rect.Empty() && !cur.scissor.Empty() {
		var core Scissor
		if b.havePlan {
			core = b.plan[opIdx].occ
		} else {
			core = b.occluderOf(s, op, cur)
		}
		if !core.Empty() {
			quad := Scissor{
				Left: int32(math.Floor(float64(op.Rect.X - 1))), Top: int32(math.Floor(float64(op.Rect.Y - 1))),
				Right: int32(math.Ceil(float64(op.Rect.X + op.Rect.W + 1))), Bottom: int32(math.Ceil(float64(op.Rect.Y + op.Rect.H + 1))),
			}.intersect(cur.scissor)
			if a := core.area(); a >= opaqueMin && 2*a >= quad.area() {
				b.addOpaque(in, op.Transform, core)
				return
			}
		}
	}
	if b.NoRingSplit || op.Transform.Set || op.Paint != scene.PaintSolid || in.Color[3] != 0 || !scene.HasBorder(in.UV) ||
		op.Rect.Empty() || cur.scissor.Empty() {
		b.addCutPtr(in, 0, op.Transform)
		return
	}
	// A fill's quad reaches a pixel out of its rectangle (see the vertex shader).
	quad := Scissor{
		Left: int32(math.Floor(float64(op.Rect.X - 1))), Top: int32(math.Floor(float64(op.Rect.Y - 1))),
		Right: int32(math.Ceil(float64(op.Rect.X + op.Rect.W + 1))), Bottom: int32(math.Ceil(float64(op.Rect.Y + op.Rect.H + 1))),
	}.intersect(cur.scissor)
	if !op.Continuous {
		// In bands that follow round corners (bands.go).
		inner, innerRadii := scene.InnerRadii(op.Rect, in.Radii, in.UV)
		full := quad
		if inner.W > 0 && inner.H > 0 {
			quad = singleSideBorderQuad(quad, op.Rect, in.Radii, in.UV)
			if quad.Empty() {
				return
			}
		}
		edges := [2]rounded{{op.Rect, in.Radii}, {inner, innerRadii}}
		if b.planBands(quad, &edges[0], edges[:]) {
			b.addBands(*in, op.Transform)
			return
		}
		if quad != full && full.area()-quad.area() > bandCost {
			b.scissorBatches(quad, true)
			b.addCutPtr(in, 0, op.Transform)
			b.scissorBatches(Scissor{}, false)
			return
		}
		b.addCutPtr(in, 0, op.Transform)
		return
	}
	core := ringCore(op.Rect, in.Radii, in.UV, true)
	if !worthSplitting(core, quad) {
		b.addCutPtr(in, 0, op.Transform)
		return
	}
	b.addAround(in, op.Transform, core)
}

// addEffect appends the instance of an effect within the current clip, in
// a batch of its own, which reads its backdrop first when it reads one.
func (b *Builder) addEffect(s *scene.Scene, op *scene.Op) {
	cur := &b.stack[len(b.stack)-1]
	if cur.scissor.Empty() {
		return
	}
	fx := &s.Effects[op.Start]
	if fx.Masked() {
		b.addMaskedEffect(s, op, fx, cur)
		return
	}
	if fx.InstanceCount() > 0 {
		if add := addInstances.Load(); add != nil {
			(*add)(b, op, fx, cur)
		}
		return
	}
	p := &fx.Params
	in := Instance{
		Rect: rect(op.Rect), Radii: scene.Corners(op.Rect, op.Radii, op.Continuous),
		Inner: p[0], Color: p[1], Color2: p[2], Border: p[3], Grad: p[4],
		Clip: rect(cur.rect), ClipRadii: cur.radii,
		Params: [4]float32{6, 0, 1, opacity(op.Opacity)},
	}
	if !b.prepare(&in, op.Transform, cur) {
		return
	}
	batch := Batch{Start: len(b.Instances), Count: 1, Scissor: cur.scissor, Effect: fx.Effect, ClipMask: b.preparedMask}
	if fx.Effect.Shader != nil {
		batch.Shader, batch.Uniforms = fx, b.uniformsOf(fx)
		for i, img := range fx.Images {
			if img != nil && img.W > 0 && img.H > 0 && b.imageTexture != nil {
				batch.Textures[i] = b.imageTexture(img)
			}
		}
	}
	if fx.Effect.Backdrop {
		bk := s.BackdropOf(op.Transform.Bounds(op.Rect), fx.Blur, s.Width, s.Height)
		if bk.Area.Empty() {
			return
		}
		b.Backdrops = append(b.Backdrops, bk)
		batch.Backdrop = len(b.Backdrops)
		tw, th := bk.Size()
		in.UV = [4]float32{float32(bk.Area.Min.X), float32(bk.Area.Min.Y), float32(tw), float32(th)}
		in.Params[2] = float32(bk.Down)
	}
	b.Batches = append(b.Batches, batch)
	b.batchAreaValid = false
	b.rp.lastFreshRun = -1
	b.Instances = append(b.Instances, in)
}

// addMaskedEffect appends the instances of a shader's effect filling mask
// glyphs (scene.EffectOp.Glyphs), in a batch of their own: each glyph's,
// as OpGlyphs has it, with 1 in Params[1], and the point the shader's
// positions start from in Grad.
func (b *Builder) addMaskedEffect(s *scene.Scene, op *scene.Op, fx *scene.EffectOp, cur *clip) {
	a := s.MaskAtlas
	if a == nil || fx.Effect.Shader == nil || fx.Effect.Backdrop {
		return
	}
	batch := Batch{Start: len(b.Instances), Scissor: cur.scissor, Effect: fx.Effect, Shader: fx, Uniforms: b.uniformsOf(fx)}
	for i, img := range fx.Images {
		if img != nil && img.W > 0 && img.H > 0 && b.imageTexture != nil {
			batch.Textures[i] = b.imageTexture(img)
		}
	}
	aw, ah := float32(a.W), float32(a.H)
	first := true
	for gi := fx.Glyphs[0]; gi < fx.Glyphs[1]; gi++ {
		g := &s.Glyphs[gi]
		if g.Colored || g.Subpixel {
			continue
		}
		text := s.Text.Of(g)
		boost := float32(0)
		if g.Thin && !g.Shape {
			boost = scene.ThinBoost
		}
		in := Instance{
			Rect:   [4]float32{float32(math.Round(float64(g.X))), float32(math.Round(float64(g.Y))), float32(g.UW), float32(g.VH)},
			Radii:  text.GammaRatios,
			Inner:  [4]float32{text.Contrast, boost},
			UV:     [4]float32{float32(g.U) / aw, float32(g.V) / ah, float32(g.U+g.UW) / aw, float32(g.V+g.VH) / ah},
			Grad:   [4]float32{fx.Origin[0], fx.Origin[1], 1, 0},
			Params: [4]float32{6, 1, 0, opacity(op.Opacity)},
		}
		if !b.prepare(&in, op.Transform.Mul(s.GlyphTransform(g)), cur) {
			continue
		}
		if first {
			batch.ClipMask, first = b.preparedMask, false
		}
		b.Instances = append(b.Instances, in)
		batch.Count++
	}
	if batch.Count > 0 {
		b.Batches = append(b.Batches, batch)
		b.batchAreaValid = false
		b.rp.lastFreshRun = -1
	}
}

// addInstances is Builder.addInstances once EnableInstances was called.
var addInstances atomic.Pointer[func(b *Builder, op *scene.Op, fx *scene.EffectOp, cur *clip)]

// EnableInstances makes builders build the effects that paint quads
// (scene.EffectOp.Instances), which they leave out before. Package ui calls
// it as it paints one (Painter.ShaderInstances), on any goroutine: apps
// that never do carry none of the code.
func EnableInstances() {
	if addInstances.Load() == nil {
		f := (*Builder).addInstances
		addInstances.CompareAndSwap(nil, &f)
	}
}

// addInstances appends the quads of a shader's effect drawing instances
// (scene.EffectOp.Instances), in a batch of their own, which renderers draw
// with one instanced draw: each quad's instance its rectangle, rounded by
// the op's radii, its data in the slots of an effect's parameters (Inner,
// Color, Color2 and Border, zero beyond the data), and in Grad its size in
// DIPs, 2 and its index, which the shader's code reads.
func (b *Builder) addInstances(op *scene.Op, fx *scene.EffectOp, cur *clip) {
	if fx.Effect.Shader == nil || fx.Effect.Backdrop {
		return
	}
	// What every quad shares: the transform and the clip.
	shared := Instance{Rect: rect(op.Rect), Params: [4]float32{6, 0, 1, opacity(op.Opacity)}}
	if !b.prepare(&shared, op.Transform, cur) {
		return
	}
	batch := Batch{Start: len(b.Instances), Scissor: cur.scissor, Effect: fx.Effect, ClipMask: b.preparedMask, Shader: fx, Uniforms: b.uniformsOf(fx)}
	for i, img := range fx.Images {
		if img != nil && img.W > 0 && img.H > 0 && b.imageTexture != nil {
			batch.Textures[i] = b.imageTexture(img)
		}
	}
	for k := range fx.InstanceCount() {
		quad, size := fx.InstanceRect(k)
		if quad.Empty() {
			continue
		}
		in := shared
		in.Rect, in.Radii = rect(quad), scene.Corners(quad, op.Radii, op.Continuous)
		var data [4][4]float32
		for j, w := range fx.InstanceData(k) {
			if j < scene.MaxInstanceData {
				data[j/4][j%4] = math.Float32frombits(w)
			}
		}
		in.Inner, in.Color, in.Color2, in.Border = data[0], data[1], data[2], data[3]
		in.Grad = [4]float32{size[0], size[1], 2, float32(int(fx.Instance) + k)}
		b.Instances = append(b.Instances, in)
		batch.Count++
	}
	if batch.Count > 0 {
		b.Batches = append(b.Batches, batch)
		b.batchAreaValid = false
		b.rp.lastFreshRun = -1
	}
}

// uniformsOf returns the words of fx's uniforms to draw with: its wide
// ones, for a wide gamut, when it has them.
func (b *Builder) uniformsOf(fx *scene.EffectOp) []uint32 {
	if b.Wide && fx.WideUniforms != nil {
		return fx.WideUniforms
	}
	return fx.Uniforms
}

// addHole appends a hole within the current clip, in a batch of holes:
// an opaque fill, whose coverage the renderers take away.
func (b *Builder) addHole(op *scene.Op) {
	cur := &b.stack[len(b.stack)-1]
	in := Instance{
		Rect: rect(op.Rect), Radii: scene.Corners(op.Rect, op.Radii, op.Continuous),
		Color:  [4]float32{0, 0, 0, 1},
		Params: [4]float32{0, 0, float32(scene.PaintSolid), opacity(op.Opacity)},
	}
	if !b.prepare(&in, op.Transform, cur) {
		return
	}
	class, continuous := b.classOf(&in)
	n := len(b.Batches)
	if n > 0 && b.Batches[n-1].Hole && b.Batches[n-1].Scissor == cur.scissor && b.Batches[n-1].ClipMask == b.preparedMask {
		if b.Batches[n-1].Class != class {
			b.Batches[n-1].Class = ClassGeneral // holes are few
		}
		b.Batches[n-1].Continuous = b.Batches[n-1].Continuous || continuous
	} else {
		b.Batches = append(b.Batches, Batch{Start: len(b.Instances), Scissor: cur.scissor, Hole: true, ClipMask: b.preparedMask, Class: class, Continuous: continuous})
		b.batchAreaValid = false
		b.rp.lastFreshRun = -1
	}
	b.Instances = append(b.Instances, in)
	b.Batches[len(b.Batches)-1].Count++
}

// classOf is classOf, or the general class under NoClasses.
func (b *Builder) classOf(in *Instance) (Class, bool) {
	if !b.Classes || b.NoClasses {
		return ClassGeneral, false
	}
	c, cont := classOf(in)
	if b.GeneralClasses&(1<<c) != 0 {
		return ClassGeneral, false
	}
	return c, cont
}

func rect(r scene.Rect) [4]float32 { return [4]float32{r.X, r.Y, r.W, r.H} }

var u8Norm [256]float32

func init() {
	for i := range u8Norm {
		u8Norm[i] = float32(i) / 255
	}
}

func straight(c scene.Color) [4]float32 {
	return [4]float32{u8Norm[c.R], u8Norm[c.G], u8Norm[c.B], u8Norm[c.A]}
}

// round32 returns float32(math.Round(float64(x))).
func round32(x float32) float32 {
	if x > 0 && x < 1<<23 {
		return float32(int32(float64(x) + 0.5))
	}
	return round32Slow(x)
}

//go:noinline
func round32Slow(x float32) float32 {
	if x == 0 {
		return x
	}
	return float32(math.Round(float64(x)))
}

// wideOf returns the colors outside the sRGB gamut of an op or a glyph of
// s whose Wide is i, or nil when it has none or b does not draw them.
func (b *Builder) wideOf(s *scene.Scene, i uint16) *scene.WideColors {
	if !b.Wide || i == 0 || int(i) > len(s.Wide) {
		return nil
	}
	return &s.Wide[i-1]
}

// wideColor returns the color of w that bit names, or c when w has none.
func wideColor(w *scene.WideColors, bit scene.WideSet, c scene.Color) [4]float32 {
	if w == nil || w.Set&bit == 0 {
		return straight(c)
	}
	switch bit {
	case scene.WideColor:
		return w.Color
	case scene.WideColor2:
		return w.Color2
	}
	return w.Border
}

func opacity(o float32) float32 {
	if o == 0 {
		return 1
	}
	return o
}
