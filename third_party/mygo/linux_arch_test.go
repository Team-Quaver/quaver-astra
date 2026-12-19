//go:build !js && !ios && !android

package mygo

import (
	"go/build"
	"io/fs"
	"path/filepath"
	"strings"
	"testing"
)

// TestLinuxLoong64BuildConstraints checks that linux/loong64 selects the exact
// same Go files as linux/arm64 across the repository (except the per-arch
// memfd syscall number files), so newly added Linux files do not silently drop
// loong64 from their build constraints.
func TestLinuxLoong64BuildConstraints(t *testing.T) {
	tagSets := [][]string{
		nil,
		{"mygo_noinspector"},
		{"mygo_nowebview"},
		{"mygo_nodownload"},
	}
	for _, tags := range tagSets {
		arm64Ctx := build.Default
		arm64Ctx.GOOS = "linux"
		arm64Ctx.GOARCH = "arm64"
		arm64Ctx.CgoEnabled = false
		arm64Ctx.BuildTags = tags

		loong64Ctx := build.Default
		loong64Ctx.GOOS = "linux"
		loong64Ctx.GOARCH = "loong64"
		loong64Ctx.CgoEnabled = false
		loong64Ctx.BuildTags = tags

		err := filepath.WalkDir(".", func(path string, d fs.DirEntry, err error) error {
			if err != nil {
				return err
			}
			name := d.Name()
			if d.IsDir() {
				if path != "." && (strings.HasPrefix(name, ".") || name == "node_modules" || name == "testdata" || name == "vendor" || name == "dist" || name == "build") {
					return filepath.SkipDir
				}
				return nil
			}
			if !strings.HasSuffix(name, ".go") {
				return nil
			}
			dir := filepath.Dir(path)
			rel := filepath.ToSlash(path)
			armOK, err := arm64Ctx.MatchFile(dir, name)
			if err != nil {
				return err
			}
			loongOK, err := loong64Ctx.MatchFile(dir, name)
			if err != nil {
				return err
			}
			switch rel {
			case "ui/video/memfd_linux_arm64.go":
				if !armOK || loongOK {
					t.Errorf("tags=%v %s: arm64=%v loong64=%v, want true/false", tags, rel, armOK, loongOK)
				}
			case "ui/video/memfd_linux_loong64.go":
				if armOK || !loongOK {
					t.Errorf("tags=%v %s: arm64=%v loong64=%v, want false/true", tags, rel, armOK, loongOK)
				}
			default:
				if armOK != loongOK {
					t.Errorf("tags=%v %s: arm64=%v loong64=%v (keep linux/loong64 in sync with linux/arm64)", tags, rel, armOK, loongOK)
				}
			}
			return nil
		})
		if err != nil {
			t.Fatal(err)
		}

		if ok, err := loong64Ctx.MatchFile(".", "backend_linux.go"); err != nil || !ok {
			t.Errorf("tags=%v backend_linux.go: match=%v err=%v, want true", tags, ok, err)
		}
		if ok, err := loong64Ctx.MatchFile(".", "backend_other.go"); err != nil || ok {
			t.Errorf("tags=%v backend_other.go: match=%v err=%v, want false", tags, ok, err)
		}
	}
}
