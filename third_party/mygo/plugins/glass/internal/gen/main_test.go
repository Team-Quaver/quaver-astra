//go:build !js

package main

import (
	"bytes"
	"go/build"
	"os"
	"path/filepath"
	"slices"
	"testing"
)

// TestGeneratedBuildTags checks that the shader files internal/gen writes
// for macOS, Windows and Linux pair mutually exclusively with the
// fallback files (shaders_nometal.go, shaders_nohlsl.go, shaders_nospirv.go)
// on every target, and match the build constraints already committed in
// package glass. On iOS, GOOS=ios satisfies "darwin", so shaders_darwin.go
// must exclude ios or it duplicates shaders_nometal.go's symbols.
func TestGeneratedBuildTags(t *testing.T) {
	glassDir := filepath.Join("..", "..")
	genDir := t.TempDir()

	stubCompile := func(file string) (string, []byte, error) {
		return file, []byte{0}, nil
	}
	for _, goos := range []string{"darwin", "windows", "linux"} {
		file, out, err := generate(goos, stubCompile)
		if err != nil {
			t.Fatalf("generate(%q): %v", goos, err)
		}
		if err := os.WriteFile(filepath.Join(genDir, file), out, 0o644); err != nil {
			t.Fatal(err)
		}
		committed, err := os.ReadFile(filepath.Join(glassDir, file))
		if err != nil {
			t.Fatal(err)
		}
		if got, want := buildTagLine(out), buildTagLine(committed); got != want {
			t.Errorf("%s generated build constraint %q, committed has %q", file, got, want)
		}
	}
	for _, fallback := range []string{"shaders_nometal.go", "shaders_nohlsl.go", "shaders_nospirv.go"} {
		data, err := os.ReadFile(filepath.Join(glassDir, fallback))
		if err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(genDir, fallback), data, 0o644); err != nil {
			t.Fatal(err)
		}
	}

	shaderFiles := []string{
		"shaders_darwin.go",
		"shaders_nometal.go",
		"shaders_windows.go",
		"shaders_nohlsl.go",
		"shaders_linux.go",
		"shaders_nospirv.go",
	}
	cases := []struct {
		goos, goarch string
		want         []string
	}{
		{"darwin", "arm64", []string{"shaders_darwin.go", "shaders_nohlsl.go", "shaders_nospirv.go"}},
		{"darwin", "amd64", []string{"shaders_darwin.go", "shaders_nohlsl.go", "shaders_nospirv.go"}},
		{"ios", "arm64", []string{"shaders_nometal.go", "shaders_nohlsl.go", "shaders_nospirv.go"}},
		{"ios", "amd64", []string{"shaders_nometal.go", "shaders_nohlsl.go", "shaders_nospirv.go"}},
		{"windows", "amd64", []string{"shaders_nometal.go", "shaders_windows.go", "shaders_nospirv.go"}},
		{"windows", "arm64", []string{"shaders_nometal.go", "shaders_windows.go", "shaders_nospirv.go"}},
		{"linux", "amd64", []string{"shaders_nometal.go", "shaders_nohlsl.go", "shaders_linux.go"}},
		{"linux", "arm64", []string{"shaders_nometal.go", "shaders_nohlsl.go", "shaders_linux.go"}},
		{"linux", "loong64", []string{"shaders_nometal.go", "shaders_nohlsl.go", "shaders_linux.go"}},
		{"linux", "386", []string{"shaders_nometal.go", "shaders_nohlsl.go", "shaders_nospirv.go"}},
		{"android", "arm64", []string{"shaders_nometal.go", "shaders_nohlsl.go", "shaders_nospirv.go"}},
		{"android", "arm", []string{"shaders_nometal.go", "shaders_nohlsl.go", "shaders_nospirv.go"}},
		{"js", "wasm", []string{"shaders_nometal.go", "shaders_nohlsl.go", "shaders_nospirv.go"}},
	}

	for _, dir := range []struct {
		name, path string
	}{
		{"generated", genDir},
		{"committed", glassDir},
	} {
		t.Run(dir.name, func(t *testing.T) {
			for _, tc := range cases {
				ctx := build.Default
				ctx.GOOS, ctx.GOARCH = tc.goos, tc.goarch
				ctx.CgoEnabled = tc.goos == "ios" || tc.goos == "android"
				var got []string
				for _, f := range shaderFiles {
					ok, err := ctx.MatchFile(dir.path, f)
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
		})
	}
}

func buildTagLine(src []byte) string {
	for line := range bytes.SplitSeq(src, []byte("\n")) {
		line = bytes.TrimSuffix(line, []byte("\r"))
		if bytes.HasPrefix(line, []byte("//go:build ")) {
			return string(line)
		}
	}
	return ""
}
