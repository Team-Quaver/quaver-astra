//go:build linux && !android && (amd64 || arm64 || loong64)

package text

import (
	"fmt"
	"hash/fnv"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"testing"

	"golang.org/x/image/font/gofont/gomono"
	"golang.org/x/image/font/gofont/goregular"

	"github.com/egoist/mygo/internal/wait"
)

// A process reads the platform's fonts once, in the environment of its
// first System. ResetForTest lets a test read them again after changing
// XDG_CONFIG_HOME: Shared starts over, and fontconfig's configuration is
// loaded again, so that the fonts and metrics are those of a process that
// started in the new environment.
func TestResetForTestReadsFontsAgain(t *testing.T) {
	if err := pangoLoaded(); err != nil {
		t.Skipf("no Pango: %v", err)
	}
	// Fontconfig reads user configuration from XDG_CONFIG_HOME; keep a
	// FONTCONFIG_FILE of the machine out of the test, and read the
	// machine's own configuration again once it ends.
	t.Cleanup(func() {
		if err := ResetForTest(); err != nil {
			t.Errorf("reading the machine's fonts again: %v", err)
		}
	})
	unsetenv(t, "FONTCONFIG_FILE")
	withGo := goFontConfig(t)
	without := t.TempDir()

	clean := cleanProcessFontSignature(t, without)

	// A process that started with the Go fonts: the family is there, and
	// its text draws otherwise than in the empty configuration.
	t.Setenv("XDG_CONFIG_HOME", withGo)
	if err := ResetForTest(); err != nil {
		t.Fatal(err)
	}
	if !hasFontFamily(New().FontFamilies(), "Go") {
		t.Fatal("the Go fonts configured under XDG_CONFIG_HOME are not found")
	}
	if !hasFontFamily(Shared().FontFamilies(), "Go") {
		t.Fatal("Shared does not read the Go fonts configured under XDG_CONFIG_HOME")
	}
	if got := fontSignature(New()); got == clean {
		t.Fatal("the Go fonts and the empty configuration draw the same; the test cannot tell a reset apart")
	}

	// Each round points XDG_CONFIG_HOME at the empty directory, resets, and
	// checks that a System made afterwards draws as one of a process that
	// started there, then returns to the Go fonts: resets repeat.
	for round := range 3 {
		t.Setenv("XDG_CONFIG_HOME", without)
		if err := ResetForTest(); err != nil {
			t.Fatalf("round %d: %v", round, err)
		}
		if hasFontFamily(New().FontFamilies(), "Go") {
			t.Errorf("round %d: the Go fonts remain after reset to an empty configuration", round)
		}
		if hasFontFamily(Shared().FontFamilies(), "Go") {
			t.Errorf("round %d: Shared keeps the Go fonts after reset to an empty configuration", round)
		}
		if got := fontSignature(New()); got != clean {
			t.Errorf("round %d: the fonts and layout after reset differ from a clean process's\n got:\n%s\nwant:\n%s", round, got, clean)
		}

		t.Setenv("XDG_CONFIG_HOME", withGo)
		if err := ResetForTest(); err != nil {
			t.Fatalf("round %d: %v", round, err)
		}
		if !hasFontFamily(New().FontFamilies(), "Go") {
			t.Errorf("round %d: the Go fonts are missing after reset back to their configuration", round)
		}
	}

	// A System made before the reset, as a Tester's is left for the next
	// test, reads the fonts again when it is reused rather than drawing
	// the old ones.
	t.Setenv("XDG_CONFIG_HOME", withGo)
	if err := ResetForTest(); err != nil {
		t.Fatal(err)
	}
	reused := New()
	if got := fontSignature(reused); got == clean {
		t.Fatal("the System under the Go fonts draws as a clean empty-configuration process")
	}
	t.Setenv("XDG_CONFIG_HOME", without)
	if err := ResetForTest(); err != nil {
		t.Fatal(err)
	}
	reused.Reuse()
	if got := fontSignature(reused); got != clean {
		t.Errorf("a reused System after reset differs from a clean process's\n got:\n%s\nwant:\n%s", got, clean)
	}
}

// ResetForTest replaces Shared, and the old Shared's Pango font map and
// the thread fontconfig starts for it must be released once no window
// holds the old system (#1902).
func TestResetForTestReleasesOldShared(t *testing.T) {
	if err := pangoLoaded(); err != nil {
		t.Skipf("no Pango: %v", err)
	}
	use := func() {
		l := Shared().Layout(Params{Text: "Hello, world", Style: Style{Size: 13}})
		_ = l
	}
	use()
	if _, ok := Shared().eng.(*pangoEngine); !ok {
		t.Skipf("the engine is a %T, not Pango", Shared().eng)
	}
	settled := func() int {
		runtime.GC()
		return threads(t)
	}
	before := settled()
	for range 20 {
		if err := ResetForTest(); err != nil {
			t.Fatal(err)
		}
		use()
	}
	wait.Until(t, "the old Shared's font map ending", func() bool {
		return settled() <= before+5
	})
	t.Logf("%d threads before, %d after 20 resets", before, threads(t))
}

// ResetForTest keeps fonts registered with RegisterAppFont usable in Shared,
// in Systems New makes afterwards, and in Systems reused from before it.
func TestResetForTestKeepsAppFonts(t *testing.T) {
	if err := pangoLoaded(); err != nil {
		t.Skipf("no Pango: %v", err)
	}
	t.Cleanup(func() {
		if err := ResetForTest(); err != nil {
			t.Errorf("reading the machine's fonts again: %v", err)
		}
	})
	unsetenv(t, "FONTCONFIG_FILE")

	const family = "MyGo Reset App Font"
	if err := RegisterAppFont(gomono.TTF, family); err != nil {
		t.Fatal(err)
	}
	reused := New()
	if !hasFontFamily(reused.FontFamilies(), family) {
		t.Fatalf("reused System lacks %q before reset", family)
	}

	t.Setenv("XDG_CONFIG_HOME", t.TempDir())
	if err := ResetForTest(); err != nil {
		t.Fatal(err)
	}
	reused.Reuse()

	monospaced := func(s *System) bool {
		width := func(text string) float32 {
			return s.Layout(Params{Text: text, Style: Style{Size: 20, Family: family}}).Lines[0].Width
		}
		i, m := width("iiiiiiii"), width("mmmmmmmm")
		return i > m-0.5 && i < m+0.5
	}
	for name, s := range map[string]*System{"Shared": Shared(), "New": New(), "Reused": reused} {
		if !hasFontFamily(s.FontFamilies(), family) {
			t.Errorf("%s: missing %q after ResetForTest", name, family)
		}
		if !monospaced(s) {
			t.Errorf("%s: %q does not shape as registered Go Mono after ResetForTest", name, family)
		}
	}
}

// TestFontEnvironmentHelper is the clean process TestResetForTestReadsFontsAgain
// compares with: with MYGO_TEXT_FONT_RESET_HELPER=1, it prints the fonts and layouts
// of a process that has just started, in the environment it was given.
func TestFontEnvironmentHelper(t *testing.T) {
	if os.Getenv("MYGO_TEXT_FONT_RESET_HELPER") != "1" {
		t.Skip("a helper process for TestResetForTestReadsFontsAgain")
	}
	fmt.Printf("font-signature:\n%sfont-signature-end\n", fontSignature(newSystem()))
}

// goFontConfig returns a directory to use as XDG_CONFIG_HOME whose
// fontconfig configuration adds the Go fonts and gives them a family name
// no system has, so that text in it draws differently from a process
// without that configuration.
func goFontConfig(t *testing.T) string {
	t.Helper()
	dir := t.TempDir()
	fonts := filepath.Join(dir, "fonts")
	if err := os.MkdirAll(fonts, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(fonts, "Go-Regular.ttf"), goregular.TTF, 0o644); err != nil {
		t.Fatal(err)
	}
	conf := filepath.Join(dir, "fontconfig")
	if err := os.MkdirAll(conf, 0o755); err != nil {
		t.Fatal(err)
	}
	xml := fmt.Sprintf(`<?xml version="1.0"?><!DOCTYPE fontconfig SYSTEM "fonts.dtd"><fontconfig>`+
		`<dir>%s</dir>`+
		`<match target="pattern"><test name="family"><string>MyGo Reset Test Font</string></test>`+
		`<edit name="family" mode="assign" binding="strong"><string>Go</string></edit></match>`+
		`</fontconfig>`, fonts)
	if err := os.WriteFile(filepath.Join(conf, "fonts.conf"), []byte(xml), 0o644); err != nil {
		t.Fatal(err)
	}
	return dir
}

// cleanProcessFontSignature returns what a process that starts with
// XDG_CONFIG_HOME set to xdg prints (TestFontEnvironmentHelper).
func cleanProcessFontSignature(t *testing.T, xdg string) string {
	t.Helper()
	cmd := exec.Command(os.Args[0], "-test.run=^TestFontEnvironmentHelper$", "-test.v=false")
	var env []string
	for _, kv := range os.Environ() {
		key, _, _ := strings.Cut(kv, "=")
		switch key {
		case "XDG_CONFIG_HOME", "FONTCONFIG_FILE", "MYGO_TEXT_FONT_RESET_HELPER":
			continue
		}
		env = append(env, kv)
	}
	cmd.Env = append(env, "XDG_CONFIG_HOME="+xdg, "MYGO_TEXT_FONT_RESET_HELPER=1")
	raw, err := cmd.CombinedOutput()
	if err != nil {
		t.Fatalf("the clean process failed: %v\n%s", err, raw)
	}
	const (
		start = "font-signature:\n"
		end   = "font-signature-end\n"
	)
	out := string(raw)
	i := strings.Index(out, start)
	if i < 0 {
		t.Fatalf("the clean process printed no font signature:\n%s", out)
	}
	i += len(start)
	j := strings.Index(out[i:], end)
	if j < 0 {
		t.Fatalf("the clean process left its font signature open:\n%s", out)
	}
	return out[i : i+j]
}

// fontSignature summarizes the fonts a System finds and how a few styles
// draw in them, for comparing two processes. The app's fonts
// (RegisterAppFont) are left out: a test that ran before this one may
// have registered some, while the clean process has none.
func fontSignature(s *System) string {
	appFonts.mu.Lock()
	app := make(map[string]bool, len(appFonts.fonts))
	for _, f := range appFonts.fonts {
		app[f.family] = true
	}
	appFonts.mu.Unlock()
	families := s.FontFamilies()
	kept := make([]FontFamily, 0, len(families))
	for _, f := range families {
		if !app[f.Name] {
			kept = append(kept, f)
		}
	}
	families = kept
	var b strings.Builder
	h := fnv.New64a()
	for _, f := range families {
		fmt.Fprintf(h, "%s\x00%t\x00", f.Name, f.Monospaced)
	}
	fmt.Fprintf(&b, "families=%d %016x\n", len(families), h.Sum64())
	for _, style := range []Style{
		{Size: 13},
		{Family: "sans-serif", Size: 13},
		{Family: "serif", Size: 13},
		{Family: "monospace", Size: 13},
		{Family: "MyGo Reset Test Font", Size: 13},
		{Family: "Go", Size: 13},
	} {
		ascent, descent, lineHeight := s.Metrics(style)
		l := s.Layout(Params{Text: "Hello, world — 你好", Style: style})
		fmt.Fprintf(&b, "%q|%.3f|%.3f|%.3f|%.3f|%.3f|%d\n", style.Family, ascent, descent, lineHeight, l.Width, l.Height, len(l.Lines))
	}
	return b.String()
}

func hasFontFamily(families []FontFamily, name string) bool {
	for _, f := range families {
		if f.Name == name {
			return true
		}
	}
	return false
}

// unsetenv unsets key for a test, and puts it back after.
func unsetenv(t *testing.T, key string) {
	t.Helper()
	old, ok := os.LookupEnv(key)
	if err := os.Unsetenv(key); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if ok {
			os.Setenv(key, old)
		} else {
			os.Unsetenv(key)
		}
	})
}
