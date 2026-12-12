package spirv

import (
	"github.com/egoist/mygo/internal/shaderir"
)

// pointer is a pointer to a value of type t, in a storage class: a
// uniform's (storageUniform) points to the block's layout of t
// (layoutTypeID).
type pointer struct {
	id      uint32
	t       shaderir.Type
	storage uint32
}

// lval is what an assignment writes: what a pointer points to, or the
// components comps of the vector it points to.
type lval struct {
	p     pointer
	comps []int
}

// flexible reports whether e takes the type of its context: a constant
// that is not marked as a uint, or an untyped shift (shaderir.Expr).
func flexible(e *shaderir.Expr) bool {
	return e.Type == shaderir.NumberExpr && !e.Unsigned || e.Untyped
}

// operandKind returns the kind of the components that the operands es
// share: the first's that is not flexible, or want's, or the first's.
// Untyped shifts among them make them integers: of want's kind where it
// is one, or int, as package interp computes them (in float(1<<s + 1),
// the sum of ints, converted).
func (fn *fnc) operandKind(want shaderir.BasicType, es ...*shaderir.Expr) shaderir.BasicType {
	untyped := false
	for _, e := range es {
		if !flexible(e) {
			return kindOf(fn.typeOf(e))
		}
		untyped = untyped || e.Untyped
	}
	if untyped {
		return integerKind(want)
	}
	if want != shaderir.None {
		return want
	}
	return kindOf(fn.typeOf(es[0]))
}

// integerKind returns kind where it is int or uint, and int otherwise:
// the kind of an untyped shift in a context of kind.
func integerKind(kind shaderir.BasicType) shaderir.BasicType {
	if kind == shaderir.Uint {
		return kind
	}
	return shaderir.Int
}

// exprAs compiles e, converted to kind unless kind is None.
func (fn *fnc) exprAs(e *shaderir.Expr, kind shaderir.BasicType) value {
	return fn.coerce(fn.expr(e, kind), kind)
}

// expr compiles e; a constant takes the kind want, unless None.
func (fn *fnc) expr(e *shaderir.Expr, want shaderir.BasicType) value {
	c := fn.c
	switch e.Type {
	case shaderir.NumberExpr:
		kind := fn.typeOf(e).Main
		if want != shaderir.None {
			kind = want
		}
		return value{c.constScalar(e.Const, kind), shaderir.Type{Main: kind}}
	case shaderir.LocalVariable, shaderir.UniformVariable:
		return fn.load(fn.addr(e))
	case shaderir.TextureVariable:
		fail("a texture is read only by __texelAt")
	case shaderir.Unary:
		return fn.unary(e, want)
	case shaderir.Binary:
		return fn.binary(e, want)
	case shaderir.Selection:
		cond := fn.exprAs(&e.Exprs[0], shaderir.Bool)
		kind := fn.operandKind(want, &e.Exprs[1], &e.Exprs[2])
		a, b := fn.exprAs(&e.Exprs[1], kind), fn.exprAs(&e.Exprs[2], kind)
		return fn.selectValue(cond.id, a, b)
	case shaderir.Call:
		if e.Exprs[0].Type == shaderir.FunctionExpr {
			return fn.call(e)
		}
		return fn.builtin(e, want)
	case shaderir.FieldSelector:
		m := &e.Exprs[1]
		if m.Type == shaderir.SwizzlingExpr {
			return fn.swizzle(fn.expr(&e.Exprs[0], shaderir.None), swizzleIndices(m.Swizzling))
		}
		if fn.addressable(e) {
			return fn.load(fn.addr(e))
		}
		base := fn.expr(&e.Exprs[0], shaderir.None)
		t := base.t.Sub[m.Index]
		return value{fn.val(opCompositeExtract, c.typeID(t), base.id, uint32(m.Index)), t}
	case shaderir.Index:
		return fn.index(e)
	}
	fail("unexpected expression %d", e.Type)
	return value{}
}

// elements returns how many elements indexing t reaches.
func elements(t shaderir.Type) int {
	switch {
	case t.Main == shaderir.Array:
		return t.Length
	case t.IsMatrix():
		return t.MatrixSize()
	}
	return t.VectorElementCount()
}

// elementType returns the type of t's elements.
func elementType(t shaderir.Type) shaderir.Type {
	switch {
	case t.Main == shaderir.Array:
		return t.Sub[0]
	case t.IsMatrix():
		return shaderir.Type{Main: shaderir.VectorOf(shaderir.Float, t.MatrixSize())}
	}
	return shaderir.Type{Main: t.Scalar()}
}

// index compiles an element of an array, a vector or a matrix, its index
// clamped within them as package interp clamps it.
func (fn *fnc) index(e *shaderir.Expr) value {
	c := fn.c
	base, ie := &e.Exprs[0], &e.Exprs[1]
	if fn.addressable(e) {
		return fn.load(fn.addr(e))
	}
	bt := fn.typeOf(base)
	et := elementType(bt)
	count := elements(bt)
	if count <= 0 {
		fail("indexing %s", typeName(bt))
	}
	if ie.Type == shaderir.NumberExpr {
		b := fn.expr(base, shaderir.None)
		return value{fn.val(opCompositeExtract, c.typeID(et), b.id, uint32(constIndex(ie.Const, count))), et}
	}
	b := fn.expr(base, shaderir.None)
	i := fn.dynamicIndex(ie, count)
	if bt.VectorElementCount() > 0 {
		return value{fn.val(opVectorExtractDyn, c.typeID(et), b.id, i), et}
	}
	// SPIR-V indexes arrays and matrices by a variable index only in
	// memory.
	v := fn.variable(c.typeID(bt))
	fn.emit(opStore, v, b.id)
	return fn.load(fn.chain(pointer{v, bt, storageFunction}, i, et))
}

// dynamicIndex returns an index, clamped within count.
func (fn *fnc) dynamicIndex(ie *shaderir.Expr, count int) uint32 {
	c := fn.c
	if ie.Type == shaderir.NumberExpr {
		return c.constInt(int32(constIndex(ie.Const, count)))
	}
	i := fn.expr(ie, shaderir.Int)
	switch i.t.Main {
	case shaderir.Int:
		return fn.ext(c.intType(), glslSClamp, i.id, c.constInt(0), c.constInt(int32(count-1)))
	case shaderir.Uint:
		return fn.ext(c.uintType(), glslUMin, i.id, c.constUint(uint32(count-1)))
	}
	fail("an index of type %s", typeName(i.t))
	return 0
}

// addressable reports whether e is in memory: a variable, or an element
// or a member of one.
func (fn *fnc) addressable(e *shaderir.Expr) bool {
	switch e.Type {
	case shaderir.LocalVariable, shaderir.UniformVariable:
		return true
	case shaderir.Index:
		bt := fn.typeOf(&e.Exprs[0])
		return fn.addressable(&e.Exprs[0]) && elements(bt) > 0
	case shaderir.FieldSelector:
		return e.Exprs[1].Type == shaderir.StructMember && fn.addressable(&e.Exprs[0])
	}
	return false
}

// addr returns the pointer to e, which is addressable.
func (fn *fnc) addr(e *shaderir.Expr) pointer {
	c := fn.c
	switch e.Type {
	case shaderir.LocalVariable:
		l := fn.lookup(e.Index)
		return pointer{l.ptr, l.t, storageFunction}
	case shaderir.UniformVariable:
		return fn.uniform(e.Index)
	case shaderir.Index:
		base := fn.addr(&e.Exprs[0])
		count := elements(base.t)
		return fn.chain(base, fn.dynamicIndex(&e.Exprs[1], count), elementType(base.t))
	case shaderir.FieldSelector:
		base := fn.addr(&e.Exprs[0])
		i := e.Exprs[1].Index
		return fn.chain(base, c.constInt(int32(i)), base.t.Sub[i])
	}
	fail("expression %d is not in memory", e.Type)
	return pointer{}
}

// uniform returns the pointer to uniform i: the instance's variable for
// Options.Instance, or the block's member.
func (fn *fnc) uniform(i int) pointer {
	c := fn.c
	if i < 0 || i >= len(c.p.Uniforms) {
		fail("no uniform %d", i)
	}
	t := c.p.Uniforms[i]
	if i == c.instance {
		return pointer{c.instVar, t, storagePrivate}
	}
	return fn.chain(pointer{c.uniformBlock(), shaderir.Type{}, storageUniform}, c.constInt(int32(i)), t)
}

// chain returns the pointer to the element or member of p at index, of
// type t.
func (fn *fnc) chain(p pointer, index uint32, t shaderir.Type) pointer {
	c := fn.c
	var tid uint32
	if p.storage == storageUniform {
		tid = c.layoutTypeID(t)
	} else {
		tid = c.typeID(t)
	}
	id := fn.val(opAccessChain, c.ptrType(p.storage, tid), p.id, index)
	return pointer{id, t, p.storage}
}

// load returns what p points to.
func (fn *fnc) load(p pointer) value {
	c := fn.c
	if p.storage == storageUniform {
		return value{fn.fromLayout(fn.val(opLoad, c.layoutTypeID(p.t), p.id), p.t), p.t}
	}
	return value{fn.val(opLoad, c.typeID(p.t), p.id), p.t}
}

// fromLayout converts a value of the uniform block's layout of t to t.
func (fn *fnc) fromLayout(id uint32, t shaderir.Type) uint32 {
	c := fn.c
	switch t.Main {
	case shaderir.Bool:
		return fn.val(opINotEqual, c.boolType(), id, c.constUint(0))
	case shaderir.Array:
		es := make([]uint32, t.Length)
		for i := range es {
			e := fn.val(opCompositeExtract, c.layoutTypeID(t.Sub[0]), id, uint32(i))
			es[i] = fn.fromLayout(e, t.Sub[0])
		}
		return fn.val(opCompositeConst, c.typeID(t), es...)
	}
	return id
}

// lvalue returns what an assignment to e writes.
func (fn *fnc) lvalue(e *shaderir.Expr) lval {
	c := fn.c
	switch e.Type {
	case shaderir.LocalVariable:
		l := fn.lookup(e.Index)
		return lval{p: pointer{l.ptr, l.t, storageFunction}}
	case shaderir.Index:
		base := fn.lvalue(&e.Exprs[0])
		if base.comps == nil {
			bt := base.p.t
			return lval{p: fn.chain(base.p, fn.dynamicIndex(&e.Exprs[1], elements(bt)), elementType(bt))}
		}
		if e.Exprs[1].Type != shaderir.NumberExpr {
			fail("an assignment to a swizzle's component by a variable index")
		}
		return lval{p: base.p, comps: []int{base.comps[constIndex(e.Exprs[1].Const, len(base.comps))]}}
	case shaderir.FieldSelector:
		base := fn.lvalue(&e.Exprs[0])
		m := &e.Exprs[1]
		if m.Type == shaderir.SwizzlingExpr {
			sw := swizzleIndices(m.Swizzling)
			if base.comps == nil {
				if comps(base.p.t) == 1 && base.p.t.VectorElementCount() < 0 {
					return base // x.x of a scalar
				}
				return lval{p: base.p, comps: sw}
			}
			cs := make([]int, len(sw))
			for i, s := range sw {
				cs[i] = base.comps[s]
			}
			return lval{p: base.p, comps: cs}
		}
		if base.comps != nil {
			fail("a member of a swizzle")
		}
		return lval{p: fn.chain(base.p, c.constInt(int32(m.Index)), base.p.t.Sub[m.Index])}
	}
	fail("cannot assign to expression %d", e.Type)
	return lval{}
}

// lvalueType returns the type of what lv writes.
func (fn *fnc) lvalueType(lv lval) shaderir.Type {
	if lv.comps == nil {
		return lv.p.t
	}
	return shaderir.Type{Main: shaderir.VectorOf(lv.p.t.Scalar(), len(lv.comps))}
}

// store writes v to lv.
func (fn *fnc) store(lv lval, v value) {
	c := fn.c
	if lv.p.storage == storageUniform {
		fail("an assignment to a uniform")
	}
	switch len(lv.comps) {
	case 0:
		fn.emit(opStore, lv.p.id, v.id)
	case 1:
		et := shaderir.Type{Main: lv.p.t.Scalar()}
		at := fn.chain(lv.p, c.constInt(int32(lv.comps[0])), et)
		fn.emit(opStore, at.id, v.id)
	default:
		old := fn.load(lv.p)
		n := comps(lv.p.t)
		mask := make([]uint32, n)
		for i := range mask {
			mask[i] = uint32(i)
		}
		for k, i := range lv.comps {
			mask[i] = uint32(n + k)
		}
		fn.emit(opStore, lv.p.id, fn.val(opVectorShuffle, c.typeID(lv.p.t), append([]uint32{old.id, v.id}, mask...)...))
	}
}

func swizzleIndices(s string) []int {
	out := make([]int, len(s))
	for i, r := range s {
		switch r {
		case 'x', 'r', 's':
			out[i] = 0
		case 'y', 'g', 't':
			out[i] = 1
		case 'z', 'b', 'p':
			out[i] = 2
		case 'w', 'a', 'q':
			out[i] = 3
		default:
			fail("bad swizzle %q", s)
		}
	}
	return out
}

// swizzle returns the components cs of v.
func (fn *fnc) swizzle(v value, cs []int) value {
	c := fn.c
	kind := v.t.Scalar()
	t := shaderir.Type{Main: shaderir.VectorOf(kind, len(cs))}
	if isScalar(v.t) {
		return fn.splat(v, len(cs))
	}
	if len(cs) == 1 {
		return value{fn.val(opCompositeExtract, c.scalarType(kind), v.id, uint32(cs[0])), t}
	}
	ops := []uint32{v.id, v.id}
	for _, i := range cs {
		ops = append(ops, uint32(i))
	}
	return value{fn.val(opVectorShuffle, c.typeID(t), ops...), t}
}

// splat returns a vector of n copies of the scalar v, or v for n 1.
func (fn *fnc) splat(v value, n int) value {
	if n == 1 || !isScalar(v.t) {
		return v
	}
	kind := v.t.Main
	t := shaderir.Type{Main: shaderir.VectorOf(kind, n)}
	if fn.c.isConst[v.id] {
		return value{fn.c.splatConst(v.id, kind, n), t}
	}
	ops := make([]uint32, n)
	for i := range ops {
		ops[i] = v.id
	}
	return value{fn.val(opCompositeConst, fn.c.typeID(t), ops...), t}
}

// splatBool returns a vector of n copies of the bool b, or b for n 1.
func (fn *fnc) splatBool(b uint32, n int) uint32 {
	if n == 1 {
		return b
	}
	ops := make([]uint32, n)
	for i := range ops {
		ops[i] = b
	}
	if fn.c.isConst[b] {
		return fn.c.splatConst(b, shaderir.Bool, n)
	}
	return fn.val(opCompositeConst, fn.c.vecType(shaderir.Bool, n), ops...)
}

// selectValue returns cond ? a : b, a and b of one type.
func (fn *fnc) selectValue(cond uint32, a, b value) value {
	c := fn.c
	if isScalar(a.t) || a.t.VectorElementCount() > 0 {
		return value{fn.val(opSelect, c.typeID(a.t), fn.splatBool(cond, comps(a.t)), a.id, b.id), a.t}
	}
	// SPIR-V 1.0 selects no composites: branch.
	merge := c.id()
	tl, fl := c.id(), c.id()
	fn.emit(opSelectionMerge, merge, 0)
	fn.emit(opBranchConditional, cond, tl, fl)
	fn.label(tl)
	fn.emit(opBranch, merge)
	fn.label(fl)
	fn.emit(opBranch, merge)
	fn.label(merge)
	return value{fn.val(opPhi, c.typeID(a.t), a.id, tl, b.id, fl), a.t}
}

// coerce converts v to kind, as GLSL's constructors convert.
func (fn *fnc) coerce(v value, kind shaderir.BasicType) value {
	c := fn.c
	from := kindOf(v.t)
	if kind == shaderir.None || from == shaderir.None || from == kind {
		return v
	}
	if v.t.IsMatrix() {
		fail("a matrix converted to %d", kind)
	}
	n := comps(v.t)
	var t shaderir.Type
	if kind == shaderir.Bool {
		if n != 1 {
			fail("a vector converted to bool")
		}
		t = shaderir.Type{Main: shaderir.Bool}
	} else {
		t = shaderir.Type{Main: shaderir.VectorOf(kind, n)}
	}
	tid := c.typeID(t)
	scalar := func(k shaderir.BasicType, x float64) uint32 {
		var s uint32
		switch k {
		case shaderir.Float:
			s = c.constFloat(float32(x))
		case shaderir.Int:
			s = c.constInt(int32(x))
		case shaderir.Uint:
			s = c.constUint(uint32(x))
		}
		return c.splatConst(s, k, n)
	}
	bools := c.vecType(shaderir.Bool, n)
	var id uint32
	switch kind {
	case shaderir.Float:
		switch from {
		case shaderir.Int:
			id = fn.val(opConvertSToF, tid, v.id)
		case shaderir.Uint:
			id = fn.val(opConvertUToF, tid, v.id)
		case shaderir.Bool:
			id = fn.val(opSelect, tid, v.id, scalar(kind, 1), scalar(kind, 0))
		}
	case shaderir.Int, shaderir.Uint:
		switch from {
		case shaderir.Int, shaderir.Uint:
			id = fn.val(opBitcast, tid, v.id)
		case shaderir.Bool:
			id = fn.val(opSelect, tid, v.id, scalar(kind, 1), scalar(kind, 0))
		case shaderir.Float:
			if kind == shaderir.Int {
				id = fn.val(opConvertFToS, tid, v.id)
				break
			}
			// A negative float keeps an int's bits, as package interp
			// converts it.
			pos := fn.val(opFOrdGreaterEqual, bools, v.id, scalar(shaderir.Float, 0))
			u := fn.val(opConvertFToU, tid, v.id)
			s := fn.val(opBitcast, tid, fn.val(opConvertFToS, c.vecType(shaderir.Int, n), v.id))
			id = fn.val(opSelect, tid, pos, u, s)
		}
	case shaderir.Bool:
		switch from {
		case shaderir.Float:
			id = fn.val(opFUnordNotEqual, tid, v.id, c.constFloat(0))
		case shaderir.Int:
			id = fn.val(opINotEqual, tid, v.id, c.constInt(0))
		case shaderir.Uint:
			id = fn.val(opINotEqual, tid, v.id, c.constUint(0))
		}
	}
	if id == 0 {
		fail("no conversion of %s to %d", typeName(v.t), kind)
	}
	return value{id, t}
}

// call compiles a call of a function of the program: its output
// parameters go to temporary variables, then to the caller's.
func (fn *fnc) call(e *shaderir.Expr) value {
	c := fn.c
	fi := c.funcs[e.Exprs[0].Index]
	if fi == nil {
		fail("a call of function %d, which is not compiled", e.Exprs[0].Index)
	}
	f := fi.f
	args := e.Exprs[1:]
	if len(args) != len(f.InParams)+len(f.OutParams) {
		fail("function %d called with %d arguments", f.Index, len(args))
	}
	ops := []uint32{fi.id}
	for i, t := range f.InParams {
		ops = append(ops, fn.exprAs(&args[i], kindOf(t)).id)
	}
	var tmps []uint32
	for _, t := range f.OutParams {
		v := fn.variable(c.typeID(t))
		tmps = append(tmps, v)
		ops = append(ops, v)
	}
	id := fn.val(opFunctionCall, c.typeID(f.Return), ops...)
	for i, t := range f.OutParams {
		lv := fn.lvalue(&args[len(f.InParams)+i])
		fn.store(lv, value{fn.val(opLoad, c.typeID(t), tmps[i]), t})
	}
	return value{id, f.Return}
}

// ext returns a GLSL.std.450 instruction of type t.
func (fn *fnc) ext(t uint32, inst uint32, args ...uint32) uint32 {
	return fn.val(opExtInst, t, append([]uint32{fn.c.glsl, inst}, args...)...)
}
