//go:build !js

package mygo

import (
	"context"
	"net/url"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"sync"
	"testing"

	"github.com/egoist/mygo/internal/wait"
)

func TestURLSchemes(t *testing.T) {
	defer func(s string) { packageURLSchemes = s }(packageURLSchemes)
	packageURLSchemes = "myapp,Other"
	if err := App.RegisterURLScheme("Run.Time+x"); err != nil {
		t.Fatal(err)
	}
	defer App.UnregisterURLScheme("run.time+x")
	for _, bad := range []string{"", "1abc", "a b", "a:b"} {
		if err := App.RegisterURLScheme(bad); err == nil {
			t.Errorf("RegisterURLScheme(%q) succeeded", bad)
		}
	}
	id := appID()
	if got := fb.URLSchemes["run.time+x"]; got != id+" "+App.Name() {
		t.Errorf("registered %q", got)
	}
	if !App.IsURLSchemeRegistered("run.time+x") || App.IsURLSchemeRegistered("myapp") {
		t.Error("IsURLSchemeRegistered")
	}

	args := []string{"--flag", "MyApp://a", "other:b", "run.time+x://c", "https://example.com", `C:\file.txt`, "nope://d", "myapp"}
	if got, want := urlArgs(args), []string{"MyApp://a", "other:b", "run.time+x://c"}; !slices.Equal(got, want) {
		t.Errorf("urlArgs = %q, want %q", got, want)
	}
	var opened []string
	off := App.OnOpenURL(func(u string) { opened = append(opened, u) })
	onMain(func() { deliverArgs(args, "") })
	off()
	if len(opened) != 3 {
		t.Errorf("OnOpenURL got %q", opened)
	}

	if err := App.UnregisterURLScheme("run.time+x"); err != nil {
		t.Fatal(err)
	}
	if handlesScheme("run.time+x") || App.IsURLSchemeRegistered("run.time+x") {
		t.Error("the scheme is still handled after UnregisterURLScheme")
	}
}

func TestPackageInfo(t *testing.T) {
	defer func(n, v, id string) { packageName, packageVersion, packageIdentifier = n, v, id }(packageName, packageVersion, packageIdentifier)
	if _, ok := packageInfo(); ok {
		t.Fatal("the test binary is not packaged")
	}
	packageName, packageVersion, packageIdentifier = "My App", "1.2.3", "com.example.app"
	if info, ok := packageInfo(); !ok || info.Name != "My App" || info.Version != "1.2.3" || !App.IsPackaged() {
		t.Errorf("linked package info = %+v %v", info, ok)
	}
	if appID() != "com.example.app" {
		t.Errorf("handler id = %q", appID())
	}
}

func TestOpenAtLogin(t *testing.T) {
	if App.OpenAtLogin() || App.WasOpenedAtLogin() {
		t.Fatal("the test binary does not start at login")
	}
	if err := App.SetOpenAtLogin(true); err != nil {
		t.Fatal(err)
	}
	if !App.OpenAtLogin() || fb.LoginItem != appID()+" "+App.Name()+" "+loginArg {
		t.Errorf("login item = %q", fb.LoginItem)
	}
	if err := App.SetOpenAtLogin(false); err != nil || App.OpenAtLogin() {
		t.Errorf("SetOpenAtLogin(false): %v", err)
	}

	args, ok := takeLoginArg([]string{"app", "-v", loginArg, "file.txt"})
	if !ok || !slices.Equal(args, []string{"app", "-v", "file.txt"}) {
		t.Errorf("takeLoginArg = %q, %v", args, ok)
	}
	if _, ok := takeLoginArg([]string{"app", "file.txt"}); ok {
		t.Error("takeLoginArg found the argument in a plain command line")
	}
}

func TestFileArgs(t *testing.T) {
	defer func(s string) { packageFileExtensions = s }(packageFileExtensions)
	packageFileExtensions = "md,txt"
	dir := t.TempDir()
	for _, f := range []string{"a.md", "b.TXT", "c.png"} {
		if err := os.WriteFile(filepath.Join(dir, f), nil, 0o644); err != nil {
			t.Fatal(err)
		}
	}
	fileURL := (&url.URL{Scheme: "file", Path: filepath.ToSlash(filepath.Join(dir, "b.TXT"))}).String()
	if runtime.GOOS == "windows" {
		fileURL = "file:///" + filepath.ToSlash(filepath.Join(dir, "b.TXT"))
	}
	got := fileArgs([]string{"--flag", "a.md", fileURL, "c.png", "missing.md", dir}, dir)
	want := []string{filepath.Join(dir, "a.md"), filepath.Join(dir, "b.TXT")}
	if !slices.Equal(got, want) {
		t.Errorf("fileArgs = %q, want %q", got, want)
	}
	var opened []string
	var batches [][]string
	offBatch := App.OnOpenFiles(func(paths []string) { batches = append(batches, paths) })
	off := App.OnOpenFile(func(p string) { opened = append(opened, p) })
	onMain(func() { deliverArgs([]string{"a.md", fileURL}, dir) })
	off()
	offBatch()
	if !slices.Equal(opened, want) {
		t.Errorf("OnOpenFile got %q, want %q", opened, want)
	}
	if len(batches) != 1 || !slices.Equal(batches[0], want) {
		t.Errorf("OnOpenFiles got %q, want [%q]", batches, want)
	}
}

func TestSetFileExtensions(t *testing.T) {
	dir := t.TempDir()
	for _, name := range []string{"build.txt", "runtime.NOTE", "later.log", "README", "ignored.bin"} {
		if err := os.WriteFile(filepath.Join(dir, name), nil, 0600); err != nil {
			t.Fatal(err)
		}
	}
	if err := os.Mkdir(filepath.Join(dir, "directory.note"), 0700); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { App.SetOpenFileExtensions() })
	onMain(func() {
		saved := packageFileExtensions
		defer func() { packageFileExtensions = saved }()
		packageFileExtensions = ""
		var opened []string
		defer App.OnOpenFile(func(path string) { opened = append(opened, path) })()
		args := []string{"runtime.NOTE", "build.txt", "later.log", "README", "ignored.bin", "missing.note", "directory.note"}
		check := func(want ...string) {
			t.Helper()
			opened = nil
			deliverArgs(args, dir)
			for i, name := range want {
				want[i] = filepath.Join(dir, name)
			}
			if !slices.Equal(opened, want) {
				t.Errorf("OnOpenFile received %q, want %q", opened, want)
			}
		}

		extensions := []string{" .NoTe ", "note", "", "."}
		App.SetOpenFileExtensions(extensions...)
		extensions[0], extensions[1] = "bin", "log"
		check("runtime.NOTE")

		packageFileExtensions = "txt"
		check("runtime.NOTE", "build.txt")
		App.SetOpenFileExtensions("log", ".TXT")
		check("build.txt", "later.log")
		App.SetOpenFileExtensions()
		check("build.txt")
	})
}

func TestSetFileExtensionsConcurrent(t *testing.T) {
	dir := t.TempDir()
	note, text := filepath.Join(dir, "one.note"), filepath.Join(dir, "two.txt")
	for _, path := range []string{note, text} {
		if err := os.WriteFile(path, nil, 0600); err != nil {
			t.Fatal(err)
		}
	}
	App.SetOpenFileExtensions("note")
	defer App.SetOpenFileExtensions()
	var wg sync.WaitGroup
	wg.Go(func() {
		for range 100 {
			App.SetOpenFileExtensions("txt")
			App.SetOpenFileExtensions("note")
		}
	})
	defer wg.Wait()
	for range 100 {
		got := fileArgs([]string{note, text}, dir)
		if len(got) != 1 || got[0] != note && got[0] != text {
			t.Fatalf("matching a batch during updates returned %q", got)
		}
	}
}

func TestSetFileExtensionsAtLaunch(t *testing.T) {
	dir := t.TempDir()
	file := filepath.Join(dir, "launch.NOTE")
	if err := os.WriteFile(file, nil, 0600); err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithTimeout(t.Context(), wait.Guard)
	defer cancel()
	cmd := exec.CommandContext(ctx, os.Args[0], "-test.run=^$", "launch.NOTE", "missing.NOTE")
	cmd.Dir = dir
	cmd.Env = append(cmd.Environ(), "MYGO_TEST_FILE_EXTENSION=.note")
	out, err := cmd.CombinedOutput()
	if err != nil || strings.TrimSpace(string(out)) != file {
		t.Fatalf("launch output = %q, err = %v, want %q", out, err, file)
	}
}
