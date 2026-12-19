package shader

import (
	"go/build"
	"path/filepath"
	"slices"
	"testing"
)

// TestCodeForRenderer checks that each target builds the code of the
// renderer package ui draws with there: Metal on macOS and iOS, Direct3D
// on Windows, Vulkan and OpenGL on Linux, OpenGL ES on Android and WebGL
// 2 in browsers. iOS once built GLSL, which its Metal renderer cannot
// draw, so shaders drew nothing there (#3104).
func TestCodeForRenderer(t *testing.T) {
	files, err := filepath.Glob("code_*.go")
	if err != nil {
		t.Fatal(err)
	}
	files = slices.DeleteFunc(files, func(f string) bool { return f == "code_test.go" })
	for _, tc := range []struct {
		goos, goarch string
		want         []string
	}{
		{"darwin", "arm64", []string{"code_darwin.go"}},
		{"darwin", "amd64", []string{"code_darwin.go"}},
		{"ios", "arm64", []string{"code_darwin.go"}},
		{"ios", "amd64", []string{"code_darwin.go"}},
		{"windows", "amd64", []string{"code_windows.go"}},
		{"windows", "arm64", []string{"code_windows.go"}},
		{"linux", "amd64", []string{"code_linux.go", "glsl.go"}},
		{"linux", "arm64", []string{"code_linux.go", "glsl.go"}},
		{"linux", "loong64", []string{"code_linux.go", "glsl.go"}},
		{"android", "arm64", []string{"code_other.go", "glsl.go"}},
		{"android", "arm", []string{"code_other.go", "glsl.go"}},
		{"js", "wasm", []string{"code_other.go", "glsl.go"}},
	} {
		ctx := build.Default
		ctx.GOOS, ctx.GOARCH = tc.goos, tc.goarch
		ctx.CgoEnabled = tc.goos == "ios" || tc.goos == "android"
		var got []string
		for _, f := range append(slices.Clone(files), "glsl.go") {
			ok, err := ctx.MatchFile(".", f)
			if err != nil {
				t.Fatal(err)
			}
			if ok {
				got = append(got, f)
			}
		}
		if !slices.Equal(got, tc.want) {
			t.Errorf("%s/%s builds %v, want %v", tc.goos, tc.goarch, got, tc.want)
		}
	}
}
