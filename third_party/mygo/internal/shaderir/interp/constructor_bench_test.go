package interp_test

import (
	"testing"

	"github.com/egoist/mygo/internal/shader"
	"github.com/egoist/mygo/internal/shaderir/interp"
)

var constructorColor [4]float32
var constructorProgram *interp.Program

func BenchmarkConstructorColor(b *testing.B) {
	for _, tc := range []struct{ name, src string }{
		{"Scalar4", "return vec4(pos.x, pos.y, dst.x, dst.w)"},
		{"Vector2x2", "return vec4(dst.xy, pos)"},
		{"MixedInt", "i := ivec4(ivec2(2,3), int(pos.x), 1); return vec4(i)"},
		{"Nested", "return vec4(vec2(pos.x, dst.w), vec2(dst.x, pos.y))"},
		{"Matrix", "return vec4(mat2(pos.x, pos.y, dst.x, dst.y) * pos, dst.zw)"},
		{"Splat", "return vec4(pos.x)"},
		{"NoConstructor", "return dst"},
	} {
		b.Run(tc.name, func(b *testing.B) {
			ir, err := shader.CompileFragment([]byte("package main\nfunc Fragment(dst vec4,pos vec2) vec4 {" + tc.src + "}"))
			if err != nil {
				b.Fatal(err)
			}
			p, err := interp.New(ir)
			if err != nil {
				b.Fatal(err)
			}
			in := &interp.Inputs{Uniforms: uniforms(ir, nil)}
			b.ReportAllocs()
			for b.Loop() {
				var ok bool
				constructorColor, ok = p.Color(in, [4]float32{0.2, 0.3, 0.7, 1}, 15, 19)
				if !ok {
					b.Fatal("unexpected discard")
				}
			}
		})
	}
}

func BenchmarkConstructorBuild(b *testing.B) {
	ir, err := shader.CompileFragment([]byte(noiseSource))
	if err != nil {
		b.Fatal(err)
	}
	b.ReportAllocs()
	for b.Loop() {
		constructorProgram, err = interp.New(ir)
		if err != nil {
			b.Fatal(err)
		}
	}
}
