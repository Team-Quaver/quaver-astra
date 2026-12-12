package spirv

import (
	"go/constant"

	"github.com/egoist/mygo/internal/shaderir"
)

func (fn *fnc) unary(e *shaderir.Expr, want shaderir.BasicType) value {
	c := fn.c
	switch e.Op {
	case shaderir.Add:
		return fn.expr(&e.Exprs[0], want)
	case shaderir.NotOp:
		x := fn.exprAs(&e.Exprs[0], shaderir.Bool)
		return value{fn.val(opLogicalNot, c.boolType(), x.id), x.t}
	}
	x := fn.expr(&e.Exprs[0], want)
	tid := c.typeID(x.t)
	switch e.Op {
	case shaderir.Sub:
		if x.t.IsMatrix() {
			return fn.columns(x.t, func(col shaderir.Type, i int) uint32 {
				return fn.val(opFNegate, c.typeID(col), fn.column(x, i))
			})
		}
		if x.t.Scalar() == shaderir.Float {
			return value{fn.val(opFNegate, tid, x.id), x.t}
		}
		return value{fn.val(opSNegate, tid, x.id), x.t}
	case shaderir.ComplementOp:
		return value{fn.val(opNot, tid, x.id), x.t}
	}
	fail("unexpected unary operator %d", e.Op)
	return value{}
}

// column returns column i of the matrix m.
func (fn *fnc) column(m value, i int) uint32 {
	col := fn.c.vecType(shaderir.Float, m.t.MatrixSize())
	return fn.val(opCompositeExtract, col, m.id, uint32(i))
}

// columns returns a matrix of type t of the columns f makes.
func (fn *fnc) columns(t shaderir.Type, f func(col shaderir.Type, i int) uint32) value {
	n := t.MatrixSize()
	col := shaderir.Type{Main: shaderir.VectorOf(shaderir.Float, n)}
	cs := make([]uint32, n)
	for i := range cs {
		cs[i] = f(col, i)
	}
	return value{fn.val(opCompositeConst, fn.c.typeID(t), cs...), t}
}

func (fn *fnc) binary(e *shaderir.Expr, want shaderir.BasicType) value {
	c := fn.c
	l, r := &e.Exprs[0], &e.Exprs[1]
	boolT := shaderir.Type{Main: shaderir.Bool}
	switch e.Op {
	case shaderir.AndAnd, shaderir.OrOr:
		a, b := fn.exprAs(l, shaderir.Bool), fn.exprAs(r, shaderir.Bool)
		op := uint32(opLogicalAnd)
		if e.Op == shaderir.OrOr {
			op = opLogicalOr
		}
		return value{fn.val(op, c.boolType(), a.id, b.id), boolT}
	case shaderir.LeftShift, shaderir.RightShift:
		// A shift's operand is an integer whatever the context: an untyped
		// one, as in float(1<<s) or 1<<s > 4, is an int.
		kind := fn.operandKind(want, l)
		if flexible(l) {
			kind = integerKind(kind)
		}
		a := fn.exprAs(l, kind)
		b := fn.expr(r, shaderir.None)
		if !a.t.IsInteger() || !b.t.IsInteger() {
			fail("a shift of %s by %s", typeName(a.t), typeName(b.t))
		}
		n := comps(a.t)
		// The count is taken modulo 32, as package interp takes it, where
		// SPIR-V's shifts by 32 or more are undefined.
		var cnt uint32
		if r.Type == shaderir.NumberExpr {
			k, _ := constant.Int64Val(constant.ToInt(r.Const))
			cnt = c.splatConst(c.constScalar(constant.MakeInt64(k&31), kindOf(b.t)), kindOf(b.t), n)
		} else {
			b = fn.splat(b, n)
			mask := c.constScalar(constant31, kindOf(b.t))
			cnt = fn.val(opBitwiseAnd, c.typeID(b.t), b.id, c.splatConst(mask, kindOf(b.t), n))
		}
		op := uint32(opShiftLeftLogical)
		if e.Op == shaderir.RightShift {
			op = opShiftRightLogical
			if kind == shaderir.Int {
				op = opShiftRightArith
			}
		}
		return value{fn.val(op, c.typeID(a.t), a.id, cnt), a.t}
	}
	// A comparison's operands take nothing of its context, a bool.
	switch e.Op {
	case shaderir.LessThanOp, shaderir.LessThanEqualOp, shaderir.GreaterThanOp, shaderir.GreaterThanEqualOp,
		shaderir.EqualOp, shaderir.VectorEqualOp, shaderir.NotEqualOp, shaderir.VectorNotEqualOp:
		want = shaderir.None
	}
	kind := fn.operandKind(want, l, r)
	a, b := fn.exprAs(l, kind), fn.exprAs(r, kind)
	switch e.Op {
	case shaderir.LessThanOp, shaderir.LessThanEqualOp, shaderir.GreaterThanOp, shaderir.GreaterThanEqualOp:
		if !isScalar(a.t) || !isScalar(b.t) {
			fail("an ordering of %s and %s", typeName(a.t), typeName(b.t))
		}
		return value{fn.compare(e.Op, kind, a.id, b.id, 1), boolT}
	case shaderir.EqualOp, shaderir.VectorEqualOp:
		return value{fn.equal(a, b), boolT}
	case shaderir.NotEqualOp, shaderir.VectorNotEqualOp:
		return value{fn.val(opLogicalNot, c.boolType(), fn.equal(a, b)), boolT}
	case shaderir.MatrixMul:
		if v, ok := fn.matrixMul(a, b); ok {
			return v
		}
	}
	return fn.arith(e.Op, a, b)
}

// matrixMul returns the product of a matrix with a matrix, a vector or a
// scalar, or false where neither is a matrix.
func (fn *fnc) matrixMul(a, b value) (value, bool) {
	c := fn.c
	switch {
	case a.t.IsMatrix() && b.t.IsMatrix():
		return value{fn.val(opMatrixTimesMatrix, c.typeID(a.t), a.id, b.id), a.t}, true
	case a.t.IsMatrix() && b.t.IsFloatVector():
		return value{fn.val(opMatrixTimesVector, c.typeID(b.t), a.id, b.id), b.t}, true
	case a.t.IsFloatVector() && b.t.IsMatrix():
		return value{fn.val(opVectorTimesMatrix, c.typeID(a.t), a.id, b.id), a.t}, true
	case a.t.IsMatrix():
		return value{fn.val(opMatrixTimesScalar, c.typeID(a.t), a.id, b.id), a.t}, true
	case b.t.IsMatrix():
		return value{fn.val(opMatrixTimesScalar, c.typeID(b.t), b.id, a.id), b.t}, true
	}
	return value{}, false
}

// arith returns a op b, component by component, a scalar going with each
// component of a vector or a matrix.
func (fn *fnc) arith(op shaderir.Op, a, b value) value {
	c := fn.c
	if a.t.IsMatrix() || b.t.IsMatrix() {
		t := a.t
		if !t.IsMatrix() {
			t = b.t
		}
		n := t.MatrixSize()
		part := func(v value, i int) value {
			col := shaderir.Type{Main: shaderir.VectorOf(shaderir.Float, n)}
			if v.t.IsMatrix() {
				return value{fn.column(v, i), col}
			}
			return fn.splat(v, n)
		}
		return fn.columns(t, func(col shaderir.Type, i int) uint32 {
			return fn.arith(op, part(a, i), part(b, i)).id
		})
	}
	n := max(comps(a.t), comps(b.t))
	a, b = fn.splat(a, n), fn.splat(b, n)
	t := a.t
	kind := t.Scalar()
	var code uint32
	switch op {
	case shaderir.Add:
		code = pick(kind, opFAdd, opIAdd, opIAdd)
	case shaderir.Sub:
		code = pick(kind, opFSub, opISub, opISub)
	case shaderir.ComponentWiseMul, shaderir.MatrixMul:
		code = pick(kind, opFMul, opIMul, opIMul)
	case shaderir.Div:
		code = pick(kind, opFDiv, opSDiv, opUDiv)
	case shaderir.ModOp:
		// Go's %, which truncates, as GLSL's on ints that are not
		// negative.
		code = pick(kind, opFMod, opSRem, opUMod)
	case shaderir.And:
		code = opBitwiseAnd
	case shaderir.Or:
		code = opBitwiseOr
	case shaderir.Xor:
		code = opBitwiseXor
	case shaderir.AndNot:
		nb := fn.val(opNot, c.typeID(b.t), b.id)
		return value{fn.val(opBitwiseAnd, c.typeID(t), a.id, nb), t}
	default:
		fail("unexpected operator %d", op)
	}
	if code == 0 || (kind == shaderir.Float) != (code == opFAdd || code == opFSub || code == opFMul || code == opFDiv || code == opFMod) {
		fail("operator %d on %s", op, typeName(t))
	}
	return value{fn.val(code, c.typeID(t), a.id, b.id), t}
}

// pick returns the opcode for float, int or uint.
func pick(kind shaderir.BasicType, f, i, u uint32) uint32 {
	switch kind {
	case shaderir.Float:
		return f
	case shaderir.Int:
		return i
	case shaderir.Uint:
		return u
	}
	return 0
}

// compare returns a comparison of a and b, scalars or vectors of n
// components of kind.
func (fn *fnc) compare(op shaderir.Op, kind shaderir.BasicType, a, b uint32, n int) uint32 {
	c := fn.c
	var code uint32
	switch op {
	case shaderir.LessThanOp:
		code = pick(kind, opFOrdLessThan, opSLessThan, opULessThan)
	case shaderir.LessThanEqualOp:
		code = pick(kind, opFOrdLessThanEqual, opSLessThanEqual, opULessThanEqual)
	case shaderir.GreaterThanOp:
		code = pick(kind, opFOrdGreaterThan, opSGreaterThan, opUGreaterThan)
	case shaderir.GreaterThanEqualOp:
		code = pick(kind, opFOrdGreaterEqual, opSGreaterThanEqual, opUGreaterThanEqual)
	case shaderir.EqualOp, shaderir.VectorEqualOp:
		code = pick(kind, opFOrdEqual, opIEqual, opIEqual)
		if kind == shaderir.Bool {
			code = opLogicalEqual
		}
	case shaderir.NotEqualOp, shaderir.VectorNotEqualOp:
		code = pick(kind, opFUnordNotEqual, opINotEqual, opINotEqual)
		if kind == shaderir.Bool {
			code = opLogicalNotEqual
		}
	}
	if code == 0 {
		fail("comparison %d of kind %d", op, kind)
	}
	return fn.val(code, c.vecType(shaderir.Bool, n), a, b)
}

// equal returns whether a and b, of one type, are equal: all their
// components.
func (fn *fnc) equal(a, b value) uint32 {
	c := fn.c
	t := a.t
	switch {
	case isScalar(t):
		return fn.compare(shaderir.EqualOp, t.Main, a.id, b.id, 1)
	case t.VectorElementCount() > 0:
		v := fn.compare(shaderir.EqualOp, t.Scalar(), a.id, b.id, comps(t))
		return fn.val(opAll, c.boolType(), v)
	}
	var parts []shaderir.Type
	switch {
	case t.IsMatrix():
		for range t.MatrixSize() {
			parts = append(parts, elementType(t))
		}
	case t.Main == shaderir.Array:
		for range t.Length {
			parts = append(parts, t.Sub[0])
		}
	case t.Main == shaderir.Struct:
		parts = t.Sub
	default:
		fail("comparing %s", typeName(t))
	}
	var all uint32
	for i, pt := range parts {
		pa := value{fn.val(opCompositeExtract, c.typeID(pt), a.id, uint32(i)), pt}
		pb := value{fn.val(opCompositeExtract, c.typeID(pt), b.id, uint32(i)), pt}
		eq := fn.equal(pa, pb)
		if i == 0 {
			all = eq
		} else {
			all = fn.val(opLogicalAnd, c.boolType(), all, eq)
		}
	}
	return all
}
