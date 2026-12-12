package main

import (
	"encoding/json"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

// A package names the Linux packages it needs in its manifest, in the
// object form only: it knows the names of the packages of each format.
func TestLinuxManifestJSON(t *testing.T) {
	for _, tc := range []struct {
		json    string
		wantErr string
		want    bool // the file names the Linux packages the package needs
	}{
		{`{"linux": {"depends": {"deb": ["gstreamer1.0-plugins-base"]}}}`, "", true},
		{`{"linux": {"recommends": {"arch": ["gst-libav: h.264 and aac"]}}}`, "", true},
		{`{"libraries": []}`, "", false},
		{`{"linux": {"depends": ["gstreamer1.0-plugins-base"]}}`, "linux.depends", false},
		{`{"linux": {"recommends": ["gstreamer1.0-libav"]}}`, "linux.recommends", false},
		{`{"linux": {"depends": {"unknown": ["foo"]}}}`, "linux.depends", false},
		{`{"linux": {"depends": {"deb": "gstreamer1.0-plugins-base"}}}`, "linux.depends", false},
	} {
		dir := t.TempDir()
		path := filepath.Join(dir, pluginFile)
		if err := os.WriteFile(path, []byte(tc.json), 0o644); err != nil {
			t.Fatal(err)
		}
		m, err := readLinuxManifest(path)
		if tc.wantErr == "" {
			if err != nil {
				t.Errorf("%s: %v", tc.json, err)
			} else if (m != nil) != tc.want {
				t.Errorf("%s: %v, want a manifest: %v", tc.json, m, tc.want)
			}
			continue
		}
		if err == nil || !strings.Contains(err.Error(), tc.wantErr) {
			t.Errorf("%s: %v, want an error naming %s", tc.json, err, tc.wantErr)
		}
	}
}

// The packages of an app's packages are merged with its own: what it
// depends on is not recommended too, and none is named twice.
func TestMergeLinuxPackages(t *testing.T) {
	manifests := []linuxManifest{
		{
			Depends:    linuxDepends{Deb: []string{"gst-base", "gst-good"}, RPM: []string{"gst-base"}, Arch: []string{"gst-base"}},
			Recommends: linuxDepends{Deb: []string{"gst-libav"}, RPM: []string{"gst-libav"}, Arch: []string{"gst-libav: h.264"}},
		},
		{
			Depends:    linuxDepends{Deb: []string{"gst-base"}},
			Recommends: linuxDepends{Deb: []string{"gst-libav", "gst-bad"}, Arch: []string{"gst-libav: h.264"}},
		},
	}
	for _, tc := range []struct {
		format                linuxFormat
		own                   []string
		defaults              []string
		wantDepends, wantRecs []string
	}{
		{formatDeb, []string{"gtk3"}, []string{"libsecret-1-0"}, []string{"gtk3", "gst-base", "gst-good"}, []string{"gst-libav", "gst-bad", "libsecret-1-0"}},
		{formatRPM, []string{"libgtk-3.so.0"}, []string{"libsecret-1.so.0"}, []string{"libgtk-3.so.0", "gst-base"}, []string{"gst-libav", "libsecret-1.so.0"}},
		// What the app depends on is not recommended too, and the reason of
		// an Arch Linux recommend does not make it another package.
		{formatArch, []string{"gtk3", "gst-libav"}, []string{"libsecret: secrets"}, []string{"gtk3", "gst-libav", "gst-base"}, []string{"libsecret: secrets"}},
	} {
		got := mergeLinuxPackages(tc.format, tc.own, manifests, tc.defaults)
		if !slices.Equal(got.depends, tc.wantDepends) {
			t.Errorf("%s: depends %q, want %q", tc.format, got.depends, tc.wantDepends)
		}
		if !slices.Equal(got.recommends, tc.wantRecs) {
			t.Errorf("%s: recommends %q, want %q", tc.format, got.recommends, tc.wantRecs)
		}
	}
}

// A package is recommended once, whatever the reason it is recommended for.
func TestMergeLinuxRecommends(t *testing.T) {
	manifests := []linuxManifest{{Recommends: linuxDepends{Arch: []string{"gst-libav: h.264", "gst-libav: aac", "libsecret: a keyring"}}}}
	got := mergeLinuxPackages(formatArch, []string{"gtk3"}, manifests, []string{"libsecret: store secrets in the system keyring"})
	if !slices.Equal(got.recommends, []string{"gst-libav: h.264", "libsecret: a keyring"}) {
		t.Errorf("recommends %q", got.recommends)
	}
}

// The packages of the framework that need Linux packages name them in their
// manifests.
func TestLinuxManifestsOfPackages(t *testing.T) {
	repo, err := filepath.Abs("../..")
	if err != nil {
		t.Fatal(err)
	}
	for _, tc := range []struct {
		dir                    string
		wantDeb, wantRPM, want []string
	}{
		{"ui/video", []string{"gstreamer1.0-plugins-base", "gstreamer1.0-plugins-good"}, []string{"gstreamer1-plugins-base", "gstreamer1-plugins-good"}, []string{"gst-plugins-base", "gst-plugins-good"}},
		{"plugins/render", []string{"gstreamer1.0-plugins-base", "gstreamer1.0-plugins-good"}, []string{"gstreamer1-plugins-base", "gstreamer1-plugins-good"}, []string{"gst-plugins-base", "gst-plugins-good"}},
	} {
		m, err := readLinuxManifest(filepath.Join(repo, filepath.FromSlash(tc.dir), pluginFile))
		if err != nil {
			t.Errorf("%s: %v", tc.dir, err)
			continue
		}
		if m == nil {
			t.Errorf("%s: no manifest", tc.dir)
			continue
		}
		deb, _ := m.packages(formatDeb)
		rpm, _ := m.packages(formatRPM)
		arch, _ := m.packages(formatArch)
		if !slices.Equal(deb, tc.wantDeb) || !slices.Equal(rpm, tc.wantRPM) || !slices.Equal(arch, tc.want) {
			t.Errorf("%s: depends %q, %q, %q; want %q, %q, %q", tc.dir, deb, rpm, arch, tc.wantDeb, tc.wantRPM, tc.want)
		}
		if _, recommends := m.packages(formatArch); len(recommends) == 0 {
			t.Errorf("%s: no recommends", tc.dir)
		}
	}
}

// TestLinuxManifestPackages packages an app that imports a package which
// names the Linux packages it needs in its manifest: its packages depend on
// them and recommend what it recommends.
func TestLinuxManifestPackages(t *testing.T) {
	root := t.TempDir()
	for name, data := range map[string]string{
		"go.mod":               "module fixture\n\ngo " + goVersion() + "\n",
		"main.go":              "package main\n\nimport _ \"fixture/gst\"\n\nfunc main() {}\n",
		"gst/gst.go":           "package gst\n",
		"mygo.json":            `{"name": "Fixture", "version": "1.0.0", "linux": {"webview": false}}`,
		"gst/mygo-plugin.json": `{"linux": {"depends": {"deb": ["gst-base"], "rpm": ["gst-base"], "arch": ["gst-base"]}, "recommends": {"deb": ["gst-libav"], "rpm": ["gst-libav"], "arch": ["gst-libav: h.264"]}}}`,
	} {
		path := filepath.Join(root, filepath.FromSlash(name))
		if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, []byte(data), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	t.Setenv("GOWORK", "off")
	t.Setenv("GOPROXY", "off")
	t.Setenv("GOFLAGS", "-mod=mod")
	c, err := loadConfig(root)
	if err != nil {
		t.Fatal(err)
	}
	stage := t.TempDir()
	if err := os.WriteFile(filepath.Join(stage, "fixture"), []byte("app"), 0o755); err != nil {
		t.Fatal(err)
	}
	if _, err := writeLinuxDesktop(c, stage, "fixture"); err != nil {
		t.Fatal(err)
	}
	installed, err := entryNames(stage)
	if err != nil {
		t.Fatal(err)
	}
	written, err := writeLinuxPackages(c, stage, "linux-amd64", "amd64", installed)
	if err != nil {
		t.Fatal(err)
	}
	var deb, rpm string
	for _, w := range written {
		switch {
		case strings.HasSuffix(w, ".deb"):
			deb = w
		case strings.HasSuffix(w, ".rpm"):
			rpm = w
		}
	}
	if deb == "" {
		t.Fatalf("no Debian package in %q", written)
	}
	control := debMember(t, deb, "control.tar.gz")["control"]
	if !strings.Contains(control, "\nDepends: libgtk-4-1 (>= 4.14), gst-base\n") {
		t.Errorf("the package does not depend on the packages of the app's packages:\n%s", control)
	}
	if !strings.Contains(control, "\nRecommends: gst-libav, libsecret-1-0, libayatana-appindicator3-1\n") {
		t.Errorf("the package does not recommend them:\n%s", control)
	}
	pkgbuild, err := os.ReadFile(filepath.Join(stage, pkgbuildName))
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(pkgbuild), "\ndepends=('gtk4>=1:4.14' 'gst-base')\n") {
		t.Errorf("the PKGBUILD does not depend on them:\n%s", pkgbuild)
	}
	if !strings.Contains(string(pkgbuild), "\noptdepends=('gst-libav: h.264' 'libsecret: store secrets in the system keyring' 'libayatana-appindicator: show a tray icon')\n") {
		t.Errorf("the PKGBUILD does not recommend them:\n%s", pkgbuild)
	}
	if tool, err := exec.LookPath("rpm"); err == nil {
		out := rpmQuery(t, tool, rpm, "-qp", "--requires")
		if !strings.Contains(out, "gst-base") {
			t.Errorf("the RPM does not require them:\n%s", out)
		}
		out = rpmQuery(t, tool, rpm, "-qp", "--recommends")
		if !strings.Contains(out, "gst-libav") || !strings.Contains(out, "libsecret-1.so.0()(64bit)") {
			t.Errorf("the RPM does not recommend them:\n%s", out)
		}
	}
}

// A manifest is read as the packages of each format, and nothing else.
func TestReadLinuxManifest(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, pluginFile)
	if err := os.WriteFile(path, []byte(`{"linux": {"recommends": {"arch": ["gst-libav: h.264 and aac"]}}}`), 0o644); err != nil {
		t.Fatal(err)
	}
	m, err := readLinuxManifest(path)
	if err != nil {
		t.Fatal(err)
	}
	if m == nil {
		t.Fatal("no manifest")
	}
	_, recommends := m.packages(formatArch)
	if !slices.Equal(recommends, []string{"gst-libav: h.264 and aac"}) {
		t.Errorf("recommends %q", recommends)
	}
	// A file without a linux key says nothing.
	if err := os.WriteFile(path, []byte(`{"libraries": []}`), 0o644); err != nil {
		t.Fatal(err)
	}
	if m, err := readLinuxManifest(path); err != nil || m != nil {
		t.Errorf("%v, %v; want no manifest", m, err)
	}
	// A file that is not JSON is an error.
	if err := os.WriteFile(path, []byte(`{`), 0o644); err != nil {
		t.Fatal(err)
	}
	if _, err := readLinuxManifest(path); err == nil {
		t.Error("no error for a broken manifest")
	}
	// A file that is not there says nothing.
	if m, err := readLinuxManifest(filepath.Join(dir, "nothing.json")); err != nil || m != nil {
		t.Errorf("%v, %v; want no manifest", m, err)
	}
}

// The JSON of a manifest is read as it is written.
func TestLinuxManifestUnmarshal(t *testing.T) {
	var f struct {
		Linux *linuxManifest `json:"linux"`
	}
	if err := json.Unmarshal([]byte(`{"linux": {"depends": {"deb": ["a"]}}}`), &f); err != nil {
		t.Fatal(err)
	}
	if f.Linux == nil || !slices.Equal(f.Linux.Depends.Deb, []string{"a"}) {
		t.Errorf("%+v", f.Linux)
	}
}
