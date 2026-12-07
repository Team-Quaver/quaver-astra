//go:build linux && !android && (amd64 || arm64)

package spirv

import (
	"encoding/binary"
	"fmt"
	"math"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"

	"github.com/egoist/mygo/internal/shader"
	"github.com/egoist/mygo/internal/shaderir"
	"github.com/egoist/mygo/internal/shaderir/interp"
	"github.com/egoist/mygo/internal/shaderir/spirv/internal/vktest"
)

// The target the GPU tests draw, and the rectangle of the effect, which
// covers it.
const (
	gpuW, gpuH = 96, 64
	rectX      = -8
	rectY      = -6
)

// testImage is an image of a pattern, premultiplied, for both the GPU and
// the interpreter.
type testImage struct{ vktest.Image }

func (m *testImage) Size() (int, int) { return m.W, m.H }

func (m *testImage) At(x, y int) [4]float32 {
	i := 4 * (y*m.W + x)
	return [4]float32(m.Pix[i : i+4])
}

func pattern(seed, w, h int) *testImage {
	m := &testImage{vktest.Image{W: w, H: h, Pix: make([]float32, 4*w*h)}}
	for y := range h {
		for x := range w {
			a := float32((x+2*y+seed)%4+1) / 4
			i := 4 * (y*w + x)
			m.Pix[i] = float32((x*37+y*11+seed*5)%17) / 16 * a
			m.Pix[i+1] = float32((x*7+y*29+seed)%13) / 12 * a
			m.Pix[i+2] = float32((x+y*y+seed*3)%9) / 8 * a
			m.Pix[i+3] = a
		}
	}
	return m
}

func gpuDevice(t *testing.T) *vktest.Device {
	d, err := vktest.Open()
	if err != nil {
		t.Skip("no Vulkan:", err)
	}
	t.Cleanup(d.Close)
	t.Logf("Vulkan device: %s", d.Name())
	return d
}

func vertexModule(t *testing.T) []uint32 {
	b, err := os.ReadFile(filepath.Join("testdata", "vert.spv"))
	if err != nil {
		t.Fatal(err)
	}
	return Words(b)
}

// effectParams are p0 to p4 of the effect, as the vertex shader passes
// them: the instance's data, and p4 its index and where a glyph lies.
func effectParams(p4z float32) [5][4]float32 {
	return [5][4]float32{
		{0.1, 0.2, 0.3, 0.4}, {0.5, 0.6, 0.7, 0.8}, {0.9, 1.0, 1.1, 1.2}, {1.3, 1.4, 1.5, 1.6},
		{5, 7, p4z, 3},
	}
}

// uniformWords returns the program's uniform words: the values given by
// name, the bridge's as ui/shader sets them, and the instance's as the
// effect function makes it.
func uniformWords(p *shaderir.Program, values map[string][]uint32, images [4]*testImage, scale float32, params [5][4]float32) []uint32 {
	v := map[string][]uint32{}
	var sizes []float32
	for _, m := range images {
		if m == nil {
			sizes = append(sizes, 0, 0)
		} else {
			sizes = append(sizes, float32(m.W), float32(m.H))
		}
	}
	v[shader.ImageSizesUniform] = fs(sizes...)
	v[shader.RectSizeUniform] = fs((gpuW-2*rectX)/scale, (gpuH-2*rectY)/scale)
	v[shader.ScaleUniform] = fs(scale)
	if params[4][2] > 1.5 {
		var inst []float32
		for _, q := range params[:4] {
			inst = append(inst, q[:]...)
		}
		inst = append(inst, params[4][3], params[4][0], params[4][1], 1)
		v[shader.InstanceUniform] = fs(inst...)
	}
	for k, w := range values {
		v[k] = w
	}
	var out []uint32
	for i, n := range interp.UniformWords(p) {
		w := v[p.UniformNames[i]]
		for j := range n {
			if j < len(w) {
				out = append(out, w[j])
			} else {
				out = append(out, 0)
			}
		}
	}
	return out
}

// draw draws a shader of ui/shader with Vulkan and the interpreter and
// returns their pixels, RGBA floats, rows from the top.
func draw(t *testing.T, d *vktest.Device, c construct) (gpu, cpu []float32) {
	t.Helper()
	p := c.program(t)
	mod, err := Effect(p, stubModule(t), Options{Instance: shader.InstanceUniform, Demote: c.demote})
	if err != nil {
		t.Fatal(err)
	}
	prog, err := interp.New(p)
	if err != nil {
		t.Fatal(err)
	}
	scale := c.scale
	if scale == 0 {
		scale = 1
	}
	var images [4]*testImage
	var vkImages [4]*vktest.Image
	in := &interp.Inputs{Images: make([]interp.Image, 4)}
	for i, s := range c.images {
		if s[0] > 0 {
			images[i] = pattern(i, s[0], s[1])
			vkImages[i] = &images[i].Image
			in.Images[i] = images[i]
		}
	}
	params := effectParams(c.p4z)
	in.Uniforms = uniformWords(p, c.uniforms, images, scale, params)
	lanes, size := UniformLanes(p)
	ubo := make([]byte, size)
	for k, w := range in.Uniforms {
		binary.LittleEndian.PutUint32(ubo[lanes[k]:], w)
	}
	push := fs(gpuW, gpuH, 0, 0, rectX, rectY, gpuW-2*rectX, gpuH-2*rectY)
	for _, q := range params {
		push = append(push, fs(q[:]...)...)
	}
	gpu, err = d.Render(&vktest.Draw{Vertex: vertexModule(t), Fragment: mod, Width: gpuW, Height: gpuH,
		Push: Bytes(push), Uniforms: ubo, Images: vkImages})
	if err != nil {
		t.Fatal(err)
	}
	origin := [2]float32{rectX, rectY}
	if c.p4z > 0.5 && c.p4z < 1.5 {
		origin = [2]float32{params[4][0], params[4][1]}
	}
	cpu = make([]float32, 4*gpuW*gpuH)
	for y := range gpuH {
		for x := range gpuW {
			px, py := float32(x)+0.5, float32(y)+0.5
			col, _ := prog.Color(in, [4]float32{px, py, 0, 1}, (px-origin[0])/scale, (py-origin[1])/scale)
			copy(cpu[4*(y*gpuW+x):], col[:])
		}
	}
	return gpu, cpu
}

// TestGPU draws the constructs' shaders with Vulkan, their modules spliced
// into the stub, and checks that the interpreter computes the same
// pixels.
func TestGPU(t *testing.T) {
	d := gpuDevice(t)
	for _, c := range constructs {
		t.Run(c.name, func(t *testing.T) {
			gpu, cpu := draw(t, d, c)
			compareFloats(t, gpu, cpu)
		})
	}
}

// TestGPUCorpus draws every shader of ui/shader's in the repository's
// tests with Vulkan and the interpreter, its uniforms zero but the
// bridge's, and images of patterns: but those taking derivatives, which
// the interpreter has none of (TestGPUDerivatives). The pixels a DIP are
// 2, which divides exactly, where GPUs divide within 2.5 ulps.
func TestGPUCorpus(t *testing.T) {
	d := gpuDevice(t)
	n := 0
	derivatives := regexp.MustCompile(`\b(dfdx|dfdy|fwidth)\(`)
	for _, s := range corpus(t) {
		p, mygo, err := compileCorpus(s.src)
		if err != nil || !mygo || derivatives.MatchString(s.src) {
			continue
		}
		n++
		t.Run(s.name, func(t *testing.T) {
			c := construct{prog: func() *shaderir.Program { return p }, images: [4][2]int{{7, 5}, {3, 9}, {11, 4}, {6, 6}}, scale: 2}
			gpu, cpu := draw(t, d, c)
			compareFloats(t, gpu, cpu)
		})
	}
	t.Logf("%d shaders", n)
}

// compareFloats checks that the GPU's pixels are the interpreter's: one
// in two hundred may differ by more than 2/255 of the larger of 1 and
// its value, as package gputest allows, where a float rounded otherwise
// moves a floor or a comparison.
func compareFloats(t *testing.T, gpu, cpu []float32) {
	t.Helper()
	{
		{
			worst, off, at := 0.0, 0, ""
			for i := range gpu {
				g, w := float64(gpu[i]), float64(cpu[i])
				diff := math.Abs(g-w) / max(1, math.Abs(w))
				if math.IsNaN(g) != math.IsNaN(w) {
					diff = math.Inf(1)
				} else if math.IsNaN(g) {
					diff = 0
				}
				if diff > worst {
					x, y := (i/4)%gpuW, i/4/gpuW
					worst, at = diff, fmt.Sprintf("(%d, %d) channel %d: GPU %v, CPU %v", x, y, i%4, g, w)
				}
				if diff > 2.0/255 {
					off++
				}
			}
			t.Logf("worst difference %.3g at %s; %d channels off", worst, at, off)
			if off > len(gpu)/4/200 {
				t.Errorf("%d channels differ by more than 2/255, the worst by %.3g at %s", off, worst, at)
			}
		}
	}
}

// TestGPUDemote draws the constructs that discard pixels with discard
// demoting invocations to helpers (Options.Demote): the same pixels.
func TestGPUDemote(t *testing.T) {
	d := gpuDevice(t)
	if !d.Demote() {
		t.Skip("the device demotes no invocations")
	}
	for _, c := range constructs {
		if !strings.Contains(c.src, "discard()") {
			continue
		}
		c.demote = true
		t.Run(c.name, func(t *testing.T) {
			gpu, cpu := draw(t, d, c)
			compareFloats(t, gpu, cpu)
		})
	}
}

// TestGPUDerivatives checks that derivatives go as the position does,
// right and down, without negation: the interpreter has none.
func TestGPUDerivatives(t *testing.T) {
	d := gpuDevice(t)
	c := construct{scale: 2, src: `package main

func Fragment(dst vec4, pos vec2) vec4 {
	return vec4(dfdx(pos.x), dfdy(pos.y), fwidth(pos.x*3 - pos.y), dfdy(dst.y))
}
`}
	gpu, _ := draw(t, d, c)
	want := [4]float32{0.5, 0.5, 2, 1}
	for i := range gpu {
		// The position is interpolated, within a float's rounding.
		if math.Abs(float64(gpu[i]-want[i%4])) > 1e-4 {
			t.Fatalf("pixel (%d, %d): %v, want %v", (i/4)%gpuW, i/4/gpuW, gpu[i&^3:i&^3+4], want)
		}
	}
}

// TestGPUDemoteDerivatives checks the derivatives that pixels take after
// their neighbours of the quad discarded (Options.Demote): the demoted
// invocations go on as helpers, whose values the derivatives read. The
// pixels of a checkerboard discard, before the loop that computes the
// values or in it, so each pixel left has a helper beside it and one
// above or below.
func TestGPUDemoteDerivatives(t *testing.T) {
	d := gpuDevice(t)
	if !d.Demote() {
		t.Skip("the device demotes no invocations")
	}
	for _, c := range []struct{ name, src string }{
		{"before", `package main

var N int

func Fragment(dst vec4, pos vec2) vec4 {
	if (int(dst.x)+int(dst.y))%2 == 1 {
		discard()
	}
	p := vec2(0)
	for i := 0; i < N; i++ {
		p += pos / float(N)
	}
	return vec4(dfdx(p.x*p.x), dfdy(p.y*p.y), fwidth(dot(p, p)), 1)
}
`},
		{"in a loop", `package main

var N int

func Fragment(dst vec4, pos vec2) vec4 {
	p := vec2(0)
	for i := 0; i < N; i++ {
		if i == 1 && (int(dst.x)+int(dst.y))%2 == 1 {
			discard()
		}
		p += pos / float(N)
	}
	return vec4(dfdx(p.x*p.x), dfdy(p.y*p.y), fwidth(dot(p, p)), 1)
}
`},
	} {
		t.Run(c.name, func(t *testing.T) {
			gpu, _ := draw(t, d, construct{src: c.src, demote: true, uniforms: map[string][]uint32{"N": is(2)}})
			for y := range gpuH {
				for x := range gpuW {
					if (x+y)%2 == 1 {
						continue
					}
					// At the scale of 1, the derivatives of x² and y² are
					// 2x+1 and 2y+1 at the quad's left column and top row,
					// coarse or fine.
					l, top := float64(x&^1)+0.5-rectX, float64(y&^1)+0.5-rectY
					want := [4]float64{2*l + 1, 2*top + 1, 2*l + 2*top + 2, 1}
					i := 4 * (y*gpuW + x)
					for k := range want {
						if math.Abs(float64(gpu[i+k])-want[k]) > 1e-2 {
							t.Fatalf("pixel (%d, %d): %v, want %v", x, y, gpu[i:i+4], want)
						}
					}
				}
			}
		})
	}
}
