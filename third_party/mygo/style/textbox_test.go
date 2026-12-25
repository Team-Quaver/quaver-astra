package style

import "testing"

// TestTextEdges completes the edges of s.TextBoxEdge as CSS's
// text-box-edge: one edge sets both where it can, and an edge that can't
// be on its side is EdgeText there.
func TestTextEdges(t *testing.T) {
	for _, tc := range []struct {
		over, under TextEdge
		want        TextEdges
	}{
		{EdgeCap, EdgeAlphabetic, TextEdges{EdgeCap, EdgeAlphabetic}},
		{EdgeIdeographic, 0, TextEdges{EdgeIdeographic, EdgeIdeographic}},
		{EdgeText, 0, TextEdges{EdgeText, EdgeText}},
		{EdgeCap, 0, TextEdges{EdgeCap, EdgeText}},
		{EdgeEx, 0, TextEdges{EdgeEx, EdgeText}},
		{EdgeAlphabetic, 0, TextEdges{EdgeText, EdgeAlphabetic}},
		{EdgeAlphabetic, EdgeCap, TextEdges{EdgeText, EdgeText}},
		{EdgeIdeographic, EdgeAlphabetic, TextEdges{EdgeIdeographic, EdgeAlphabetic}},
		{0, EdgeCap, TextEdges{}},
	} {
		if got := textEdges(tc.over, tc.under); got != tc.want {
			t.Errorf("s.TextBoxEdge(%v, %v) sets %v, want %v", tc.over, tc.under, got, tc.want)
		}
	}
	if x := TextBoxEdge(TextEdge(0)); x != (Attr{}) {
		t.Error("s.TextBoxEdge(0) sets something")
	}
}
