package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/egoist/mygo/internal/nativegen"
)

// Gradle 9 refuses a project directory it can't write to: the Kotlin of a
// module in the read-only module cache builds from a writable copy in the
// host's Gradle project, a local module's from its own directory.
func TestAndroidModulesFromModuleCache(t *testing.T) {
	cached, local, project := t.TempDir(), t.TempDir(), t.TempDir()
	for _, dir := range []string{cached, local} {
		build := filepath.Join(dir, "kotlin", "build.gradle.kts")
		if err := os.MkdirAll(filepath.Dir(build), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(build, []byte("plugins {}"), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	// As Go's module cache leaves it.
	if err := os.Chmod(filepath.Join(cached, "kotlin", "build.gradle.kts"), 0o444); err != nil {
		t.Fatal(err)
	}
	if err := os.Chmod(filepath.Join(cached, "kotlin"), 0o555); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { os.Chmod(filepath.Join(cached, "kotlin"), 0o755) })

	core := &phoneModule{m: &nativegen.Module{Dir: cached, Package: "sqlite_core"}}
	app := &phoneModule{m: &nativegen.Module{Dir: local, Package: "app"}, local: true, deps: []*phoneModule{core}}
	got, err := androidModules([]*phoneModule{core, app}, project)
	if err != nil {
		t.Fatal(err)
	}
	copied := filepath.Join(project, "modules", "native-sqlite-core")
	want := "native-sqlite-core|" + filepath.ToSlash(copied) + "|," +
		"native-app|" + filepath.ToSlash(filepath.Join(local, "kotlin")) + "|native-sqlite-core"
	if got != want {
		t.Errorf("androidModules:\n got %s\nwant %s", got, want)
	}
	if b, err := os.ReadFile(filepath.Join(copied, "build.gradle.kts")); err != nil || string(b) != "plugins {}" {
		t.Errorf("the copy's build.gradle.kts: %q, %v", b, err)
	}
	for _, path := range []string{copied, filepath.Join(copied, "build.gradle.kts")} {
		if info, err := os.Stat(path); err != nil || info.Mode().Perm()&0o200 == 0 {
			t.Errorf("%s is not writable: %v", strings.TrimPrefix(path, project), err)
		}
	}
	// Built again, the copy is replaced, not refused.
	if _, err := androidModules([]*phoneModule{core}, project); err != nil {
		t.Error(err)
	}
}
