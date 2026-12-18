package interp

import "github.com/egoist/mygo/internal/shaderir"

func constructParts(o slot, args []operand, kind shaderir.BasicType) operand {
	n := o.n
	// Types and lane counts are fixed at compile time. Keep each read
	// after its argument's evaluation, even once the result is full.
	type part struct {
		run             func(*state)
		conv            func(uint32) uint32
		src, dst, count int
	}
	parts := make([]part, len(args))
	k := 0
	for i, a := range args {
		count := max(0, min(a.n(), n-k))
		p := part{run: a.run, src: a.off, dst: o.off + k, count: count}
		if from := a.t.Scalar(); from != kind {
			p.conv = convert(from, kind)
		}
		parts[i] = p
		k += count
	}
	return operand{off: o.off, t: o.t, run: func(s *state) {
		for _, p := range parts {
			if p.run != nil {
				p.run(s)
			}
			if p.conv == nil {
				for j := range p.count {
					s.r[p.dst+j] = s.r[p.src+j]
				}
			} else {
				for j := range p.count {
					s.r[p.dst+j] = p.conv(s.r[p.src+j])
				}
			}
		}
	}}
}
