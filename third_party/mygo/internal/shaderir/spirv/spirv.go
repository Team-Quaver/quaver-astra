// Package spirv compiles programs of package shaderir, the shaders of
// package ui/shader, to SPIR-V for the Vulkan renderer, in Go: Vulkan
// compiles no source at run time.
//
// The renderer gives a module of its own, its effect fragment shader
// (scene.Effect) compiled ahead of time with a stand-in effect function,
// and Effect makes of it the module of a program: it keeps the module's
// declarations, adds the program's functions, its uniform block and its
// images, and replaces the body of the effect function with a call of
// the program's fragment entry point, as ui/shader's GLSL code calls it.
package spirv

import (
	"errors"
	"fmt"
	"slices"
	"strings"

	"github.com/egoist/mygo/internal/shaderir"
)

// Descriptors of the module Effect writes: the uniform block and the
// images are in DescriptorSet, the block at UniformBinding and image i
// (sampler2D Ti) at ImageBinding+i.
const (
	DescriptorSet  = 1
	UniformBinding = 0
	ImageBinding   = 1
)

// Options are how Effect compiles a program.
type Options struct {
	// Instance, unless empty, names a uniform of the program
	// (shaderir.Program.UniformNames), of type [5]vec4, that the renderer
	// sets for each instance it draws rather than with the uniforms
	// (ui/shader's DrawInstances; shader.InstanceUniform): the functions
	// read in its place a private global variable, which the effect
	// function assigns from the effect's parameters, as package glsl's
	// Options.Instance. The uniform keeps its room in the block.
	Instance string
	// Demote makes discard demote the invocation to a helper
	// (OpDemoteToHelperInvocation, SPV_EXT_demote_to_helper_invocation),
	// which goes on taking part in its quad's derivatives, rather than
	// end it (OpKill), after which they are undefined: for a device with
	// shaderDemoteToHelperInvocation (VK_EXT_shader_demote_to_helper_invocation,
	// Vulkan 1.3).
	Demote bool
}

// EffectFunction is the prefix of the name (OpName) of the effect
// function in the renderer's module: glslang names it after its
// signature, effect(vf2;struct-Effect-...;.
const EffectFunction = "effect("

// Effect returns the module of the renderer's effect fragment shader stub
// in which the effect function, of GLSL's
//
//	vec4 effect(vec2 p, Effect e)
//
// where Effect is the renderer's struct of an effect's parameters
// (vec4 rect, radii, p0, p1, p2, p3, p4, area; float down; vec4
// transform0, transform1, transform2), calls p's fragment entry point, as
// ui/shader's GLSL code does:
//
//	vec4 effect(vec2 p, Effect e) {
//		bool many = e.p4.z > 1.5;
//		shaderInstance[0..3] = many ? e.p0..e.p3 : vec4(0.0);
//		shaderInstance[4] = many ? vec4(e.p4.w, e.p4.xy, 1.0) : vec4(0.0);
//		return shaderFragment(vec4(p, 0.0, 1.0), (p - (e.p4.z > 0.5 && !many ? e.p4.xy : e.rect.xy)) / U2);
//	}
//
// p is in pixels from the target's top left corner, y going down, as
// Vulkan's; images' rows go down. The uniforms are the members U0, U1, ...
// of the std140 uniform block ShaderUniforms (UniformLanes), and image i
// the sampler2D Ti, in DescriptorSet, the block at UniformBinding and the
// images that p reads from ImageBinding. stub is left as it is.
func Effect(p *shaderir.Program, stub []uint32, o Options) ([]uint32, error) {
	return compile(p, stub, o, false)
}

// failure is a panic of the compiler that Effect returns as its error.
type failure struct{ err error }

func fail(format string, args ...any) {
	panic(failure{fmt.Errorf("spirv: "+format, args...)})
}

// funcInfo is a function of the program: its id and its type's.
type funcInfo struct {
	f        *shaderir.Func
	id, typ  uint32
	params   []uint32 // the ids of the types of its parameters
	compiled bool
}

// compiler compiles a program into a module.
type compiler struct {
	m          *module
	p          *shaderir.Program
	types      map[string]uint32
	consts     map[string]uint32
	aggregates map[string]uint32
	layouts    map[string]uint32
	isConst    map[uint32]bool
	structs    int
	glsl       uint32 // GLSL.std.450
	funcs      map[int]*funcInfo
	order      []*funcInfo
	block      uint32 // the uniform block's variable, once declared
	samplers   [4]uint32
	instance   int // the index of the instance uniform, or -1
	instVar    uint32
	imageQuery bool
	demote     bool     // Options.Demote
	demoted    bool     // a function demotes
	globals    []uint32 // the global variables declared, for the entry point's interface
}

func compile(p *shaderir.Program, stub []uint32, o Options, all bool) (words []uint32, err error) {
	defer func() {
		if r := recover(); r != nil {
			if f, ok := r.(failure); ok {
				words, err = nil, f.err
				return
			}
			words, err = nil, fmt.Errorf("spirv: %v", r)
		}
	}()
	lib, entry, funcs := p.FragmentLibrary()
	if all {
		funcs = nil
		for i := range lib.Funcs {
			funcs = append(funcs, &lib.Funcs[i])
		}
	} else if entry == nil {
		return nil, errors.New("spirv: the program has no fragment entry point")
	}
	m, err := parse(slices.Clone(stub))
	if err != nil {
		return nil, err
	}
	c := &compiler{m: m, p: lib, types: map[string]uint32{}, consts: map[string]uint32{}, aggregates: map[string]uint32{},
		layouts: map[string]uint32{}, isConst: map[uint32]bool{}, funcs: map[int]*funcInfo{}, instance: -1, demote: o.Demote}
	c.seed()
	for _, id := range c.consts {
		c.isConst[id] = true
	}
	fx := c.findEffect()
	c.glsl = c.extInstImport("GLSL.std.450")
	if o.Instance != "" {
		c.instance = slices.Index(lib.UniformNames, o.Instance)
	}
	if c.instance >= 0 {
		t := lib.Uniforms[c.instance]
		if t.Main != shaderir.Array || t.Length != 5 || t.Sub[0].Main != shaderir.Vec4 {
			fail("the instance uniform %s is %s, not [5]vec4", o.Instance, typeName(t))
		}
		c.instVar = c.id()
		c.global(mkInst(opVariable, c.ptrType(storagePrivate, c.typeID(t)), c.instVar, storagePrivate))
		c.name(c.instVar, "shaderInstance")
		c.globals = append(c.globals, c.instVar)
	}
	for _, f := range funcs {
		c.declareFunc(f)
	}
	if entry != nil {
		c.name(c.funcs[entry.Index].id, "shaderFragment")
	}
	var defs []inst
	for _, fi := range c.order {
		defs = append(defs, c.function(fi)...)
	}
	var body []inst
	if all {
		body = c.testBody(fx, entry)
	} else {
		body = c.effectBody(fx, entry)
	}
	fs := c.m.sec[secFunction]
	out := append(slices.Clone(fs[:fx.body]), body...)
	out = append(out, fs[fx.end:]...)
	c.m.sec[secFunction] = append(out, defs...)
	c.dropRemoved(fs[fx.body:fx.end])
	c.finish()
	return c.m.words(), nil
}

// extInstImport returns the id of the extended instruction set name,
// importing it the first time.
func (c *compiler) extInstImport(name string) uint32 {
	for _, in := range c.m.sec[secExtInstImport] {
		if decodeStr(in[2:]) == name {
			return in[1]
		}
	}
	id := c.id()
	c.m.sec[secExtInstImport] = append(c.m.sec[secExtInstImport], mkInst(opExtInstImport, append([]uint32{id}, str(name)...)...))
	return id
}

// finish declares the capabilities and extensions the module needs and,
// for SPIR-V 1.4 and later, which list every global variable an entry
// point uses, the globals in the entry points' interfaces.
func (c *compiler) finish() {
	if c.imageQuery {
		c.capability(capImageQuery)
	}
	if c.demoted {
		c.capability(capDemoteToHelper)
		if c.m.version < 0x00010600 {
			c.extension("SPV_EXT_demote_to_helper_invocation")
		}
	}
	if c.m.version >= 0x00010400 && len(c.globals) > 0 {
		for i, in := range c.m.sec[secEntryPoint] {
			c.m.sec[secEntryPoint][i] = append(slices.Clone(in), c.globals...)
			c.m.sec[secEntryPoint][i][0] = uint32(len(c.m.sec[secEntryPoint][i]))<<16 | opEntryPoint
		}
	}
}

func (c *compiler) capability(cp uint32) {
	for _, in := range c.m.sec[secCapability] {
		if in[1] == cp {
			return
		}
	}
	c.m.sec[secCapability] = append(c.m.sec[secCapability], mkInst(opCapability, cp))
}

func (c *compiler) extension(name string) {
	for _, in := range c.m.sec[secExtension] {
		if decodeStr(in[1:]) == name {
			return
		}
	}
	c.m.sec[secExtension] = append(c.m.sec[secExtension], mkInst(opExtension, str(name)...))
}

// dropRemoved removes the names and decorations of what the stub's
// effect function defined in its body, which is gone.
func (c *compiler) dropRemoved(body []inst) {
	gone := map[uint32]bool{}
	for _, in := range body {
		if id := resultID(in); id != 0 {
			gone[id] = true
		}
	}
	for _, s := range []int{secDebugName, secAnnotation} {
		c.m.sec[s] = slices.DeleteFunc(c.m.sec[s], func(in inst) bool {
			switch in.op() {
			case opName, opDecorate, opDecorateId, opDecorateString:
				return gone[in[1]]
			}
			return false
		})
	}
}

// stubEffect is the effect function of the stub: where its body lies in
// the module's functions, its parameters, and whether it takes them by
// pointer.
type stubEffect struct {
	body, end int
	params    [2]uint32
	byPtr     [2]bool
	ret       uint32
}

// findEffect finds the stub's effect function and checks its signature.
func (c *compiler) findEffect() stubEffect {
	var id uint32
	for _, in := range c.m.sec[secDebugName] {
		if in.op() == opName && strings.HasPrefix(decodeStr(in[2:]), EffectFunction) {
			if id != 0 {
				fail("the module has two effect functions")
			}
			id = in[1]
		}
	}
	if id == 0 {
		fail("the module has no function named %s...", EffectFunction)
	}
	defs := map[uint32]inst{}
	for _, in := range c.m.sec[secGlobal] {
		if in.op() >= opTypeVoid && in.op() <= opTypeFunction {
			defs[in[1]] = in
		}
	}
	isFloat := func(t uint32) bool { d := defs[t]; return d != nil && d.op() == opTypeFloat && d[2] == 32 }
	isVec := func(t uint32, n uint32) bool {
		d := defs[t]
		return d != nil && d.op() == opTypeVector && d[3] == n && isFloat(d[2])
	}
	var fx stubEffect
	fs := c.m.sec[secFunction]
	start := slices.IndexFunc(fs, func(in inst) bool { return in.op() == opFunction && in[2] == id })
	if start < 0 {
		fail("the effect function is not defined")
	}
	fx.ret = fs[start][1]
	if !isVec(fx.ret, 4) {
		fail("the effect function does not return a vec4")
	}
	i := start + 1
	for k := 0; i < len(fs) && fs[i].op() == opFunctionParameter; k, i = k+1, i+1 {
		if k >= 2 {
			fail("the effect function takes more than two parameters")
		}
		t := fs[i][1]
		fx.params[k] = fs[i][2]
		if d := defs[t]; d != nil && d.op() == opTypePointer && d[2] == storageFunction {
			fx.byPtr[k], t = true, d[3]
		}
		switch k {
		case 0:
			if !isVec(t, 2) {
				fail("the effect function's first parameter is not a vec2")
			}
		case 1:
			d := defs[t]
			ok := d != nil && d.op() == opTypeStruct && len(d) == 2+12
			for m := 0; ok && m < 12; m++ {
				if m == 8 {
					ok = isFloat(d[2+m])
				} else {
					ok = isVec(d[2+m], 4)
				}
			}
			if !ok {
				fail("the effect function's second parameter is not the struct Effect")
			}
		}
	}
	if fx.params[1] == 0 {
		fail("the effect function takes fewer than two parameters")
	}
	fx.body = i
	fx.end = slices.IndexFunc(fs[i:], func(in inst) bool { return in.op() == opFunctionEnd })
	if fx.end < 0 {
		fail("the effect function does not end")
	}
	fx.end += i
	return fx
}

// declareFunc gives a function of the program its id and type.
func (c *compiler) declareFunc(f *shaderir.Func) {
	fi := &funcInfo{f: f, id: c.id()}
	for _, t := range f.InParams {
		if t.Main == shaderir.Texture {
			fail("function %d takes a texture", f.Index)
		}
		fi.params = append(fi.params, c.typeID(t))
	}
	for _, t := range f.OutParams {
		fi.params = append(fi.params, c.ptrType(storageFunction, c.typeID(t)))
	}
	fi.typ = c.funcType(c.typeID(f.Return), fi.params...)
	c.name(fi.id, fmt.Sprintf("F%d", f.Index))
	c.funcs[f.Index] = fi
	c.order = append(c.order, fi)
}

// uniformBlock returns the variable of the uniform block, declaring it
// the first time a function reads a uniform.
func (c *compiler) uniformBlock() uint32 {
	if c.block != 0 {
		return c.block
	}
	members := make([]uint32, len(c.p.Uniforms))
	for i, t := range c.p.Uniforms {
		members[i] = c.layoutTypeID(t)
	}
	st := c.id()
	c.global(mkInst(opTypeStruct, append([]uint32{st}, members...)...))
	c.name(st, "ShaderUniforms")
	c.decorate(st, decorationBlock)
	for i, off := range uniformOffsets(c.p) {
		c.memberName(st, uint32(i), fmt.Sprintf("U%d", i))
		c.memberDecorate(st, uint32(i), decorationOffset, uint32(off))
		t := c.p.Uniforms[i]
		for t.Main == shaderir.Array {
			t = t.Sub[0]
		}
		if t.IsMatrix() {
			c.memberDecorate(st, uint32(i), decorationColMajor)
			c.memberDecorate(st, uint32(i), decorationMatrixStride, 16)
		}
	}
	c.block = c.id()
	c.global(mkInst(opVariable, c.ptrType(storageUniform, st), c.block, storageUniform))
	c.name(c.block, "shaderUniforms")
	c.decorate(c.block, decorationDescriptorSet, DescriptorSet)
	c.decorate(c.block, decorationBinding, UniformBinding)
	c.globals = append(c.globals, c.block)
	return c.block
}

func (c *compiler) imageType() uint32 {
	return c.typ(opTypeImage, c.floatType(), dim2D, 0, 0, 0, 1, 0)
}

func (c *compiler) sampledImageType() uint32 { return c.typ(opTypeSampledImage, c.imageType()) }

// sampler returns the variable of image i, sampler2D Ti, declaring it the
// first time a function reads it.
func (c *compiler) sampler(i int) uint32 {
	if i < 0 || i >= len(c.samplers) {
		fail("image %d of %d", i, len(c.samplers))
	}
	if c.samplers[i] != 0 {
		return c.samplers[i]
	}
	id := c.id()
	c.global(mkInst(opVariable, c.ptrType(storageUniformConstant, c.sampledImageType()), id, storageUniformConstant))
	c.name(id, fmt.Sprintf("T%d", i))
	c.decorate(id, decorationDescriptorSet, DescriptorSet)
	c.decorate(id, decorationBinding, uint32(ImageBinding+i))
	c.samplers[i] = id
	c.globals = append(c.globals, id)
	return id
}

// effectBody returns the new body of the stub's effect function, which
// calls the entry point as ui/shader's GLSL code does.
func (c *compiler) effectBody(fx stubEffect, entry *shaderir.Func) []inst {
	ei := c.funcs[entry.Index]
	if len(entry.InParams) != 2 || entry.InParams[1].Main != shaderir.Vec2 {
		fail("the fragment entry point takes %d parameters, not the position and a vec2", len(entry.InParams))
	}
	if len(c.p.Uniforms) < 3 || c.p.Uniforms[2].Main != shaderir.Float {
		fail("the program's uniform U2 is not a float (the pixels a DIP)")
	}
	fn := &fnc{c: c}
	fn.label(c.id())
	p, e := fx.params[0], fx.params[1]
	v2, v4, ft := c.vecType(shaderir.Float, 2), c.vecType(shaderir.Float, 4), c.floatType()
	effectT := c.m.sec[secFunction][fx.body-1][1]
	if fx.byPtr[0] {
		p = fn.val(opLoad, v2, p)
	}
	if fx.byPtr[1] {
		for _, in := range c.m.sec[secGlobal] {
			if in.op() == opTypePointer && in[1] == effectT {
				effectT = in[3]
			}
		}
		e = fn.val(opLoad, effectT, e)
	}
	member := func(i uint32) uint32 { return fn.val(opCompositeExtract, v4, e, i) }
	rect, p4 := member(0), member(6)
	z := fn.val(opCompositeExtract, ft, p4, 2)
	many := fn.val(opFOrdGreaterThan, c.boolType(), z, c.constFloat(1.5))
	if c.instance >= 0 {
		many4 := fn.splatBool(many, 4)
		none := c.null(v4)
		ptr := c.ptrType(storagePrivate, v4)
		set := func(k int32, v uint32) {
			at := fn.val(opAccessChain, ptr, c.instVar, c.constInt(k))
			fn.emit(opStore, at, fn.val(opSelect, v4, many4, v, none))
		}
		for k := range int32(4) {
			set(k, member(uint32(2+k)))
		}
		w := fn.val(opCompositeExtract, ft, p4, 3)
		x := fn.val(opCompositeExtract, ft, p4, 0)
		y := fn.val(opCompositeExtract, ft, p4, 1)
		set(4, fn.val(opCompositeConst, v4, w, x, y, c.constFloat(1)))
	}
	glyph := fn.val(opLogicalAnd, c.boolType(), fn.val(opFOrdGreaterThan, c.boolType(), z, c.constFloat(0.5)),
		fn.val(opLogicalNot, c.boolType(), many))
	p4xy := fn.val(opVectorShuffle, v2, p4, p4, 0, 1)
	rectxy := fn.val(opVectorShuffle, v2, rect, rect, 0, 1)
	origin := fn.val(opSelect, v2, fn.splatBool(glyph, 2), p4xy, rectxy)
	scale := fn.load(fn.uniform(2))
	pos := fn.val(opFDiv, v2, fn.val(opFSub, v2, p, origin), fn.splat(scale, 2).id)
	px := fn.val(opCompositeExtract, ft, p, 0)
	py := fn.val(opCompositeExtract, ft, p, 1)
	position := fn.val(opCompositeConst, v4, px, py, c.constFloat(0), c.constFloat(1))
	ret := fn.val(opFunctionCall, v4, ei.id, position, pos)
	fn.emit(opReturnValue, ret)
	return fn.instructions()
}

// testBody returns a body of the effect function for tests compiling any
// program: it calls the entry point, if any, with the position and zeros.
func (c *compiler) testBody(fx stubEffect, entry *shaderir.Func) []inst {
	fn := &fnc{c: c}
	fn.label(c.id())
	v4 := c.vecType(shaderir.Float, 4)
	if entry == nil || entry.Return.Main != shaderir.Vec4 || len(entry.OutParams) > 0 {
		fn.emit(opReturnValue, c.null(v4))
		return fn.instructions()
	}
	p := fx.params[0]
	if fx.byPtr[0] {
		p = fn.val(opLoad, c.vecType(shaderir.Float, 2), p)
	}
	ft := c.floatType()
	position := fn.val(opCompositeConst, v4, fn.val(opCompositeExtract, ft, p, 0), fn.val(opCompositeExtract, ft, p, 1),
		c.constFloat(0), c.constFloat(1))
	args := []uint32{c.funcs[entry.Index].id, position}
	for _, t := range entry.InParams[1:] {
		args = append(args, c.null(c.typeID(t)))
	}
	fn.emit(opReturnValue, fn.val(opFunctionCall, v4, args...))
	return fn.instructions()
}
