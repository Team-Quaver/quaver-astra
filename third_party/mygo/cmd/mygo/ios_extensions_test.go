package main

import (
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
)

func TestIOSExtensionsConfig(t *testing.T) {
	for config, want := range map[string]string{
		`{"ios": {"extensions": [{"path": "build/PacketTunnel"}]}}`:                                               "not an app extension",
		`{"ios": {"extensions": [{"path": ""}]}}`:                                                                 "not an app extension",
		`{"ios": {"extensions": [{"path": "a/Tunnel.appex"}, {"path": "b/Tunnel.appex"}]}}`:                       "another extension is Tunnel.appex",
		`{"ios": {"extensions": [{"path": "Tunnel.appex"}, {"path": "Widget.appex"}, {"path": "Tunnel.appex"}]}}`: "extensions[2]",
	} {
		dir := t.TempDir()
		writeBytes(t, filepath.Join(dir, jsonConfig), []byte(config))
		if _, err := loadConfig(dir); err == nil || !strings.Contains(err.Error(), want) {
			t.Errorf("%s: %v", config, err)
		}
	}
	dir := t.TempDir()
	writeBytes(t, filepath.Join(dir, jsonConfig), []byte(`{"identifier": "com.example.vpn", "ios": {"extensions": [
		{"path": "build/PacketTunnel.appex/", "provisioningProfile": "PacketTunnel App Store"}]}}`))
	c, err := loadConfig(dir)
	if err != nil {
		t.Fatal(err)
	}
	if len(c.IOS.Extensions) != 1 || c.IOS.Extensions[0].ProvisioningProfile != "PacketTunnel App Store" {
		t.Errorf("%+v", c.IOS.Extensions)
	}
}

func TestExtensionIdentifier(t *testing.T) {
	for _, tc := range []struct{ app, id, want string }{
		{"com.example.vpn", "com.example.vpn.tunnel", "com.example.vpn.tunnel"},
		{"com.example.vpn.dev", "com.example.vpn.tunnel", "com.example.vpn.dev.tunnel"}, // the development app's
		{"com.example.vpn", "com.example.vpn.a.b", "com.example.vpn.a.b"},
	} {
		if got, err := extensionIdentifier("com.example.vpn", tc.app, tc.id); err != nil || got != tc.want {
			t.Errorf("%s in %s: %q, %v", tc.id, tc.app, got, err)
		}
	}
	for _, id := range []string{"com.example.vpntunnel", "com.example.vpn", "com.example.vpn.", "com.other.tunnel", ""} {
		if _, err := extensionIdentifier("com.example.vpn", "com.example.vpn", id); err == nil || !strings.Contains(err.Error(), "com.example.vpn.") {
			t.Errorf("%q: %v", id, err)
		}
	}
}

func TestExtensionEntitlements(t *testing.T) {
	p := &profile{team: "TEAM", appID: "PREFIX.com.example.vpn.*", entitlements: map[string]any{
		"application-identifier":                          "PREFIX.com.example.vpn.*",
		"com.apple.developer.networking.networkextension": []any{"packet-tunnel-provider"},
		associatedDomainsKey:                              "*",
	}}
	ent := p.extensionEntitlements("com.example.vpn.tunnel")
	if ent["application-identifier"] != "PREFIX.com.example.vpn.tunnel" {
		t.Errorf("application-identifier: %v", ent["application-identifier"])
	}
	if _, ok := ent["com.apple.developer.networking.networkextension"]; !ok {
		t.Errorf("the profile's capability is gone: %v", ent)
	}
	if _, ok := ent[associatedDomainsKey]; ok {
		t.Errorf("the profile's wildcard domains: %v", ent)
	}
	if p.entitlements["application-identifier"] != "PREFIX.com.example.vpn.*" {
		t.Error("the profile's own changed")
	}
	if got := (&profile{team: "TEAM"}).extensionEntitlements("x.y")["application-identifier"]; got != "TEAM.x.y" {
		t.Errorf("no app ID: %v", got)
	}
}

// recordIOSCodesign records the calls of codesign for the test, as the paths
// relative to dir they sign.
func recordIOSCodesign(t *testing.T, dir string) *[]string {
	t.Helper()
	var calls []string
	old := iosCodesign
	iosCodesign = func(args ...string) error {
		path, _ := filepath.Rel(dir, args[len(args)-1])
		calls = append(calls, strings.Join(append(args[:len(args)-1:len(args)-1], filepath.ToSlash(path)), " "))
		return nil
	}
	t.Cleanup(func() { iosCodesign = old })
	return &calls
}

func extensionBundle(t *testing.T) (dir, bundle string, exts []*iosExtension) {
	dir = t.TempDir()
	src := filepath.Join(dir, "build", "PacketTunnel.appex")
	writeBytes(t, filepath.Join(src, "Info.plist"), []byte("<plist/>"))
	writeBytes(t, filepath.Join(src, "PacketTunnel"), []byte("binary"))
	os.Chmod(filepath.Join(src, "PacketTunnel"), 0o755)
	writeBytes(t, filepath.Join(src, "Frameworks", "Core.framework", "Core"), []byte("framework"))
	// An Xcode build leaves its own signature and profile in the .appex.
	writeBytes(t, filepath.Join(src, "embedded.mobileprovision"), []byte("Xcode's profile"))
	writeBytes(t, filepath.Join(src, "_CodeSignature", "CodeResources"), []byte("Xcode's seal"))
	bundle = filepath.Join(dir, "App.app")
	writeBytes(t, filepath.Join(bundle, "App"), []byte("app"))
	writeBytes(t, filepath.Join(bundle, "Frameworks", "Module.framework", "Module"), []byte("module"))
	exts = []*iosExtension{{src: src, name: "PacketTunnel.appex", srcID: "com.example.vpn.tunnel", id: "com.example.vpn.tunnel"}}
	if err := embedExtensions(bundle, exts); err != nil {
		t.Fatal(err)
	}
	return dir, bundle, exts
}

func TestEmbedExtensions(t *testing.T) {
	_, bundle, exts := extensionBundle(t)
	ext := filepath.Join(bundle, "PlugIns", "PacketTunnel.appex")
	exe := filepath.Join(ext, "PacketTunnel")
	// iOS bundles are flat: no Contents/, unlike a macOS extension's.
	if _, err := os.Stat(filepath.Join(ext, "Info.plist")); err != nil {
		t.Error(err)
	}
	if _, err := os.Stat(filepath.Join(ext, "Contents")); !os.IsNotExist(err) {
		t.Errorf("the extension has a Contents/: %v", err)
	}
	// Windows keeps no executable bit, which only a Mac's build needs kept.
	if info, err := os.Stat(exe); err != nil || runtime.GOOS != "windows" && info.Mode().Perm()&0o100 == 0 {
		t.Errorf("the extension's executable: %v, %v", info, err)
	}
	if _, err := os.Stat(filepath.Join(ext, "Frameworks", "Core.framework", "Core")); err != nil {
		t.Error(err)
	}
	for _, stale := range []string{"embedded.mobileprovision", "_CodeSignature"} {
		if _, err := os.Stat(filepath.Join(ext, stale)); !os.IsNotExist(err) {
			t.Errorf("the extension keeps Xcode's %s: %v", stale, err)
		}
	}
	// A new build replaces what was there.
	stale := filepath.Join(ext, "stale")
	writeBytes(t, stale, nil)
	if err := embedExtensions(bundle, exts); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(stale); err == nil {
		t.Error("the old extension's files stay")
	}
}

// An unsigned build embeds the extensions without signing them or giving
// them a profile, for a sideloading tool to sign the .ipa later.
func TestUnsignedExtensions(t *testing.T) {
	dir, bundle, exts := extensionBundle(t)
	calls := recordIOSCodesign(t, dir)
	c := &Config{root: dir, Identifier: "com.example.vpn", IOS: IOS{Distribution: "unsigned"}}
	prof, err := signingProfile(c, exts)
	if err != nil || prof != nil {
		t.Fatalf("an unsigned build: profile %v, %v", prof, err)
	}
	if len(*calls) != 0 {
		t.Errorf("an unsigned build signs: %v", *calls)
	}
	for _, ext := range exts {
		if ext.prof != nil {
			t.Errorf("%s has a profile: %v", ext.name, ext.prof)
		}
		if _, err := os.Stat(filepath.Join(bundle, "PlugIns", ext.name, "embedded.mobileprovision")); !os.IsNotExist(err) {
			t.Errorf("%s embeds a profile: %v", ext.name, err)
		}
	}
}

// Every extension needs a profile of its own identifier and kind, with the
// app's certificate; a missing one names the setting that can pick it.
func TestPickExtensionProfilesRefuses(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("USERPROFILE", home) // Windows' home
	c := &Config{root: home, Identifier: "com.example.vpn", IOS: IOS{Team: "TEAM", Distribution: "app-store"}}
	app := &profile{identity: "CERT", identityName: "Apple Distribution"}
	exts := []*iosExtension{{
		name: "PacketTunnel.appex", id: "com.example.vpn.tunnel",
		config: IOSExtension{ProvisioningProfile: "PacketTunnel App Store"},
	}}
	for _, tc := range []struct{ dist, want string }{
		{"app-store", "no app-store provisioning profile for com.example.vpn.tunnel"},
		{"development", "no development provisioning profile for com.example.vpn.tunnel"},
	} {
		err := pickExtensionProfiles(c, exts, tc.dist, "", app)
		if err == nil || !strings.Contains(err.Error(), "PacketTunnel.appex: "+tc.want) ||
			!strings.Contains(err.Error(), "ios.extensions[0].provisioningProfile") {
			t.Errorf("%s: %v", tc.dist, err)
		}
		if exts[0].prof != nil {
			t.Errorf("%s picked %v", tc.dist, exts[0].prof)
		}
	}
}

// The extension is signed, after its frameworks, with its own profile
// embedded and its entitlements, before the app, which is then verified
// with what it holds.
func TestSignWithExtensions(t *testing.T) {
	dir, bundle, exts := extensionBundle(t)
	work := filepath.Join(dir, "work")
	os.MkdirAll(work, 0o755)
	writeBytes(t, filepath.Join(dir, "app.mobileprovision"), []byte("app profile"))
	writeBytes(t, filepath.Join(dir, "tunnel.mobileprovision"), []byte("tunnel profile"))
	app := &profile{path: filepath.Join(dir, "app.mobileprovision"), name: "app", team: "TEAM", appID: "TEAM.com.example.vpn", identity: "CERT",
		entitlements: map[string]any{"application-identifier": "TEAM.com.example.vpn"}}
	exts[0].prof = &profile{path: filepath.Join(dir, "tunnel.mobileprovision"), name: "tunnel", team: "TEAM", appID: "TEAM.com.example.vpn.tunnel", identity: "CERT",
		entitlements: map[string]any{"application-identifier": "TEAM.com.example.vpn.tunnel", "com.apple.developer.networking.networkextension": []any{"packet-tunnel-provider"}}}
	calls := recordIOSCodesign(t, dir)
	c := &Config{root: dir, Identifier: "com.example.vpn"}
	if err := app.sign(work, bundle, c, exts); err != nil {
		t.Fatal(err)
	}
	want := []string{
		"--force --sign CERT App.app/Frameworks/Module.framework",
		"--force --sign CERT App.app/PlugIns/PacketTunnel.appex/Frameworks/Core.framework",
		"--force --sign CERT --entitlements " + filepath.Join(work, "entitlements-PacketTunnel.plist") + " --generate-entitlement-der App.app/PlugIns/PacketTunnel.appex",
		"--force --sign CERT --entitlements " + filepath.Join(work, "entitlements.plist") + " --generate-entitlement-der App.app",
		"--verify --deep --strict App.app",
	}
	if strings.Join(*calls, "\n") != strings.Join(want, "\n") {
		t.Errorf("codesign:\n%s\nwant:\n%s", strings.Join(*calls, "\n"), strings.Join(want, "\n"))
	}
	read := func(path string) string { return string(mustRead(t, path)) }
	if got := read(filepath.Join(bundle, "PlugIns", "PacketTunnel.appex", "embedded.mobileprovision")); got != "tunnel profile" {
		t.Errorf("the extension embeds %q", got)
	}
	if got := read(filepath.Join(bundle, "embedded.mobileprovision")); got != "app profile" {
		t.Errorf("the app embeds %q", got)
	}
	ent := read(filepath.Join(work, "entitlements-PacketTunnel.plist"))
	if !strings.Contains(ent, "<string>TEAM.com.example.vpn.tunnel</string>") || !strings.Contains(ent, "<string>packet-tunnel-provider</string>") {
		t.Errorf("the extension's entitlements: %s", ent)
	}
	if ent := read(filepath.Join(work, "entitlements.plist")); strings.Contains(ent, "packet-tunnel-provider") || !strings.Contains(ent, "<string>TEAM.com.example.vpn</string>") {
		t.Errorf("the app's entitlements: %s", ent)
	}
}

// The simulator signs extensions ad hoc, as it does frameworks, before the
// app.
func TestSignForSimulatorWithExtensions(t *testing.T) {
	dir, bundle, _ := extensionBundle(t)
	calls := recordIOSCodesign(t, dir)
	if err := signForSimulator(bundle); err != nil {
		t.Fatal(err)
	}
	want := []string{
		"--force --sign - App.app/Frameworks/Module.framework",
		"--force --sign - App.app/PlugIns/PacketTunnel.appex/Frameworks/Core.framework",
		"--force --sign - App.app/PlugIns/PacketTunnel.appex",
		"--force --sign - App.app",
	}
	if strings.Join(*calls, "\n") != strings.Join(want, "\n") {
		t.Errorf("codesign:\n%s\nwant:\n%s", strings.Join(*calls, "\n"), strings.Join(want, "\n"))
	}
	if _, err := os.Stat(filepath.Join(bundle, "PlugIns", "PacketTunnel.appex", "embedded.mobileprovision")); !os.IsNotExist(err) {
		t.Errorf("the simulator's extension embeds a profile: %v", err)
	}
}

// iosExtensions reads the identifier from the extension's Info.plist, with
// plutil (macOS).
func TestIOSExtensionsRead(t *testing.T) {
	if _, err := exec.LookPath("plutil"); err != nil {
		t.Skip("no plutil")
	}
	dir := t.TempDir()
	plist := func(id string) []byte {
		return plistBytes(map[string]any{"CFBundleIdentifier": id, "CFBundlePackageType": "XPC!"})
	}
	writeBytes(t, filepath.Join(dir, "build", "Tunnel.appex", "Info.plist"), plist("com.example.vpn.tunnel"))
	writeBytes(t, filepath.Join(dir, "build", "Other.appex", "Info.plist"), plist("com.other.tunnel"))
	c := &Config{root: dir, Identifier: "com.example.vpn", IOS: IOS{Extensions: []IOSExtension{{Path: "build/Tunnel.appex"}}}}
	exts, err := iosExtensions(c, devConfig(c))
	if err != nil {
		t.Fatal(err)
	}
	if len(exts) != 1 || exts[0].srcID != "com.example.vpn.tunnel" || exts[0].id != "com.example.vpn.dev.tunnel" || exts[0].name != "Tunnel.appex" {
		t.Errorf("%+v", exts[0])
	}
	bundle := filepath.Join(dir, "App.app")
	if err := embedExtensions(bundle, exts); err != nil {
		t.Fatal(err)
	}
	if got := string(mustRead(t, filepath.Join(bundle, "PlugIns", "Tunnel.appex", "Info.plist"))); !strings.Contains(got, "com.example.vpn.dev.tunnel") {
		t.Errorf("the development app's extension: %s", got)
	}
	c.IOS.Extensions = []IOSExtension{{Path: "build/Other.appex"}}
	if _, err := iosExtensions(c, c); err == nil || !strings.Contains(err.Error(), "does not start with com.example.vpn.") {
		t.Errorf("another app's: %v", err)
	}
	c.IOS.Extensions = []IOSExtension{{Path: "build/Missing.appex"}}
	if _, err := iosExtensions(c, c); err == nil || !strings.Contains(err.Error(), "not a built app extension") {
		t.Errorf("missing: %v", err)
	}

	// ios.identifier is the app's identifier an extension's starts with.
	writeBytes(t, filepath.Join(dir, "build", "Legacy.appex", "Info.plist"), plist("com.example.old.tunnel"))
	c.IOS.Identifier = "com.example.old"
	c.IOS.Extensions = []IOSExtension{{Path: "build/Legacy.appex"}}
	ios := c.forIOS()
	legacy, err := iosExtensions(ios, devConfig(ios))
	if err != nil {
		t.Fatal(err)
	}
	if len(legacy) != 1 || legacy[0].id != "com.example.old.dev.tunnel" {
		t.Errorf("ios.identifier: %+v", legacy)
	}
	if err := embedExtensions(bundle, legacy); err != nil {
		t.Fatal(err)
	}
	if got := string(mustRead(t, filepath.Join(bundle, "PlugIns", "Legacy.appex", "Info.plist"))); !strings.Contains(got, "com.example.old.dev.tunnel") {
		t.Errorf("the development app's extension: %s", got)
	}
}

// A real signature of an app with an extension verifies from the inside
// out: the app's frameworks, those of the extension and the extension with
// its own entitlements, then the app with its own.
func TestSignWithExtensionsVerifies(t *testing.T) {
	if runtime.GOOS != "darwin" {
		t.Skip("needs codesign")
	}
	if _, err := exec.LookPath("codesign"); err != nil {
		t.Skip("needs codesign")
	}
	exe, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	dir := t.TempDir()
	bundle := filepath.Join(dir, "App.app")
	writeFiles(t, bundle, map[string]string{
		"Info.plist": string(plistBytes(map[string]any{"CFBundleIdentifier": "com.example.vpn", "CFBundleExecutable": "App"})),
		"PlugIns/PacketTunnel.appex/Info.plist": string(plistBytes(map[string]any{
			"CFBundleIdentifier": "com.example.vpn.tunnel", "CFBundleExecutable": "PacketTunnel", "CFBundlePackageType": "XPC!",
		})),
	})
	for _, p := range []string{
		"App",
		"PlugIns/PacketTunnel.appex/PacketTunnel",
		"PlugIns/PacketTunnel.appex/Frameworks/Core.framework/Core",
		"Frameworks/Module.framework/Module",
	} {
		dst := filepath.Join(bundle, filepath.FromSlash(p))
		if err := os.MkdirAll(filepath.Dir(dst), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := copyFile(exe, dst, 0o755); err != nil {
			t.Fatal(err)
		}
	}
	work := t.TempDir()
	appProfile, extProfile := filepath.Join(dir, "app.mobileprovision"), filepath.Join(dir, "tunnel.mobileprovision")
	writeBytes(t, appProfile, []byte("app profile"))
	writeBytes(t, extProfile, []byte("tunnel profile"))
	app := &profile{path: appProfile, identity: "-", appID: "TEAM.com.example.vpn",
		entitlements: map[string]any{"application-identifier": "TEAM.com.example.vpn"}}
	exts := []*iosExtension{{name: "PacketTunnel.appex", id: "com.example.vpn.tunnel", prof: &profile{
		path: extProfile, identity: "-", appID: "TEAM.com.example.vpn.tunnel",
		entitlements: map[string]any{
			"application-identifier":                          "TEAM.com.example.vpn.tunnel",
			"com.apple.developer.networking.networkextension": []any{"packet-tunnel-provider"},
		},
	}}}
	c := &Config{root: dir, Identifier: "com.example.vpn"}
	if err := app.sign(work, bundle, c, exts); err != nil {
		t.Fatal(err)
	}
	if out, err := exec.Command("codesign", "--verify", "--deep", "--strict", bundle).CombinedOutput(); err != nil {
		t.Errorf("the app does not verify: %v\n%s", err, out)
	}
	entitlements := func(path string) string {
		out, err := exec.Command("codesign", "--display", "--entitlements", "-", "--xml", path).CombinedOutput()
		if err != nil {
			t.Errorf("codesign --display %s: %v\n%s", path, err, out)
		}
		return string(out)
	}
	if out := entitlements(filepath.Join(bundle, "PlugIns", "PacketTunnel.appex")); !strings.Contains(out, "packet-tunnel-provider") {
		t.Errorf("the extension lacks its entitlements:\n%s", out)
	}
	if out := entitlements(bundle); strings.Contains(out, "packet-tunnel-provider") || !strings.Contains(out, "TEAM.com.example.vpn") {
		t.Errorf("the app's entitlements are not its own:\n%s", out)
	}
}

func mustRead(t *testing.T, path string) []byte {
	t.Helper()
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	return data
}
