//go:build (darwin && !ios) || (linux && !android && (amd64 || arm64 || loong64)) || (windows && (amd64 || arm64))

package mygo

import (
	"encoding/json/v2"
	"errors"
	"os"
	"path/filepath"
	"runtime"
	"slices"
	"syscall"
	"testing"

	"github.com/egoist/mygo/internal/platform"
	"github.com/egoist/mygo/internal/wait"
)

// Exercise the native launcher behind the fake desktop with this same
// test binary. On macOS also put it in a bundle with a different name,
// which LaunchServices starts in /, with Env added to the environment.
func TestLaunchExecutable(t *testing.T) {
	exe, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	t.Setenv("MYGO_LAUNCH_PARENT", "inherited")
	t.Setenv("MYGO_LAUNCH_CHILD", "")
	args := []string{
		"", "two words", "'single'", `"double"`, "a\tb\nc", "你好 🐈", `a\\"b`, `trailing space \`,
		"$HOME", "%PATH%", "*", "$(echo expanded)", "a;b&c|d", "",
	}
	for _, tc := range []struct {
		name          string
		env           []string
		parent, child string
	}{
		{"inherit", nil, "inherited", ""},
		{"replace", []string{"MYGO_LAUNCH_CHILD=first", "MYGO_LAUNCH_CHILD=你好=🌐"}, "", "你好=🌐"},
		{"empty", []string{}, "", ""},
	} {
		t.Run(tc.name, func(t *testing.T) {
			dir := t.TempDir()
			path := exe
			if tc.name == "inherit" {
				// Resolve even a bare filename from the parent, before changing Dir.
				t.Chdir(filepath.Dir(exe))
				path = filepath.Base(exe)
			}
			bundle := runtime.GOOS == "darwin" && tc.name == "replace"
			if bundle {
				onMain(func() { newBackend() }) // load Foundation for NSBundle
				path = filepath.Join(dir, "My App.app")
				macOS := filepath.Join(path, "Contents", "MacOS")
				if err := os.MkdirAll(macOS, 0o755); err != nil {
					t.Fatal(err)
				}
				if err := os.Symlink(exe, filepath.Join(macOS, "Helper")); err != nil {
					t.Fatal(err)
				}
				info := `<plist version="1.0"><dict><key>CFBundleExecutable</key><string>Helper</string></dict></plist>`
				if err := os.WriteFile(filepath.Join(path, "Contents", "Info.plist"), []byte(info), 0o600); err != nil {
					t.Fatal(err)
				}
			}
			report := filepath.Join(dir, "report")
			opts := platform.LaunchOptions{Args: append([]string{"--mygo-launch-helper", report}, args...), Env: tc.env, Dir: dir}
			if bundle {
				if err := startLaunch(t, path, opts); !errors.Is(err, errors.ErrUnsupported) {
					t.Fatalf("bundle with a working directory: %v", err)
				}
				opts.Dir = ""
			}
			// LaunchServices answers once the app has checked in, which the
			// helper never does: the main thread must be free until then.
			launched := make(chan error, 1)
			onMain(func() { launchExecutable(path, opts, func(err error) { launched <- err }) })
			if bundle && len(launched) > 0 {
				t.Fatalf("the launch held the main thread until LaunchServices answered: %v", <-launched)
			}
			onMain(func() {
				if err := os.WriteFile(report+".ready", nil, 0o600); err != nil {
					t.Error(err)
				}
			})
			if err := wait.For(t, "the launch", launched); err != nil {
				t.Fatal(err)
			}
			// The child renames its report into place, and on Windows the
			// report is there before that returns, not to be opened until it
			// has: wait for what it says, not for the file.
			var data []byte
			wait.Until(t, "the child to report", func() bool {
				var err error
				data, err = os.ReadFile(report)
				return err == nil
			})
			var got launchReport
			if err := json.Unmarshal(data, &got); err != nil {
				t.Fatal(err)
			}
			parent := tc.parent
			if bundle {
				parent = "inherited"
			}
			if !slices.Equal(got.Args, args) || got.Parent != parent || got.Child != tc.child {
				t.Errorf("child got args %q, parent %q, child %q", got.Args, got.Parent, got.Child)
			}
			want, err := os.Stat(dir)
			if err != nil {
				t.Fatal(err)
			}
			if bundle {
				want, err = os.Stat("/")
				if err != nil {
					t.Fatal(err)
				}
			}
			if cwd, err := os.Stat(got.Dir); err != nil || !os.SameFile(cwd, want) {
				t.Errorf("child in %q, want %q", got.Dir, dir)
			}
			wait.Until(t, "the child to be reaped", func() bool {
				p, err := os.FindProcess(got.PID)
				if err != nil {
					return runtime.GOOS == "windows"
				}
				defer p.Release()
				return errors.Is(p.Signal(syscall.Signal(0)), os.ErrProcessDone)
			})
		})
	}
}

func TestLaunchExecutableErrors(t *testing.T) {
	dir := t.TempDir()
	missing := filepath.Join(dir, "missing.exe")
	if err := startLaunch(t, missing, platform.LaunchOptions{}); !errors.Is(err, os.ErrNotExist) {
		t.Errorf("missing executable: %v", err)
	}
	exe, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	if err := startLaunch(t, exe, platform.LaunchOptions{Args: []string{"-test.run=^$"}, Dir: missing}); err == nil {
		t.Error("accepted missing working directory")
	}
	bad := filepath.Join(dir, "invalid.exe")
	if err := os.WriteFile(bad, []byte("invalid binary"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := startLaunch(t, bad, platform.LaunchOptions{}); err == nil || (runtime.GOOS != "windows" && !errors.Is(err, os.ErrPermission)) {
		t.Errorf("non-executable: %v", err)
	}
	if runtime.GOOS != "windows" {
		if err := os.Chmod(bad, 0o700); err != nil {
			t.Fatal(err)
		}
		if err := startLaunch(t, bad, platform.LaunchOptions{}); err == nil {
			t.Error("accepted an invalid executable image")
		}
	}
	var unsupported []string
	switch runtime.GOOS {
	case "linux":
		unsupported = []string{"app.desktop"}
	case "windows":
		unsupported = []string{`shell:AppsFolder\app.exe`, "app.lnk", "script.cmd", "script.bat"}
	}
	for _, path := range unsupported {
		if err := startLaunch(t, path, platform.LaunchOptions{Args: []string{"one"}}); !errors.Is(err, errors.ErrUnsupported) {
			t.Errorf("launch of %q: %v", path, err)
		}
	}
}

// startLaunch starts path on the main thread, as Shell does, and waits for the
// launcher's answer.
func startLaunch(t *testing.T, path string, opts platform.LaunchOptions) error {
	ch := make(chan error, 1)
	onMain(func() { launchExecutable(path, opts, func(err error) { ch <- err }) })
	return wait.For(t, "the launch", ch)
}
