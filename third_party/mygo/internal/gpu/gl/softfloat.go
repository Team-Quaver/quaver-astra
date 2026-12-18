//go:build (linux && !android && (amd64 || arm64 || loong64)) || android

package gl

import "math"

// softFloatArgs registers the functions taking floats again for 32-bit
// ARM on Android (load_android.go), passing each float's bits as an
// integer. Android's armeabi-v7a libraries take floats in the core
// registers (softfp), while purego, under Go's hard-float GOARM=7, puts
// them in the VFP ones: the library read zeros, glClearColor cleared to
// transparent and glUniform2f scaled every vertex to the origin, and a
// Mali-G52 television on Android 10 showed nothing. It is here rather
// than in load_android.go for its test to run on Linux.
func softFloatArgs(gl func(f any, name string)) {
	var clearColor func(r, g, b, a uint32)
	var uniform2f func(location int32, x, y uint32)
	var uniform1f func(location int32, v uint32)
	gl(&clearColor, "glClearColor")
	gl(&uniform2f, "glUniform2f")
	gl(&uniform1f, "glUniform1f")
	glClearColor = func(r, g, b, a float32) {
		clearColor(math.Float32bits(r), math.Float32bits(g), math.Float32bits(b), math.Float32bits(a))
	}
	glUniform2f = func(location int32, x, y float32) {
		uniform2f(location, math.Float32bits(x), math.Float32bits(y))
	}
	glUniform1f = func(location int32, v float32) { uniform1f(location, math.Float32bits(v)) }
}
