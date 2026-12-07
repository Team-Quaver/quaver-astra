package spirv

import (
	"go/constant"

	"github.com/egoist/mygo/internal/shaderir"
)

var constant31 = constant.MakeInt64(31)

// unaryFloat are the built-in functions of one float, a scalar or a
// vector, that GLSL.std.450 computes.
var unaryFloat = map[shaderir.BuiltinFunc]uint32{
	shaderir.Radians:     glslRadians,
	shaderir.Degrees:     glslDegrees,
	shaderir.Sin:         glslSin,
	shaderir.Cos:         glslCos,
	shaderir.Tan:         glslTan,
	shaderir.Asin:        glslAsin,
	shaderir.Acos:        glslAcos,
	shaderir.Atan:        glslAtan,
	shaderir.Exp:         glslExp,
	shaderir.Log:         glslLog,
	shaderir.Exp2:        glslExp2,
	shaderir.Log2:        glslLog2,
	shaderir.Sqrt:        glslSqrt,
	shaderir.Inversesqrt: glslInverseSqrt,
	shaderir.Floor:       glslFloor,
	shaderir.Ceil:        glslCeil,
	shaderir.Fract:       glslFract,
	shaderir.Normalize:   glslNormalize,
}

// builtin compiles a call of a built-in function.
func (fn *fnc) builtin(e *shaderir.Expr, want shaderir.BasicType) value {
	c := fn.c
	f := e.Exprs[0].BuiltinFunc
	args := e.Exprs[1:]
	t := fn.typeOf(e)
	kind := kindOf(t)
	n := comps(t)
	float := shaderir.Type{Main: shaderir.Float}
	// same compiles the arguments as of the result's type, a scalar
	// going with each component of a vector.
	same := func(k shaderir.BasicType) []uint32 {
		ids := make([]uint32, len(args))
		for i := range args {
			ids[i] = fn.splat(fn.exprAs(&args[i], k), n).id
		}
		return ids
	}
	switch f {
	case shaderir.Len, shaderir.Cap:
		at := fn.typeOf(&args[0])
		if at.Main != shaderir.Array {
			fail("%s of %s", f, typeName(at))
		}
		return value{c.constInt(int32(at.Length)), shaderir.Type{Main: shaderir.Int}}
	case shaderir.BoolF, shaderir.IntF, shaderir.UintF, shaderir.FloatF:
		v := fn.expr(&args[0], t.Main)
		if !isScalar(v.t) {
			v = fn.swizzle(v, []int{0})
		}
		return fn.coerce(v, t.Main)
	case shaderir.Vec2F, shaderir.Vec3F, shaderir.Vec4F, shaderir.IVec2F, shaderir.IVec3F, shaderir.IVec4F,
		shaderir.UVec2F, shaderir.UVec3F, shaderir.UVec4F:
		return fn.constructVector(t, args)
	case shaderir.Mat2F, shaderir.Mat3F, shaderir.Mat4F:
		return fn.constructMatrix(t, args)
	case shaderir.FrontFacing:
		// A library draws front faces alone.
		return value{c.constBool(true), shaderir.Type{Main: shaderir.Bool}}
	case shaderir.TexelAt:
		return fn.texelAt(args)
	case shaderir.DiscardF:
		fail("discard as a function")
	case shaderir.Dfdx, shaderir.Dfdy, shaderir.Fwidth:
		// Vulkan's y goes down, as the position's: no negation.
		op := map[shaderir.BuiltinFunc]uint32{shaderir.Dfdx: opDPdx, shaderir.Dfdy: opDPdy, shaderir.Fwidth: opFwidth}[f]
		x := fn.exprAs(&args[0], shaderir.Float)
		return value{fn.val(op, c.typeID(x.t), x.id), x.t}
	case shaderir.Transpose:
		m := fn.exprAs(&args[0], shaderir.Float)
		return value{fn.val(opTranspose, c.typeID(m.t), m.id), m.t}
	case shaderir.Dot:
		a, b := fn.exprAs(&args[0], shaderir.Float), fn.exprAs(&args[1], shaderir.Float)
		if isScalar(a.t) {
			return value{fn.val(opFMul, c.floatType(), a.id, b.id), float}
		}
		return value{fn.val(opDot, c.floatType(), a.id, b.id), float}
	case shaderir.Length, shaderir.Distance:
		inst := uint32(glslLength)
		if f == shaderir.Distance {
			inst = glslDistance
		}
		var ids []uint32
		for i := range args {
			ids = append(ids, fn.exprAs(&args[i], shaderir.Float).id)
		}
		return value{fn.ext(c.floatType(), inst, ids...), float}
	case shaderir.Cross, shaderir.Faceforward, shaderir.Reflect:
		inst := map[shaderir.BuiltinFunc]uint32{shaderir.Cross: glslCross, shaderir.Faceforward: glslFaceForward, shaderir.Reflect: glslReflect}[f]
		return value{fn.ext(c.typeID(t), inst, same(shaderir.Float)...), t}
	case shaderir.Refract:
		i, nv := fn.exprAs(&args[0], shaderir.Float), fn.exprAs(&args[1], shaderir.Float)
		eta := fn.exprAs(&args[2], shaderir.Float)
		return value{fn.ext(c.typeID(t), glslRefract, i.id, nv.id, eta.id), t}
	case shaderir.Abs, shaderir.Sign:
		x := fn.exprAs(&args[0], kind)
		tid := c.typeID(x.t)
		switch kind {
		case shaderir.Float:
			inst := uint32(glslFAbs)
			if f == shaderir.Sign {
				inst = glslFSign
			}
			return value{fn.ext(tid, inst, x.id), x.t}
		case shaderir.Int, shaderir.Uint:
			// A uint is as an int's bits, as package interp takes it.
			it := c.vecType(shaderir.Int, n)
			v := x.id
			if kind == shaderir.Uint {
				v = fn.val(opBitcast, it, v)
			}
			inst := uint32(glslSAbs)
			if f == shaderir.Sign {
				inst = glslSSign
			}
			r := fn.ext(it, inst, v)
			if kind == shaderir.Uint {
				r = fn.val(opBitcast, tid, r)
			}
			return value{r, x.t}
		}
	case shaderir.Min, shaderir.Max, shaderir.Clamp:
		// Floats as GPUs' and package interp's: a NaN gives way to the
		// other operand (NMin, NMax, NClamp).
		var inst uint32
		switch f {
		case shaderir.Min:
			inst = pick(kind, glslNMin, glslSMin, glslUMin)
		case shaderir.Max:
			inst = pick(kind, glslNMax, glslSMax, glslUMax)
		default:
			inst = pick(kind, glslNClamp, glslSClamp, glslUClamp)
		}
		if inst == 0 {
			fail("%s of %s", f, typeName(t))
		}
		ids := same(kind)
		if f == shaderir.Clamp {
			return value{fn.ext(c.typeID(t), inst, ids...), t}
		}
		r := ids[0]
		for _, x := range ids[1:] {
			r = fn.ext(c.typeID(t), inst, r, x)
		}
		return value{r, t}
	case shaderir.Mix:
		return value{fn.ext(c.typeID(t), glslFMix, same(shaderir.Float)...), t}
	case shaderir.Step:
		return value{fn.ext(c.typeID(t), glslStep, same(shaderir.Float)...), t}
	case shaderir.Smoothstep:
		// Clamped as package interp clamps. Equal edges make a step, 1
		// past them and 0 at and before them, chosen here rather than
		// left to a division by zero, which Vulkan leaves undefined
		// (lavapipe's gives 0 everywhere).
		ids := same(shaderir.Float)
		tid, bid := c.typeID(t), c.vecType(shaderir.Bool, n)
		num, den := fn.val(opFSub, tid, ids[2], ids[0]), fn.val(opFSub, tid, ids[1], ids[0])
		zero, one := c.splatConst(c.constFloat(0), shaderir.Float, n), c.splatConst(c.constFloat(1), shaderir.Float, n)
		k := fn.ext(tid, glslNClamp, fn.val(opFDiv, tid, num, den), zero, one)
		past := fn.val(opSelect, tid, fn.val(opFOrdGreaterThan, bid, num, zero), one, zero)
		k = fn.val(opSelect, tid, fn.val(opFOrdEqual, bid, den, zero), past, k)
		two, three := c.splatConst(c.constFloat(2), shaderir.Float, n), c.splatConst(c.constFloat(3), shaderir.Float, n)
		u := fn.val(opFSub, tid, three, fn.val(opFMul, tid, two, k))
		return value{fn.val(opFMul, tid, fn.val(opFMul, tid, k, k), u), t}
	case shaderir.Mod:
		// GLSL's mod, x - y*floor(x/y): the sign of y.
		ids := same(shaderir.Float)
		return value{fn.val(opFMod, c.typeID(t), ids[0], ids[1]), t}
	case shaderir.Atan2, shaderir.Pow:
		inst := uint32(glslAtan2)
		if f == shaderir.Pow {
			inst = glslPow
		}
		return value{fn.ext(c.typeID(t), inst, same(shaderir.Float)...), t}
	}
	if inst, ok := unaryFloat[f]; ok {
		x := fn.exprAs(&args[0], shaderir.Float)
		return value{fn.ext(c.typeID(x.t), inst, x.id), x.t}
	}
	fail("unexpected built-in function %s", f)
	return value{}
}

// components returns the scalars of v, a scalar, a vector or a matrix,
// in order (a matrix's by columns), converted to kind.
func (fn *fnc) components(v value, kind shaderir.BasicType) []uint32 {
	c := fn.c
	switch {
	case isScalar(v.t):
		return []uint32{fn.coerce(v, kind).id}
	case v.t.IsMatrix():
		var out []uint32
		n := v.t.MatrixSize()
		col := shaderir.Type{Main: shaderir.VectorOf(shaderir.Float, n)}
		for i := range n {
			out = append(out, fn.components(value{fn.column(v, i), col}, kind)...)
		}
		return out
	case v.t.VectorElementCount() > 0:
		v = fn.coerce(v, kind)
		var out []uint32
		for i := range comps(v.t) {
			out = append(out, fn.val(opCompositeExtract, c.scalarType(kind), v.id, uint32(i)))
		}
		return out
	}
	fail("components of %s", typeName(v.t))
	return nil
}

// constructVector compiles a vector's constructor: its arguments'
// components in order, converted to its kind, or a scalar for all.
func (fn *fnc) constructVector(t shaderir.Type, args []shaderir.Expr) value {
	c := fn.c
	kind, n := t.Scalar(), comps(t)
	tid := c.typeID(t)
	if len(args) == 1 {
		v := fn.expr(&args[0], kind)
		if isScalar(v.t) {
			return fn.splat(fn.coerce(v, kind), n)
		}
		if v.t.VectorElementCount() == n {
			return fn.coerce(v, kind)
		}
		return value{fn.val(opCompositeConst, tid, fn.components(v, kind)[:n]...), t}
	}
	allConst, total := true, 0
	parts := make([]value, len(args))
	for i := range args {
		allConst = allConst && args[i].Type == shaderir.NumberExpr
		v := fn.expr(&args[i], kind)
		if !v.t.IsMatrix() {
			v = fn.coerce(v, kind)
		}
		parts[i] = v
		if v.t.IsMatrix() {
			total += v.t.MatrixSize() * v.t.MatrixSize()
		} else {
			total += comps(v.t)
		}
	}
	if allConst && len(parts) == n {
		ids := make([]uint32, n)
		for i, p := range parts {
			ids[i] = p.id
		}
		return value{c.constant(opConstantComposite, tid, ids...), t}
	}
	var ids []uint32
	if total == n {
		for _, p := range parts {
			if p.t.IsMatrix() {
				ids = append(ids, fn.components(p, kind)...)
			} else {
				ids = append(ids, p.id)
			}
		}
	} else {
		for _, p := range parts {
			ids = append(ids, fn.components(p, kind)...)
		}
		if len(ids) < n {
			fail("%s of %d components", typeName(t), len(ids))
		}
		ids = ids[:n]
	}
	return value{fn.val(opCompositeConst, tid, ids...), t}
}

// constructMatrix compiles a matrix's constructor: a scalar on its
// diagonal, or its arguments' components in order, by columns.
func (fn *fnc) constructMatrix(t shaderir.Type, args []shaderir.Expr) value {
	c := fn.c
	n := t.MatrixSize()
	col := shaderir.Type{Main: shaderir.VectorOf(shaderir.Float, n)}
	colID := c.typeID(col)
	if len(args) == 1 {
		v := fn.expr(&args[0], shaderir.Float)
		if v.t.Main == t.Main {
			return v
		}
		if isScalar(v.t) {
			s := fn.coerce(v, shaderir.Float).id
			zero := c.constFloat(0)
			return fn.columns(t, func(_ shaderir.Type, i int) uint32 {
				cs := make([]uint32, n)
				for k := range cs {
					cs[k] = zero
					if k == i {
						cs[k] = s
					}
				}
				if c.isConst[s] {
					return c.constant(opConstantComposite, colID, cs...)
				}
				return fn.val(opCompositeConst, colID, cs...)
			})
		}
	}
	vals := make([]value, len(args))
	columns := len(args) == n
	for i := range args {
		vals[i] = fn.expr(&args[i], shaderir.Float)
		columns = columns && vals[i].t.VectorElementCount() == n
	}
	if columns {
		ids := make([]uint32, n)
		for i, v := range vals {
			ids[i] = fn.coerce(v, shaderir.Float).id
		}
		return value{fn.val(opCompositeConst, c.typeID(t), ids...), t}
	}
	var scalars []uint32
	for _, v := range vals {
		scalars = append(scalars, fn.components(v, shaderir.Float)...)
	}
	if len(scalars) < n*n {
		fail("%s of %d components", typeName(t), len(scalars))
	}
	return fn.columns(t, func(_ shaderir.Type, i int) uint32 {
		return fn.val(opCompositeConst, colID, scalars[i*n:(i+1)*n]...)
	})
}

// texelAt compiles the texel of an image at a position, in its pixels from
// its top left corner: the position is floored, and the read clamped
// within the image, which Vulkan reads beyond as it pleases. As the other
// backends' texelFetch, Load and sample, it does not make what is outside
// the image transparent: its only caller, package shader's bridge, keeps
// the position inside (imageNSample) or masks what is outside (imageNAt).
// Testing the bounds again here kept a predicate live per read, which
// made shaders reading many texels spill and run several times as slow on
// some GPUs (#2955).
func (fn *fnc) texelAt(args []shaderir.Expr) value {
	c := fn.c
	if args[0].Type != shaderir.TextureVariable {
		fail("__texelAt of expression %d, not a texture", args[0].Type)
	}
	c.imageQuery = true
	v2f, v2i, v4 := c.vecType(shaderir.Float, 2), c.vecType(shaderir.Int, 2), c.vecType(shaderir.Float, 4)
	si := fn.val(opLoad, c.sampledImageType(), c.sampler(args[0].Index))
	img := fn.val(opImage, c.imageType(), si)
	size := fn.val(opImageQuerySizeLod, v2i, img, c.constInt(0))
	pos := fn.exprAs(&args[1], shaderir.Float)
	fp := fn.ext(v2f, glslFloor, pos.id)
	hi := fn.val(opISub, v2i, size, c.splatConst(c.constInt(1), shaderir.Int, 2))
	at := fn.ext(v2i, glslSMax, fn.ext(v2i, glslSMin, fn.val(opConvertFToS, v2i, fp), hi), c.null(v2i))
	texel := fn.val(opImageFetch, v4, img, at, imageOperandLod, c.constInt(0))
	return value{texel, shaderir.Type{Main: shaderir.Vec4}}
}
