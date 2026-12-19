package main

import (
	"bytes"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// TestMigrateUI lists without -write, writes with it, and finds nothing
// more to migrate the second time.
func TestMigrateUI(t *testing.T) {
	dir := t.TempDir()
	const old = `package main

import "github.com/egoist/mygo/ui"

func view(c *ui.Context) {
	ui.Column(c).Padding(16).Gap(8).Children(func() {
		if ui.Button(c, "Quit").Clicked() {
			quit()
		}
	})
}

func quit() {}
`
	path := filepath.Join(dir, "main.go")
	if err := os.WriteFile(path, []byte(old), 0o600); err != nil {
		t.Fatal(err)
	}
	// The filesystem's own mode: some can't keep every Unix bit asked for.
	before, err := os.Stat(path)
	if err != nil {
		t.Fatal(err)
	}
	// Not the app's: dependencies, a hidden directory (a worktree an agent
	// keeps in .claude) and another module. Invalid Go in them is not read.
	for _, sub := range []string{"node_modules/x", ".claude/worktrees/x", "tools/gen"} {
		if err := os.MkdirAll(filepath.Join(dir, sub), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(dir, sub, "x.go"), []byte(old), 0o644); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(dir, sub, "invalid.go"), []byte("invalid Go"), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	if err := os.WriteFile(filepath.Join(dir, "tools", "gen", "go.mod"), []byte("module gen\n"), 0o644); err != nil {
		t.Fatal(err)
	}

	var out bytes.Buffer
	if err := migrateUI([]string{dir}, &out); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(out.String(), "would migrate "+path) || !strings.Contains(out.String(), "run again with -write") {
		t.Fatalf("dry run said:\n%s", out.String())
	}
	for _, sub := range []string{"node_modules", ".claude", "gen"} {
		if strings.Contains(out.String(), sub) {
			t.Fatalf("migrated %s:\n%s", sub, out.String())
		}
	}
	if got, _ := os.ReadFile(path); string(got) != old {
		t.Fatalf("the dry run wrote:\n%s", got)
	}

	out.Reset()
	if err := migrateUI([]string{"-write", dir}, &out); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(out.String(), "migrated "+path) {
		t.Fatalf("-write said:\n%s", out.String())
	}
	got, _ := os.ReadFile(path)
	if info, err := os.Stat(path); err != nil {
		t.Fatal(err)
	} else if info.Mode().Perm() != before.Mode().Perm() {
		t.Errorf("-write changed the file's mode: %03o to %03o", before.Mode().Perm(), info.Mode().Perm())
	}
	for _, want := range []string{
		"func view() {",
		"ui.Column().Style(s.Padding(16), s.Gap(8)).Children(func() {",
		`ui.Button("Quit").OnClick(func() {`,
		`"github.com/egoist/mygo/style"`,
	} {
		if !strings.Contains(string(got), want) {
			t.Errorf("missing %s in:\n%s", want, got)
		}
	}

	out.Reset()
	if err := migrateUI([]string{"-write", dir}, &out); err != nil {
		t.Fatal(err)
	}
	if strings.TrimSpace(out.String()) != "nothing to migrate" {
		t.Fatalf("the second run said:\n%s", out.String())
	}
}

// A package's component is known by its import path and result type.
// Other packages and a variable shadowing the import keep their methods.
func TestMigrateUIImportedComponent(t *testing.T) {
	dir := testModule(t, map[string]string{
		"internal/components/text.go": `package widgets

import native "github.com/egoist/mygo/ui"

func Muted(c *native.Context, text string) native.Element { return native.Text(c, text) }
type Report struct{}
func (Report) FontSize(int) Report { return Report{} }
func (Report) Title(c *native.Context) native.Element { return native.Text(c, "title") }
func Title() Report { return Report{} }
`,
		"internal/report/report.go": `package report

type Report struct{}
func Muted(string) Report { return Report{} }
func (Report) FontSize(int) Report { return Report{} }
`,
		"internal/pane.go": `package app

import (
	w "example.com/app/internal/components"
	"example.com/app/internal/report"
	"github.com/egoist/mygo/ui"
)

func pane(c *ui.Context) {
	w.Muted(c, "Offline").FontSize(12)
	w.Muted(c.Key("id"), "Busy").Fill()
	w.Title().FontSize(12)
	report.Muted("title").FontSize(12)
}
func other(w interface{ Muted(string) report.Report }) {
	w.Muted("other").FontSize(12)
}
`,
		"internal/status.go": `package app

import (
	"example.com/app/internal/components"
	"github.com/egoist/mygo/ui"
)

func status(c *ui.Context) {
	widgets.Muted(c, "Ready").FontSize(11)
	b := widgets.Muted(c, "Click")
	if b.Clicked() {
		println("clicked")
	}
}
`,
	})
	var out bytes.Buffer
	sub := filepath.Join(dir, "internal")
	if err := migrateUI([]string{"-write", sub}, &out); err != nil {
		t.Fatal(err)
	}
	for file, wants := range map[string][]string{
		"pane.go": {
			`w.Muted("Offline").Style(s.FontSize(12))`,
			`w.Muted("Busy").Key("id").Style(s.Width(s.Fill), s.Height(s.Fill))`,
			`w.Title().FontSize(12)`, `report.Muted("title").FontSize(12)`, `w.Muted("other").FontSize(12)`,
		},
		"status.go": {`widgets.Muted("Ready").Style(s.FontSize(11))`, "b.OnClick(func() {"},
	} {
		got, err := os.ReadFile(filepath.Join(sub, file))
		if err != nil {
			t.Fatal(err)
		}
		for _, want := range wants {
			if !strings.Contains(string(got), want) {
				t.Errorf("missing %s in:\n%s", want, got)
			}
		}
	}
	out.Reset()
	if err := migrateUI([]string{sub}, &out); err != nil || strings.TrimSpace(out.String()) != "nothing to migrate" {
		t.Fatalf("second pass: %v, %s", err, out.String())
	}
}
