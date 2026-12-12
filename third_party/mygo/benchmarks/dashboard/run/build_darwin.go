package main

import (
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
)

// buildProbe compiles frames.m, the probe the runner injects.
func buildProbe(root, out string) error {
	cmd := exec.Command("clang", "-O2", "-dynamiclib", "-fno-objc-arc", "-Wall",
		"-framework", "Foundation", "-framework", "Metal", "-framework", "QuartzCore", "-framework", "AppKit",
		filepath.Join(root, "benchmarks", "dashboard", "frames", "frames.m"), "-o", out)
	cmd.Stdout, cmd.Stderr = os.Stderr, os.Stderr
	return cmd.Run()
}

// build compiles a framework's app as it ships, into bin, and returns its
// path and the size of its binary stripped: MyGo's as mygo build and
// scripts/bench.ts do, the Rust ones with the release profile of
// gui-bench's Cargo.toml. prebuilt takes the binaries already in bin.
func build(root, bin, fw string, prebuilt bool) (string, uint64, error) {
	dir := filepath.Join(root, "benchmarks", "dashboard")
	path := filepath.Join(bin, fw)
	goBuild := func(pkgDir, pkg string) *exec.Cmd {
		cmd := exec.Command("go", "build", "-trimpath", "-tags", "mygo_noinspector",
			"-ldflags", "-s -w -X github.com/egoist/mygo.production=1", "-o", path, pkg)
		cmd.Dir = pkgDir
		return cmd
	}
	var cmd *exec.Cmd
	var built string
	switch fw {
	case "mygo":
		cmd = goBuild(root, "./benchmarks/dashboard/mygo")
	case "mygo-old":
		// Its own module, which requires MyGo at main's commit.
		cmd = goBuild(filepath.Join(dir, "mygo-old"), ".")
	case "zgui":
		cmd = exec.Command("cargo", "build", "--release", "--locked")
		cmd.Dir = filepath.Join(dir, "zgui")
		built = filepath.Join(cmd.Dir, "target", "release", "zgui-bench")
	case "gpui":
		cmd = exec.Command("cargo", "build", "--release", "--locked")
		cmd.Dir = filepath.Join(dir, "gpui-kit")
		built = filepath.Join(cmd.Dir, "target", "release", "gpui-kit-bench")
	default:
		return "", 0, fmt.Errorf("no framework %q", fw)
	}
	if !prebuilt {
		cmd.Stdout, cmd.Stderr = os.Stderr, os.Stderr
		if err := cmd.Run(); err != nil {
			return "", 0, err
		}
		if built != "" {
			b, err := os.ReadFile(built)
			if err != nil {
				return "", 0, err
			}
			if err := os.WriteFile(path, b, 0o755); err != nil {
				return "", 0, err
			}
		}
	}
	// The size as it would ship: without symbols (MyGo's are stripped by
	// -s -w already).
	stripped := path + ".stripped"
	if out, err := exec.Command("strip", "-o", stripped, path).CombinedOutput(); err != nil {
		return "", 0, fmt.Errorf("strip: %v: %s", err, out)
	}
	defer os.Remove(stripped)
	info, err := os.Stat(stripped)
	if err != nil {
		return "", 0, err
	}
	return path, uint64(info.Size()), nil
}
