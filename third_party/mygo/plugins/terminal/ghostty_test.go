package terminal

import (
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/egoist/mygo/style"
)

func TestParseGhosttyTheme(t *testing.T) {
	th, err := ParseGhosttyTheme([]byte(`# A theme
palette = 0=#123
palette = 0b1=#aaabbbccc
palette = 0x2 = 445566
palette = 200=#ffffff
background = "#fdf6e3"
foreground=#657b83
cursor-color = cell-foreground
cursor-text = #002b36
selection-background = #eee8d5
selection-foreground = #586e75
font-family = "Iosevka"
`))
	if err != nil {
		t.Fatal(err)
	}
	want := map[string][2]style.Color{
		"palette 0":     {th.Palette[0], style.Hex("#112233")},
		"palette 1":     {th.Palette[1], style.RGB(0xaa, 0xbb, 0xcc)},
		"palette 2":     {th.Palette[2], style.Hex("#445566")},
		"background":    {th.Background, style.Hex("#fdf6e3")},
		"foreground":    {th.Foreground, style.Hex("#657b83")},
		"cursor":        {th.Cursor, {}},
		"cursor text":   {th.CursorText, style.Hex("#002b36")},
		"selection":     {th.Selection, style.Hex("#eee8d5")},
		"selected text": {th.SelectionText, style.Hex("#586e75")},
		// What the theme leaves out comes from the light theme, as its
		// background is light.
		"palette 3": {th.Palette[3], LightTheme().Palette[3]},
	}
	for name, c := range want {
		if c[0] != c[1] {
			t.Errorf("%s = %v, want %v", name, c[0], c[1])
		}
	}
	empty, err := ParseGhosttyTheme(nil)
	if err != nil || *empty != *DarkTheme() {
		t.Errorf("an empty theme is %+v, %v; want the dark theme", empty, err)
	}
	for _, bad := range []string{"background = red", "palette = 300=#000000", "palette = #000000", "background"} {
		if _, err := ParseGhosttyTheme([]byte(bad)); err == nil || !strings.Contains(err.Error(), "line 1") {
			t.Errorf("%q: err = %v", bad, err)
		}
	}
}

func TestGhosttyTheme(t *testing.T) {
	config := t.TempDir()
	t.Setenv("XDG_CONFIG_HOME", config)
	if len(ghosttyThemes) < 500 || !slices.IsSortedFunc(ghosttyThemes[:], func(a, b ghosttyTheme) int { return strings.Compare(a.name, b.name) }) {
		t.Fatalf("%d themes, sorted: want hundreds", len(ghosttyThemes))
	}
	mocha, err := GhosttyTheme("Catppuccin Mocha")
	if err != nil {
		t.Fatal(err)
	}
	if mocha.Background != style.Hex("#1e1e2e") || mocha.Foreground != style.Hex("#cdd6f4") || mocha.Palette[1] != style.Hex("#f38ba8") ||
		mocha.Cursor != style.Hex("#f5e0dc") || mocha.SelectionText != style.Hex("#1e1e2e") || !mocha.dark() {
		t.Errorf("Catppuccin Mocha is %+v", mocha)
	}
	if th, err := GhosttyTheme("catppuccin mocha"); err != nil || *th != *mocha {
		t.Errorf("names of another case: %+v, %v", th, err)
	}
	if th, _ := GhosttyTheme("Catppuccin Mocha"); th == mocha {
		t.Error("two calls returned the same theme")
	}
	for _, bad := range []string{"", "No Such Theme", "../Dracula", "."} {
		if _, err := GhosttyTheme(bad); err == nil {
			t.Errorf("%q found a theme", bad)
		}
	}

	// The user's themes come first, as in Ghostty.
	dir := filepath.Join(config, "ghostty", "themes")
	os.MkdirAll(dir, 0o755)
	os.WriteFile(filepath.Join(dir, "Mine"), []byte("background = #102030\n"), 0o644)
	os.WriteFile(filepath.Join(dir, "Dracula"), []byte("background = #010203\n"), 0o644)
	os.WriteFile(filepath.Join(dir, "Broken"), []byte("background = nope\n"), 0o644)
	for name, bg := range map[string]string{"Mine": "#102030", "Dracula": "#010203", filepath.Join(dir, "Mine"): "#102030"} {
		if th, err := GhosttyTheme(name); err != nil || th.Background != style.Hex(bg) {
			t.Errorf("%s: %+v, %v", name, th, err)
		}
	}
	if _, err := GhosttyTheme("Broken"); err == nil || !strings.Contains(err.Error(), "Broken") {
		t.Errorf("a broken theme: %v", err)
	}
	names := GhosttyThemes()
	if !slices.Contains(names, "Mine") || !slices.Contains(names, "Catppuccin Latte") || len(slices.Compact(slices.Clone(names))) != len(names) {
		t.Errorf("GhosttyThemes misses the user's or Ghostty's themes, or repeats some: %d names", len(names))
	}
	if n := len(names); n != len(ghosttyThemes)+2 {
		t.Errorf("%d names, want %d", n, len(ghosttyThemes)+2)
	}
}

func TestGhosttyThemesDirs(t *testing.T) {
	env := func(vars map[string]string) func(string) string {
		return func(k string) string { return vars[k] }
	}
	home := filepath.Join("h", "me")
	for _, c := range []struct {
		goos string
		vars map[string]string
		home string
		want []string
	}{
		{"darwin", nil, home, []string{filepath.Join(home, ".config", "ghostty", "themes")}},
		{"linux", map[string]string{"XDG_CONFIG_HOME": "x"}, home, []string{filepath.Join("x", "ghostty", "themes")}},
		{"linux", map[string]string{"LOCALAPPDATA": "l"}, home, []string{filepath.Join(home, ".config", "ghostty", "themes")}},
		{"windows", map[string]string{"LOCALAPPDATA": "l"}, home, []string{filepath.Join("l", "ghostty", "themes"), filepath.Join(home, ".config", "ghostty", "themes")}},
		{"windows", map[string]string{"LOCALAPPDATA": "l", "XDG_CONFIG_HOME": "x"}, home, []string{filepath.Join("x", "ghostty", "themes")}},
		{"windows", nil, "", nil},
	} {
		if got := ghosttyThemesDirsOn(c.goos, env(c.vars), c.home); !slices.Equal(got, c.want) {
			t.Errorf("%s %v %q: %q, want %q", c.goos, c.vars, c.home, got, c.want)
		}
	}
}
