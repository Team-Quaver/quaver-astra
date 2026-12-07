package style

import "testing"

// TestPad takes the edges as CSS's padding does, three values included.
func TestPad(t *testing.T) {
	for _, tc := range []struct {
		in   []float32
		want [4]float32
	}{
		{nil, [4]float32{}},
		{[]float32{1}, [4]float32{1, 1, 1, 1}},
		{[]float32{1, 2}, [4]float32{1, 2, 1, 2}},
		{[]float32{1, 2, 3}, [4]float32{1, 2, 3, 2}},
		{[]float32{1, 2, 3, 4}, [4]float32{1, 2, 3, 4}},
		{[]float32{1, 2, 3, 4, 5}, [4]float32{1, 2, 3, 4}},
	} {
		e := Pad(tc.in...)
		if got := [4]float32{e.Top, e.Right, e.Bottom, e.Left}; got != tc.want || !e.IsSet() {
			t.Errorf("Pad%v = %v (set %v), want %v", tc.in, got, e.IsSet(), tc.want)
		}
	}
}
