//go:build darwin && !ios

package darwin

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"syscall"

	"github.com/ebitengine/purego/objc"

	"github.com/egoist/mygo/internal/platform"
)

// appDirs are the folders apps are installed in, as Spotlight and Launchpad
// find them: apps in a folder of their own one level down too.
func appDirs() []string {
	dirs := []string{
		"/Applications",
		"/System/Applications",
		"/System/Library/CoreServices/Applications",
	}
	if home, err := os.UserHomeDir(); err == nil {
		dirs = append(dirs, filepath.Join(home, "Applications"))
	}
	return dirs
}

// Applications finds the .app bundles in the folders apps are installed in
// and those one level down (Utilities, an app's folder), without looking
// inside bundles, and Finder (which is in CoreServices), each once: an app
// a symbolic link points to, as /Applications/Safari.app does, is listed
// at the link, which FileIcon draws without the badge of links. Each has the
// name Finder shows (localized, without .app) and its bundle identifier,
// or its path without one.
func (b *Backend) Applications() ([]platform.Application, error) {
	var paths []string
	seen := map[string]bool{}
	add := func(p string) {
		real := p
		if r, err := filepath.EvalSymlinks(p); err == nil {
			real = r
		}
		if !seen[real] {
			seen[real] = true
			paths = append(paths, p)
		}
	}
	for _, dir := range appDirs() {
		entries, _ := os.ReadDir(dir)
		for _, e := range entries {
			p := filepath.Join(dir, e.Name())
			if strings.HasSuffix(e.Name(), ".app") {
				add(p)
				continue
			}
			if info, err := os.Stat(p); err != nil || !info.IsDir() {
				continue
			}
			sub, _ := os.ReadDir(p)
			for _, s := range sub {
				if strings.HasSuffix(s.Name(), ".app") {
					add(filepath.Join(p, s.Name()))
				}
			}
		}
	}
	add("/System/Library/CoreServices/Finder.app")

	apps := make([]platform.Application, 0, len(paths))
	withPool(func() {
		fm := send(class("NSFileManager"), "defaultManager")
		for _, p := range paths {
			ns := nsString(p)
			bundle := send(class("NSBundle"), "bundleWithPath:", uintptr(ns))
			if bundle == 0 {
				continue
			}
			a := platform.Application{
				// Finder shows .app where the user has it show all
				// extensions; Launchpad and Spotlight never do.
				Name: strings.TrimSuffix(goString(send(fm, "displayNameAtPath:", uintptr(ns))), ".app"),
				ID:   goString(send(bundle, "bundleIdentifier")),
				Path: p,
			}
			if a.ID == "" {
				a.ID = p // as Steam's shortcuts to games, which have none
			}
			apps = append(apps, a)
		}
	})
	return apps, nil
}

// OpenApplication starts an app, or brings it to the front.
func (s shell) OpenApplication(path string) error { return s.OpenPath(path) }

// LaunchExecutable starts a new process and calls done once it has
// started, from any goroutine. A .app bundle goes through
// LaunchServices, as Finder, the Dock and open -n launch apps: a new
// instance with the arguments, and Env added to the environment, which
// is its own responsible process for privacy prompts (TCC) instead of
// this app. LaunchServices has no working directory, so Dir needs the
// bundle's executable. Any other path runs directly, in a new session.
func LaunchExecutable(path string, options platform.LaunchOptions, done func(error)) {
	if strings.EqualFold(filepath.Ext(filepath.Clean(path)), ".app") {
		abs, err := filepath.Abs(path)
		if err != nil {
			done(err)
			return
		}
		info, err := os.Stat(abs)
		if err != nil {
			done(err)
			return
		}
		if info.IsDir() {
			if options.Dir != "" {
				done(platform.Unsupported("mygo: a .app bundle cannot take a working directory, launch its executable in Contents/MacOS"))
				return
			}
			openApplication(abs, options, done)
			return
		}
	}
	done(options.Start(path, &syscall.SysProcAttr{Setsid: true}, nil))
}

// openApplication launches a new instance of the bundle at path with
// NSWorkspace's openApplicationAtURL:configuration:completionHandler:
// (macOS 10.15+). LaunchServices answers once the app has checked in,
// or exited if it never does: done is called then, by the completion
// handler, on a queue of its own, not on the main thread.
func openApplication(path string, options platform.LaunchOptions, done func(error)) {
	withPool(func() {
		config := send(class("NSWorkspaceOpenConfiguration"), "configuration")
		send(config, "setCreatesNewApplicationInstance:", boolArg(true))
		args := send(class("NSMutableArray"), "arrayWithCapacity:", uintptr(len(options.Args)))
		for _, a := range options.Args {
			send(args, "addObject:", uintptr(nsString(a)))
		}
		send(config, "setArguments:", uintptr(args))
		if len(options.Env) > 0 {
			// Added to the environment; the last value of a key wins.
			env := send(class("NSMutableDictionary"), "dictionary")
			for _, kv := range options.Env {
				k, v, _ := strings.Cut(kv, "=")
				send(env, "setObject:forKey:", uintptr(nsString(v)), uintptr(nsString(k)))
			}
			send(config, "setEnvironment:", uintptr(env))
		}
		blk := newBlock(func(_ objc.Block, _ id, nserr id) {
			if err := nsError(nserr); err != nil {
				done(fmt.Errorf("mygo: cannot launch %q: %w", path, err))
				return
			}
			done(nil)
		})
		send(workspace(), "openApplicationAtURL:configuration:completionHandler:", uintptr(fileURL(path)), uintptr(config), uintptr(blk))
		blk.Release()
	})
}
