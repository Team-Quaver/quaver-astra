//go:build !js

package mygo

import (
	"bytes"
	"encoding/json/v2"
	"errors"
	"image/png"
	"os"
	"path/filepath"
	"runtime"
	"slices"
	"testing"

	"github.com/egoist/mygo/internal/fake"
	"github.com/egoist/mygo/internal/platform"
	"github.com/egoist/mygo/internal/wait"
)

func TestFileIcon(t *testing.T) {
	dir := t.TempDir()
	data, err := Shell.FileIcon(dir, 24)
	if err != nil {
		t.Fatal(err)
	}
	if img, err := png.Decode(bytes.NewReader(data)); err != nil || img.Bounds().Dx() != 24 {
		t.Errorf("FileIcon: %v, %v", img, err)
	}
	if _, err := Shell.FileIcon(dir, 0); err == nil {
		t.Error("FileIcon of size 0 did not fail")
	}
	if _, err := Shell.FileIcon(filepath.Join(dir, "missing"), 16); err == nil {
		t.Error("FileIcon of a missing file did not fail")
	}
}

func TestTypeIcon(t *testing.T) {
	data, err := Shell.TypeIcon(".pdf", 24)
	if err != nil {
		t.Fatal(err)
	}
	if img, err := png.Decode(bytes.NewReader(data)); err != nil || img.Bounds().Dx() != 24 {
		t.Errorf("TypeIcon: %v, %v", img, err)
	}
	if _, err := Shell.TypeIcon("pdf", 0); err == nil {
		t.Error("TypeIcon of size 0 did not fail")
	}
}

func TestRevealItem(t *testing.T) {
	t.Chdir(t.TempDir())
	defer func() { fake.Revealed = nil }()
	wd, err := os.Getwd()
	if err != nil {
		t.Fatal(err)
	}
	const name = "报告 #1, 50% & +.txt"
	if err := os.WriteFile(name, nil, 0o600); err != nil {
		t.Fatal(err)
	}
	if err := Shell.RevealItem(name); err != nil {
		t.Fatal(err)
	}
	// A call from a listener must let the main thread deliver its result.
	done := make(chan error, 1)
	postMain(func() { done <- Shell.RevealItem(wd) })
	if err := wait.For(t, "the main thread to reveal a directory", done); err != nil {
		t.Fatal(err)
	}
	if want := []string{filepath.Join(wd, name), wd}; !slices.Equal(fake.Revealed, want) {
		t.Errorf("revealed %q, want %q", fake.Revealed, want)
	}
}

func TestRevealItemInvalidPath(t *testing.T) {
	dir := t.TempDir()
	defer func() { fake.Revealed = nil }()
	for _, tt := range []struct {
		path string
		want error
	}{
		{"", os.ErrInvalid},
		{dir + "\x00ignored", os.ErrInvalid},
		{filepath.Join(dir, "missing"), os.ErrNotExist},
	} {
		if err := Shell.RevealItem(tt.path); !errors.Is(err, tt.want) {
			t.Errorf("RevealItem(%q) = %v, want %v", tt.path, err, tt.want)
		}
	}
	if runtime.GOOS != "windows" && os.Geteuid() != 0 {
		if err := os.Chmod(dir, 0); err != nil {
			t.Fatal(err)
		}
		defer os.Chmod(dir, 0o700)
		if err := Shell.RevealItem(filepath.Join(dir, "hidden")); !errors.Is(err, os.ErrPermission) {
			t.Errorf("RevealItem under an inaccessible directory = %v, want permission denied", err)
		}
	}
	if len(fake.Revealed) != 0 {
		t.Errorf("invalid paths reached the file manager: %q", fake.Revealed)
	}
}

func TestTrashItemRelativePath(t *testing.T) {
	t.Chdir(t.TempDir())
	defer func() { fake.Trashed = nil }()
	if err := Shell.TrashItem(filepath.Join("notes", "old.txt")); err != nil {
		t.Fatal(err)
	}
	wd, _ := os.Getwd()
	if want := []string{filepath.Join(wd, "notes", "old.txt")}; !slices.Equal(fake.Trashed, want) {
		t.Errorf("TrashItem passed %q, want %q", fake.Trashed, want)
	}
}

func TestTrashItemResultRelativePath(t *testing.T) {
	t.Chdir(t.TempDir())
	defer func() { fake.Trashed = nil }()
	trashPath, err := Shell.TrashItemResult(filepath.Join("docs", "report.pdf"))
	if err != nil {
		t.Fatal(err)
	}
	wd, _ := os.Getwd()
	wantSrc := filepath.Join(wd, "docs", "report.pdf")
	if !slices.Equal(fake.Trashed, []string{wantSrc}) {
		t.Errorf("TrashItemResult recorded %q, want %q", fake.Trashed, wantSrc)
	}
	if trashPath == "" {
		t.Error("TrashItemResult returned an empty trash path")
	}
}

// TestItemWithoutPath checks that a path that names no item reaches no
// backend: filepath.Abs makes the working directory of an empty one, which
// TrashItem moved to the trash, and native calls cut a path at a NUL.
func TestItemWithoutPath(t *testing.T) {
	dir := t.TempDir()
	t.Chdir(dir)
	defer func() { fake.Trashed, fake.Previewed, fake.Revealed = nil, nil, nil }()
	for _, path := range []string{"", dir + "\x00ignored"} {
		if err := Shell.TrashItem(path); !errors.Is(err, os.ErrInvalid) {
			t.Errorf("TrashItem(%q) = %v, want %v", path, err, os.ErrInvalid)
		}
		if p, err := Shell.TrashItemResult(path); p != "" || !errors.Is(err, os.ErrInvalid) {
			t.Errorf("TrashItemResult(%q) = %q, %v, want %v", path, p, err, os.ErrInvalid)
		}
		if err := Shell.PreviewItem(path); !errors.Is(err, os.ErrInvalid) {
			t.Errorf("PreviewItem(%q) = %v, want %v", path, err, os.ErrInvalid)
		}
		Shell.ShowItemInFolder(path) // tells no error
	}
	if len(fake.Trashed) != 0 || len(fake.Previewed) != 0 || len(fake.Revealed) != 0 {
		t.Errorf("trashed %q, previewed %q, showed %q, want nothing", fake.Trashed, fake.Previewed, fake.Revealed)
	}
}

// TestPreviewItemRelativePath checks that a relative path reaches the
// backend absolute, as the preview needs a file URL.
func TestPreviewItemRelativePath(t *testing.T) {
	t.Chdir(t.TempDir())
	defer func() { fake.Previewed = nil }()
	if err := Shell.PreviewItem(filepath.Join("notes", "old.txt")); err != nil {
		t.Fatal(err)
	}
	wd, _ := os.Getwd()
	if want := []string{filepath.Join(wd, "notes", "old.txt")}; !slices.Equal(fake.Previewed, want) {
		t.Errorf("PreviewItem passed %q, want %q", fake.Previewed, want)
	}
}

func TestInstalledApps(t *testing.T) {
	fake.Apps = []platform.Application{
		{Name: "zed", ID: "dev.zed.Zed", Path: "/Applications/Zed.app"},
		{Name: "Calculator", ID: "com.apple.calculator", Path: "/System/Applications/Calculator.app"},
		{Name: "Arc", ID: "company.thebrowser.Browser", Path: "/Applications/Arc.app"},
	}
	defer func() { fake.Apps, fake.Launches = nil, nil }()
	apps, err := Shell.InstalledApps()
	if err != nil {
		t.Fatal(err)
	}
	var names []string
	for _, a := range apps {
		names = append(names, a.Name)
	}
	if want := []string{"Arc", "Calculator", "zed"}; !slices.Equal(names, want) {
		t.Errorf("InstalledApps: %v, want %v", names, want)
	}
	if err := Shell.LaunchApp(apps[1]); err != nil || len(fake.Launches) != 1 || fake.Launches[0].Path != apps[1].Path || fake.Launches[0].NewProcess {
		t.Errorf("LaunchApp: %v, launches %v", err, fake.Launches)
	}
	if err := Shell.LaunchApp(InstalledApp{Name: "nothing"}); err == nil {
		t.Error("LaunchApp of an app without a path did not fail")
	}
}

func TestLaunchOptions(t *testing.T) {
	defer func() { fake.Launches = nil }()
	app := InstalledApp{Path: "editor"}
	for _, o := range []LaunchOptions{
		{Args: []string{""}}, {Env: []string{}}, {Dir: "work"},
	} {
		fake.Launches = nil
		if err := Shell.LaunchAppWithOptions(app, o); err != nil {
			t.Fatal(err)
		}
		if len(fake.Launches) != 1 || !fake.Launches[0].NewProcess {
			t.Errorf("%+v did not request a new process", o)
		}
	}
	fake.Launches = nil
	for _, o := range []LaunchOptions{
		{Args: []string{"a\x00b"}}, {Dir: "a\x00b"}, {Env: []string{"A=b\x00c"}},
		{Env: []string{"missing value"}}, {Env: []string{"=no key"}}, {Env: []string{""}},
	} {
		if err := Shell.LaunchAppWithOptions(app, o); err == nil {
			t.Errorf("accepted invalid options %+v", o)
		}
	}
	for _, path := range []string{"", "a\x00b"} {
		if err := Shell.LaunchAppWithOptions(InstalledApp{Path: path}, LaunchOptions{}); err == nil {
			t.Errorf("accepted invalid application path %q", path)
		}
		if err := Shell.LaunchExecutable(path, LaunchOptions{}); err == nil {
			t.Errorf("accepted invalid path %q", path)
		}
	}
	if len(fake.Launches) != 0 {
		t.Errorf("invalid requests reached the backend: %+v", fake.Launches)
	}
}

type launchReport struct {
	PID    int
	Args   []string
	Dir    string
	Parent string
	Child  string
}

// launchHelper only finishes once the caller has returned from launching it.
func launchHelper(path string) {
	if !wait.Poll(func() bool { _, err := os.Stat(path + ".ready"); return err == nil }) {
		os.Exit(1)
	}
	dir, err := os.Getwd()
	if err != nil {
		os.Exit(1)
	}
	data, err := json.Marshal(launchReport{
		PID: os.Getpid(), Args: os.Args[3:], Dir: dir,
		Parent: os.Getenv("MYGO_LAUNCH_PARENT"), Child: os.Getenv("MYGO_LAUNCH_CHILD"),
	})
	if err != nil || os.WriteFile(path+".tmp", data, 0o600) != nil || os.Rename(path+".tmp", path) != nil {
		os.Exit(1)
	}
}

func TestDefaultApp(t *testing.T) {
	defer func() { fake.DefaultAppURLs = nil }()
	app, err := Shell.DefaultApp("https://example.com")
	if err != nil {
		t.Fatal(err)
	}
	if app.Path == "" {
		t.Error("DefaultApp returned an app without a path")
	}
	if want := []string{"https://example.com"}; !slices.Equal(fake.DefaultAppURLs, want) {
		t.Errorf("DefaultApp passed %q, want %q", fake.DefaultAppURLs, want)
	}
}
