package spirv

import (
	"math"
	"testing"

	"github.com/egoist/mygo/internal/shader"
	"github.com/egoist/mygo/internal/shaderir"
)

// construct is a shader of ui/shader that exercises constructs of the
// IR, with the values of its uniforms: TestConstructs validates its
// module, and TestGPU draws it with Vulkan and the interpreter.
type construct struct {
	name, src string
	uniforms  map[string][]uint32
	// images are what image0 to image3 hold: images of patterns of their
	// sizes, or none.
	images [4][2]int
	// scale is the pixels a DIP (U2), 1 for 0.
	scale float32
	// p4z is the effect's p4.z: 0 for a rectangle, 1 for a mask glyph,
	// 2 for an instance of many.
	p4z float32
	// prog, unless nil, makes the program in place of src.
	prog func() *shaderir.Program
	// demote is Options.Demote.
	demote bool
}

// program returns the construct's program.
func (c construct) program(t *testing.T) *shaderir.Program {
	t.Helper()
	if c.prog != nil {
		return c.prog()
	}
	p, err := shader.CompileFragment([]byte(c.src))
	if err != nil {
		t.Fatal(err)
	}
	return p
}

func fs(v ...float32) []uint32 {
	out := make([]uint32, len(v))
	for i := range v {
		out[i] = math.Float32bits(v[i])
	}
	return out
}

func is(v ...int32) []uint32 {
	out := make([]uint32, len(v))
	for i := range v {
		out[i] = uint32(v[i])
	}
	return out
}

// noiseSource is package interp's parity shader: hashes of uints, value
// noise, loops over uniform arrays to counts that are not constants,
// swizzles, a matrix, and the usual functions.
const noiseSource = `package main

var Seed uint
var Time float
var Count int
var Taps [4]vec4
var Turn mat2

func pcg(v uint) uint {
	s := v*747796405 + 2891336453
	w := ((s >> ((s >> 28) + 4)) ^ s) * 277803737
	return (w >> 22) ^ w
}

func unit(h uint) float {
	return float(h>>8) * (1.0 / 16777216.0)
}

func value(p vec2) float {
	i := floor(p)
	f := p - i
	w := f * f * (3 - 2*f)
	x0, y0 := uint(int(i.x)), uint(int(i.y))
	a := unit(pcg(x0 ^ pcg(y0^Seed)))
	b := unit(pcg((x0 + 1) ^ pcg(y0^Seed)))
	c := unit(pcg(x0 ^ pcg((y0+1)^Seed)))
	d := unit(pcg((x0 + 1) ^ pcg((y0+1)^Seed)))
	return mix(mix(a, b, w.x), mix(c, d, w.x), w.y)
}

func Fragment(dst vec4, pos vec2) vec4 {
	q := Turn * pos
	n := value(q/9 + Time) * 0.6 + value(q/4) * 0.4
	glow := 0.0
	for i := 0; i < Count; i++ {
		d := distance(pos, Taps[i].xy)
		glow += Taps[i].z * exp(-d*d/(Taps[i].w*Taps[i].w))
	}
	k := 0.0
	for j := uint(0); j < Seed%7+uint(int(pos.x/40)); j += 2 {
		k += 0.02
	}
	m := Count + int(pos.y/30)
	for i := range m {
		m--
		k += 0.01 * float(i+1)
	}
	u := uvec3(Seed + uint(int(pos.x)))
	k += float(u.y%5)*0.01 + smoothstep(Time, Time, Time)
	var bits [4]uint
	for i := range Seed%3 + 1 {
		bits[i] = ^uint(0) >> (i * 8)
	}
	s := int(pos.x)
	s >>= Seed % 3
	sel := bits[uint(int(pos.y))%4] & (1 << (s % 31))
	k += float(sel>>(s%31)) * 0.03
	for j := uint(4294967290); j < 4294967293; j++ {
		k += float(j%3) * 0.01
	}
	c := vec3(n, smoothstep(0.2, 0.8, n), clamp(glow, 0, 1))
	c.rb = c.br * vec2(1, 0.5+0.5*sin(pos.x/7))
	c.g = fract(c.g + k)
	return vec4(c*0.9, 0.9)
}
`

var constructs = []construct{
	{name: "noise", src: noiseSource, uniforms: map[string][]uint32{
		"Seed":  {0x3fa1c2d9},
		"Time":  fs(1.75),
		"Count": {3},
		"Taps":  fs(40, 30, 1, 20, 150, 60, 0.7, 35, 220, 100, 0.4, 50, 0, 0, 9, 1),
		"Turn":  fs(0.8, 0.6, -0.6, 0.8),
	}},
	{name: "integers", src: `package main

var A int
var B uint
var V ivec3
var W uvec2

func Fragment(dst vec4, pos vec2) vec4 {
	x := int(pos.x) - 20
	y := int(pos.y) - 15
	q := 0
	r := 0
	if y != 0 {
		q = x / y
		r = x % y
	}
	u := uint(int(pos.x)) * 2654435761
	h := (u ^ B) >> 3
	h &^= 0xf0
	h |= uint(y&3) << 9
	n := ^x
	sh := (x << 2) >> 1
	v := V*x + ivec3(y, -y, q)
	v %= 7
	w := W/2 + uvec2(h, u) % 5
	return vec4(float(q*3+r)/41, float(h%251)/250, float(n&255+sh&15)/270, 1) +
		vec4(float(v.x+v.y-v.z)/40, float(w.x%13)/13, float(A-x), 0)/9
}
`, uniforms: map[string][]uint32{"A": is(-7), "B": {0xdeadbeef}, "V": is(3, -5, 11), "W": {9, 31}}},
	{name: "vectors", src: `package main

var Pal [3]vec3
var Flags [3]bool
var On bool
var Pick int

func Fragment(dst vec4, pos vec2) vec4 {
	c := vec4(pos/64, 0.5, 1)
	c.zx = c.xz * 0.5
	c.y += 0.25
	i := int(pos.x/16) % 4
	c[i] = 0.75
	v := c.wzyx
	v[3-i] *= 0.5
	k := Pal[int(pos.y/10)%3]
	if Flags[int(pos.x/20)%3] == On {
		k = k.bgr
	}
	if vec2(c.x, 0.25) == vec2(c.x, c.y) || v != c {
		k.g = 1 - k.g
	}
	arr := [4]float{1, 2, 3, 4}
	arr2 := arr
	arr2[Pick] = 9
	if arr2[Pick] == arr[Pick] {
		k = vec3(0)
	}
	return vec4(k, 1)*0.5 + v*0.5 + vec4(arr2[i]/20, length(c.xy), 0, 0)
}
`, uniforms: map[string][]uint32{"Pal": fs(1, 0, 0, 0.2, 0.8, 0.1, 0.1, 0.3, 0.9), "Flags": {1, 0, 1}, "On": {1}, "Pick": is(2)}},
	{name: "matrices", src: `package main

var M3 mat3
var M4 mat4
var Ms [2]mat2

func Fragment(dst vec4, pos vec2) vec4 {
	p := pos / 32
	a := mat2(p.x, p.y, -p.y, p.x)
	b := mat2(1.5)
	c := mat2(vec2(0.5, 0.25), vec2(-0.25, 0.5))
	d := a*b + c - transpose(a)*0.5
	d = d / 2
	d = -d
	v := d * p
	w := p * d
	e := d * c
	m := M3 * vec3(p, 1)
	n := vec4(p, 1, 0) * M4
	f := Ms[int(pos.x/50)%2]
	g := f[1] + f[0][1]
	h := mat3(vec3(d[0], 1), vec3(d[1], 2), vec3(0.5))
	k := mat4(1, 2, 3, 4, 5, 6, 7, 8, 9, 10, 11, 12, 13, 14, 15, 16)
	d[1] = vec2(0.5)
	d[0][1] = 0.25
	return vec4(v+w, e[1]+d[1]+d[0])/4 + vec4(m, n.x)/9 + vec4(g, h[1].xy)/9 + k[int(pos.y)%4]/64
}
`, uniforms: map[string][]uint32{
		"M3": fs(1, 0.5, 0.25, -0.5, 1, 0.125, 0.25, 0.5, 2),
		"M4": fs(1, 2, 3, 4, 0.5, 0.25, 0.125, 1, -1, 0, 1, 0, 2, 2, 2, 2),
		"Ms": fs(1, 2, 3, 4, -1, 0.5, 0.25, 2)}},
	{name: "builtins", src: `package main

var Edge float

func Fragment(dst vec4, pos vec2) vec4 {
	p := pos/48 + 0.01
	s := sin(p.x) + cos(p.y) + tan(p.x*0.5) + asin(p.x*0.4) + acos(p.y*0.3) + atan(p.y) + atan2(p.y-1, p.x-1)
	e := pow(p.x, 1.5) + exp(p.y) + log(p.x+1) + exp2(p.y) + log2(p.x+1) + sqrt(p.y) + inversesqrt(p.x+0.5)
	a := abs(p - 1) + sign(p - 1) + floor(p*3)/3 + ceil(p*2)/2 + fract(p*5) + mod(p*7-3, 2) + mod(p.x-2, 1.5)
	m := min(p, 0.8) + max(p.x, p.y) + clamp(p, vec2(0.2), vec2(0.6, 0.9)) + mix(p, vec2(1, 0), 0.3) +
		step(0.5, p) + smoothstep(0.2, 0.9, p) + smoothstep(Edge, Edge, p.x) + min(p.x, p.y, 0.5, 0.4)
	i := ivec2(pos) - 30
	ii := abs(i) + sign(i) + min(i, 5) + max(i, ivec2(-3, 2)) + clamp(i, -4, 4)
	u := uvec2(pos)
	uu := min(u, 40) + max(u, uvec2(7)) + clamp(u, 3, 50)
	v3 := vec3(p, 0.5)
	g := length(v3) + distance(v3, vec3(1)) + dot(v3, vec3(0.5, 1, 2)) + dot(p.x, p.y)
	r := cross(v3, vec3(0, 1, 0)) + normalize(v3) + faceforward(v3, vec3(1, -1, 0), vec3(0, 0, 1)) +
		reflect(v3, normalize(vec3(1, 1, 0))) + refract(normalize(v3), vec3(0, 0, 1), 0.7) + refract(vec3(1, 0, 0), vec3(0, 0, 1), 2.5)
	return vec4(s/8, e/20, (a.x+a.y)/12, (m.x+m.y)/16) + vec4(float(ii.x+ii.y)/90, float(uu.x+uu.y)/400, g/10, (r.x+r.y+r.z)/20)
}
`, uniforms: map[string][]uint32{"Edge": fs(0.5)}},
	{name: "control", src: `package main

var N int

func steps(x float) (float, int) {
	n := 0
	for i := 0; i < 50; i++ {
		if x <= 1 {
			break
		}
		x /= 2
		n++
	}
	return x, n
}

func collatz(v int) int {
	for i := 0; i < 100; i++ {
		if v <= 1 {
			return i
		}
		if v%2 == 0 {
			v /= 2
			continue
		}
		v = 3*v + 1
	}
	return -1
}

func classify(x float) float {
	if x < 10 {
		return 0.1
	} else if x < 20 {
		return 0.3
	} else if x < 30 {
		return 0.5
	}
	return 0.9
}

func Fragment(dst vec4, pos vec2) vec4 {
	if pos.x > 70 && pos.y < 8 {
		discard()
	}
	f, n := steps(pos.x * 3)
	sum := 0.0
	for i := 0; i < N; i++ {
		for j := 0; j < 4; j++ {
			if j == i {
				continue
			}
			if i+j > 5 {
				break
			}
			sum += float(i*j) * 0.01
		}
	}
	t := 0.0
	for x := 10.0; x > 0; x -= 2.5 {
		t += x * 0.01
	}
	var acc [3]int
	for k := 2; k >= 0; k-- {
		acc[k] = k * collatz(int(pos.y)+k)
	}
	return vec4(f, float(n)/12, sum+t, classify(pos.y)) + vec4(float(acc[0]+acc[1]+acc[2])/300, 0, 0, 0)
}
`, uniforms: map[string][]uint32{"N": is(4)}},
	{name: "images", images: [4][2]int{{13, 9}, {5, 17}, {}, {}}, scale: 2, src: `package main

func Fragment(dst vec4, pos vec2) vec4 {
	p := pos * pixelScale() / 3 - 2
	a := image0At(p)
	b := image1Sample(p.yx * 1.3)
	c := image0At(vec2(-0.5, p.y)) + image1At(vec2(p.x, 1e9)) + image2At(p)
	s := image0Size() + image1Size()
	return a*0.5 + b*0.5 + c + vec4(s/64, rectSize()/200)
}
`},
	{name: "instances", p4z: 2, src: `package main

func Fragment(dst vec4, pos vec2) vec4 {
	return vec4(instanceData(0), instanceData(5)+instanceData(15), float(instanceIndex())/10, 1) +
		vec4(rectSize()/100, instanceData(16), instanceData(-1)) + vec4(pos/100, 0, 0)
}
`},
	{name: "structs", prog: structProgram, uniforms: map[string][]uint32{"U0": fs(0.5), "U1": fs(2), "U2": fs(1)}},
	// Untyped shifts, integers in contexts of floats and bools.
	{name: "shifts", src: `package main

var S int
var B uint

func Fragment(dst vec4, pos vec2) vec4 {
	s := S + int(pos.x/8)%12 + int(pos.y/16)*7
	a := float(1<<s + 1)
	b := 0.0
	if 1<<s > 4 {
		b = 0.5
	}
	if 1<<s == 64 || 256>>s != 0 && 1<<s >= 1<<S {
		b += 0.25
	}
	c := float(-(1 << s)) + float(1<<s-1<<S)/2
	u := B + 1<<s
	k := float(u%1000) + float(512>>s|1<<(s%3))
	return vec4(a/4096, b, c/8192, k/1500)
}
`, uniforms: map[string][]uint32{"S": is(1), "B": {0xfffffff0}}},
	// Results, indices and ranges computed before what they read changes,
	// and a loop's local around a block that is all its body holds.
	{name: "evaluation", src: `package main

func swap(x int) (a, b int) {
	a = x
	b = 10
	return b, a
}

func Fragment(dst vec4, pos vec2) vec4 {
	x := int(pos.x / 8)
	p, q := swap(x)
	var a [4]int
	i := 0
	i, a[i] = 2, x
	s := 0
	for k, v := range a {
		a[3] = 50
		k += v
		s += k
	}
	for j := 0; j < 3; j++ {
		var n int
		{
			n += j + x
			s += n
		}
	}
	return vec4(float(p*3+q)/64, float(a[0]+i)/32, float(s)/256, 1)
}
`},
	{name: "glyph", p4z: 1, src: `package main

func Fragment(dst vec4, pos vec2) vec4 {
	return vec4(pos/80, rectSize()/100) + vec4(instanceData(2), float(instanceIndex()), 0, 0)
}
`},
}

// TestConstructs validates the modules of the constructs' shaders.
func TestConstructs(t *testing.T) {
	stub := stubModule(t)
	for _, c := range constructs {
		t.Run(c.name, func(t *testing.T) {
			for _, demote := range []bool{false, true} {
				w, err := Effect(c.program(t), stub, Options{Instance: shader.InstanceUniform, Demote: demote})
				if err != nil {
					t.Fatal(err)
				}
				validate(t, w)
			}
		})
	}
}
