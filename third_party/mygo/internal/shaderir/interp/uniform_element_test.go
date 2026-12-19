package interp_test

import (
	"math"
	"testing"

	"github.com/egoist/mygo/internal/shader"
	"github.com/egoist/mygo/internal/shaderir/interp"
)

func uniformColorBits(c [4]float32) [4]uint32 {
	var got [4]uint32
	for i, x := range c {
		got[i] = math.Float32bits(x)
	}
	return got
}

func TestUniformArrayElementAssignment(t *testing.T) {
	p, prog := compile(t, `package main

var Pad float
var Colors [3]vec4
var Index int
var UnsignedIndex uint

func Fragment(dst vec4, pos vec2) vec4 {
    if pos.x < -1 {
        i := UnsignedIndex
        v := Colors[i-uint(1)]
        return v
    }
    if pos.x < Pad {
        v := Colors[1]
        return v
    }
    if pos.x > 0 {
        i := UnsignedIndex
        v := Colors[i+uint(1)]
        return v
    }
    i := Index
    v := Colors[i-1]
    return v
}
`)
	colors := [3][4]uint32{
		{0x80000000, 0x7fc01234, 0x3f800001, 0},
		{0x00000001, 0x40000000, 0, 0x3f800000},
		{0x7f800000, 0xff800000, 0x7fc05678, 0},
	}
	var words []uint32
	for _, c := range colors {
		words = append(words, c[:]...)
	}
	for _, i := range []int32{math.MinInt32, -1, 0, 1, 2, 3, math.MaxInt32} {
		for _, u := range []uint32{0, 1, 2, math.MaxUint32} {
			in := &interp.Inputs{Uniforms: uniforms(p, map[string][]uint32{
				"Colors": words, "Index": {uint32(i)}, "UnsignedIndex": {u},
			})}
			for withAlternateBuffer := range 2 {
				expected := colors
				if withAlternateBuffer != 0 {
					expected[0], expected[2] = expected[2], expected[0]
					var alternate []uint32
					for _, c := range expected {
						alternate = append(alternate, c[:]...)
					}
					in = &interp.Inputs{Uniforms: uniforms(p, map[string][]uint32{"Colors": alternate, "Index": {uint32(i)}, "UnsignedIndex": {u}})}
				}
				wants := [4][4]uint32{expected[min(2, u-1)], expected[1], expected[max(0, min(2, i-1))], expected[min(2, u+1)]}
				for j, want := range wants {
					out, ok := prog.Color(in, [4]float32{}, float32(j-2), 0)
					if got := uniformColorBits(out); !ok || got != want {
						t.Fatalf("buffer %d, case %d, int %d, uint %d: got %08x (ok=%t), want %08x", withAlternateBuffer, j, i, u, got, ok, want)
					}
				}
			}
		}
	}
}

type uniformIndexImage struct{ reads int }

func (i *uniformIndexImage) Size() (int, int)       { return 1, 1 }
func (i *uniformIndexImage) At(x, y int) [4]float32 { i.reads++; return [4]float32{.5, 0, 0, 1} }

func TestUniformArrayComputedIndex(t *testing.T) {
	p, prog := compile(t, `package main

var Colors [2]vec4

func Fragment(dst vec4, pos vec2) vec4 {
    v := Colors[int(image0At(vec2(0)).x * 2)]
    return v
}
`)
	img := new(uniformIndexImage)
	in := &interp.Inputs{
		Uniforms: uniforms(p, map[string][]uint32{
			"Colors": f(0, 0, 0, 1, .25, .5, .75, 1), shader.ImageSizesUniform: f(1, 1),
		}),
		Images: []interp.Image{img},
	}
	out, ok := prog.Color(in, [4]float32{}, 0, 0)
	want := [4]float32{.25, .5, .75, 1}
	if !ok || out != want || img.reads != 1 {
		t.Fatalf("got %v (ok=%t) with %d reads, want %v and one read", out, ok, img.reads, want)
	}
}

func TestUniformArrayElementWidths(t *testing.T) {
	p, prog := compile(t, `package main
var Scalar [2]float
var Pair [2]vec2
var Triple [2]vec3
var Matrix [2]mat3

func Fragment(dst vec4, pos vec2) vec4 {
    i := int(pos.x)
    a := Scalar[i]
    b := Pair[i]
    c := Triple[i]
    d := Matrix[i]
    return vec4(a,b.y,c.z,d[2][2])
}
`)
	in := &interp.Inputs{Uniforms: uniforms(p, map[string][]uint32{
		"Scalar": f(1, 2), "Pair": f(0, 3, 0, 4), "Triple": f(0, 0, 5, 0, 0, 6),
		"Matrix": f(0, 0, 0, 0, 0, 0, 0, 0, 7, 0, 0, 0, 0, 0, 0, 0, 0, 8),
	})}
	for i, want := range [2][4]float32{{1, 3, 5, 7}, {2, 4, 6, 8}} {
		out, ok := prog.Color(in, [4]float32{}, float32(i), 0)
		if !ok || out != want {
			t.Fatalf("element %d: got %v (ok=%t), want %v", i, out, ok, want)
		}
	}
}
