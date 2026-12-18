package interp

import (
	"math/rand/v2"
	"slices"
	"testing"

	"github.com/egoist/mygo/internal/shaderir"
)

// Compare with the precomputed-plan-independent, per-lane reference.
func TestConstructorLanePlan(t *testing.T) {
	types := []shaderir.BasicType{shaderir.Float, shaderir.Int, shaderir.Uint, shaderir.Bool, shaderir.Vec2, shaderir.Vec3, shaderir.Vec4, shaderir.IVec2, shaderir.UVec3, shaderir.Mat2, shaderir.Mat3, shaderir.Mat4}
	boundaries := []uint32{0, 1, 0xffffffff, 0x80000000, 0x7fc01234, 0x7f800001, 0xff800000, 0x7f800000, 0x4f800000, 0x4effffff, 0x3f800000, 0xbf800000}
	rng := rand.New(rand.NewPCG(111, 222))
	for caseID := range 24000 {
		c := compiler{size: 160}
		args := make([]operand, rng.IntN(8))
		var order []int
		for i := range args {
			args[i] = operand{off: 16 * i, t: shaderir.Type{Main: types[rng.IntN(len(types))]}}
			if rng.IntN(2) == 0 {
				args[i].run = func(s *state) {
					order = append(order, i)
					s.r[0] ^= uint32(i + 1)
					s.r[i*16] ^= uint32(i + 7)
				}
			}
		}
		target := shaderir.Type{Main: types[caseID%len(types)]}
		out := c.construct(target, args)
		regs := make([]uint32, c.size+1)
		for i := range regs {
			if rng.IntN(3) == 0 {
				regs[i] = boundaries[rng.IntN(len(boundaries))]
			} else {
				regs[i] = rng.Uint32()
			}
		}
		got, want := &state{r: slices.Clone(regs)}, &state{r: slices.Clone(regs)}
		out.run(got)
		gotOrder := slices.Clone(order)
		order = order[:0]
		n := out.n()
		if len(args) == 1 && args[0].n() == 1 {
			a := args[0]
			eval(want, a)
			v := convert(a.t.Scalar(), target.Scalar())(want.r[a.off])
			if target.IsMatrix() {
				for i := range n {
					want.r[out.off+i] = 0
					if i%(target.MatrixSize()+1) == 0 {
						want.r[out.off+i] = v
					}
				}
			} else {
				for i := range n {
					want.r[out.off+i] = v
				}
			}
		} else {
			k := 0
			for _, a := range args {
				eval(want, a)
				conv := convert(a.t.Scalar(), target.Scalar())
				for j := 0; j < a.n() && k < n; j++ {
					want.r[out.off+k] = conv(want.r[a.off+j])
					k++
				}
			}
		}
		if !slices.Equal(got.r, want.r) || !slices.Equal(gotOrder, order) {
			t.Fatalf("case %d, target %v, args %v: bits or evaluation order differ", caseID, target, args)
		}
	}
}
