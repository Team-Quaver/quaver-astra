package interp_test

import (
	"math"
	"testing"

	"github.com/egoist/mygo/internal/shader"
	"github.com/egoist/mygo/internal/shaderir/interp"
)

// Evaluating the argument may itself call the same function. Its result
// must reach the outer call unchanged, including the original lane bits.
func TestNestedSingleArgument(t *testing.T) {
	p, prog := compile(t, `package main

var Words vec4

func rotate(v vec4) vec4 { return v.yzwx }

func Fragment(dst vec4, pos vec2) vec4 {
    return rotate(rotate(Words))
}
`)
	words := []uint32{0x80000000, 0x7fc01234, 0x3f800001, 0x00000001}
	in := &interp.Inputs{Uniforms: uniforms(p, map[string][]uint32{"Words": words})}
	got, ok := prog.Color(in, [4]float32{}, 0, 0)
	want := [4]uint32{words[2], words[3], words[0], words[1]}
	var bits [4]uint32
	for i, value := range got {
		bits[i] = math.Float32bits(value)
	}
	if !ok || bits != want {
		t.Fatalf("nested call returned %08x (ok=%t), want %08x", bits, ok, want)
	}
}

type unaryReadCounter struct{ reads int }

func (i *unaryReadCounter) Size() (int, int) { return 1, 1 }
func (i *unaryReadCounter) At(x, y int) [4]float32 {
	i.reads++
	return [4]float32{0.125, 0.25, 0.5, 1}
}

func TestSingleArgumentEvaluatedOnce(t *testing.T) {
	p, prog := compile(t, `package main

func scale(v vec4) vec4 { return v * 0.5 }

func Fragment(dst vec4, pos vec2) vec4 {
    return scale(scale(image0At(vec2(0))))
}
`)
	img := new(unaryReadCounter)
	in := &interp.Inputs{Uniforms: uniforms(p, map[string][]uint32{shader.ImageSizesUniform: f(1, 1)}), Images: []interp.Image{img}}
	got, ok := prog.Color(in, [4]float32{}, 0, 0)
	want := [4]float32{0.03125, 0.0625, 0.125, 0.25}
	if !ok || got != want || img.reads != 1 {
		t.Fatalf("nested call returned %v (ok=%t) with %d image reads, want %v and one read", got, ok, img.reads, want)
	}
}
