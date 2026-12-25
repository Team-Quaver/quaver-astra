package main

import (
	"bytes"
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"runtime"
	"slices"
	"strings"
	"sync"
	"time"

	"github.com/egoist/mygo/internal/nativelib"
)

// The builds of native libraries, kept in the user's cache by what they
// were built from, as ccache and Bazel keep theirs: their sources' hash
// (nativelib.SourceHash), those of the modules they use, the platform,
// the configuration and the toolchain. Another run of the CLI, or another
// checkout of the same sources (a git worktree), takes the build from
// there instead of running swift build, cargo or zig build again.
//
// An entry is a directory, <cache>/mygo/native-builds/<key>, with the
// built files under files/ and entry.json, which also records the inputs
// outside the build's directory it was built from (packages that it uses
// by path), relative to that directory, with their hashes: an entry whose
// inputs changed since is not used.

// nativeCacheEntry is the entry.json of a cached build.
type nativeCacheEntry struct {
	// Group is what the entries of one library for one target share, of
	// which the cache keeps the most recently used few.
	Group string `json:"group"`
	// Inputs are the hashes of the files and directories outside the
	// build's directory that it was built from, by their paths relative
	// to it.
	Inputs map[string]string `json:"inputs,omitempty"`
	// Lib is the library, and Frameworks and Resources what goes with it
	// (nativeBuild), relative to files/.
	Lib        string   `json:"lib"`
	Frameworks []string `json:"frameworks,omitempty"`
	Resources  []string `json:"resources,omitempty"`
}

// nativeCacheKeep is how many builds of a library for a target the cache
// keeps, and nativeCacheAge how long it keeps one that is not used.
const (
	nativeCacheKeep = 3
	nativeCacheAge  = 30 * 24 * time.Hour
)

// nativeCacheRoot returns the directory of the cache, or "" when there is
// none: MYGO_NATIVE_CACHE names another directory, or with 0 or off turns
// the cache off.
func nativeCacheRoot() string {
	switch v := os.Getenv("MYGO_NATIVE_CACHE"); strings.ToLower(v) {
	case "0", "off", "false", "no":
		return ""
	case "":
	default:
		if filepath.IsAbs(v) {
			return v
		}
	}
	dir, err := os.UserCacheDir()
	if err != nil {
		return ""
	}
	return filepath.Join(dir, "mygo", "native-builds")
}

// nativeCacheKey returns the key of an entry: the hash of the parts.
func nativeCacheKey(parts ...string) string {
	h := sha256.New()
	for _, p := range parts {
		fmt.Fprintf(h, "%d:%s\x00", len(p), p)
	}
	return hex.EncodeToString(h.Sum(nil))
}

// lookupNativeCache returns the entry of key, and its files' directory,
// when there is one whose inputs outside src are still those it was built
// from.
func lookupNativeCache(key, src string) (string, nativeCacheEntry, bool) {
	root := nativeCacheRoot()
	if root == "" {
		return "", nativeCacheEntry{}, false
	}
	dir := filepath.Join(root, key)
	data, err := os.ReadFile(filepath.Join(dir, "entry.json"))
	if err != nil {
		return "", nativeCacheEntry{}, false
	}
	var e nativeCacheEntry
	if json.Unmarshal(data, &e) != nil || e.Lib == "" {
		return "", nativeCacheEntry{}, false
	}
	for rel, want := range e.Inputs {
		if h, err := inputHash(filepath.Join(src, rel)); err != nil || h != want {
			return "", nativeCacheEntry{}, false
		}
	}
	files := filepath.Join(dir, "files")
	if _, err := os.Stat(filepath.Join(files, e.Lib)); err != nil {
		return "", nativeCacheEntry{}, false
	}
	// Its time of use, which pruning goes by.
	now := time.Now()
	_ = os.Chtimes(filepath.Join(dir, "entry.json"), now, now)
	return files, e, true
}

// storeNativeCache keeps the files of a build as the entry of key and
// returns its files' directory, or "" when it keeps none: each of paths
// goes under its base name, and e names them so. inputs are the files and
// directories outside src that it was built from.
func storeNativeCache(key, src string, e nativeCacheEntry, paths, inputs []string) (string, error) {
	root := nativeCacheRoot()
	if root == "" {
		return "", nil
	}
	if err := os.MkdirAll(root, 0o755); err != nil {
		return "", err
	}
	for _, in := range inputs {
		rel, err := filepath.Rel(src, in)
		if err != nil {
			return "", err
		}
		h, err := inputHash(in)
		if err != nil {
			return "", err
		}
		if e.Inputs == nil {
			e.Inputs = map[string]string{}
		}
		e.Inputs[filepath.ToSlash(rel)] = h
	}
	tmp, err := os.MkdirTemp(root, ".tmp-")
	if err != nil {
		return "", err
	}
	defer os.RemoveAll(tmp)
	files := filepath.Join(tmp, "files")
	if err := os.Mkdir(files, 0o755); err != nil {
		return "", err
	}
	for _, p := range paths {
		if err := copyPath(p, filepath.Join(files, filepath.Base(p))); err != nil {
			return "", err
		}
	}
	data, err := json.MarshalIndent(e, "", "  ")
	if err != nil {
		return "", err
	}
	if err := os.WriteFile(filepath.Join(tmp, "entry.json"), data, 0o644); err != nil {
		return "", err
	}
	dir := filepath.Join(root, key)
	// An entry there is one whose inputs changed, or another run's of the
	// same sources, which went first.
	if old := filepath.Join(root, ".old-"+rand.Text()); os.Rename(dir, old) == nil {
		defer os.RemoveAll(old)
	}
	if os.Rename(tmp, dir) != nil {
		// Another run put its entry there in between, or one in use
		// stays (Windows): this build is not kept.
		return "", nil
	}
	pruneNativeCache(root, e.Group, key)
	return filepath.Join(dir, "files"), nil
}

// pruneNativeCache removes the entries of group but the most recently
// used nativeCacheKeep, and every entry that has not been used for
// nativeCacheAge, but keep's. It also removes what runs that were stopped
// left of entries they were writing.
func pruneNativeCache(root, group, keep string) {
	entries, err := os.ReadDir(root)
	if err != nil {
		return
	}
	type used struct {
		dir string
		at  time.Time
	}
	var mine []used
	now := time.Now()
	for _, d := range entries {
		dir := filepath.Join(root, d.Name())
		if strings.HasPrefix(d.Name(), ".") {
			if info, err := d.Info(); err == nil && now.Sub(info.ModTime()) > 24*time.Hour {
				_ = os.RemoveAll(dir)
			}
			continue
		}
		if d.Name() == keep {
			continue
		}
		info, err := os.Stat(filepath.Join(dir, "entry.json"))
		if err != nil {
			continue
		}
		if now.Sub(info.ModTime()) > nativeCacheAge {
			_ = os.RemoveAll(dir)
			continue
		}
		data, err := os.ReadFile(filepath.Join(dir, "entry.json"))
		var e nativeCacheEntry
		if err == nil && json.Unmarshal(data, &e) == nil && e.Group == group {
			mine = append(mine, used{dir, info.ModTime()})
		}
	}
	slices.SortFunc(mine, func(a, b used) int { return b.at.Compare(a.at) })
	for i, u := range mine {
		if i >= nativeCacheKeep-1 { // keep is one of them
			_ = os.RemoveAll(u.dir)
		}
	}
}

// inputHash returns the hash of a file, or of a directory's sources
// (nativelib.SourceHash).
func inputHash(path string) (string, error) {
	info, err := os.Stat(path)
	if err != nil {
		return "", err
	}
	if info.IsDir() {
		return nativelib.SourceHash(path, &nativelib.Build{})
	}
	data, err := os.ReadFile(path)
	if err != nil {
		return "", err
	}
	sum := sha256.Sum256(data)
	return hex.EncodeToString(sum[:]), nil
}

// toolVersion returns what identifies the build of a tool that builds in
// dir: the output of the command, run there, as rustup's toolchain files
// pick the compiler by directory, and "" when it fails. Each command runs
// once a run of the CLI.
func toolVersion(dir, name string, args ...string) string {
	key := strings.Join(append([]string{dir, name}, args...), "\x00")
	if v, ok := toolVersions.Load(key); ok {
		return v.(string)
	}
	cmd := exec.Command(name, args...)
	cmd.Dir = dir
	out, err := cmd.CombinedOutput()
	v := strings.TrimSpace(string(out))
	if err != nil {
		v = ""
	}
	toolVersions.Store(key, v)
	return v
}

var toolVersions sync.Map

// swiftToolchain identifies the Swift compiler and, on macOS, the SDK
// that builds; "" when it cannot tell, which keeps builds out of the
// cache.
func swiftToolchain() string {
	v := toolVersion("", "swift", "--version")
	if v == "" || runtime.GOOS != "darwin" {
		return v
	}
	sdk := toolVersion("", "xcrun", "--sdk", "macosx", "--show-sdk-path")
	build := toolVersion("", "xcrun", "--sdk", "macosx", "--show-sdk-build-version")
	if sdk == "" {
		return ""
	}
	return v + "\n" + sdk + "\n" + build
}

// nativeToolchain identifies the tool that builds lib for goos/goarch in
// src, cargo or zig build (see buildNative), with the environment that
// changes what it builds; "" when it cannot tell.
func nativeToolchain(tool, src, goos, goarch string) string {
	var parts []string
	if tool == "cargo" {
		parts = append(parts, toolVersion(src, "rustc", "-vV"), toolVersion(src, "cargo", "-V"))
		if zigbuild(goos, goarch) {
			parts = append(parts, toolVersion(src, "cargo-zigbuild", "-V"), toolVersion(src, "zig", "version"))
		}
		for _, k := range []string{"RUSTFLAGS", "CARGO_ENCODED_RUSTFLAGS", "CARGO_BUILD_RUSTFLAGS", "RUSTC", "RUSTC_WRAPPER", "CC", "CFLAGS", "CXX", "CXXFLAGS"} {
			parts = append(parts, k+"="+os.Getenv(k))
		}
	} else {
		parts = append(parts, toolVersion(src, "zig", "version"))
	}
	if slices.Contains(parts[:1], "") {
		return ""
	}
	return strings.Join(parts, "\n")
}

// swiftPathDeps returns the directories of the packages that the Swift
// package in src uses by path, which its build depends on as on its own
// sources: those SwiftPM resolved outside its scratch directory. args are
// the --scratch-path of its build, if any.
func swiftPathDeps(src string, args []string) ([]string, error) {
	manifest, err := os.ReadFile(filepath.Join(src, "Package.swift"))
	if err != nil {
		return nil, err
	}
	if !bytes.Contains(manifest, []byte("path:")) {
		return nil, nil // .package(path:) is how a package uses another by path
	}
	out, err := exec.Command("swift", append(append(append([]string{"package", "--package-path", src}, args...), swiftFlags()...), "show-dependencies", "--format", "json")...).Output()
	if err != nil {
		return nil, fmt.Errorf("swift package show-dependencies: %v", err)
	}
	type pkg struct {
		Path         string `json:"path"`
		Dependencies []pkg  `json:"dependencies"`
	}
	var root pkg
	if err := json.Unmarshal(out, &root); err != nil {
		return nil, fmt.Errorf("swift package show-dependencies: %v", err)
	}
	scratch := filepath.Join(src, ".build")
	if i := slices.Index(args, "--scratch-path"); i >= 0 && i+1 < len(args) {
		scratch = args[i+1]
	}
	var dirs []string
	var walk func([]pkg)
	walk = func(ps []pkg) {
		for _, p := range ps {
			if p.Path != "" && !within(p.Path, scratch) && !within(p.Path, src) && !slices.Contains(dirs, p.Path) {
				dirs = append(dirs, p.Path)
			}
			walk(p.Dependencies)
		}
	}
	walk(root.Dependencies)
	return dirs, nil
}

// cargoPathDeps returns what the crate in src builds from outside it: the
// crates it uses by path, and its workspace's manifest and lock file when
// the workspace is not the crate's own.
func cargoPathDeps(src, triple string) ([]string, error) {
	args := []string{"metadata", "--format-version", "1", "--offline"}
	if triple != "" {
		args = append(args, "--filter-platform", triple)
	}
	args = append(args, "--manifest-path", filepath.Join(src, "Cargo.toml"))
	out, err := exec.Command("cargo", args...).Output()
	if err != nil {
		return nil, fmt.Errorf("cargo metadata: %v", err)
	}
	var m struct {
		Packages []struct {
			Source       *string `json:"source"`
			ManifestPath string  `json:"manifest_path"`
		} `json:"packages"`
		WorkspaceRoot string `json:"workspace_root"`
	}
	if err := json.Unmarshal(out, &m); err != nil {
		return nil, fmt.Errorf("cargo metadata: %v", err)
	}
	var deps []string
	for _, p := range m.Packages {
		if dir := filepath.Dir(p.ManifestPath); p.Source == nil && !within(dir, src) && !slices.Contains(deps, dir) {
			deps = append(deps, dir)
		}
	}
	if m.WorkspaceRoot != "" && !within(m.WorkspaceRoot, src) {
		for _, f := range []string{"Cargo.toml", "Cargo.lock"} {
			if p := filepath.Join(m.WorkspaceRoot, f); fileExists(p) {
				deps = append(deps, p)
			}
		}
	}
	return deps, nil
}

// zigPathDeps returns the packages that the Zig package in src uses by
// path (.path in build.zig.zon), and those they use.
func zigPathDeps(src string) ([]string, error) {
	var deps []string
	var walk func(dir string) error
	walk = func(dir string) error {
		data, err := os.ReadFile(filepath.Join(dir, "build.zig.zon"))
		if os.IsNotExist(err) {
			return nil
		} else if err != nil {
			return err
		}
		for _, m := range zonPath.FindAllSubmatch(data, -1) {
			var rel string
			if err := json.Unmarshal(m[1], &rel); err != nil {
				return fmt.Errorf("%s: %v", filepath.Join(dir, "build.zig.zon"), err)
			}
			p := filepath.Clean(filepath.Join(dir, filepath.FromSlash(rel)))
			if within(p, src) || slices.Contains(deps, p) {
				continue
			}
			deps = append(deps, p)
			if err := walk(p); err != nil {
				return err
			}
		}
		return nil
	}
	return deps, walk(src)
}

var zonPath = regexp.MustCompile(`\.path\s*=\s*("(?:[^"\\]|\\.)*")`)

// installStamp is the file in a directory of libraries (installLocal,
// buildNative) that records which cached build of a library is there, so
// that a run that takes the same build from the cache does not copy it
// again.
func installStamp(dir, lib string) string {
	return filepath.Join(dir, ".mygo-"+lib+".key")
}

// installed reports whether the build key of lib is what dir holds.
func installed(dir, lib, key string) bool {
	if key == "" {
		return false
	}
	data, err := os.ReadFile(installStamp(dir, lib))
	return err == nil && string(data) == key
}

// markInstalled records that dir holds the build key of lib, or forgets
// what it held when key is "".
func markInstalled(dir, lib, key string) {
	if key == "" {
		_ = os.Remove(installStamp(dir, lib))
		return
	}
	_ = os.WriteFile(installStamp(dir, lib), []byte(key), 0o644)
}

// progress shows the last line a build prints as what its step is doing,
// and keeps all of it for errors.
type progress struct {
	t    *task
	mu   sync.Mutex
	all  bytes.Buffer
	line []byte
}

func (p *progress) Write(b []byte) (int, error) {
	p.mu.Lock()
	defer p.mu.Unlock()
	p.all.Write(b)
	p.line = append(p.line, b...)
	for {
		i := bytes.IndexAny(p.line, "\r\n")
		if i < 0 {
			break
		}
		if s := strings.TrimSpace(ansiEscape.ReplaceAllString(string(p.line[:i]), "")); s != "" {
			p.t.set(s)
		}
		p.line = p.line[i+1:]
	}
	return len(b), nil
}

func (p *progress) String() string {
	p.mu.Lock()
	defer p.mu.Unlock()
	return p.all.String()
}

var _ io.Writer = (*progress)(nil)

// cacheNote is how the step of a build taken from the cache ends.
func cacheNote(what string) string {
	return fmt.Sprintf("Built %s  %s", what, dim("cached"))
}
