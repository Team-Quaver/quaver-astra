package main

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"maps"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"sync"
	"time"

	"github.com/egoist/mygo/internal/i18ngen"
	"github.com/egoist/mygo/internal/nativegen"
	"github.com/egoist/mygo/internal/nativelib"
)

// buildInputs is what building the app reads, which is what mygo dev
// watches: the frontend is the dev server's business, so editing it never
// rebuilds the app. Resources are copied into the app, so they count.
type buildInputs struct {
	sourceDirs []string // directories of compiled packages: their .go and .s files
	fileDirs   []string // directories of embedded files: all their files
	// embedTrees are the directories that //go:embed patterns name, which
	// Go embeds whole: everything in them, subdirectories included.
	embedTrees []string
	files      []string // go.mod and go.sum files, the configuration, icons, entitlements
	// resources is the resources directory: everything in it but the
	// platform directories of other platforms.
	resources string
	trees     []string // the listed resources: everything in them
	// natives are the sources of the native libraries that the app's
	// packages build (see pluginFile): everything in them but what builds
	// write.
	natives []string
	// generated are files the build writes itself, from inputs: the Go
	// accessors of the catalogs.
	generated []string
	// built is when the build that found these inputs began, if one did.
	built time.Time
}

// listBuildInputs asks go list for the packages the app is built from,
// leaving out the standard library and the module cache, which do not
// change.
func listBuildInputs(c *Config) (*buildInputs, error) {
	var out, stderr bytes.Buffer
	cmd := goCommand(c.root, nil, "list", "-e", "-deps", "-json=Dir,ImportPath,Standard,EmbedPatterns,EmbedFiles,Module", c.Main)
	cmd.Stdout, cmd.Stderr = &out, &stderr
	if err := cmd.Run(); err != nil {
		return nil, fmt.Errorf("go list: %v\n%s", err, strings.TrimSpace(stderr.String()))
	}
	modcache := goEnv("GOMODCACHE")
	outside := func(dir string) bool {
		return dir == "" || modcache != "" && strings.HasPrefix(dir, modcache+string(filepath.Separator))
	}
	in := &buildInputs{
		files:     []string{filepath.Join(c.root, jsonConfig), filepath.Join(c.root, tsConfig)},
		resources: c.path(resourcesDir),
	}
	// Workspace selection depends on the app's directory and GOWORK,
	// so it cannot use the process-wide goEnv cache.
	var work bytes.Buffer
	workCmd := goCommand(c.root, nil, "env", "GOWORK")
	workCmd.Stdout = &work
	if err := workCmd.Run(); err != nil {
		return nil, fmt.Errorf("go env GOWORK: %w", err)
	}
	if path := strings.TrimSpace(work.String()); path != "" && path != "off" {
		in.files = append(in.files, path, path+".sum")
	}
	if icon := c.devIcon(); icon != "" {
		in.files = append(in.files, c.path(icon))
	}
	if c.Icon != "" {
		in.files = append(in.files, c.path(c.Icon))
	}
	for _, icon := range []string{c.IOS.DarkIcon, c.IOS.TintedIcon} {
		if icon != "" {
			in.files = append(in.files, c.path(icon))
		}
	}
	for _, icon := range []string{c.MacOS.Icon, c.Windows.Icon} {
		if icon == "" {
			continue
		}
		// Watch the missing sibling too, so adding it switches the dev icon.
		icons := []string{c.path(icon), c.path(devIconPath(icon))}
		if strings.EqualFold(filepath.Ext(icon), ".icon") {
			in.trees = append(in.trees, icons...)
		} else {
			in.files = append(in.files, icons...)
		}
	}
	if a := c.Android.AdaptiveIcon; a != nil {
		in.files = append(in.files, c.path(a.Foreground))
	}
	if l := c.IOS.LaunchScreen; l != nil && l.Image != "" {
		in.files = append(in.files, c.path(l.Image))
	}
	if c.MacOS.Entitlements != "" {
		in.files = append(in.files, c.path(c.MacOS.Entitlements))
	}
	if c.MacOS.ProvisioningProfile != "" {
		in.files = append(in.files, c.path(c.MacOS.ProvisioningProfile))
	}
	for _, f := range c.MacOS.HelperEntitlements {
		in.files = append(in.files, c.path(f))
	}
	for _, p := range c.Resources {
		in.trees = append(in.trees, c.path(p))
	}
	if c.I18n != nil {
		// The catalogs, which the app embeds once it imports them, and the
		// TypeScript module is made of; not the accessors written from them.
		dir := c.path(c.I18n.Dir)
		in.fileDirs = append(in.fileDirs, dir)
		in.generated = append(in.generated, filepath.Join(dir, i18ngen.GoFile))
	}
	modules := map[string]string{} // the directories of the modules worked on, by path
	var missing []string           // imported packages that were not found
	dec := json.NewDecoder(&out)
	for {
		var p struct {
			Dir           string
			ImportPath    string
			Standard      bool
			EmbedPatterns []string
			EmbedFiles    []string
			Module        *struct{ Path, Dir, GoMod string }
		}
		if err := dec.Decode(&p); errors.Is(err, io.EOF) {
			break
		} else if err != nil {
			return nil, fmt.Errorf("go list: %w", err)
		}
		if p.Dir == "" {
			missing = append(missing, p.ImportPath)
		}
		if p.Standard || outside(p.Dir) {
			continue
		}
		in.sourceDirs = append(in.sourceDirs, p.Dir)
		if nativegen.IsModule(p.Dir) {
			// A native module: its implementations, as the libraries
			// below, and its Swift package's plists, but not what mygo dev
			// generates from its interfaces.
			swift := filepath.Join(p.Dir, "swift")
			in.files = append(in.files, filepath.Join(swift, "Info.plist"), filepath.Join(swift, "Entitlements.plist"))
			for _, lang := range nativegen.Langs {
				in.natives = append(in.natives, filepath.Join(p.Dir, lang))
			}
			if m, err := nativegen.Load(p.Dir); err == nil {
				in.generated = append(in.generated, filepath.Join(p.Dir, nativegen.GeneratedGo(m.Package)))
				for _, lang := range nativegen.Langs {
					in.generated = append(in.generated, nativegen.GeneratedFile(m, lang))
				}
			}
		}
		for _, f := range p.EmbedFiles {
			path := filepath.Join(p.Dir, f)
			in.files = append(in.files, path)
			in.fileDirs = append(in.fileDirs, filepath.Dir(path))
		}
		trees, files := embeddedDirs(p.Dir, p.EmbedPatterns)
		in.embedTrees = append(in.embedTrees, trees...)
		in.fileDirs = append(in.fileDirs, files...)
		if p.Module != nil {
			modules[p.Module.Path] = p.Module.Dir
		}
		if p.Module != nil && p.Module.GoMod != "" && !outside(filepath.Dir(p.Module.GoMod)) {
			in.files = append(in.files, p.Module.GoMod, filepath.Join(filepath.Dir(p.Module.GoMod), "go.sum"))
		}
		manifest := filepath.Join(p.Dir, pluginFile)
		if data, err := os.ReadFile(manifest); err == nil {
			in.files = append(in.files, manifest)
			if m, err := nativelib.Parse(data); err == nil {
				for _, l := range m.Libraries {
					if l.Build != nil {
						_, dir := l.Build.Tool()
						in.natives = append(in.natives, filepath.Join(p.Dir, filepath.FromSlash(dir)))
					}
				}
			}
		}
	}
	// A package of these modules that is imported before it is written: its
	// directory, so that writing it builds the app.
	for _, path := range missing {
		for module, dir := range modules {
			if rel, ok := strings.CutPrefix(path, module+"/"); ok {
				in.sourceDirs = append(in.sourceDirs, filepath.Join(dir, filepath.FromSlash(rel)))
			}
		}
	}
	for _, s := range []*[]string{&in.sourceDirs, &in.fileDirs, &in.embedTrees, &in.files, &in.trees, &in.natives} {
		slices.Sort(*s)
		*s = slices.Compact(*s)
	}
	return in, nil
}

// embeddedDirs returns the directories of the package in dir that its
// //go:embed patterns match, which Go embeds with all they hold. What a
// pattern that matches nothing names may still be written: it is one of
// trees too or, with a wildcard, its directory is one of files.
func embeddedDirs(dir string, patterns []string) (trees, files []string) {
	fsys := os.DirFS(dir)
	for _, p := range patterns {
		p = strings.TrimPrefix(p, "all:")
		matches, _ := fs.Glob(fsys, p)
		if len(matches) == 0 {
			if i := strings.IndexAny(p, `*?[\`); i >= 0 {
				files = append(files, filepath.Join(dir, filepath.FromSlash(p[:strings.LastIndex(p[:i], "/")+1])))
			} else {
				trees = append(trees, filepath.Join(dir, filepath.FromSlash(p)))
			}
		}
		for _, m := range matches {
			if info, err := fs.Stat(fsys, m); err == nil && info.IsDir() {
				trees = append(trees, filepath.Join(dir, filepath.FromSlash(m)))
			}
		}
	}
	return trees, files
}

var goEnvCache sync.Map

func goEnv(key string) string {
	if v, ok := goEnvCache.Load(key); ok {
		return v.(string)
	}
	out, err := exec.Command("go", "env", key).Output()
	if err != nil {
		return ""
	}
	v := strings.TrimSpace(string(out))
	goEnvCache.Store(key, v)
	return v
}

// watcher detects changes to the build inputs by polling. Stat'ing a few
// hundred files a few times a second is cheap and needs no platform APIs.
type watcher struct {
	mu      sync.Mutex
	inputs  *buildInputs
	last    map[string]string // the inputs' snapshot at the last look
	changed []string          // what changed since the last report
}

// set replaces what is watched. Edits made during a build still count as
// changes, of what was watched before and of what the build found, and so
// do all from here on: the next look may come after some.
func (w *watcher) set(in *buildInputs) {
	w.mu.Lock()
	defer w.mu.Unlock()
	if w.inputs != nil && w.inputs.equal(in) {
		return
	}
	cur := snapshot(in) // before the look, so that no edit falls between them
	if w.inputs != nil {
		w.look()
	}
	if !in.built.IsZero() {
		for p := range cur {
			if _, ok := w.last[p]; ok {
				continue
			}
			if info, err := os.Stat(p); err == nil && !info.IsDir() && info.ModTime().After(in.built) {
				w.changed = append(w.changed, p)
			}
		}
	}
	w.inputs, w.last = in, cur
}

// look adds the inputs that changed since the last look to changed, and
// reports whether any did. The caller holds mu.
func (w *watcher) look() bool {
	last, cur := w.last, snapshot(w.inputs)
	w.last = cur
	if maps.Equal(cur, last) {
		return false
	}
	for p, v := range cur {
		if last[p] != v {
			w.changed = append(w.changed, p)
		}
	}
	for p := range last {
		if _, ok := cur[p]; !ok {
			w.changed = append(w.changed, p)
		}
	}
	return true
}

func (in *buildInputs) equal(o *buildInputs) bool {
	return slices.Equal(in.sourceDirs, o.sourceDirs) && slices.Equal(in.fileDirs, o.fileDirs) &&
		slices.Equal(in.embedTrees, o.embedTrees) &&
		slices.Equal(in.files, o.files) && in.resources == o.resources && slices.Equal(in.trees, o.trees) &&
		slices.Equal(in.natives, o.natives) && slices.Equal(in.generated, o.generated)
}

// snapshot stamps each input with what tells that it changed: "-" when it
// is missing. It stats the files listed in a directory, as on Windows the
// listing itself says what a file was when it was last closed.
func snapshot(in *buildInputs) map[string]string {
	s := map[string]string{}
	add := func(path string, info os.FileInfo) {
		if slices.Contains(in.generated, path) {
			return
		}
		s[path] = fmt.Sprintf("%v %d %d", info.Mode(), info.Size(), info.ModTime().UnixNano())
	}
	list := func(dir string, keep func(name string) bool) {
		entries, _ := readDir(dir)
		for _, e := range entries {
			if e.IsDir() || !keep(e.Name()) {
				continue
			}
			path := filepath.Join(dir, e.Name())
			if info, err := os.Lstat(path); err == nil {
				add(path, info)
			}
		}
	}
	for _, dir := range in.sourceDirs {
		list(dir, func(name string) bool {
			return !strings.HasSuffix(name, "_test.go") && (strings.HasSuffix(name, ".go") || strings.HasSuffix(name, ".s"))
		})
	}
	for _, dir := range in.fileDirs {
		// Builds write their Windows resources into the main package,
		// which may embed files too.
		list(dir, func(name string) bool { return !mygoSyso(name) })
	}
	// Stamps path or, when it is a directory, what is below it, but for
	// what skip names. filepath.WalkDir would open directories as os.Open
	// does: see openDir.
	var walk func(path string, skip func(name string) bool)
	walk = func(path string, skip func(name string) bool) {
		if info, err := os.Lstat(path); err == nil && !info.IsDir() {
			add(path, info)
			return
		}
		entries, err := readDir(path)
		if err != nil {
			s[path] = "-"
		}
		for _, e := range entries {
			if !skip(e.Name()) {
				walk(filepath.Join(path, e.Name()), skip)
			}
		}
	}
	for _, dir := range in.embedTrees {
		// A file in a new subdirectory is embedded too, and inputs only
		// refresh after a build, so the trees are watched whole.
		walk(dir, mygoSyso)
	}
	for _, f := range in.files {
		if info, err := os.Stat(f); err == nil {
			add(f, info)
		} else {
			s[f] = "-"
		}
	}
	tree := func(t string) {
		err := walkResource(t, func(path string, info fs.FileInfo) error {
			if info.IsDir() {
				// Its time changes with hidden files too.
				s[path] = "dir"
			} else {
				add(path, info)
			}
			return nil
		})
		if err != nil {
			s[t] = "-"
		}
	}
	// The entries of the resources directory are followed like listed
	// resources, and so are those of the platform directories of this
	// platform, which is the one mygo dev builds for.
	var entries func(dir string, platforms bool)
	entries = func(dir string, platforms bool) {
		list, err := readDir(dir)
		if err != nil {
			s[dir] = "-"
			return
		}
		for _, e := range list {
			path := filepath.Join(dir, e.Name())
			switch goos, goarch, ok := platformDir(e.Name()); {
			case hiddenName(e.Name()):
			case !platforms || !ok:
				tree(path)
			case goos == runtime.GOOS && (goarch == "" || goarch == runtime.GOARCH):
				entries(path, false)
			}
		}
	}
	if in.resources != "" {
		entries(in.resources, true)
	}
	for _, t := range in.trees {
		tree(t)
	}
	for _, dir := range in.natives {
		walk(dir, nativelib.Skipped)
	}
	return s
}

// readDir is os.ReadDir, but lets others delete the directory while it
// reads it (openDir), as the watcher reads directories all the time.
func readDir(name string) ([]os.DirEntry, error) {
	f, err := openDir(name)
	if err != nil {
		return nil, err
	}
	defer f.Close()
	entries, err := f.ReadDir(-1)
	slices.SortFunc(entries, func(a, b os.DirEntry) int { return strings.Compare(a.Name(), b.Name()) })
	return entries, err
}

// watch polls every interval and sends the paths of the inputs that changed
// on the returned channel once they stayed unchanged for an interval, so
// that a burst of writes (a formatter, a branch switch) causes a single
// rebuild.
func (w *watcher) watch(ctx context.Context, interval time.Duration) <-chan []string {
	ch := make(chan []string, 1)
	go func() {
		tick := time.NewTicker(interval)
		defer tick.Stop()
		for {
			select {
			case <-ctx.Done():
				return
			case <-tick.C:
			}
			w.mu.Lock()
			if w.inputs == nil || w.look() || len(w.changed) == 0 {
				w.mu.Unlock()
				continue
			}
			changed := w.changed
			w.changed = nil
			w.mu.Unlock()
			// Along with those not taken yet.
			select {
			case paths := <-ch:
				changed = append(changed, paths...)
			default:
			}
			slices.Sort(changed)
			ch <- slices.Compact(changed)
		}
	}()
	return ch
}
