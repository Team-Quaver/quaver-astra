package main

import (
	"maps"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"testing"
)

func TestMacOSExtensionsConfig(t *testing.T) {
	for config, want := range map[string]string{
		`{"macos": {"extensions": [{"path": "build/ShareExtension"}]}}`:                                           "not an app extension or a system extension",
		`{"macos": {"extensions": [{"path": ""}]}}`:                                                               "not an app extension",
		`{"macos": {"extensions": [{"path": "build/Filter.dext"}]}}`:                                              "not an app extension",
		`{"macos": {"extensions": [{"path": "a/F.systemextension"}, {"path": "b/F.systemextension/"}]}}`:          "which Contents/Library/SystemExtensions holds one of",
		`{"macos": {"extensions": [{"path": "a/Share.appex"}, {"path": "b/Share.appex"}]}}`:                       "another extension is Share.appex",
		`{"macos": {"extensions": [{"path": "Share.appex"}, {"path": "Action.appex"}, {"path": "Share.appex"}]}}`: "extensions[2]",
	} {
		dir := t.TempDir()
		writeBytes(t, filepath.Join(dir, jsonConfig), []byte(config))
		if _, err := loadConfig(dir); err == nil || !strings.Contains(err.Error(), want) {
			t.Errorf("%s: %v", config, err)
		}
	}
	dir := t.TempDir()
	writeBytes(t, filepath.Join(dir, jsonConfig), []byte(`{"identifier": "com.example.app", "macos": {"extensions": [{"path": "build/Share.appex/"}, {"path": "build/Filter.systemextension"}]}}`))
	c, err := loadConfig(dir)
	if err != nil {
		t.Fatal(err)
	}
	if len(c.MacOS.Extensions) != 2 || c.MacOS.Extensions[0].Path != "build/Share.appex/" || c.MacOS.Extensions[1].Path != "build/Filter.systemextension" {
		t.Errorf("%+v", c.MacOS.Extensions)
	}
}

// macOSExtensionProject writes a project whose app, com.example.app,
// carries build/Share.appex, of the identifier id, and returns its
// configuration and an executable for writeBundle.
func macOSExtensionProject(t *testing.T, id string) (c *Config, bin string) {
	t.Helper()
	return macOSExtensionsProject(t, map[string]string{"build/Share.appex": id})
}

// macOSExtensionsProject writes a project whose app, com.example.app,
// carries the extensions of exts, their paths mapped to their identifiers,
// each with an executable named after it, and returns its configuration
// and an executable for writeBundle.
func macOSExtensionsProject(t *testing.T, exts map[string]string) (c *Config, bin string) {
	t.Helper()
	dir := t.TempDir()
	files := map[string]string{"app": "executable"}
	var list []string
	for _, path := range slices.Sorted(maps.Keys(exts)) {
		name := strings.TrimSuffix(filepath.Base(path), filepath.Ext(path))
		files[path+"/Contents/Info.plist"] = string(infoPlist(&Config{Name: name, Identifier: exts[path]}, name, "", ""))
		files[path+"/Contents/MacOS/"+name] = "extension"
		list = append(list, `{"path": "`+path+`"}`)
	}
	files[jsonConfig] = `{"name": "App", "identifier": "com.example.app", "macos": {"extensions": [` + strings.Join(list, ", ") + `]}}`
	writeFiles(t, dir, files)
	for path := range exts {
		name := strings.TrimSuffix(filepath.Base(path), filepath.Ext(path))
		if err := os.Chmod(filepath.Join(dir, filepath.FromSlash(path), "Contents", "MacOS", name), 0o755); err != nil {
			t.Fatal(err)
		}
	}
	c, err := loadConfig(dir)
	if err != nil {
		t.Fatal(err)
	}
	return c, filepath.Join(dir, "app")
}

// The app bundle carries a system extension in
// Contents/Library/SystemExtensions, where macOS activates one from, and an
// app extension beside it in Contents/PlugIns; the development app carries
// neither.
func TestMacOSSystemExtensionsBundle(t *testing.T) {
	c, bin := macOSExtensionsProject(t, map[string]string{
		"build/Share.appex":                            "com.example.app.share",
		"build/com.example.app.filter.systemextension": "com.example.app.filter",
	})
	writeBytes(t, c.path("build/com.example.app.filter.systemextension/Contents/embedded.provisionprofile"), []byte("profile"))
	app, err := writeBundle(c, t.TempDir(), bin, nil, nil, nil)
	if err != nil {
		t.Fatal(err)
	}
	ext := filepath.Join(app, "Contents", "Library", "SystemExtensions", "com.example.app.filter.systemextension")
	if data, err := os.ReadFile(filepath.Join(ext, "Contents", "Info.plist")); err != nil || !strings.Contains(string(data), "<string>com.example.app.filter</string>") {
		t.Errorf("the system extension's Info.plist: %s, %v", data, err)
	}
	if data, err := os.ReadFile(filepath.Join(ext, "Contents", "embedded.provisionprofile")); err != nil || string(data) != "profile" {
		t.Errorf("the system extension's profile: %q, %v", data, err)
	}
	if info, err := os.Stat(filepath.Join(ext, "Contents", "MacOS", "com.example.app.filter")); err != nil || runtime.GOOS != "windows" && info.Mode().Perm()&0o100 == 0 {
		t.Errorf("the system extension's executable: %v, %v", info, err)
	}
	if entries, err := os.ReadDir(filepath.Join(app, "Contents", "PlugIns")); err != nil || len(entries) != 1 || entries[0].Name() != "Share.appex" {
		t.Errorf("PlugIns holds %v, %v", entries, err)
	}

	writeBytes(t, bin, []byte("executable"))
	dev, err := writeBundle(devConfig(c), t.TempDir(), bin, nil, nil, nil)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(filepath.Join(dev, "Contents", "Library")); !os.IsNotExist(err) {
		t.Errorf("the development app carries the system extensions: %v", err)
	}

	for _, id := range []string{"com.example.filter", "com.example.app"} {
		c, bin := macOSExtensionsProject(t, map[string]string{"build/Filter.systemextension": id})
		if _, err := writeBundle(c, t.TempDir(), bin, nil, nil, nil); err == nil || !strings.Contains(err.Error(), "does not start with com.example.app.") {
			t.Errorf("%q: %v", id, err)
		}
	}
	c, bin = macOSExtensionsProject(t, map[string]string{"build/Filter.systemextension": "com.example.app.filter"})
	if err := os.RemoveAll(c.path("build")); err != nil {
		t.Fatal(err)
	}
	if _, err := writeBundle(c, t.TempDir(), bin, nil, nil, nil); err == nil || !strings.Contains(err.Error(), "macos.extensions[0]: build/Filter.systemextension is not a built system extension") {
		t.Errorf("no system extension: %v", err)
	}
}

// The app bundle carries the extension in Contents/PlugIns, as it was
// built; the development app carries none.
func TestMacOSExtensionsBundle(t *testing.T) {
	c, bin := macOSExtensionProject(t, "com.example.app.share")
	app, err := writeBundle(c, t.TempDir(), bin, nil, nil, nil)
	if err != nil {
		t.Fatal(err)
	}
	ext := filepath.Join(app, "Contents", "PlugIns", "Share.appex")
	if data, err := os.ReadFile(filepath.Join(ext, "Contents", "Info.plist")); err != nil || !strings.Contains(string(data), "<string>com.example.app.share</string>") {
		t.Errorf("the extension's Info.plist: %s, %v", data, err)
	}
	// Windows keeps no executable bit, which only a Mac's build needs kept.
	if info, err := os.Stat(filepath.Join(ext, "Contents", "MacOS", "Share")); err != nil || runtime.GOOS != "windows" && info.Mode().Perm()&0o100 == 0 {
		t.Errorf("the extension's executable: %v, %v", info, err)
	}

	writeBytes(t, bin, []byte("executable"))
	dev, err := writeBundle(devConfig(c), t.TempDir(), bin, nil, nil, nil)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(filepath.Join(dev, "Contents", "PlugIns")); !os.IsNotExist(err) {
		t.Errorf("the development app carries the extensions: %v", err)
	}
	if len(c.MacOS.Extensions) != 1 {
		t.Error("devConfig changed the app's configuration")
	}
}

func TestMacOSExtensionsRefused(t *testing.T) {
	for _, id := range []string{"com.example.share", "com.example.appshare", "com.example.app", "com.example.app.", ""} {
		c, bin := macOSExtensionProject(t, id)
		if _, err := writeBundle(c, t.TempDir(), bin, nil, nil, nil); err == nil || !strings.Contains(err.Error(), "does not start with com.example.app.") {
			t.Errorf("%q: %v", id, err)
		}
	}

	c, bin := macOSExtensionProject(t, "com.example.app.share")
	if err := os.RemoveAll(c.path("build")); err != nil {
		t.Fatal(err)
	}
	if _, err := writeBundle(c, t.TempDir(), bin, nil, nil, nil); err == nil || !strings.Contains(err.Error(), "macos.extensions[0]: build/Share.appex is not a built app extension") {
		t.Errorf("no extension: %v", err)
	}

	if runtime.GOOS != "darwin" {
		c, bin := macOSExtensionProject(t, "com.example.app.share")
		writeBytes(t, c.path("build/Share.appex/Contents/Info.plist"), []byte("bplist00"))
		if _, err := writeBundle(c, t.TempDir(), bin, nil, nil, nil); err == nil || !strings.Contains(err.Error(), "plutil -convert xml1") {
			t.Errorf("a binary Info.plist off macOS: %v", err)
		}
	}
}

// Nested code is signed before the app, so the app is signed without --deep
// even when it has no extensions. With extensions, only the extensions need
// a --deep pass of their own; Frameworks were already signed inside out.
func TestAppCodesigning(t *testing.T) {
	dir := t.TempDir()
	app := filepath.Join(dir, "App.app")
	writeFiles(t, app, map[string]string{
		"Contents/MacOS/App":                      "app",
		"Contents/Frameworks/libmodule.dylib":     "module",
		"Contents/Frameworks/Core.framework/Core": "framework",
		"Contents/Resources/bin/helper":           "helper",
	})
	calls := func(identity, entitlements string) []string {
		t.Helper()
		got, err := appCodesigning(app, identity, entitlements, true)
		if err != nil {
			t.Fatal(err)
		}
		var out []string
		for _, args := range got {
			path, _ := filepath.Rel(dir, args[len(args)-1])
			out = append(out, strings.Join(append(args[:len(args)-1:len(args)-1], filepath.ToSlash(path)), " "))
		}
		return out
	}
	const id = "Developer ID Application: X"
	if got, want := calls(id, "e.plist"), []string{
		"--force --sign " + id + " --options runtime --timestamp --entitlements e.plist App.app",
	}; !slices.Equal(got, want) {
		t.Errorf("without extensions:\n%s", strings.Join(got, "\n"))
	}

	writeFiles(t, app, map[string]string{"Contents/PlugIns/Share.appex/Contents/MacOS/Share": "extension"})
	if got, want := calls(id, "e.plist"), []string{
		"--force --sign " + id + " --options runtime --timestamp --preserve-metadata=entitlements --deep App.app/Contents/PlugIns/Share.appex",
		"--force --sign " + id + " --options runtime --timestamp --entitlements e.plist App.app",
	}; !slices.Equal(got, want) {
		t.Errorf("with extensions:\n%s", strings.Join(got, "\n"))
	}
	if got, want := calls("-", ""), []string{
		"--force --sign - --preserve-metadata=entitlements --deep App.app/Contents/PlugIns/Share.appex",
		"--force --sign - App.app",
	}; !slices.Equal(got, want) {
		t.Errorf("ad hoc, with extensions:\n%s", strings.Join(got, "\n"))
	}

	if err := os.RemoveAll(filepath.Join(app, "Contents", "Frameworks")); err != nil {
		t.Fatal(err)
	}
	if got, want := calls("-", ""), []string{
		"--force --sign - --preserve-metadata=entitlements --deep App.app/Contents/PlugIns/Share.appex",
		"--force --sign - App.app",
	}; !slices.Equal(got, want) {
		t.Errorf("with extensions, without frameworks:\n%s", strings.Join(got, "\n"))
	}

	writeFiles(t, app, map[string]string{"Contents/Library/SystemExtensions/Filter.systemextension/Contents/MacOS/Filter": "extension"})
	if got, want := calls(id, "e.plist"), []string{
		"--force --sign " + id + " --options runtime --timestamp --preserve-metadata=entitlements --deep App.app/Contents/PlugIns/Share.appex",
		"--force --sign " + id + " --options runtime --timestamp --preserve-metadata=entitlements --deep App.app/Contents/Library/SystemExtensions/Filter.systemextension",
		"--force --sign " + id + " --options runtime --timestamp --entitlements e.plist App.app",
	}; !slices.Equal(got, want) {
		t.Errorf("with a system extension:\n%s", strings.Join(got, "\n"))
	}
}

// TestSignMacOSExtensions signs an app with an app extension, which keeps
// the App Sandbox it was signed with, and a system extension, which keeps
// its entitlements and its profile, while the app gets its own entitlements
// and its signature seals the extensions.
func TestSignMacOSExtensions(t *testing.T) {
	t.Parallel()
	if _, err := exec.LookPath("codesign"); err != nil || runtime.GOOS != "darwin" {
		t.Skip("needs codesign")
	}
	exe, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	plist := func(key string) string {
		return `<?xml version="1.0" encoding="UTF-8"?>
<!DOCTYPE plist PUBLIC "-//Apple//DTD PLIST 1.0//EN" "http://www.apple.com/DTDs/PropertyList-1.0.dtd">
<plist version="1.0"><dict><key>` + key + `</key><true/></dict></plist>
`
	}
	c, bin := macOSExtensionsProject(t, map[string]string{
		"build/Share.appex":            "com.example.app.share",
		"build/Filter.systemextension": "com.example.app.filter",
	})
	c.MacOS.Entitlements = "app.plist"
	writeFiles(t, c.root, map[string]string{
		"app.plist":    plist("com.apple.security.cs.allow-jit"),
		"share.plist":  plist("com.apple.security.app-sandbox"),
		"filter.plist": plist("com.apple.security.network.client"),
		"build/Filter.systemextension/Contents/embedded.provisionprofile": "profile",
	})
	for path, name := range map[string]string{"build/Share.appex": "Share", "build/Filter.systemextension": "Filter"} {
		src := c.path(path)
		if err := copyFile(exe, filepath.Join(src, "Contents", "MacOS", name), 0o755); err != nil {
			t.Fatal(err)
		}
		if out, err := exec.Command("codesign", "--force", "--sign", "-", "--entitlements", c.path(strings.ToLower(name)+".plist"), src).CombinedOutput(); err != nil {
			t.Fatalf("codesign %s: %v\n%s", path, err, out)
		}
	}
	if err := copyFile(exe, bin, 0o755); err != nil {
		t.Fatal(err)
	}
	app, err := writeBundle(c, t.TempDir(), bin, nil, nil, nil)
	if err != nil {
		t.Fatal(err)
	}
	// A library, as native modules put in Contents/Frameworks. Leave it
	// unsigned so signNestedCode signs it without the app's entitlements.
	lib := filepath.Join(app, "Contents", "Frameworks", "libmodule.dylib")
	if err := os.MkdirAll(filepath.Dir(lib), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := copyFile(exe, lib, 0o755); err != nil {
		t.Fatal(err)
	}
	if out, err := exec.Command("codesign", "--remove-signature", lib).CombinedOutput(); err != nil {
		t.Fatalf("remove the library signature: %v\n%s", err, out)
	}

	if err := codesign(c, app, "-", true); err != nil {
		t.Fatal(err)
	}
	if out, err := exec.Command("codesign", "--verify", "--deep", "--strict", app).CombinedOutput(); err != nil {
		t.Errorf("the app does not verify: %v\n%s", err, out)
	}
	entitlements := func(path string) string {
		out, err := exec.Command("codesign", "--display", "--entitlements", "-", "--xml", path).CombinedOutput()
		if err != nil {
			t.Errorf("codesign --display %s: %v\n%s", path, err, out)
		}
		return string(out)
	}
	if out := entitlements(filepath.Join(app, "Contents", "PlugIns", "Share.appex")); !strings.Contains(out, "app-sandbox") || strings.Contains(out, "allow-jit") {
		t.Errorf("the extension's entitlements are not its own:\n%s", out)
	}
	filter := filepath.Join(app, "Contents", "Library", "SystemExtensions", "Filter.systemextension")
	if out := entitlements(filter); !strings.Contains(out, "network.client") || strings.Contains(out, "allow-jit") || strings.Contains(out, "app-sandbox") {
		t.Errorf("the system extension's entitlements are not its own:\n%s", out)
	}
	// The profile is among what the system extension's signature seals.
	if out, err := exec.Command("codesign", "--verify", "--strict", "--verbose=4", filter).CombinedOutput(); err != nil {
		t.Errorf("the system extension does not verify: %v\n%s", err, out)
	}
	writeBytes(t, filepath.Join(filter, "Contents", "embedded.provisionprofile"), []byte("another profile"))
	if out, err := exec.Command("codesign", "--verify", "--strict", filter).CombinedOutput(); err == nil {
		t.Errorf("the system extension's signature does not seal its profile:\n%s", out)
	}
	if out := entitlements(app); !strings.Contains(out, "allow-jit") {
		t.Errorf("the app lacks its entitlements:\n%s", out)
	}
	// The library was signed inside out, without the app's entitlements, and
	// the app's own signature must not give it any.
	if out := entitlements(lib); strings.Contains(out, "allow-jit") {
		t.Errorf("the library took the app's entitlements:\n%s", out)
	}
}
