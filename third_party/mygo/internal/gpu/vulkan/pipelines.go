//go:build linux && !android && (amd64 || arm64 || loong64)

package vulkan

import (
	"fmt"
	"os"
	"sync"
	"unsafe"

	"github.com/egoist/mygo/internal/gpu"
)

// The pipelines of the classes of batches (gpu.Class) are the fragment
// shader specialized for them (its specialization constants), which the
// driver compiles as it makes the pipeline: up to tens of milliseconds. A
// frame never waits for one: pipeFor returns the general pipeline, which
// draws the same pixels, until the device's worker goroutine made the
// specialized one, which every renderer of the device then draws with. The
// pipeline cache, kept in a file between runs (device.saveCache), makes
// them at once the next time.

// blendMode is how a pipeline blends the shader's colors with the target.
type blendMode uint8

const (
	blendOver blendMode = iota // premultiplied colors over what is drawn
	blendHole                  // takes the coverage of holes away
	blendNone                  // none: writes the colors, for opaque cores
)

// pipeKey names a pipeline: the format of the target, the classes of its
// batches (gpu.Batch.Classes: one, or those of joined batches) and whether
// its instances have continuous corners, and how it blends.
type pipeKey struct {
	format  uint32
	classes uint32
	cont    bool
	mode    blendMode
}

// passKey names the pipeline of a pass computing backdrops.
type passKey struct {
	format uint32
	blur   bool
}

// general is the class of the full general pipeline (all op kinds,
// transforms and continuous corners).
const general = 1 << gpu.ClassGeneral

// plainGeneral is the class of the untransformed general pipeline: every
// op kind without transforms (kTransformed=false). Without kTransformed
// (and, when cont is false, kContinuous=false), the shader is much smaller
// and compiles several times faster than the full general pipeline while
// drawing the same pixels for untransformed batches.
const plainGeneral = (1<<gpu.NumClasses - 1) &^ general

// syncPipelines makes pipeFor make a missing pipeline at once, for tests
// that compare the specialized pipelines with the general ones.
var syncPipelines bool

// classConstants are the specialization constants (shader.glsl) of each
// class of batches: whether the fragment shader has the code of instances
// under a transform, continuous corners, plain fills, other fills,
// shadows, glyphs, subpixel glyphs and images. A shader of several classes
// has the constants of each.
var classConstants = [gpu.NumClasses][8]bool{
	gpu.ClassGeneral:  {true, true, true, true, true, true, true, true},
	gpu.ClassPlain:    {2: true},
	gpu.ClassFill:     {3: true},
	gpu.ClassShadow:   {4: true},
	gpu.ClassGlyph:    {5: true},
	gpu.ClassSubpixel: {6: true},
	gpu.ClassImage:    {7: true},
}

// warmer is the device's worker making pipelines, and what it made.
type warmer struct {
	mu      sync.Mutex
	queued  map[pipeKey]bool
	work    chan pipeKey
	wg      sync.WaitGroup
	closed  bool
	warmed  map[uint32]bool  // the formats whose likely pipelines were asked for
	opaque  map[pipeKey]bool // the opaque fallback pipelines asked for
	nbuilt  int
	nfailed int
}

// specializable reports whether batches of the classes cl blended as mode
// draw with a specialized pipeline in targets of format.
func specializable(format, cl uint32, mode blendMode) bool {
	if cl&general != 0 || cl >= 1<<gpu.NumClasses {
		return false
	}
	if format == formatR16G16B16A16Float {
		// As Metal's: a shadow's blur (erf, exp) may round a unit in the
		// last place of a half apart between the general shader and a
		// specialized one, so shadows keep the general shader there, and
		// the cores blend (coresBlend).
		return cl&(1<<gpu.ClassShadow) == 0 && mode != blendNone
	}
	return true
}

// coresBlend reports whether the cores of opaque fills draw blended in
// targets of format: float16 targets blend them, as Metal's do, which
// hides the rasterizer's noise in a coverage of 1 in the alpha.
func coresBlend(format uint32) bool { return format == formatR16G16B16A16Float }

// warmSet returns the pipelines that frames most likely draw with in a
// target of format: every class without continuous corners drawn over
// what is there, the plain and other fills drawn as opaque cores, and the
// classes that small batches join most. Continuous corners are macOS-only
// in MyGo's themes, so pipelines with them are built on demand when a
// batch uses them.
func warmSet(format uint32) (keys []pipeKey) {
	for _, cl := range []uint32{1 << gpu.ClassPlain, 1 << gpu.ClassGlyph, 1 << gpu.ClassImage, 1 << gpu.ClassFill, 1 << gpu.ClassShadow, 1 << gpu.ClassSubpixel,
		1<<gpu.ClassShadow | 1<<gpu.ClassPlain, 1<<gpu.ClassPlain | 1<<gpu.ClassGlyph} {
		if specializable(format, cl, blendOver) {
			keys = append(keys, pipeKey{format, cl, false, blendOver})
		}
		if (cl == 1<<gpu.ClassPlain || cl == 1<<gpu.ClassFill) && specializable(format, cl, blendNone) {
			keys = append(keys, pipeKey{format, cl, false, blendNone})
		}
	}
	return keys
}

// specFor returns the specialization constants (shader.glsl) of k.
func specFor(k pipeKey) [8]uint32 {
	var spec [8]uint32
	for i := range spec {
		for c, on := range classConstants {
			if on[i] && k.classes&(1<<c) != 0 || i == 1 && k.cont {
				spec[i] = 1
			}
		}
	}
	return spec
}

// fallbackKey returns the general pipeline key that can draw batches of
// classes cl (with continuous corners when cont) in format blended as mode.
func fallbackKey(format, cl uint32, cont bool, mode blendMode) pipeKey {
	if mode == blendNone && coresBlend(format) {
		mode = blendOver
	}
	// Float16 shadows keep the full general pipeline so shadow blur
	// matches the general shader to the last bit (see specializable).
	if cl&general != 0 || cl >= 1<<gpu.NumClasses || format == formatR16G16B16A16Float {
		return pipeKey{format: format, classes: general, cont: true, mode: mode}
	}
	return pipeKey{format: format, classes: plainGeneral, cont: cont, mode: mode}
}

// generalPipe returns the general pipeline k (from fallbackKey), making
// it the first time.
func (d *device) generalPipe(k pipeKey) (uintptr, error) {
	if k.mode == blendNone && coresBlend(k.format) {
		k.mode = blendOver
	}
	d.mu.Lock()
	p, ok := d.pipelines[k]
	d.mu.Unlock()
	if ok && p != 0 {
		return p, nil
	}
	var spec *[8]uint32
	if k.classes != general {
		s := specFor(k)
		spec = &s
	}
	p, err := d.newPipeline(d.fs, spec, k.format, k.mode, d.dual)
	if err != nil {
		return 0, err
	}
	d.mu.Lock()
	defer d.mu.Unlock()
	if q := d.pipelines[k]; q != 0 {
		call(d.vk.destroyPipeline, d.dev, p, 0)
		return q, nil
	}
	d.pipelines[k] = p
	d.cacheSaveDirty = true
	return p, nil
}

// pipeFor returns the pipeline drawing batches of the classes cl in
// targets of format, blended as mode, and whether it is a general one
// standing in for a specialized one being made. It never waits for a
// compile, but with syncPipelines.
func (d *device) pipeFor(format, cl uint32, cont bool, mode blendMode) (pipe uintptr, fallback bool, err error) {
	if mode == blendNone && coresBlend(format) {
		mode = blendOver
	}
	specOK := specializable(format, cl, mode)
	k := pipeKey{format, cl, cont, mode}
	if specOK {
		d.mu.Lock()
		p, known := d.pipelines[k]
		d.mu.Unlock()
		if known && p != 0 {
			return p, false, nil
		}
		if syncPipelines && !known {
			d.buildPipeline(k)
			d.mu.Lock()
			p = d.pipelines[k]
			d.mu.Unlock()
			if p != 0 {
				return p, false, nil
			}
		}
	}
	fk := fallbackKey(format, cl, cont, mode)
	if mode == blendNone && !syncPipelines && !d.made(fk) {
		// Opaque cores blended over draw the same pixels, as coresBlend's
		// do. The first frame uses the already-prepared blended pipeline,
		// and the opaque one is made in the background meanwhile.
		d.opaqueLater(fk)
		mode = blendOver
		specOK = specializable(format, cl, mode)
		k = pipeKey{format, cl, cont, mode}
		fk = fallbackKey(format, cl, cont, mode)
		if specOK {
			d.mu.Lock()
			p, known := d.pipelines[k]
			d.mu.Unlock()
			if known && p != 0 {
				return p, false, nil
			}
		}
	}
	gen, err := d.generalPipe(fk)
	if err != nil || !specOK {
		return gen, false, err
	}
	d.mu.Lock()
	p, known := d.pipelines[k]
	d.mu.Unlock()
	if known {
		if p == 0 {
			return gen, false, nil // failed: the general one
		}
		return p, false, nil
	}
	d.warm(format)
	d.enqueue(k)
	return gen, true, nil
}

// made reports whether the pipeline k is made.
func (d *device) made(k pipeKey) bool {
	d.mu.Lock()
	defer d.mu.Unlock()
	return d.pipelines[k] != 0
}

// opaqueLater makes the opaque general fallback pipeline fk in the
// background, once.
func (d *device) opaqueLater(fk pipeKey) {
	w := &d.warmer
	w.mu.Lock()
	defer w.mu.Unlock()
	if w.closed || w.opaque[fk] {
		return
	}
	if w.opaque == nil {
		w.opaque = map[pipeKey]bool{}
	}
	w.opaque[fk] = true
	w.wg.Add(1)
	goLater(func() {
		defer w.wg.Done()
		if _, err := d.generalPipe(fk); err != nil {
			fmt.Fprintf(os.Stderr, "%v: drawing opaque cores blended\n", err)
		}
		d.saveCache()
		trimHeap()
	})
}

// goLater runs f in the background: a test holds it back.
var goLater = func(f func()) { go f() }

// warm asks the worker for the likely pipelines of format, once.
func (d *device) warm(format uint32) {
	w := &d.warmer
	w.mu.Lock()
	done := w.warmed[format]
	if w.warmed == nil {
		w.warmed = map[uint32]bool{}
	}
	w.warmed[format] = true
	w.mu.Unlock()
	if done || syncPipelines {
		return
	}
	for _, k := range warmSet(format) {
		d.enqueue(k)
	}
}

// enqueue asks the worker for the pipeline k, unless it is made or asked
// for, starting the worker the first time. It never blocks: a full queue
// drops the request, which the next frame makes again.
func (d *device) enqueue(k pipeKey) {
	w := &d.warmer
	d.mu.Lock()
	_, made := d.pipelines[k]
	d.mu.Unlock()
	w.mu.Lock()
	defer w.mu.Unlock()
	if made || w.closed || w.queued[k] {
		return
	}
	if w.work == nil {
		w.queued = map[pipeKey]bool{}
		w.work = make(chan pipeKey, 128)
		w.wg.Add(1)
		go d.pipelineWorker()
	}
	select {
	case w.work <- k:
		w.queued[k] = true
	default:
	}
}

// pipelineWorker makes the pipelines asked for, until the device goes,
// and writes the pipeline cache as it runs out of work.
func (d *device) pipelineWorker() {
	w := &d.warmer
	defer w.wg.Done()
	for k := range w.work {
		w.mu.Lock()
		closed := w.closed
		w.mu.Unlock()
		if closed {
			return
		}
		d.buildPipeline(k)
		w.mu.Lock()
		delete(w.queued, k)
		idle := len(w.queued) == 0
		w.mu.Unlock()
		if idle {
			d.saveCache()
			trimHeap()
		}
	}
}

// buildPipeline makes the specialized pipeline k, unless made.
func (d *device) buildPipeline(k pipeKey) {
	d.mu.Lock()
	_, made := d.pipelines[k]
	d.mu.Unlock()
	if made {
		return
	}
	spec := specFor(k)
	p, err := d.newPipeline(d.fs, &spec, k.format, k.mode, d.dual)
	if err != nil {
		fmt.Fprintf(os.Stderr, "%v: drawing with the general shader\n", err)
	}
	d.mu.Lock()
	if q, ok := d.pipelines[k]; ok {
		if p != 0 {
			call(d.vk.destroyPipeline, d.dev, p, 0)
		}
		p = q
	}
	d.pipelines[k] = p
	d.cacheSaveDirty = true
	d.mu.Unlock()
	d.warmer.mu.Lock()
	if err != nil {
		d.warmer.nfailed++
	} else {
		d.warmer.nbuilt++
	}
	d.warmer.mu.Unlock()
}

// stopWarmer ends the worker and waits for it.
func (d *device) stopWarmer() {
	w := &d.warmer
	w.mu.Lock()
	if w.work != nil && !w.closed {
		close(w.work)
	}
	w.closed = true
	w.mu.Unlock()
	w.wg.Wait()
}

// newPipeline makes a pipeline drawing instances with the vertex shader
// and the fragment shader fs, specialized with spec unless nil, into
// targets of format, blending as mode says, with a second color when dual.
func (d *device) newPipeline(fs uintptr, spec *[8]uint32, format uint32, mode blendMode, dual bool) (uintptr, error) {
	main := cstr("main")
	stages := [2]pipelineShaderStageCreateInfo{
		{sType: stPipelineShaderStageCreateInfo, stage: shaderStageVertex, module: d.vs, name: main},
		{sType: stPipelineShaderStageCreateInfo, stage: shaderStageFragment, module: fs, name: main},
	}
	var entries [8]specializationMapEntry
	var si specializationInfo
	if spec != nil {
		for i := range entries {
			entries[i] = specializationMapEntry{id: uint32(i), offset: uint32(4 * i), size: 4}
		}
		si = specializationInfo{entryCount: 8, entries: unsafe.Pointer(&entries[0]), dataSize: 32, data: unsafe.Pointer(&spec[0])}
		stages[1].spec = unsafe.Pointer(&si)
	}
	blend := pipelineColorBlendAttachmentState{enable: 1, srcColor: blendOne, dstColor: blendOneMinusSrcAlpha, srcAlpha: blendOne,
		dstAlpha: blendOneMinusSrcAlpha, writeMask: colorComponentAll}
	if dual {
		// The shader's second color is the source's alpha of each channel.
		blend.dstColor, blend.dstAlpha = blendOneMinusSrc1Color, blendOneMinusSrc1Alpha
	}
	switch mode {
	case blendHole:
		blend.srcColor, blend.srcAlpha = blendZero, blendZero
	case blendNone:
		blend.enable = 0
	}
	return d.graphicsPipeline(stages[:], d.layout, format, &blend)
}

// effectVariant is the code an effect's fragment shader keeps of what its
// tail draws (effect.glsl): bits for instances under a transform, with
// continuous corners, and mask glyphs. Without them the driver compiles
// a shader as large as the general one around every effect, which spills
// registers on some GPUs and runs several times as slow there (#2955).
type effectVariant uint8

const (
	effectTransformed effectVariant = 1 << iota
	effectContinuous
	effectGlyph
	numEffectVariants = 1 << iota
)

// effectVariantOf returns the variant drawing the instances inst of an
// effect's batch: the code of each that any of them needs, as classOf
// (internal/gpu) tells it for the renderer's own instances.
func effectVariantOf(inst []gpu.Instance) effectVariant {
	neg := func(r [4]float32) bool { return r[0] < 0 || r[1] < 0 || r[2] < 0 || r[3] < 0 }
	var v effectVariant
	for i := range inst {
		in := &inst[i]
		if in.Transform0[3] > 0.5 {
			v |= effectTransformed
		}
		// The shader cuts the clip itself unless a mask or the builder
		// does.
		if in.Transform1[3] == 0 && neg(in.ClipRadii) || neg(in.Radii) {
			v |= effectContinuous
		}
		if in.Params[1] > 0.5 {
			v |= effectGlyph
		}
	}
	return v
}

// newEffectPipeline makes the pipeline of an effect's fragment module fs,
// specialized as v says, blending its premultiplied colors over what is
// drawn. The constants of the fills, shadows and images, which the tail
// does not read, keep their defaults.
func (d *device) newEffectPipeline(fs uintptr, format uint32, v effectVariant) (uintptr, error) {
	on := func(bit effectVariant) uint32 {
		if v&bit != 0 {
			return 1
		}
		return 0
	}
	// kTransformed, kContinuous and kGlyph are 0, 1 and 5 (shader.glsl).
	spec := [8]uint32{on(effectTransformed), on(effectContinuous), 1, 1, 1, on(effectGlyph), 1, 1}
	return d.newPipeline(fs, &spec, format, blendOver, false)
}

// passPipe returns the pipeline of the down pass, or the blur pass, into
// targets of format, making it the first time.
func (d *device) passPipe(format uint32, blur bool) (uintptr, error) {
	k := passKey{format, blur}
	d.mu.Lock()
	p := d.passPipes[k]
	d.mu.Unlock()
	if p != 0 {
		return p, nil
	}
	fs := d.down
	if blur {
		fs = d.blur
	}
	main := cstr("main")
	stages := [2]pipelineShaderStageCreateInfo{
		{sType: stPipelineShaderStageCreateInfo, stage: shaderStageVertex, module: d.passVS, name: main},
		{sType: stPipelineShaderStageCreateInfo, stage: shaderStageFragment, module: fs, name: main},
	}
	blend := pipelineColorBlendAttachmentState{writeMask: colorComponentAll}
	p, err := d.graphicsPipeline(stages[:], d.passLayout, format, &blend)
	if err != nil {
		return 0, err
	}
	d.mu.Lock()
	defer d.mu.Unlock()
	if q := d.passPipes[k]; q != 0 {
		call(d.vk.destroyPipeline, d.dev, p, 0)
		return q, nil
	}
	d.passPipes[k] = p
	d.cacheSaveDirty = true
	return p, nil
}

// graphicsPipeline makes a pipeline drawing triangle strips without
// vertex buffers, with a dynamic viewport and scissor, into one color
// attachment of format (dynamic rendering).
func (d *device) graphicsPipeline(stages []pipelineShaderStageCreateInfo, layout uintptr, format uint32, blend *pipelineColorBlendAttachmentState) (uintptr, error) {
	vi := pipelineVertexInputStateCreateInfo{sType: stPipelineVertexInputStateInfo}
	ia := pipelineInputAssemblyStateCreateInfo{sType: stPipelineInputAssemblyStateInfo, topology: topologyTriangleStrip}
	vp := pipelineViewportStateCreateInfo{sType: stPipelineViewportStateInfo, viewportCount: 1, scissorCount: 1}
	rs := pipelineRasterizationStateCreateInfo{sType: stPipelineRasterizationStateInfo, lineWidth: 1}
	ms := pipelineMultisampleStateCreateInfo{sType: stPipelineMultisampleStateInfo, samples: sampleCount1}
	cb := pipelineColorBlendStateCreateInfo{sType: stPipelineColorBlendStateInfo, attachmentCount: 1, attachments: unsafe.Pointer(blend)}
	dyn := [2]uint32{dynamicViewport, dynamicScissor}
	ds := pipelineDynamicStateCreateInfo{sType: stPipelineDynamicStateInfo, count: 2, states: unsafe.Pointer(&dyn[0])}
	rendering := pipelineRenderingCreateInfo{sType: stPipelineRenderingCreateInfo, colorCount: 1, colorFormats: unsafe.Pointer(&format)}
	ci := graphicsPipelineCreateInfo{
		sType: stGraphicsPipelineCreateInfo, next: unsafe.Pointer(&rendering),
		stageCount: uint32(len(stages)), stages: unsafe.Pointer(&stages[0]),
		vertexInput: unsafe.Pointer(&vi), inputAssembly: unsafe.Pointer(&ia), viewport: unsafe.Pointer(&vp),
		rasterization: unsafe.Pointer(&rs), multisample: unsafe.Pointer(&ms), colorBlend: unsafe.Pointer(&cb),
		dynamic: unsafe.Pointer(&ds), layout: layout, basePipelineIx: -1,
	}
	var p uintptr
	if err := check("vkCreateGraphicsPipelines", call(d.vk.createGraphicsPipelines, d.dev, d.cache, 1, uintptr(unsafe.Pointer(&ci)), 0, uintptr(unsafe.Pointer(&p)))); err != nil {
		return 0, err
	}
	return p, nil
}

// pipelineCounts returns how many specialized pipelines the worker made and
// how many failed, for tests.
func (d *device) pipelineCounts() (built, failed int) {
	d.warmer.mu.Lock()
	defer d.warmer.mu.Unlock()
	return d.warmer.nbuilt, d.warmer.nfailed
}
