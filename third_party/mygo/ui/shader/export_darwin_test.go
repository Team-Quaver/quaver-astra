package shader

import "github.com/egoist/mygo/internal/gpu/metal"

// WaitPrecompiles waits for the goroutines compiling shaders' code for
// Metal, whose allocations testing.AllocsPerRun would count as the
// draws'.
func WaitPrecompiles() { metal.WaitPrecompiles() }
