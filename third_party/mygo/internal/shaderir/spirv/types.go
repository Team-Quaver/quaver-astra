package spirv

import (
	"fmt"
	"go/constant"
	"strings"

	"github.com/egoist/mygo/internal/shaderir"
)

// key returns a map key of an instruction's opcode and operands.
func key(op uint32, operands ...uint32) string {
	b := make([]byte, 0, 4*(1+len(operands)))
	for _, w := range append([]uint32{op}, operands...) {
		b = append(b, byte(w), byte(w>>8), byte(w>>16), byte(w>>24))
	}
	return string(b)
}

// seed fills the tables of types and constants with the module's own, so
// that what the compiler declares reuses them: SPIR-V allows no two
// declarations of the same non-aggregate type. Structs and arrays are
// left out, as they are aggregates the compiler declares anew, without
// their decorations.
func (c *compiler) seed() {
	for _, in := range c.m.sec[secGlobal] {
		switch op := in.op(); op {
		case opTypeVoid, opTypeBool, opTypeInt, opTypeFloat, opTypeVector, opTypeMatrix, opTypeImage,
			opTypeSampler, opTypeSampledImage, opTypePointer, opTypeFunction:
			k := key(op, in[2:]...)
			if _, ok := c.types[k]; !ok {
				c.types[k] = in[1]
			}
		case opConstant, opConstantTrue, opConstantFalse, opConstantComposite, opConstantNull:
			k := key(op, append([]uint32{in[1]}, in[3:]...)...)
			if _, ok := c.consts[k]; !ok {
				c.consts[k] = in[2]
			}
		}
	}
}

// id returns a new id.
func (c *compiler) id() uint32 {
	id := c.m.bound
	c.m.bound++
	return id
}

// global appends an instruction to the module's types, constants and
// global variables.
func (c *compiler) global(in inst) { c.m.sec[secGlobal] = append(c.m.sec[secGlobal], in) }

func (c *compiler) decorate(operands ...uint32) {
	c.m.sec[secAnnotation] = append(c.m.sec[secAnnotation], mkInst(opDecorate, operands...))
}

func (c *compiler) memberDecorate(operands ...uint32) {
	c.m.sec[secAnnotation] = append(c.m.sec[secAnnotation], mkInst(opMemberDecorate, operands...))
}

func (c *compiler) name(id uint32, name string) {
	c.m.sec[secDebugName] = append(c.m.sec[secDebugName], mkInst(opName, append([]uint32{id}, str(name)...)...))
}

func (c *compiler) memberName(id, member uint32, name string) {
	c.m.sec[secDebugName] = append(c.m.sec[secDebugName], mkInst(opMemberName, append([]uint32{id, member}, str(name)...)...))
}

// typ returns the id of a non-aggregate type, declaring it the first time.
func (c *compiler) typ(op uint32, operands ...uint32) uint32 {
	k := key(op, operands...)
	if id, ok := c.types[k]; ok {
		return id
	}
	id := c.id()
	c.global(mkInst(op, append([]uint32{id}, operands...)...))
	c.types[k] = id
	return id
}

func (c *compiler) voidType() uint32  { return c.typ(opTypeVoid) }
func (c *compiler) boolType() uint32  { return c.typ(opTypeBool) }
func (c *compiler) intType() uint32   { return c.typ(opTypeInt, 32, 1) }
func (c *compiler) uintType() uint32  { return c.typ(opTypeInt, 32, 0) }
func (c *compiler) floatType() uint32 { return c.typ(opTypeFloat, 32) }

func (c *compiler) ptrType(storage, t uint32) uint32 { return c.typ(opTypePointer, storage, t) }

func (c *compiler) funcType(ret uint32, params ...uint32) uint32 {
	return c.typ(opTypeFunction, append([]uint32{ret}, params...)...)
}

// scalarType returns the id of a scalar type of kind.
func (c *compiler) scalarType(kind shaderir.BasicType) uint32 {
	switch kind {
	case shaderir.Bool:
		return c.boolType()
	case shaderir.Int:
		return c.intType()
	case shaderir.Uint:
		return c.uintType()
	case shaderir.Float:
		return c.floatType()
	}
	panic(fmt.Sprintf("spirv: no scalar type %d", kind))
}

// vecType returns the id of a vector of n components of kind (bool among
// them), or of the scalar for n 1.
func (c *compiler) vecType(kind shaderir.BasicType, n int) uint32 {
	s := c.scalarType(kind)
	if n == 1 {
		return s
	}
	return c.typ(opTypeVector, s, uint32(n))
}

// typeID returns the id of t as functions keep it.
func (c *compiler) typeID(t shaderir.Type) uint32 {
	switch t.Main {
	case shaderir.None:
		return c.voidType()
	case shaderir.Bool, shaderir.Int, shaderir.Uint, shaderir.Float:
		return c.scalarType(t.Main)
	case shaderir.Vec2, shaderir.Vec3, shaderir.Vec4, shaderir.IVec2, shaderir.IVec3, shaderir.IVec4,
		shaderir.UVec2, shaderir.UVec3, shaderir.UVec4:
		return c.vecType(t.Scalar(), t.VectorElementCount())
	case shaderir.Mat2, shaderir.Mat3, shaderir.Mat4:
		n := t.MatrixSize()
		return c.typ(opTypeMatrix, c.vecType(shaderir.Float, n), uint32(n))
	case shaderir.Array, shaderir.Struct:
		k := t.String()
		if id, ok := c.aggregates[k]; ok {
			return id
		}
		var id uint32
		if t.Main == shaderir.Array {
			elem := c.typeID(t.Sub[0])
			length := c.constUint(uint32(t.Length))
			id = c.id()
			c.global(mkInst(opTypeArray, id, elem, length))
		} else {
			members := make([]uint32, len(t.Sub))
			for i := range t.Sub {
				members[i] = c.typeID(t.Sub[i])
			}
			id = c.id()
			c.global(mkInst(opTypeStruct, append([]uint32{id}, members...)...))
			c.name(id, fmt.Sprintf("S%d", c.structs))
			for i := range t.Sub {
				c.memberName(id, uint32(i), fmt.Sprintf("M%d", i))
			}
			c.structs++
		}
		c.aggregates[k] = id
		return id
	}
	panic(fmt.Sprintf("spirv: no type for %s", t))
}

// layoutTypeID returns the id of t as the uniform block keeps it: a bool
// as a uint, and arrays with their std140 strides.
func (c *compiler) layoutTypeID(t shaderir.Type) uint32 {
	switch t.Main {
	case shaderir.Bool:
		return c.uintType()
	case shaderir.Array:
		k := t.String()
		if id, ok := c.layouts[k]; ok {
			return id
		}
		elem := c.layoutTypeID(t.Sub[0])
		length := c.constUint(uint32(t.Length))
		id := c.id()
		c.global(mkInst(opTypeArray, id, elem, length))
		s, _ := std140(&t.Sub[0])
		c.decorate(id, decorationArrayStride, uint32(roundUp(s, 16)))
		c.layouts[k] = id
		return id
	case shaderir.Struct:
		panic("spirv: a struct in the uniforms")
	}
	return c.typeID(t)
}

// constant returns the id of a constant of a type, declaring it the first
// time.
func (c *compiler) constant(op, t uint32, values ...uint32) uint32 {
	k := key(op, append([]uint32{t}, values...)...)
	if id, ok := c.consts[k]; ok {
		return id
	}
	id := c.id()
	c.global(mkInst(op, append([]uint32{t, id}, values...)...))
	c.consts[k] = id
	c.isConst[id] = true
	return id
}

func (c *compiler) constInt(v int32) uint32   { return c.constant(opConstant, c.intType(), uint32(v)) }
func (c *compiler) constUint(v uint32) uint32 { return c.constant(opConstant, c.uintType(), v) }
func (c *compiler) constFloat(v float32) uint32 {
	return c.constant(opConstant, c.floatType(), f32bits(float64(v)))
}

func (c *compiler) constBool(v bool) uint32 {
	if v {
		return c.constant(opConstantTrue, c.boolType())
	}
	return c.constant(opConstantFalse, c.boolType())
}

// constScalar returns the constant v as a scalar of kind, converted as
// package interp converts it.
func (c *compiler) constScalar(v constant.Value, kind shaderir.BasicType) uint32 {
	switch kind {
	case shaderir.Bool:
		if v.Kind() == constant.Bool {
			return c.constBool(constant.BoolVal(v))
		}
		f, _ := constant.Float64Val(constant.ToFloat(v))
		return c.constBool(f != 0)
	case shaderir.Float:
		if v.Kind() == constant.Bool {
			return c.constFloat(b2f(constant.BoolVal(v)))
		}
		f, _ := constant.Float64Val(constant.ToFloat(v))
		return c.constFloat(float32(f))
	}
	var bits uint32
	switch {
	case v.Kind() == constant.Bool:
		if constant.BoolVal(v) {
			bits = 1
		}
	case v.Kind() == constant.Float && constant.ToInt(v).Kind() == constant.Unknown:
		f, _ := constant.Float64Val(v)
		bits = uint32(int32(f))
	default:
		iv := constant.ToInt(v)
		if x, ok := constant.Int64Val(iv); ok {
			bits = uint32(x)
		} else {
			x, _ := constant.Uint64Val(iv)
			bits = uint32(x)
		}
	}
	return c.constant(opConstant, c.scalarType(kind), bits)
}

func b2f(b bool) float32 {
	if b {
		return 1
	}
	return 0
}

// null returns the zero value of a type.
func (c *compiler) null(t uint32) uint32 { return c.constant(opConstantNull, t) }

// splatConst returns a constant vector of n copies of the scalar constant
// s of kind, or s for n 1.
func (c *compiler) splatConst(s uint32, kind shaderir.BasicType, n int) uint32 {
	if n == 1 {
		return s
	}
	vs := make([]uint32, n)
	for i := range vs {
		vs[i] = s
	}
	return c.constant(opConstantComposite, c.vecType(kind, n), vs...)
}

// typeName is a type's name in messages.
func typeName(t shaderir.Type) string { return strings.TrimSpace(t.String()) }
