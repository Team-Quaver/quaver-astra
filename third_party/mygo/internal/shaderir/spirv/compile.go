package spirv

import (
	"go/constant"

	"github.com/egoist/mygo/internal/shaderir"
)

// value is an expression compiled: its id and its type.
type value struct {
	id uint32
	t  shaderir.Type
}

// local is a local variable: the pointer to it, a variable of the
// function or an output parameter, and its type.
type local struct {
	ptr uint32
	t   shaderir.Type
}

// loop is a loop around what is being compiled: where break and continue
// go.
type loop struct{ merge, cont uint32 }

// fnc is a function being compiled.
type fnc struct {
	c          *compiler
	fi         *funcInfo
	vars       []inst // the variables, which SPIR-V wants first in the first block
	body       []inst
	terminated bool // the current block has ended
	params     []local
	scopes     []map[int]local
	loops      []loop
}

func (fn *fnc) emit(op uint32, operands ...uint32) {
	if fn.terminated {
		panic("spirv: an instruction after a block's end")
	}
	fn.body = append(fn.body, mkInst(op, operands...))
	switch op {
	case opBranch, opBranchConditional, opReturn, opReturnValue, opKill, opTerminateInvoc, opUnreachable:
		fn.terminated = true
	}
}

// val emits an instruction with a result of type t, and returns its id.
func (fn *fnc) val(op, t uint32, operands ...uint32) uint32 {
	id := fn.c.id()
	fn.emit(op, append([]uint32{t, id}, operands...)...)
	return id
}

// label starts the block id.
func (fn *fnc) label(id uint32) {
	fn.body = append(fn.body, mkInst(opLabel, id))
	fn.terminated = false
}

// variable returns a new variable of the function of type t.
func (fn *fnc) variable(t uint32) uint32 {
	id := fn.c.id()
	fn.vars = append(fn.vars, mkInst(opVariable, fn.c.ptrType(storageFunction, t), id, storageFunction))
	return id
}

// instructions returns the body: the first block's label, the
// variables, and the rest.
func (fn *fnc) instructions() []inst {
	out := make([]inst, 0, len(fn.vars)+len(fn.body))
	out = append(out, fn.body[0])
	out = append(out, fn.vars...)
	return append(out, fn.body[1:]...)
}

// lookup returns local index where it is being compiled.
func (fn *fnc) lookup(index int) local {
	for i := len(fn.scopes) - 1; i >= 0; i-- {
		if l, ok := fn.scopes[i][index]; ok {
			return l
		}
	}
	if index < len(fn.params) {
		return fn.params[index]
	}
	fail("function %d has no local %d", fn.fi.f.Index, index)
	return local{}
}

// The function's types, for shaderir.TypeOf.
func (fn *fnc) LocalType(index int) shaderir.Type   { return fn.lookup(index).t }
func (fn *fnc) UniformType(index int) shaderir.Type { return fn.c.p.Uniforms[index] }
func (fn *fnc) FuncReturn(index int) shaderir.Type {
	fi := fn.c.funcs[index]
	if fi == nil {
		fail("a call of function %d, which is not compiled", index)
	}
	return fi.f.Return
}

func (fn *fnc) typeOf(e *shaderir.Expr) shaderir.Type { return shaderir.TypeOf(e, fn) }

// function compiles a function of the program.
func (c *compiler) function(fi *funcInfo) []inst {
	f := fi.f
	fn := &fnc{c: c, fi: fi}
	head := []inst{mkInst(opFunction, c.typeID(f.Return), fi.id, 0, fi.typ)}
	entry := c.id()
	fn.label(entry)
	for i, t := range f.InParams {
		param := c.id()
		head = append(head, mkInst(opFunctionParameter, fi.params[i], param))
		// Parameters are variables of the function, which it may assign.
		v := fn.variable(fi.params[i])
		fn.emit(opStore, v, param)
		fn.params = append(fn.params, local{ptr: v, t: t})
	}
	for i, t := range f.OutParams {
		param := c.id()
		head = append(head, mkInst(opFunctionParameter, fi.params[len(f.InParams)+i], param))
		fn.params = append(fn.params, local{ptr: param, t: t})
	}
	fn.block(f.Block)
	if !fn.terminated {
		// Go's compiler has checked that the function returns: this end
		// is never reached.
		fn.returnZero()
	}
	out := append(head, fn.instructions()...)
	return append(out, mkInst(opFunctionEnd))
}

// returnZero returns from the function, the zero of its type.
func (fn *fnc) returnZero() {
	if t := fn.fi.f.Return; t.Main != shaderir.None {
		fn.emit(opReturnValue, fn.c.null(fn.c.typeID(t)))
		return
	}
	fn.emit(opReturn)
}

// block compiles a block: its locals, which start at zero, and its
// statements, up to the first that ends it, after which the rest is
// unreachable.
func (fn *fnc) block(b *shaderir.Block) {
	if b == nil {
		return
	}
	scope := map[int]local{}
	fn.scopes = append(fn.scopes, scope)
	defer func() { fn.scopes = fn.scopes[:len(fn.scopes)-1] }()
	for i, t := range b.LocalVars {
		index := b.LocalVarIndexOffset + i
		if t.Main == shaderir.None {
			// A loop's counter, of its loop's type, which the loop sets.
			for _, st := range b.Stmts {
				if st.Type == shaderir.For && st.ForVarIndex == index {
					t = st.ForVarType
				}
			}
			if t.Main == shaderir.None {
				continue
			}
			scope[index] = local{ptr: fn.variable(fn.c.typeID(t)), t: t}
			continue
		}
		tid := fn.c.typeID(t)
		l := local{ptr: fn.variable(tid), t: t}
		scope[index] = l
		fn.emit(opStore, l.ptr, fn.c.null(tid))
	}
	for i := range b.Stmts {
		if fn.terminated {
			return
		}
		fn.stmt(&b.Stmts[i])
	}
}

func (fn *fnc) stmt(st *shaderir.Stmt) {
	c := fn.c
	switch st.Type {
	case shaderir.ExprStmt:
		fn.expr(&st.Exprs[0], shaderir.None)
	case shaderir.BlockStmt:
		fn.block(st.Blocks[0])
	case shaderir.Assign:
		lv := fn.lvalue(&st.Exprs[0])
		t := fn.lvalueType(lv)
		v := fn.exprAs(&st.Exprs[1], kindOf(t))
		fn.store(lv, v)
	case shaderir.Init:
		l := fn.lookup(st.InitIndex)
		fn.emit(opStore, l.ptr, c.null(c.typeID(l.t)))
	case shaderir.If:
		cond := fn.exprAs(&st.Exprs[0], shaderir.Bool)
		then, merge := c.id(), c.id()
		els := merge
		hasElse := len(st.Blocks) > 1 && st.Blocks[1] != nil
		if hasElse {
			els = c.id()
		}
		fn.emit(opSelectionMerge, merge, 0)
		fn.emit(opBranchConditional, cond.id, then, els)
		fn.label(then)
		fn.block(st.Blocks[0])
		if !fn.terminated {
			fn.emit(opBranch, merge)
		}
		if hasElse {
			fn.label(els)
			fn.block(st.Blocks[1])
			if !fn.terminated {
				fn.emit(opBranch, merge)
			}
		}
		fn.label(merge)
	case shaderir.For:
		fn.loop(st)
	case shaderir.Continue:
		if len(fn.loops) == 0 {
			fail("continue outside a loop")
		}
		fn.emit(opBranch, fn.loops[len(fn.loops)-1].cont)
	case shaderir.Break:
		if len(fn.loops) == 0 {
			fail("break outside a loop")
		}
		fn.emit(opBranch, fn.loops[len(fn.loops)-1].merge)
	case shaderir.Return:
		if len(st.Exprs) == 0 {
			fn.emit(opReturn)
			return
		}
		rt := fn.fi.f.Return
		v := fn.exprAs(&st.Exprs[0], kindOf(rt))
		fn.emit(opReturnValue, v.id)
	case shaderir.Discard:
		switch {
		case c.demote:
			// The invocation goes on as a helper, through the rest of the
			// function, computing the values its quad's derivatives read
			// after: returning would leave them undefined. What it
			// returns, and the entry point writes, is ignored.
			c.demoted = true
			fn.emit(opDemoteToHelper)
		case c.m.version >= 0x00010600:
			fn.emit(opTerminateInvoc)
		default:
			// As glslang compiles GLSL's discard for Vulkan 1.1: the
			// invocation ends, and its quad's derivatives after are
			// undefined.
			fn.emit(opKill)
		}
	default:
		fail("unexpected statement %d", st.Type)
	}
}

// loop compiles a for loop: its counter goes from the start by the step
// while it compares with the end, evaluated before each iteration.
func (fn *fnc) loop(st *shaderir.Stmt) {
	c := fn.c
	t := st.ForVarType
	kind := t.Scalar()
	counter := fn.lookup(st.ForVarIndex)
	var start value
	if len(st.Exprs) == 2 {
		start = fn.exprAs(&st.Exprs[0], kind)
	} else {
		start = value{c.constScalar(st.ForInit, kind), shaderir.Type{Main: kind}}
	}
	fn.emit(opStore, counter.ptr, start.id)
	header, cond, body, cont, merge := c.id(), c.id(), c.id(), c.id(), c.id()
	fn.emit(opBranch, header)
	fn.label(header)
	fn.emit(opLoopMerge, merge, cont, 0)
	fn.emit(opBranch, cond)
	fn.label(cond)
	var end value
	if len(st.Exprs) == 2 {
		end = fn.exprAs(&st.Exprs[1], kind)
	} else {
		end = value{c.constScalar(st.ForEnd, kind), shaderir.Type{Main: kind}}
	}
	cur := fn.val(opLoad, c.typeID(t), counter.ptr)
	ok := fn.compare(st.ForOp, kind, cur, end.id, 1)
	fn.emit(opBranchConditional, ok, body, merge)
	fn.label(body)
	fn.loops = append(fn.loops, loop{merge: merge, cont: cont})
	fn.block(st.Blocks[0])
	fn.loops = fn.loops[:len(fn.loops)-1]
	if !fn.terminated {
		fn.emit(opBranch, cont)
	}
	fn.label(cont)
	cur = fn.val(opLoad, c.typeID(t), counter.ptr)
	var add uint32 = opIAdd
	if kind == shaderir.Float {
		add = opFAdd
	}
	fn.emit(opStore, counter.ptr, fn.val(add, c.typeID(t), cur, c.constScalar(st.ForDelta, kind)))
	fn.emit(opBranch, header)
	fn.label(merge)
}

// kindOf returns the kind of t's components for a scalar, a vector or a
// matrix, or None for others, which take no conversion.
func kindOf(t shaderir.Type) shaderir.BasicType {
	switch t.Main {
	case shaderir.Array, shaderir.Struct, shaderir.None, shaderir.Texture:
		return shaderir.None
	}
	return t.Scalar()
}

// comps returns how many components a scalar or a vector has.
func comps(t shaderir.Type) int {
	if n := t.VectorElementCount(); n > 0 {
		return n
	}
	return 1
}

// isScalar reports whether t is bool, int, uint or float.
func isScalar(t shaderir.Type) bool {
	switch t.Main {
	case shaderir.Bool, shaderir.Int, shaderir.Uint, shaderir.Float:
		return true
	}
	return false
}

// constIndex returns a constant index, clamped within count as package
// interp clamps it.
func constIndex(v constant.Value, count int) int {
	i, _ := constant.Int64Val(constant.ToInt(v))
	return int(min(max(i, 0), int64(count-1)))
}
