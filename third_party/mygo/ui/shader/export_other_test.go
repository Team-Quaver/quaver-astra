//go:build !darwin && !windows

package shader

// WaitPrecompiles returns at once: no goroutine compiles shaders' code
// here.
func WaitPrecompiles() {}
