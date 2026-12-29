//go:build linux && !android && (amd64 || arm64 || loong64)

package e2e

import (
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/internal/linux"
	"github.com/egoist/mygo/internal/platform"
	"github.com/egoist/mygo/internal/wait"
)

// programName is the helper process of the tests below: it prints the name
// GLib has for the program once the app runs, or, for an app of a slug,
// which only the CLI's builds have, once its backend started, with its
// desktop entry.
func programName() {
	if name := os.Getenv("MYGO_E2E_PROGRAM_NAME_SET"); name != "" {
		if err := linux.TestSetProgramName(name); err != nil {
			fmt.Println(err)
			os.Exit(1)
		}
	}
	if slug := os.Getenv("MYGO_E2E_PROGRAM_NAME_SLUG"); slug != "" {
		if err := linux.New().Init(nil, platform.AppOptions{Slug: slug}); err != nil {
			fmt.Println(err)
			os.Exit(1)
		}
		fmt.Println("program:", linux.TestProgramName(), "entry:", linux.TestDesktopEntryID())
		return
	}
	mygo.App.WhenReady(func() {
		fmt.Println("program:", linux.TestProgramName())
		go mygo.App.Quit()
	})
	if err := mygo.App.Run(); err != nil {
		fmt.Println(err)
		os.Exit(1)
	}
}

// TestProgramNameByALink starts the app through a link of another name, as
// linux.command puts in /usr/bin: it is the program of its executable all
// the same, after which GTK names the class of its windows, as the desktop
// entry does, and WebKitGTK the directories of its pages' data. It was the
// program of the link, whose window no desktop entry named and whose pages
// found another localStorage.
func TestProgramNameByALink(t *testing.T) {
	exe, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	link := filepath.Join(t.TempDir(), "another-name")
	if err := os.Symlink(exe, link); err != nil {
		t.Fatal(err)
	}
	ctx := wait.Context(t)
	for _, name := range []string{exe, link} {
		cmd := exec.CommandContext(ctx, name, "-test.run=^$")
		cmd.Env = append(os.Environ(), "MYGO_E2E_PROGRAM_NAME=1")
		out, err := cmd.Output()
		if want := "program: " + filepath.Base(exe); err != nil || strings.TrimSpace(string(out)) != want {
			t.Errorf("started as %s: output %q, %v, want %q", name, out, err, want)
		}
	}
}

// TestProgramNameTheAppSet starts an app that names the program itself
// before Run, as one does to give its windows the reverse-DNS ID of its
// desktop entry: it keeps that name, by its executable or a link, so its
// windows match the entry. Run named it after the executable all the same,
// and the windows had the executable's class and app id.
func TestProgramNameTheAppSet(t *testing.T) {
	exe, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	link := filepath.Join(t.TempDir(), "another-name")
	if err := os.Symlink(exe, link); err != nil {
		t.Fatal(err)
	}
	const id = "org.example.ProgramName"
	ctx := wait.Context(t)
	for _, name := range []string{exe, link} {
		cmd := exec.CommandContext(ctx, name, "-test.run=^$")
		cmd.Env = append(os.Environ(), "MYGO_E2E_PROGRAM_NAME=1", "MYGO_E2E_PROGRAM_NAME_SET="+id)
		out, err := cmd.Output()
		if want := "program: " + id; err != nil || strings.TrimSpace(string(out)) != want {
			t.Errorf("started as %s: output %q, %v, want %q", name, out, err, want)
		}
	}
}

// TestProgramNameOfABuild starts an app the CLI built, whose executable a
// package renamed, as Nix's wrappers do to .my-app-wrapped, or runs through
// the dynamic loader: it is the program its desktop entry names, unless it
// named itself. It was the program of the file that ran, and no desktop
// entry named its windows.
func TestProgramNameOfABuild(t *testing.T) {
	ctx := wait.Context(t)
	for _, tt := range []struct{ set, want string }{
		{"", "program: my-app entry: my-app.desktop"},
		{"org.example.MyApp", "program: org.example.MyApp entry: org.example.MyApp.desktop"},
	} {
		cmd := exec.CommandContext(ctx, os.Args[0], "-test.run=^$")
		cmd.Env = append(os.Environ(), "MYGO_E2E_PROGRAM_NAME=1", "MYGO_E2E_PROGRAM_NAME_SLUG=my-app",
			"MYGO_E2E_PROGRAM_NAME_SET="+tt.set, "GIO_LAUNCHED_DESKTOP_FILE=", "BAMF_DESKTOP_FILE_HINT=")
		out, err := cmd.Output()
		if err != nil || strings.TrimSpace(string(out)) != tt.want {
			t.Errorf("named %q: output %q, %v, want %q", tt.set, out, err, tt.want)
		}
	}
}
