package text

import (
	"math"
	"math/rand/v2"
	"slices"
	"strings"
	"testing"
)

func linearCaretHit(stops []caretStop, x float32) CaretPosition {
	best, distance := stops[0], float32(-1)
	for _, s := range stops {
		d := abs(s.x - x)
		if distance < 0 || d < distance || d == distance && s.index == best.index && s.affinity == Downstream {
			best, distance = s, d
		}
	}
	return best.position()
}
func TestIndexedCaretSearch(t *testing.T) {
	r := rand.New(rand.NewPCG(1, 2))
	for k := range 3000 {
		stops := make([]caretStop, 70+r.IntN(200))
		for i := range stops {
			stops[i] = caretStop{x: float32(r.IntN(80)-40) * .003, index: r.IntN(20), affinity: Affinity(r.IntN(2)), arrival: int8(r.IntN(3) - 1)}
		}
		slices.SortStableFunc(stops, func(a, b caretStop) int {
			if a.x < b.x {
				return -1
			}
			if a.x > b.x {
				return 1
			}
			return 0
		})
		if k%2 == 0 {
			stops[0].x = float32(math.Inf(-1))
			stops[len(stops)-1].x = float32(math.Inf(1))
		}
		for _, x := range []float32{-math.MaxFloat32, math.MaxFloat32, -10, 10, float32(r.IntN(80)-40) * .0035} {
			if a, b := nearestStop(stops, x), linearCaretHit(stops, x); a != b {
				t.Fatalf("hit x=%v got %v want %v", x, a, b)
			}
		}
		for _, dir := range []int{-1, 1} {
			at := 1 + r.IntN(len(stops)-2)
			x := stops[at].x
			if a, b := arrivingAt(stops, at, dir, true), arriving(stops, x, dir); a != b {
				t.Fatalf("arrive got %v want %v", a, b)
			}
		}
	}
}

func linearMoveCaret(l *Layout, p CaretPosition, direction int) CaretPosition {
	if len(l.Lines) == 0 || direction == 0 {
		return p
	}
	if direction < 0 {
		direction = -1
	} else {
		direction = 1
	}
	li := l.caretLine(p)
	q := p
	q.Index = max(0, min(q.Index, len(l.Runes)))
	ql := l.caretLine(q)
	l.visualStops(ql)
	line := &l.Lines[ql]
	lc := line.caret
	i := max(0, min(q.Index-line.Start, len(lc.carets)-1))
	x := lc.carets[i]
	if q.Affinity == Upstream {
		x = lc.upstream[i]
	}
	stops := l.visualStops(li)
	if direction > 0 {
		for _, s := range stops {
			if s.x > x+0.001 {
				return arriving(stops, s.x, direction)
			}
		}
	} else {
		for i := len(stops) - 1; i >= 0; i-- {
			if stops[i].x < x-0.001 {
				return arriving(stops, stops[i].x, direction)
			}
		}
	}
	next := li + direction
	if l.Lines[li].RTL {
		next = li - direction
	}
	if next < 0 || next >= len(l.Lines) {
		return p
	}
	stops = l.visualStops(next)
	x = stops[0].x
	if direction < 0 {
		x = stops[len(stops)-1].x
	}
	return arriving(stops, x, direction)
}

func TestIndexedCaretRoundedArrival(t *testing.T) {
	x := float32(0.015)
	for _, tc := range []struct {
		target, first float32
		want          CaretPosition
	}{
		{16, 15.99, CaretPosition{2, Upstream}},
		{x, math.Nextafter32(x-float32(0.01), 0), CaretPosition{1, Downstream}},
	} {
		stops := []caretStop{{x: tc.first, index: 1, arrival: 1}, {x: tc.target, index: 2, affinity: Upstream, arrival: -1}}
		if got := arriving(stops, tc.target, 1); got != tc.want {
			t.Fatalf("old %v want %v", got, tc.want)
		}
		if got := arrivingAt(stops, 1, 1, true); got != tc.want {
			t.Fatalf("new %v want %v", got, tc.want)
		}
	}
}
func TestIndexedCaretRoundedHitTie(t *testing.T) {
	stops := []caretStop{
		{x: -1, index: 3, affinity: Upstream},
		{x: 0, index: 7, affinity: Downstream},
		{x: 1, index: 3, affinity: Downstream},
	}
	// The three distinct coordinates all give the same float32 distance.
	if got := nearestStop(stops, math.MaxFloat32); got != (CaretPosition{3, Downstream}) {
		t.Fatalf("rounded tie: got %v", got)
	}
}

func TestIndexedCaretExtremeCoordinates(t *testing.T) {
	r := rand.New(rand.NewPCG(13, 37))
	for trial := range 3000 {
		stops := make([]caretStop, 65+r.IntN(200))
		for i := range stops {
			x := math.Float32frombits(r.Uint32())
			if math.IsNaN(float64(x)) {
				x = 0
			}
			if trial%4 == 0 {
				x = float32(i % 5)
			}
			stops[i] = caretStop{x: x, index: r.IntN(12), affinity: Affinity(r.IntN(2)), arrival: int8(r.IntN(3) - 1)}
		}
		slices.SortStableFunc(stops, func(a, b caretStop) int {
			if a.x < b.x {
				return -1
			}
			if a.x > b.x {
				return 1
			}
			return 0
		})
		for _, x := range []float32{0, -math.MaxFloat32, math.MaxFloat32, stops[r.IntN(len(stops))].x} {
			if x-x != 0 {
				continue
			}
			if got, want := nearestStop(stops, x), linearCaretHit(stops, x); got != want {
				t.Fatalf("trial %d x %v: %v != %v", trial, x, got, want)
			}
		}
		for _, d := range []int{-1, 1} {
			at := r.IntN(len(stops))
			if got, want := arrivingAt(stops, at, d, true), arriving(stops, stops[at].x, d); got != want {
				t.Fatalf("arrival %v != %v", got, want)
			}
		}
	}
}
func TestIndexedCaretWrappedAndNonfinite(t *testing.T) {
	sys := newSystem()
	for _, w := range []float32{0, 400, 800} {
		l := sys.Layout(Params{Text: strings.Repeat("abc אבג e\u0301 中文 👩‍💻 ", 150), Style: Style{Size: 17}, Width: w, NoWrap: w == 0, KeepSpaces: true})
		for li, line := range l.Lines {
			stops := l.visualStops(li)
			if w == 0 && (len(stops) <= indexedMoveStops || !l.Lines[li].caret.indexedStops) {
				t.Fatal("long line missed indexed path")
			}
			y := line.Y + line.Height/2
			for _, x := range []float32{float32(math.NaN()), float32(math.Inf(-1)), float32(math.Inf(1)), 0, 10, line.Width / 2, line.Width} {
				if got, want := l.PositionAt(x, y), linearCaretHit(stops, x); got != want {
					t.Fatalf("line %d x %v: %v != %v", li, x, got, want)
				}
			}
		}
		for i := 0; i <= len(l.Runes); i++ {
			for _, a := range []Affinity{Upstream, Downstream} {
				for _, d := range []int{-1, 1} {
					p := CaretPosition{i, a}
					if got, want := l.MoveCaret(p, d), linearMoveCaret(l, p, d); got != want {
						t.Fatalf("width %v p %v dir %d: %v != %v", w, p, d, got, want)
					}
				}
			}
		}
	}
}

func TestIndexedCaretFallback(t *testing.T) {
	for _, n := range []int{3, 4, 5, 8, 9, 16, 17, 32, 33, 100} {
		for _, bad := range []int{-1, 0, n / 2, n - 1} {
			l := &Layout{Runes: []rune(strings.Repeat("a", n)), Lines: []Line{{Start: 0, End: n, Width: float32(n * 10), Height: 20}}}
			for i := range n {
				x := float32(i * 10)
				if i == bad {
					x = float32(math.NaN())
				}
				l.Lines[0].Glyphs = append(l.Lines[0].Glyphs, Glyph{X: x, Advance: 10, Cluster: i, Runes: 1})
			}
			stops := l.visualStops(0)
			want := len(stops) > indexedHitStops && bad < 0
			if got := l.Lines[0].caret.indexedStops; got != want {
				t.Fatalf("n=%d bad=%d index=%v expected %v", n, bad, got, want)
			}
			for _, x := range []float32{-10, 0, 10, 50, 100, float32(n * 10), float32(math.NaN()), float32(math.Inf(1))} {
				if got, want := l.PositionAt(x, 10), linearCaretHit(stops, x); got != want {
					t.Fatalf("n=%d bad=%d x=%v got %v want %v", n, bad, x, got, want)
				}
			}
			for i := -2; i <= n+2; i++ {
				for _, a := range []Affinity{Downstream, Upstream} {
					for _, d := range []int{-1, 1} {
						p := CaretPosition{i, a}
						if got, want := l.MoveCaret(p, d), linearMoveCaret(l, p, d); got != want {
							t.Fatalf("n=%d bad=%d p=%v dir=%d got %v want %v", n, bad, p, d, got, want)
						}
					}
				}
			}
		}
	}
}
