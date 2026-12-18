package main

import (
	"bytes"
	"errors"
	"flag"
	"io"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestInstallSkills(t *testing.T) {
	for _, mode := range []string{"current directory", "explicit directory"} {
		t.Run(mode, func(t *testing.T) {
			dir := t.TempDir()
			var args []string
			if mode == "current directory" {
				t.Chdir(dir)
			} else {
				args = []string{dir}
			}
			preserved := map[string]string{
				"main.go":                        "package main\n",
				".agents/skills/custom/SKILL.md": "custom skill",
				".agents/skills/mygo-maintenance/references/local.md": "local guidance",
				".claude/skills/custom/SKILL.md":                      "claude skill",
				".claude/settings.json":                               "{}",
			}
			// What earlier versions copied, which goes.
			copied := map[string]string{
				".agents/skills/mygo-maintenance/SKILL.md":              "old guide",
				".agents/skills/mygo-maintenance/agents/openai.yaml":    "old",
				".agents/skills/mygo-native-modules/SKILL.md":           "old guide",
				".agents/skills/mygo-native-modules/agents/openai.yaml": "old",
			}
			for _, files := range []map[string]string{preserved, copied} {
				for path, content := range files {
					full := filepath.Join(dir, filepath.FromSlash(path))
					if err := os.MkdirAll(filepath.Dir(full), 0o755); err != nil {
						t.Fatal(err)
					}
					if err := os.WriteFile(full, []byte(content), 0o644); err != nil {
						t.Fatal(err)
					}
				}
			}
			for _, phase := range []string{"install", "update", "repeat"} {
				if err := runInstallSkills(args); err != nil {
					t.Fatal(err)
				}
				for _, path := range []string{".agents/skills/mygo-skills/SKILL.md", ".agents/skills/mygo-skills/agents/openai.yaml", claudeSkill} {
					want, err := templateFS.ReadFile("template/shared/" + strings.Replace(path, ".claude/", ".agents/", 1))
					if err != nil {
						t.Fatal(err)
					}
					full := filepath.Join(dir, filepath.FromSlash(path))
					got, err := os.ReadFile(full)
					if err != nil {
						t.Fatal(err)
					}
					if !bytes.Equal(got, want) {
						t.Errorf("%s: %s differs from the bundled skill", phase, path)
					}
					if phase == "install" {
						if err := os.WriteFile(full, []byte("old skill content"), 0o644); err != nil {
							t.Fatal(err)
						}
					}
				}
				for path := range copied {
					if _, err := os.Stat(filepath.Join(dir, filepath.FromSlash(path))); !os.IsNotExist(err) {
						t.Errorf("%s: %s is still there (%v)", phase, path, err)
					}
				}
				// The emptied directory goes; one with the app's own files stays.
				if _, err := os.Stat(filepath.Join(dir, ".agents/skills/mygo-native-modules")); !os.IsNotExist(err) {
					t.Errorf("%s: the emptied mygo-native-modules is still there (%v)", phase, err)
				}
				for path, want := range preserved {
					got, err := os.ReadFile(filepath.Join(dir, filepath.FromSlash(path)))
					if err != nil || string(got) != want {
						t.Errorf("%s: %s was changed: %q, %v", phase, path, got, err)
					}
				}
			}
		})
	}
}

// mygo-automation's guide is served by mygo skills too, the same.
func TestAutomationSkillUpToDate(t *testing.T) {
	want, err := os.ReadFile("../../plugins/automation/cmd/mygo-automation/SKILL.md")
	if err != nil {
		t.Fatal(err)
	}
	got, err := skillFS.ReadFile("skills/automation/SKILL.md")
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(got, want) {
		t.Error("cmd/mygo/skills/automation/SKILL.md differs from plugins/automation/cmd/mygo-automation/SKILL.md: copy it over")
	}
}

// skills lists every guide with when to use it, and get prints one as it
// is.
func TestSkills(t *testing.T) {
	list, err := skills()
	if err != nil {
		t.Fatal(err)
	}
	var names []string
	for _, s := range list {
		names = append(names, s.name)
		if s.description == "" {
			t.Errorf("%s has no description in its front matter", s.name)
		}
	}
	if got := strings.Join(names, " "); got != "automation maintenance native-modules" {
		t.Errorf("guides %q", got)
	}
	out := captureStdout(t, func() {
		if err := runSkills(nil); err != nil {
			t.Fatal(err)
		}
	})
	for _, s := range list {
		if !strings.Contains(out, s.name+"\n  "+s.description) {
			t.Errorf("the list lacks %s:\n%s", s.name, out)
		}
	}
	out = captureStdout(t, func() {
		if err := runSkills([]string{"get", "maintenance"}); err != nil {
			t.Fatal(err)
		}
	})
	if out != string(list[1].text) {
		t.Error("get maintenance does not print its SKILL.md as it is")
	}
	for _, args := range [][]string{{"get"}, {"get", "nope"}, {"get", "a", "b"}, {"other"}, {"list", "x"}} {
		if err := runSkills(args); err == nil {
			t.Errorf("%v: expected an error", args)
		}
	}
}

func TestInstallSkillsErrors(t *testing.T) {
	if err := runInstallSkills([]string{"-h"}); !errors.Is(err, flag.ErrHelp) {
		t.Fatalf("help: %v", err)
	}
	dir := t.TempDir()
	file := filepath.Join(dir, "file")
	if err := os.WriteFile(file, nil, 0o644); err != nil {
		t.Fatal(err)
	}
	for _, args := range [][]string{{"-unknown"}, {dir, dir}, {filepath.Join(dir, "missing")}, {file}} {
		if err := runInstallSkills(args); err == nil {
			t.Errorf("%v: expected an error", args)
		}
	}
	// A file blocking the destination is an error, not a successful install.
	if err := os.WriteFile(filepath.Join(dir, ".agents"), nil, 0o644); err != nil {
		t.Fatal(err)
	}
	if err := runInstallSkills([]string{dir}); err == nil {
		t.Error("blocked destination: expected an error")
	}
	// So is one blocking .claude.
	if err := os.Remove(filepath.Join(dir, ".agents")); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, ".claude"), nil, 0o644); err != nil {
		t.Fatal(err)
	}
	if err := runInstallSkills([]string{dir}); err == nil {
		t.Error("blocked .claude: expected an error")
	}
}

// captureStdout returns what f prints.
func captureStdout(t *testing.T, f func()) string {
	t.Helper()
	r, w, err := os.Pipe()
	if err != nil {
		t.Fatal(err)
	}
	old := os.Stdout
	os.Stdout = w
	done := make(chan []byte)
	go func() {
		b, _ := io.ReadAll(r)
		done <- b
	}()
	defer func() { os.Stdout = old }()
	f()
	w.Close()
	os.Stdout = old
	return string(<-done)
}
