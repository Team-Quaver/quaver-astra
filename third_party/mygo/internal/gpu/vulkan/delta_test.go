//go:build linux && !android && (amd64 || arm64 || loong64)

package vulkan

import (
	"slices"
	"testing"
)

func TestPatch(t *testing.T) {
	base := []uint32{1, 2, 3, 4, 5, 6}
	// Keep 1, drop 2, insert 9 8; keep 4, drop 5, insert nothing; keep 6.
	delta := []uint32{1, 2, 2, 9, 8, 1, 1, 0}
	if got, want := patch(base, delta), []uint32{1, 9, 8, 4, 6}; !slices.Equal(got, want) {
		t.Errorf("patch = %v, want %v", got, want)
	}
	if got := patch(base, nil); !slices.Equal(got, base) {
		t.Errorf("patch with no delta = %v, want %v", got, base)
	}
}

// TestDualModule checks that the dual-source fragment shader made of the
// delta is a module of SPIR-V, other than the fragment shader.
func TestDualModule(t *testing.T) {
	base := words(fragmentSPIRV)
	dual := patch(base, words(fragmentDualDelta))
	if len(dual) < 5 || dual[0] != 0x07230203 {
		t.Fatalf("the dual-source module is no SPIR-V: % x", dual[:min(len(dual), 5)])
	}
	if slices.Equal(dual, base) {
		t.Fatal("the dual-source module is the fragment shader")
	}
}
