package main

import (
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"slices"
	"testing"
	"time"
)

func writeTestFile(t *testing.T, path, data string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(data), 0o644); err != nil {
		t.Fatal(err)
	}
}

// A build in the cache is found by its key from any checkout, until a
// package it uses by path changes.
func TestNativeCache(t *testing.T) {
	cache := t.TempDir()
	t.Setenv("MYGO_NATIVE_CACHE", cache)
	work := t.TempDir()
	src := filepath.Join(work, "a", "swift")
	dep := filepath.Join(work, "b")
	writeTestFile(t, filepath.Join(src, "Package.swift"), "a")
	writeTestFile(t, filepath.Join(dep, "Sources", "B.swift"), "b")
	built := filepath.Join(t.TempDir(), "libA.dylib")
	writeTestFile(t, built, "the library")

	key := nativeCacheKey("swift A darwin arm64 debug", "hash", "toolchain")
	if _, _, ok := lookupNativeCache(key, src); ok {
		t.Fatal("found a build in an empty cache")
	}
	files, err := storeNativeCache(key, src, nativeCacheEntry{Group: "g", Lib: "libA.dylib"}, []string{built}, []string{dep})
	if err != nil || files == "" {
		t.Fatalf("store: %q, %v", files, err)
	}
	if data, _ := os.ReadFile(filepath.Join(files, "libA.dylib")); string(data) != "the library" {
		t.Fatalf("the kept library: %q", data)
	}

	// Another checkout of the same sources, with its own b beside it.
	other := t.TempDir()
	otherSrc := filepath.Join(other, "a", "swift")
	writeTestFile(t, filepath.Join(otherSrc, "Package.swift"), "a")
	writeTestFile(t, filepath.Join(other, "b", "Sources", "B.swift"), "b")
	for _, s := range []string{src, otherSrc} {
		got, e, ok := lookupNativeCache(key, s)
		if !ok || got != files || e.Lib != "libA.dylib" {
			t.Fatalf("lookup from %s: %q, %+v, %v", s, got, e, ok)
		}
	}
	// The package it uses changed there: the build is not that one's.
	writeTestFile(t, filepath.Join(other, "b", "Sources", "B.swift"), "b changed")
	if _, _, ok := lookupNativeCache(key, otherSrc); ok {
		t.Fatal("a build was found though a package it uses changed")
	}
	if _, _, ok := lookupNativeCache(key, src); !ok {
		t.Fatal("the unchanged checkout lost the build")
	}
	// Built there again, it replaces the entry.
	if _, err := storeNativeCache(key, otherSrc, nativeCacheEntry{Group: "g", Lib: "libA.dylib"}, []string{built}, []string{filepath.Join(other, "b")}); err != nil {
		t.Fatal(err)
	}
	if _, _, ok := lookupNativeCache(key, otherSrc); !ok {
		t.Fatal("the new build was not kept")
	}
	if _, _, ok := lookupNativeCache(key, src); ok {
		t.Fatal("the old build is still found")
	}

	t.Setenv("MYGO_NATIVE_CACHE", "off")
	if _, _, ok := lookupNativeCache(key, otherSrc); ok {
		t.Fatal("MYGO_NATIVE_CACHE=off found a build")
	}
	if files, err := storeNativeCache(key, otherSrc, nativeCacheEntry{Group: "g", Lib: "libA.dylib"}, []string{built}, nil); err != nil || files != "" {
		t.Fatalf("MYGO_NATIVE_CACHE=off kept a build: %q, %v", files, err)
	}
}

// The cache keeps the few most recently used builds of a library, and
// none unused for long.
func TestNativeCachePrune(t *testing.T) {
	cache := t.TempDir()
	t.Setenv("MYGO_NATIVE_CACHE", cache)
	src := t.TempDir()
	built := filepath.Join(t.TempDir(), "libA.dylib")
	writeTestFile(t, built, "x")
	store := func(key, group string, age time.Duration) {
		t.Helper()
		if _, err := storeNativeCache(key, src, nativeCacheEntry{Group: group, Lib: "libA.dylib"}, []string{built}, nil); err != nil {
			t.Fatal(err)
		}
		at := time.Now().Add(-age)
		if err := os.Chtimes(filepath.Join(cache, key, "entry.json"), at, at); err != nil {
			t.Fatal(err)
		}
	}
	store("old", "other", nativeCacheAge+time.Hour)
	store("b1", "b", 5*time.Hour)
	store("b2", "b", 4*time.Hour)
	store("b3", "b", 3*time.Hour)
	// Used again, b1 is the most recent.
	if _, _, ok := lookupNativeCache("b1", src); !ok {
		t.Fatal("b1 is gone")
	}
	store("b4", "b", 0)
	var left []string
	entries, _ := os.ReadDir(cache)
	for _, e := range entries {
		left = append(left, e.Name())
	}
	if want := []string{"b1", "b3", "b4"}; !slices.Equal(left, want) {
		t.Fatalf("left %v, want %v", left, want)
	}
}

func TestZigPathDeps(t *testing.T) {
	root := t.TempDir()
	src := filepath.Join(root, "mod", "zig")
	writeTestFile(t, filepath.Join(src, "build.zig.zon"), `.{
    .name = .mod,
    .paths = .{ "build.zig", "src" },
    .dependencies = .{
        .inner = .{ .path = "vendor/inner" },
        .shared = .{ .path = "../../shared" },
        .remote = .{ .url = "https://example.com/x.tar.gz", .hash = "x" },
    },
}`)
	writeTestFile(t, filepath.Join(root, "shared", "build.zig.zon"), `.{ .dependencies = .{ .more = .{ .path = "../more" } } }`)
	writeTestFile(t, filepath.Join(root, "more", "build.zig"), "")
	writeTestFile(t, filepath.Join(src, "vendor", "inner", "build.zig"), "")
	deps, err := zigPathDeps(src)
	if err != nil {
		t.Fatal(err)
	}
	want := []string{filepath.Join(root, "shared"), filepath.Join(root, "more")}
	if !slices.Equal(realPaths(deps), realPaths(want)) {
		t.Fatalf("deps %v, want %v", deps, want)
	}
}

func TestCargoPathDeps(t *testing.T) {
	if _, err := exec.LookPath("cargo"); err != nil {
		t.Skip("no cargo")
	}
	root := t.TempDir()
	src := filepath.Join(root, "mod", "rust")
	writeTestFile(t, filepath.Join(src, "Cargo.toml"), "[package]\nname = \"a\"\nversion = \"0.1.0\"\nedition = \"2021\"\n\n[lib]\ncrate-type = [\"cdylib\"]\n\n[dependencies]\nb = { path = \"../../b\" }\n\n[workspace]\n")
	writeTestFile(t, filepath.Join(src, "src", "lib.rs"), "")
	writeTestFile(t, filepath.Join(root, "b", "Cargo.toml"), "[package]\nname = \"b\"\nversion = \"0.1.0\"\nedition = \"2021\"\n")
	writeTestFile(t, filepath.Join(root, "b", "src", "lib.rs"), "")
	deps, err := cargoPathDeps(src, "")
	if err != nil {
		t.Fatal(err)
	}
	if want := []string{filepath.Join(root, "b")}; !slices.Equal(realPaths(deps), realPaths(want)) {
		t.Fatalf("deps %v, want %v", deps, want)
	}
}

func TestSwiftPathDeps(t *testing.T) {
	if _, err := exec.LookPath("swift"); err != nil || runtime.GOOS != "darwin" && runtime.GOOS != "linux" {
		t.Skip("no swift")
	}
	root := t.TempDir()
	src := filepath.Join(root, "mod", "swift")
	writeTestFile(t, filepath.Join(src, "Package.swift"), `// swift-tools-version: 6.0
import PackageDescription
let package = Package(name: "A", products: [.library(name: "A", type: .dynamic, targets: ["A"])],
    dependencies: [.package(path: "../../b")],
    targets: [.target(name: "A", dependencies: [.product(name: "B", package: "b")])])
`)
	writeTestFile(t, filepath.Join(src, "Sources", "A", "A.swift"), "import B\n")
	writeTestFile(t, filepath.Join(root, "b", "Package.swift"), `// swift-tools-version: 6.0
import PackageDescription
let package = Package(name: "B", products: [.library(name: "B", targets: ["B"])], targets: [.target(name: "B")])
`)
	writeTestFile(t, filepath.Join(root, "b", "Sources", "B", "B.swift"), "")
	scratch := []string{"--scratch-path", filepath.Join(src, ".build", "mygo-debug")}
	deps, err := swiftPathDeps(src, scratch)
	if err != nil {
		t.Fatal(err)
	}
	if want := []string{filepath.Join(root, "b")}; !slices.Equal(realPaths(deps), realPaths(want)) {
		t.Fatalf("deps %v, want %v", deps, want)
	}
	// A package that uses none is not asked.
	writeTestFile(t, filepath.Join(root, "b", "Package.swift"), "")
	if deps, err := swiftPathDeps(filepath.Join(root, "b"), nil); err != nil || deps != nil {
		t.Fatalf("a package without path dependencies: %v, %v", deps, err)
	}
}

func realPaths(paths []string) []string {
	var out []string
	for _, p := range paths {
		if r, err := filepath.EvalSymlinks(p); err == nil {
			p = r
		}
		out = append(out, p)
	}
	return out
}

// A build's output shows as its step's detail, line by line.
func TestBuildProgress(t *testing.T) {
	tk := con.start("Building")
	defer tk.stop()
	p := &progress{t: tk}
	p.Write([]byte("Fetching https://github.com/ml-explore/mlx-swift\n[1/12] Comp"))
	if tk.detail != "Fetching https://github.com/ml-explore/mlx-swift" {
		t.Fatalf("detail %q", tk.detail)
	}
	p.Write([]byte("iling Cmlx \x1b[1mmlx.cpp\x1b[0m\r\n\n"))
	if tk.detail != "[1/12] Compiling Cmlx mlx.cpp" {
		t.Fatalf("detail %q", tk.detail)
	}
	if p.String() != "Fetching https://github.com/ml-explore/mlx-swift\n[1/12] Compiling Cmlx \x1b[1mmlx.cpp\x1b[0m\r\n\n" {
		t.Fatalf("output %q", p.String())
	}
}
