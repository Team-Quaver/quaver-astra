package shader

import "github.com/egoist/mygo/internal/gpu/d3d11"

// WaitPrecompiles waits for the goroutines compiling shaders' code for
// Direct3D and writing it to the disk cache, whose allocations
// testing.AllocsPerRun would count as the draws'.
func WaitPrecompiles() { d3d11.WaitPrecompiles() }
