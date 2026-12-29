package main

import (
	"bytes"
	"crypto/ed25519"
	"encoding/base64"
	"encoding/json"
	"os"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"testing"

	"github.com/egoist/mygo/internal/update"
)

// TestNotarizeValidationScopesToDarwinTargets verifies that macos.notarize
// only requires a Developer ID signing identity when building a darwin target,
// so non-macOS builds (such as linux/amd64 or web in cross-platform CI) are
// not blocked when -sign is only supplied on macOS runners.
func TestNotarizeValidationScopesToDarwinTargets(t *testing.T) {
	if testing.Short() {
		t.Skip("compiles programs")
	}
	dir := t.TempDir()
	writeFiles(t, dir, map[string]string{
		"go.mod":  "module example.com/notaryscope\n\n" + goDirective(t) + "\n",
		"main.go": "package main\n\nfunc main() {}\n",
		"mygo.json": `{
			"name": "Notary Scope",
			"identifier": "com.example.notaryscope",
			"version": "1.0.0",
			"out": "build",
			"macos": {
				"notarize": { "keychainProfile": "notary" }
			}
		}`,
	})
	t.Setenv("GOWORK", "off")

	for _, target := range []string{"linux/amd64", "web"} {
		if err := runBuild([]string{"-platform", target, dir}); err != nil {
			t.Errorf("runBuild -platform %s failed with macos.notarize set: %v", target, err)
		}
	}

	if err := runBuild([]string{"-platform", "darwin/arm64", dir}); err == nil || !strings.Contains(err.Error(), "Developer ID signing identity") {
		t.Errorf("runBuild -platform darwin/arm64 without signing identity = %v, want Developer ID error", err)
	}

	if err := runBuild([]string{"-platform", "darwin/arm64", "-skip-notarize", "-skip-dmg", dir}); err != nil {
		t.Errorf("runBuild -platform darwin/arm64 -skip-notarize failed: %v", err)
	}
}

// TestPackageMacOSNotarization verifies that app bundle notarization runs
// before installer packaging regardless of whether a disk image is built
// (default DMG, -skip-dmg, pkg-only, or empty formats), respects
// -skip-notarize, and warns and skips cleanly off macOS.
func TestPackageMacOSNotarization(t *testing.T) {
	origHost := buildHost
	t.Cleanup(func() { buildHost = origHost })

	notary := &Notarize{KeychainProfile: "notary"}
	cases := []struct {
		name      string
		host      string
		formats   []string
		notarize  *Notarize
		opts      buildOptions
		wantSteps []string
		wantArts  []string
		wantWarns []string
	}{
		{
			name:      "default dmg notarizes app then builds dmg",
			host:      "darwin",
			notarize:  notary,
			wantSteps: []string{"notarizeApp", "dmg"},
			wantArts:  []string{"app.dmg"},
		},
		{
			name:      "skip-dmg still notarizes app",
			host:      "darwin",
			notarize:  notary,
			opts:      buildOptions{skipDMG: true},
			wantSteps: []string{"notarizeApp"},
		},
		{
			name:      "pkg-only notarizes app before pkg",
			host:      "darwin",
			formats:   []string{"pkg"},
			notarize:  notary,
			wantSteps: []string{"notarizeApp", "pkg"},
			wantArts:  []string{"app.pkg"},
		},
		{
			name:      "dmg and pkg notarizes app once before both",
			host:      "darwin",
			formats:   []string{"dmg", "pkg"},
			notarize:  notary,
			wantSteps: []string{"notarizeApp", "dmg", "pkg"},
			wantArts:  []string{"app.dmg", "app.pkg"},
		},
		{
			name:      "empty formats still notarizes app",
			host:      "darwin",
			formats:   []string{},
			notarize:  notary,
			wantSteps: []string{"notarizeApp"},
		},
		{
			name:      "skip-notarize skips app notarization",
			host:      "darwin",
			formats:   []string{"dmg", "pkg"},
			notarize:  notary,
			opts:      buildOptions{skipNotarize: true},
			wantSteps: []string{"dmg", "pkg"},
			wantArts:  []string{"app.dmg", "app.pkg"},
		},
		{
			name:      "non-darwin host warns and skips notarization and installers",
			host:      "linux",
			formats:   []string{"dmg", "pkg"},
			notarize:  notary,
			wantWarns: []string{"Skipping notarization: it needs macOS", "Skipping the disk image: it needs macOS", "Skipping the installer package: it needs macOS"},
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			buildHost = tc.host
			output := consoleOutput(t)
			c := &Config{
				Name:    "Demo",
				Version: "1.0.0",
				MacOS: MacOS{
					Formats:  tc.formats,
					Notarize: tc.notarize,
				},
			}
			var steps []string
			arts, err := packageMacOSWith(
				c, "/tmp/Demo.app", "/tmp", "arm64", tc.opts,
				func(*Notarize, string) error {
					steps = append(steps, "notarizeApp")
					return nil
				},
				func(*Config, string, string, string, buildOptions) (string, error) {
					steps = append(steps, "dmg")
					return "app.dmg", nil
				},
				func(*Config, string, string, string, buildOptions) (string, error) {
					steps = append(steps, "pkg")
					return "app.pkg", nil
				},
			)
			if err != nil {
				t.Fatalf("packageMacOSWith: %v", err)
			}
			if !slices.Equal(steps, tc.wantSteps) {
				t.Errorf("steps = %q, want %q", steps, tc.wantSteps)
			}
			if !slices.Equal(arts, tc.wantArts) {
				t.Errorf("artifacts = %q, want %q", arts, tc.wantArts)
			}
			out := output()
			for _, w := range tc.wantWarns {
				if !strings.Contains(out, w) {
					t.Errorf("output lacks warning %q:\n%s", w, out)
				}
			}
		})
	}
}

// TestBuildMacOSNotarizesWithoutDMG verifies on macOS that mygo build still
// notarizes and staples the .app bundle before creating installer packages
// (.pkg) or update archives when -skip-dmg is passed or macos.formats omits
// "dmg".
func TestBuildMacOSNotarizesWithoutDMG(t *testing.T) {
	if runtime.GOOS != "darwin" || testing.Short() {
		t.Skip("needs macOS")
	}
	pub, priv, _ := ed25519.GenerateKey(nil)
	t.Setenv("MYGO_UPDATER_PRIVATE_KEY", base64.StdEncoding.EncodeToString(priv))
	t.Setenv("GOWORK", "off")

	bin := t.TempDir()
	logPath := filepath.Join(bin, "calls.log")
	xcrunScript := `#!/bin/sh
case "$1 $2" in
"notarytool submit")
	echo "submit $(basename "$3")" >> '` + logPath + `'
	echo '{"id": "1", "status": "Accepted"}';;
"stapler staple")
	echo "staple $(basename "$3")" >> '` + logPath + `'
	if [ -d "$3" ]; then echo ticket > "$3/Contents/CodeResources"; fi;;
*) exec /usr/bin/xcrun "$@";;
esac
`
	productbuildScript := `#!/bin/sh
app=""
out=""
while [ $# -gt 0 ]; do
	if [ "$1" = "--component" ]; then
		app="$2"
		shift 3
		continue
	fi
	out="$1"
	shift
done
has_ticket=0
if [ -f "$app/Contents/CodeResources" ]; then has_ticket=1; fi
echo "productbuild $(basename "$app") ticket=$has_ticket" >> '` + logPath + `'
printf pkg > "$out"
`
	if err := os.WriteFile(filepath.Join(bin, "xcrun"), []byte(xcrunScript), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(bin, "productbuild"), []byte(productbuildScript), 0o755); err != nil {
		t.Fatal(err)
	}
	t.Setenv("PATH", bin+string(os.PathListSeparator)+os.Getenv("PATH"))

	target := "darwin-" + runtime.GOARCH
	cases := []struct {
		name      string
		formats   string
		extraArgs []string
		wantLog   string
	}{
		{
			name:      "skip-dmg",
			formats:   `["dmg"]`,
			extraArgs: []string{"-skip-dmg"},
			wantLog:   "submit Notary App.zip\nstaple Notary App.app\n",
		},
		{
			name:    "pkg-only",
			formats: `["pkg"]`,
			wantLog: "submit Notary App.zip\nstaple Notary App.app\n" +
				"productbuild Notary App.app ticket=1\n" +
				"submit notary-app-1.0.0-" + runtime.GOARCH + ".pkg\n" +
				"staple notary-app-1.0.0-" + runtime.GOARCH + ".pkg\n",
		},
		{
			name:    "no-formats",
			formats: `[]`,
			wantLog: "submit Notary App.zip\nstaple Notary App.app\n",
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			_ = os.Remove(logPath)
			dir := t.TempDir()
			writeFiles(t, dir, map[string]string{
				"go.mod":  "module example.com/notaryapp\n\n" + goDirective(t) + "\n",
				"main.go": "package main\n\nfunc main() {}\n",
				"mygo.json": `{
					"name": "Notary App",
					"identifier": "com.example.notaryapp",
					"version": "1.0.0",
					"out": "build",
					"updates": {
						"publicKey": "` + base64.StdEncoding.EncodeToString(pub) + `",
						"url": "https://example.com/updates",
						"deltas": 0
					},
					"macos": {
						"signCommand": "true %1",
						"signingIdentity": "Developer ID Application: Test (TEAMID)",
						"installerIdentity": "Developer ID Installer: Test (TEAMID)",
						"formats": ` + tc.formats + `,
						"notarize": { "keychainProfile": "notary" }
					}
				}`,
			})
			args := append([]string{"-platform", "darwin/" + runtime.GOARCH}, tc.extraArgs...)
			args = append(args, dir)
			if err := runBuild(args); err != nil {
				t.Fatal(err)
			}
			gotLog, _ := os.ReadFile(logPath)
			if string(gotLog) != tc.wantLog {
				t.Errorf("calls =\n%s\nwant\n%s", gotLog, tc.wantLog)
			}
			outDir := filepath.Join(dir, "build", target)
			if got, err := os.ReadFile(filepath.Join(outDir, "Notary App.app", "Contents", "CodeResources")); err != nil || string(got) != "ticket\n" {
				t.Errorf("app bundle lacks stapled ticket: %q, %v", got, err)
			}
			manifestData, err := os.ReadFile(filepath.Join(outDir, update.ManifestName(target)))
			if err != nil {
				t.Fatal(err)
			}
			var m update.Manifest
			if err := json.Unmarshal(manifestData, &m); err != nil {
				t.Fatal(err)
			}
			archive, err := os.ReadFile(filepath.Join(outDir, filepath.Base(m.URL)))
			if err != nil {
				t.Fatal(err)
			}
			extracted := t.TempDir()
			if err := update.ExtractArchive(bytes.NewReader(archive), extracted); err != nil {
				t.Fatal(err)
			}
			if got, err := os.ReadFile(filepath.Join(extracted, "Notary App.app", "Contents", "CodeResources")); err != nil || string(got) != "ticket\n" {
				t.Errorf("update archive lacks stapled ticket: %q, %v", got, err)
			}
		})
	}
}
