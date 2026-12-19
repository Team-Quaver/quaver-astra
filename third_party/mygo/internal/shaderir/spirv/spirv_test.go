package spirv

import (
	"bytes"
	"flag"
	"go/constant"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/egoist/mygo/internal/shader"
	"github.com/egoist/mygo/internal/shaderir"
	"github.com/egoist/mygo/internal/shaderir/glsl"
)

var update = flag.Bool("update", false, "rewrite testdata/*.spv with glslangValidator")

// TestStub checks that the committed modules of testdata are what
// glslangValidator compiles of their sources, where it is: -update
// rewrites them.
func TestStub(t *testing.T) {
	glslang, err := exec.LookPath("glslangValidator")
	if err != nil {
		t.Skip("no glslangValidator")
	}
	for _, f := range []string{"stub.frag", "vert.vert"} {
		src := filepath.Join("testdata", f)
		want := filepath.Join("testdata", strings.TrimSuffix(f, filepath.Ext(f))+".spv")
		out := filepath.Join(t.TempDir(), "out.spv")
		if b, err := exec.Command(glslang, "-V", "--target-env", "vulkan1.1", "-o", out, src).CombinedOutput(); err != nil {
			t.Fatalf("glslangValidator %s: %v\n%s", f, err, b)
		}
		got, err := os.ReadFile(out)
		if err != nil {
			t.Fatal(err)
		}
		if *update {
			if err := os.WriteFile(want, got, 0o644); err != nil {
				t.Fatal(err)
			}
			continue
		}
		old, err := os.ReadFile(want)
		if err != nil {
			t.Fatal(err)
		}
		// Words 2 is the generator's version, which says nothing of the
		// module.
		if len(got) < 12 || len(old) < 12 || !bytes.Equal(got[12:], old[12:]) {
			t.Errorf("%s is not what glslangValidator compiles of %s: go test -run TestStub -update", want, src)
		}
	}
	validate(t, stubModule(t))
}

func compileSource(t *testing.T, src string) *shaderir.Program {
	t.Helper()
	p, err := shader.CompileFragment([]byte(src))
	if err != nil {
		t.Fatal(err)
	}
	return p
}

// Effect is deterministic and leaves the stub as it is.
func TestDeterministic(t *testing.T) {
	stub := stubModule(t)
	orig := slices.Clone(stub)
	var first []uint32
	for range 3 {
		w, err := Effect(compileSource(t, noiseSource), stub, Options{Instance: shader.InstanceUniform})
		if err != nil {
			t.Fatal(err)
		}
		if first == nil {
			first = w
		} else if !slices.Equal(first, w) {
			t.Fatal("two compilations of a program differ")
		}
	}
	if !slices.Equal(stub, orig) {
		t.Error("Effect changed the stub")
	}
}

// The block's layout is package glsl's.
func TestUniformLanes(t *testing.T) {
	for _, c := range constructs {
		p := c.program(t)
		l1, s1 := UniformLanes(p)
		l2, s2 := glsl.UniformLanes(p)
		if !slices.Equal(l1, l2) || s1 != s2 {
			t.Errorf("%s: lanes %v, size %d; glsl's %v, %d", c.name, l1, s1, l2, s2)
		}
	}
}

func TestErrors(t *testing.T) {
	stub := stubModule(t)
	noise := compileSource(t, noiseSource)
	if _, err := Effect(noise, []uint32{1, 2, 3}, Options{}); err == nil {
		t.Error("no error for a module that is none")
	}
	// The stub without the name of its effect function.
	m, err := parse(slices.Clone(stub))
	if err != nil {
		t.Fatal(err)
	}
	m.sec[secDebugName] = slices.DeleteFunc(m.sec[secDebugName], func(in inst) bool {
		return strings.HasPrefix(decodeStr(in[2:]), EffectFunction)
	})
	if _, err := Effect(noise, m.words(), Options{}); err == nil || !strings.Contains(err.Error(), "no function") {
		t.Errorf("a stub without an effect function: %v", err)
	}
	if _, err := Effect(&shaderir.Program{}, stub, Options{}); err == nil {
		t.Error("no error for a program without a fragment entry point")
	}
	// An instance uniform that is not [5]vec4.
	p := compileSource(t, "package main\n\nvar X float\n\nfunc Fragment(dst vec4, pos vec2) vec4 {\n\treturn vec4(X)\n}\n")
	if _, err := Effect(p, stub, Options{Instance: "X"}); err == nil {
		t.Error("no error for an instance uniform of a float")
	}
}

// byValueStub returns a stub of SPIR-V 1.4, written by hand, whose effect
// function takes its parameters by value and has a body of its own, with
// a named variable: Effect must drop its name with it, and list its
// globals in the entry point's interface, as SPIR-V 1.4 wants.
func byValueStub() []uint32 {
	const (
		glslID = iota + 1
		mainID
		inID
		outID
		voidT
		floatT
		v2T
		v4T
		effectT
		voidFn
		effectFn
		inPtr
		outPtr
		fnPtrV4
		zero
		zero4
		effectID
		pParam
		eParam
		bodyLabel
		tmp
		mainLabel
		loaded
		xy
		eVal
		call
		bound
	)
	var w []uint32
	add := func(op uint32, operands ...uint32) { w = append(w, mkInst(op, operands...)...) }
	w = append(w, magic, 0x00010400, 0, bound, 0)
	add(opCapability, capShader)
	add(opExtInstImport, append([]uint32{glslID}, str("GLSL.std.450")...)...)
	add(opMemoryModel, 0, 1)
	add(opEntryPoint, append(append([]uint32{4, mainID}, str("main")...), inID, outID)...)
	add(opExecutionMode, mainID, 7)
	add(opName, append([]uint32{effectID}, str("effect(vf2;struct-Effect;")...)...)
	add(opName, append([]uint32{tmp}, str("tmp")...)...)
	add(opDecorate, inID, 30, 0)
	add(opDecorate, outID, 30, 0)
	add(opTypeVoid, voidT)
	add(opTypeFloat, floatT, 32)
	add(opTypeVector, v2T, floatT, 2)
	add(opTypeVector, v4T, floatT, 4)
	add(opTypeStruct, effectT, v4T, v4T, v4T, v4T, v4T, v4T, v4T, v4T, floatT, v4T, v4T, v4T)
	add(opTypeFunction, voidFn, voidT)
	add(opTypeFunction, effectFn, v4T, v2T, effectT)
	add(opTypePointer, inPtr, storageInput, v4T)
	add(opTypePointer, outPtr, storageOutput, v4T)
	add(opTypePointer, fnPtrV4, storageFunction, v4T)
	add(opConstant, floatT, zero, 0)
	add(opConstantComposite, v4T, zero4, zero, zero, zero, zero)
	add(opVariable, inPtr, inID, storageInput)
	add(opVariable, outPtr, outID, storageOutput)
	add(opFunction, v4T, effectID, 0, effectFn)
	add(opFunctionParameter, v2T, pParam)
	add(opFunctionParameter, effectT, eParam)
	add(opLabel, bodyLabel)
	add(opVariable, fnPtrV4, tmp, storageFunction)
	add(opStore, tmp, zero4)
	add(opReturnValue, zero4)
	add(opFunctionEnd)
	add(opFunction, voidT, mainID, 0, voidFn)
	add(opLabel, mainLabel)
	add(opLoad, v4T, loaded, inID)
	add(opVectorShuffle, v2T, xy, loaded, loaded, 0, 1)
	add(opCompositeConst, effectT, eVal, loaded, loaded, loaded, loaded, loaded, loaded, loaded, loaded, zero, loaded, loaded, loaded)
	add(opFunctionCall, v4T, call, effectID, xy, eVal)
	add(opStore, outID, call)
	add(opReturn)
	add(opFunctionEnd)
	return w
}

func TestByValueStub(t *testing.T) {
	stub := byValueStub()
	validateEnv(t, stub, "vulkan1.1spv1.4")
	for _, c := range constructs {
		w, err := Effect(c.program(t), stub, Options{Instance: shader.InstanceUniform})
		if err != nil {
			t.Fatal(err)
		}
		validateEnv(t, w, "vulkan1.1spv1.4")
		if strings.Contains(disassemble(w), `"tmp"`) {
			t.Errorf("%s: the stub's body's names are left", c.name)
		}
	}
}

// Hand-built programs, of what package shader's compiler makes none of:
// structs, assigned by member, selected and compared as wholes, arrays
// selected, a function's output parameters, and a block's local of an
// index reused.
var (
	structT = shaderir.Type{Main: shaderir.Struct, Sub: []shaderir.Type{{Main: shaderir.Float}, {Main: shaderir.Vec2}}}
	arrayT  = shaderir.Type{Main: shaderir.Array, Length: 2, Sub: []shaderir.Type{{Main: shaderir.Float}}}
)

func lv(i int) shaderir.Expr { return shaderir.Expr{Type: shaderir.LocalVariable, Index: i} }

func num(f float64) shaderir.Expr {
	return shaderir.Expr{Type: shaderir.NumberExpr, Const: constant.MakeFloat64(f)}
}

func integer(i int64) shaderir.Expr {
	return shaderir.Expr{Type: shaderir.NumberExpr, Const: constant.MakeInt64(i)}
}

func member(e shaderir.Expr, i int) shaderir.Expr {
	return shaderir.Expr{Type: shaderir.FieldSelector, Exprs: []shaderir.Expr{e, {Type: shaderir.StructMember, Index: i}}}
}

func swizzle(e shaderir.Expr, s string) shaderir.Expr {
	return shaderir.Expr{Type: shaderir.FieldSelector, Exprs: []shaderir.Expr{e, {Type: shaderir.SwizzlingExpr, Swizzling: s}}}
}

func index(e, i shaderir.Expr) shaderir.Expr {
	return shaderir.Expr{Type: shaderir.Index, Exprs: []shaderir.Expr{e, i}}
}

func bin(op shaderir.Op, a, b shaderir.Expr) shaderir.Expr {
	return shaderir.Expr{Type: shaderir.Binary, Op: op, Exprs: []shaderir.Expr{a, b}}
}

func builtinCall(f shaderir.BuiltinFunc, args ...shaderir.Expr) shaderir.Expr {
	return shaderir.Expr{Type: shaderir.Call, Exprs: append([]shaderir.Expr{{Type: shaderir.BuiltinFuncExpr, BuiltinFunc: f}}, args...)}
}

func assign(l, r shaderir.Expr) shaderir.Stmt {
	return shaderir.Stmt{Type: shaderir.Assign, Exprs: []shaderir.Expr{l, r}}
}

func selection(c, a, b shaderir.Expr) shaderir.Expr {
	return shaderir.Expr{Type: shaderir.Selection, Exprs: []shaderir.Expr{c, a, b}}
}

func structProgram() *shaderir.Program {
	f := shaderir.Type{Main: shaderir.Float}
	// F0(x float) (s S, a [2]float) float
	f0 := shaderir.Func{
		Index:     0,
		InParams:  []shaderir.Type{f},
		OutParams: []shaderir.Type{structT, arrayT},
		Return:    f,
		Block: &shaderir.Block{LocalVarIndexOffset: 3, Stmts: []shaderir.Stmt{
			assign(member(lv(1), 0), lv(0)),
			assign(member(lv(1), 1), builtinCall(shaderir.Vec2F, lv(0), bin(shaderir.ComponentWiseMul, lv(0), num(2)))),
			assign(index(lv(2), integer(0)), lv(0)),
			assign(index(lv(2), integer(1)), shaderir.Expr{Type: shaderir.Unary, Op: shaderir.Sub, Exprs: []shaderir.Expr{lv(0)}}),
			{Type: shaderir.Return, Exprs: []shaderir.Expr{bin(shaderir.ComponentWiseMul, lv(0), num(3))}},
		}},
	}
	call := shaderir.Expr{Type: shaderir.Call, Exprs: []shaderir.Expr{{Type: shaderir.FunctionExpr, Index: 0}, swizzle(lv(1), "x"), lv(2), lv(3)}}
	// The entry point: position 0, pos 1; s 2, a 3, r 4, s2 5, a2 6.
	entry := &shaderir.Block{
		LocalVars:           []shaderir.Type{structT, arrayT, f, structT, arrayT},
		LocalVarIndexOffset: 2,
		Stmts: []shaderir.Stmt{
			{Type: shaderir.Init, InitIndex: 6},
			assign(lv(4), call),
			assign(lv(5), selection(bin(shaderir.GreaterThanOp, swizzle(lv(1), "y"), num(10)), lv(2), lv(5))),
			assign(lv(6), selection(bin(shaderir.GreaterThanOp, swizzle(lv(1), "x"), num(20)), lv(3), lv(6))),
			{Type: shaderir.If, Exprs: []shaderir.Expr{bin(shaderir.EqualOp, lv(2), lv(5))}, Blocks: []*shaderir.Block{
				{Stmts: []shaderir.Stmt{assign(lv(4), bin(shaderir.Add, lv(4), num(1)))}}, nil,
			}},
			{Type: shaderir.BlockStmt, Blocks: []*shaderir.Block{{
				LocalVars:           []shaderir.Type{{Main: shaderir.Int}},
				LocalVarIndexOffset: 7,
				Stmts: []shaderir.Stmt{
					assign(lv(7), integer(3)),
					assign(lv(4), bin(shaderir.Add, lv(4), builtinCall(shaderir.FloatF, lv(7)))),
				},
			}}},
			{Type: shaderir.Return, Exprs: []shaderir.Expr{bin(shaderir.Div, builtinCall(shaderir.Vec4F,
				member(lv(5), 0), swizzle(member(lv(5), 1), "y"), index(lv(6), integer(1)), lv(4)), num(40))}},
		},
	}
	return &shaderir.Program{
		UniformNames: []string{"U0", "U1", "U2"},
		Uniforms:     []shaderir.Type{f, f, f},
		Varyings:     []shaderir.Type{{Main: shaderir.Vec2}},
		Funcs:        []shaderir.Func{f0},
		FragmentFunc: shaderir.FragmentFunc{Block: entry},
	}
}

func TestStructs(t *testing.T) {
	w, err := Effect(structProgram(), stubModule(t), Options{})
	if err != nil {
		t.Fatal(err)
	}
	validate(t, w)
}

// validate checks words with spirv-val for Vulkan 1.1.
func validate(t testing.TB, words []uint32) {
	t.Helper()
	validateEnv(t, words, "vulkan1.1")
}
