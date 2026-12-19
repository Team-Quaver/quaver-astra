package main

import (
	"bytes"
	"encoding/json"
	"encoding/xml"
	"image"
	"image/color"
	"image/png"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"reflect"
	"regexp"
	"slices"
	"strings"
	"testing"
	"time"

	androidHost "github.com/egoist/mygo/internal/mobile/android"
)

func solidPNG(t *testing.T, size int, c color.Color) []byte {
	t.Helper()
	img := image.NewNRGBA(image.Rect(0, 0, size, size))
	for y := range size {
		for x := range size {
			img.Set(x, y, c)
		}
	}
	var b bytes.Buffer
	if err := png.Encode(&b, img); err != nil {
		t.Fatal(err)
	}
	return b.Bytes()
}

func writeBytes(t *testing.T, path string, data []byte) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, data, 0o644); err != nil {
		t.Fatal(err)
	}
}

func TestMobileConfigValidate(t *testing.T) {
	for config, want := range map[string]string{
		`{"ios": {"associatedDomains": ["https://example.com"]}}`:                 "associatedDomains",
		`{"ios": {"launchScreen": {}}}`:                                           "launchScreen",
		`{"ios": {"launchScreen": {"background": "red"}}}`:                        "launchScreen.background",
		`{"ios": {"backgroundModes": ["not one"]}}`:                               "backgroundModes",
		`{"android": {"appLinks": ["https://example.com"]}}`:                      "appLinks",
		`{"android": {"appLinks": ["example.com/"]}}`:                             "appLinks",
		`{"android": {"appLinks": ["example.com//s"]}}`:                           "appLinks",
		`{"android": {"appLinks": ["example.com/s?x"]}}`:                          "appLinks",
		`{"android": {"appLinks": ["https://example.com/s"]}}`:                    "appLinks",
		`{"android": {"adaptiveIcon": {"background": "#000"}}}`:                   "foreground",
		`{"android": {"adaptiveIcon": {"foreground": "a.png"}}}`:                  "background",
		`{"android": {"adaptiveIcon": {"foreground": "a", "background": "#12"}}}`: "background",
		`{"android": {"splash": "#12345g"}}`:                                      "splash",
		`{"android": {"launcherAlias": ".MainActivity"}}`:                         "launcherAlias",
		`{"android": {"tvBanner": "banner.jpg"}}`:                                 "tvBanner",
		`{"android": {"gradle": {"mirror": "mirrors.example.com/gradle"}}}`:       "gradle.mirror",
		`{"android": {"gradle": {"networkTimeout": -1}}}`:                         "gradle.networkTimeout",
	} {
		dir := t.TempDir()
		writeBytes(t, filepath.Join(dir, jsonConfig), []byte(config))
		if _, err := loadConfig(dir); err == nil || !strings.Contains(err.Error(), want) {
			t.Errorf("%s: %v", config, err)
		}
	}
	dir := t.TempDir()
	writeBytes(t, filepath.Join(dir, jsonConfig), []byte(`{
		"ios": {"associatedDomains": ["example.com", "webcredentials:example.com", "applinks:*.example.com?mode=developer"],
			"launchScreen": {"background": "#102030"}, "backgroundModes": ["audio"]},
		"android": {"appLinks": ["example.com", "*.example.org", "example.net/s", "example.net/open/app"], "splash": "#fff", "launcherAlias": "com.example.old.MainActivity", "tvBanner": "tv.png", "cleartextLocalhost": true,
			"gradle": {"mirror": "https://mirrors.example.com/gradle/", "networkTimeout": 60000},
			"adaptiveIcon": {"foreground": "fg.png", "background": "#102030"}}
	}`))
	if _, err := loadConfig(dir); err != nil {
		t.Error(err)
	}
	if got, err := parseHexColor("#1a2"); err != nil || got != [3]uint8{0x11, 0xaa, 0x22} {
		t.Errorf("#1a2: %v, %v", got, err)
	}
}

func TestGradleWrapperProperties(t *testing.T) {
	host, err := fs.ReadFile(androidHost.Files, "gradle/wrapper/gradle-wrapper.properties")
	if err != nil {
		t.Fatal(err)
	}
	if got := gradleWrapperProperties(host, AndroidGradle{}); !bytes.Equal(got, host) {
		t.Errorf("without android.gradle:\n%s", got)
	}
	m := regexp.MustCompile(`distributionUrl=https\\://services\.gradle\.org/distributions/(gradle-[0-9.]+-bin\.zip)`).FindSubmatch(host)
	if m == nil {
		t.Fatalf("the host's distributionUrl is not services.gradle.org's:\n%s", host)
	}
	zip := string(m[1])
	for _, mirror := range []string{"https://mirrors.example.com/gradle", "https://mirrors.example.com/gradle/"} {
		got := string(gradleWrapperProperties(host, AndroidGradle{Mirror: mirror, NetworkTimeout: 60000}))
		for _, line := range []string{
			`distributionUrl=https\://mirrors.example.com/gradle/` + zip,
			"networkTimeout=60000",
			"distributionBase=GRADLE_USER_HOME",
		} {
			if !slices.Contains(strings.Split(got, "\n"), line) {
				t.Errorf("%s: no %q in\n%s", mirror, line, got)
			}
		}
	}
	got := string(gradleWrapperProperties(host, AndroidGradle{Mirror: "https://example.com/a=b"}))
	if !strings.Contains(got, `distributionUrl=https\://example.com/a\=b/`+zip+"\n") || !strings.Contains(got, "networkTimeout=10000\n") {
		t.Errorf("escaped mirror, default timeout:\n%s", got)
	}
}

func TestAndroidManifestOfConfig(t *testing.T) {
	c := &Config{Android: Android{AppLinks: []string{"example.com", "*.example.org"}}, URLSchemes: []string{"myapp"}}
	m := string(androidManifest(c, nil))
	if n := strings.Count(m, `android:autoVerify="true"`); n != 2 {
		t.Errorf("%d verified filters:\n%s", n, m)
	}
	for _, want := range []string{`<data android:scheme="https" android:host="example.com" />`, `android:host="*.example.org"`,
		`<data android:scheme="myapp" />`, `android:theme="@style/Theme.MyGo"`} {
		if !strings.Contains(m, want) {
			t.Errorf("no %s in:\n%s", want, m)
		}
	}
	// A custom scheme's filter is not verified: it has no host to ask.
	if i := strings.Index(m, `android:scheme="myapp"`); strings.Contains(m[strings.LastIndex(m[:i], "<intent-filter"):i], "autoVerify") {
		t.Errorf("the scheme's filter is verified:\n%s", m)
	}
	c.Android.Splash = "#102030"
	if m := string(androidManifest(c, nil)); !strings.Contains(m, `android:theme="@style/`+androidSplashTheme+`"`) {
		t.Errorf("no splash theme:\n%s", m)
	}
	// Plain http stays refused unless the app asks for the loopback.
	if strings.Contains(m, "networkSecurityConfig") {
		t.Errorf("a network security configuration without cleartextLocalhost:\n%s", m)
	}
	c.Android.CleartextLocalhost = true
	if m := string(androidManifest(c, nil)); !strings.Contains(m, `android:networkSecurityConfig="@xml/`+androidNetworkSecurity+`"`) {
		t.Errorf("no network security configuration:\n%s", m)
	}
}

// Release builds reach the loopback over plain http only when asked;
// development builds always do, and the dev server's host too.
func TestAndroidCleartextHosts(t *testing.T) {
	loopback := []string{"localhost", "127.0.0.1", "::1"}
	for _, tc := range []struct {
		name   string
		a      Android
		devURL string
		want   []string
	}{
		{"release", Android{}, "http://192.168.1.5:5173", nil},
		{"release, loopback", Android{CleartextLocalhost: true}, "http://192.168.1.5:5173", loopback},
		{"dev, no dev server", Android{dev: true}, "", loopback},
		{"dev, local dev server", Android{dev: true}, "http://localhost:5173", loopback},
		{"dev, dev server on the network", Android{dev: true}, "http://192.168.1.5:5173", append(loopback, "192.168.1.5")},
		{"dev, https dev server", Android{dev: true}, "https://dev.example.com", loopback},
	} {
		if got := tc.a.cleartextHosts(tc.devURL); !slices.Equal(got, tc.want) {
			t.Errorf("%s: %q, want %q", tc.name, got, tc.want)
		}
	}
	if !devConfig(&Config{}).Android.dev {
		t.Error("the development build's configuration is not dev")
	}
}

func TestAndroidNetworkSecurity(t *testing.T) {
	res := t.TempDir()
	if err := writeAndroidNetworkSecurity(res, []string{"localhost", "::1"}); err != nil {
		t.Fatal(err)
	}
	b, err := os.ReadFile(filepath.Join(res, "xml", androidNetworkSecurity+".xml"))
	if err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{`<domain-config cleartextTrafficPermitted="true">`,
		`<domain includeSubdomains="false">localhost</domain>`, `<domain includeSubdomains="false">::1</domain>`} {
		if !strings.Contains(string(b), want) {
			t.Errorf("no %s in:\n%s", want, b)
		}
	}
}

// An app link with a path opens only that path in the app; the host's
// other pages stay in the browser.
func TestAndroidAppLinkPath(t *testing.T) {
	c := &Config{Android: Android{AppLinks: []string{"example.com/s", "example.org"}}}
	m := string(androidManifest(c, nil))
	for _, want := range []string{
		`<data android:scheme="https" android:host="example.com" android:path="/s" />`,
		`<data android:scheme="https" android:host="example.org" />`,
	} {
		if !strings.Contains(m, want) {
			t.Errorf("no %s in:\n%s", want, m)
		}
	}
}

func TestAndroidManifestFileAssociationsAreShareTargets(t *testing.T) {
	without := string(androidManifest(&Config{}, nil))
	for _, action := range []string{"android.intent.action.SEND", "android.intent.action.SEND_MULTIPLE"} {
		if strings.Contains(without, action) {
			t.Fatalf("unconfigured manifest has %s filter:\n%s", action, without)
		}
	}
	c := &Config{Slug: "notes", FileAssociations: []FileAssociation{
		{Ext: []string{"md", "markdown"}, MimeType: "text/markdown"},
		{Ext: []string{"note"}},
	}}
	m := string(androidManifest(c, nil))
	for _, want := range []string{
		`<action android:name="android.intent.action.VIEW" />`,
		`<action android:name="android.intent.action.SEND" />`,
		`<action android:name="android.intent.action.SEND_MULTIPLE" />`,
		`<data android:mimeType="text/markdown" />`,
		`<data android:mimeType="application/x-notes-note" />`,
	} {
		if !strings.Contains(m, want) {
			t.Errorf("configured manifest lacks %s:\n%s", want, m)
		}
	}
}

func TestAndroidManifestEscapesFileAssociationMIMEType(t *testing.T) {
	m := androidManifest(&Config{FileAssociations: []FileAssociation{{MimeType: "text/a&b"}}}, nil)
	if !strings.Contains(string(m), `android:mimeType="text/a&amp;b"`) {
		t.Fatalf("manifest does not escape MIME type:\n%s", m)
	}
	var manifest struct {
		XMLName xml.Name `xml:"manifest"`
	}
	if err := xml.Unmarshal(m, &manifest); err != nil {
		t.Fatalf("manifest is not valid XML: %v\n%s", err, m)
	}
}

func TestIOSDocumentTypes(t *testing.T) {
	system := map[string]string{"md": "net.daringfireball.markdown", "markdown": "net.daringfireball.markdown", "json": "public.json"}
	c := &Config{Slug: "notes", Identifier: "com.example.notes", FileAssociations: []FileAssociation{
		{Ext: []string{"md", "markdown"}, Name: "Markdown", MimeType: "text/markdown"},
		{Ext: []string{"note"}, Role: "Viewer"},
		{Ext: []string{"Ab_c"}, MimeType: "application/vnd.example"},
		{Ext: []string{"json"}},
		{Name: "no extensions"},
	}}
	docs, exported, imported := iosDocumentTypes(c, func(ext string) string { return system[ext] })
	want := []any{
		map[string]any{"CFBundleTypeName": "Markdown", "CFBundleTypeRole": "Editor", "LSHandlerRank": "Default",
			"LSItemContentTypes": []any{"net.daringfireball.markdown"}},
		map[string]any{"CFBundleTypeName": "NOTE file", "CFBundleTypeRole": "Viewer", "LSHandlerRank": "Default",
			"LSItemContentTypes": []any{"com.example.notes.note"}},
		map[string]any{"CFBundleTypeName": "AB_C file", "CFBundleTypeRole": "Editor", "LSHandlerRank": "Default",
			"LSItemContentTypes": []any{"com.example.notes.ab-c"}},
		map[string]any{"CFBundleTypeName": "JSON file", "CFBundleTypeRole": "Editor", "LSHandlerRank": "Default",
			"LSItemContentTypes": []any{"public.json"}},
	}
	if !reflect.DeepEqual(docs, want) {
		t.Errorf("document types\n%#v\nwant\n%#v", docs, want)
	}
	wantExported := []any{map[string]any{
		"UTTypeIdentifier": "com.example.notes.note", "UTTypeDescription": "NOTE file",
		"UTTypeConformsTo": []any{"public.data", "public.content"},
		"UTTypeTagSpecification": map[string]any{
			"public.filename-extension": []any{"note"}, "public.mime-type": []any{"application/x-notes-note"}},
	}}
	if !reflect.DeepEqual(exported, wantExported) {
		t.Errorf("exported types\n%#v\nwant\n%#v", exported, wantExported)
	}
	wantImported := []any{map[string]any{
		"UTTypeIdentifier": "com.example.notes.ab-c", "UTTypeDescription": "AB_C file",
		"UTTypeConformsTo": []any{"public.data", "public.content"},
		"UTTypeTagSpecification": map[string]any{
			"public.filename-extension": []any{"Ab_c"}, "public.mime-type": []any{"application/vnd.example"}},
	}}
	if !reflect.DeepEqual(imported, wantImported) {
		t.Errorf("imported types\n%#v\nwant\n%#v", imported, wantImported)
	}
}

func TestIOSInfoPlistFileAssociations(t *testing.T) {
	if _, err := exec.LookPath("xcrun"); err != nil {
		t.Skip("xcrun is not installed")
	}
	tt := &iosToolchain{sdkName: "iphoneos", minimumVersion: "17.0"}
	info, err := tt.infoPlist(&Config{
		Name: "Notes", Identifier: "com.example.notes", Version: "1.0",
		FileAssociations: []FileAssociation{{Ext: []string{"md"}, Name: "Markdown", MimeType: "text/markdown"}},
	}, "Notes")
	if err != nil {
		t.Skipf("iOS SDK is not installed: %v", err)
	}
	docs, _ := info["CFBundleDocumentTypes"].([]any)
	if len(docs) != 1 {
		t.Fatalf("document types %#v", info["CFBundleDocumentTypes"])
	}
	if types := docs[0].(map[string]any)["LSItemContentTypes"]; !reflect.DeepEqual(types, []any{"net.daringfireball.markdown"}) {
		t.Errorf("Markdown documents are of types %#v", types)
	}
	if info["LSSupportsOpeningDocumentsInPlace"] != true {
		t.Errorf("documents are not opened in place: %#v", info["LSSupportsOpeningDocumentsInPlace"])
	}
	if _, ok := info["UISupportsDocumentBrowser"]; ok {
		t.Errorf("Info.plist unconditionally enables the document browser: %#v", info["UISupportsDocumentBrowser"])
	}
}

// Text sharing alone registers only SEND. An existing text/plain file
// association keeps its three actions without a second SEND filter.
func TestAndroidManifestReceiveSharedText(t *testing.T) {
	dir := t.TempDir()
	writeBytes(t, filepath.Join(dir, jsonConfig), []byte(`{"android":{"receiveSharedText":true}}`))
	c, err := loadConfig(dir)
	if err != nil {
		t.Fatal(err)
	}
	m := string(androidManifest(c, nil))
	if strings.Count(m, `android.intent.action.SEND"`) != 1 || strings.Count(m, `android:mimeType="text/plain"`) != 1 ||
		strings.Contains(m, "android.intent.action.SEND_MULTIPLE") || strings.Contains(m, "android.intent.action.VIEW") {
		t.Fatalf("unexpected text share filters:\n%s", m)
	}
	c.FileAssociations = []FileAssociation{
		{Ext: []string{"txt"}, MimeType: "text/plain"},
		{Ext: []string{"log"}, MimeType: "text/plain"},
	}
	m = string(androidManifest(c, nil))
	for _, action := range []string{"VIEW", "SEND", "SEND_MULTIPLE"} {
		want := `android:name="android.intent.action.` + action + `"`
		if got := strings.Count(m, want); got != 1 {
			t.Errorf("%s filters = %d, want 1\n%s", action, got, m)
		}
	}
}

func TestAndroidAdaptiveIcon(t *testing.T) {
	dir := t.TempDir()
	writeBytes(t, filepath.Join(dir, "fg.png"), solidPNG(t, 432, color.NRGBA{255, 0, 0, 255}))
	c := &Config{root: dir, Android: Android{AdaptiveIcon: &AndroidAdaptiveIcon{Foreground: "fg.png", Background: "#102030"}}}
	res := filepath.Join(dir, "res")
	has, err := androidIcons(c, res)
	if err != nil || !has {
		t.Fatalf("icons: %v, %v", has, err)
	}
	xml, err := os.ReadFile(filepath.Join(res, "mipmap-anydpi-v26", "ic_launcher.xml"))
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(xml), "@mipmap/ic_launcher_foreground") || !strings.Contains(string(xml), "@color/ic_launcher_background") {
		t.Errorf("adaptive icon: %s", xml)
	}
	values, err := os.ReadFile(filepath.Join(res, "values", "mygo_icon.xml"))
	if err != nil || !strings.Contains(string(values), `<color name="ic_launcher_background">#102030</color>`) {
		t.Errorf("color: %s, %v", values, err)
	}
	for density, size := range map[string]int{"mdpi": 108, "hdpi": 162, "xhdpi": 216, "xxhdpi": 324, "xxxhdpi": 432} {
		data, err := os.ReadFile(filepath.Join(res, "mipmap-"+density, "ic_launcher_foreground.png"))
		if err != nil {
			t.Fatal(err)
		}
		cfg, err := png.DecodeConfig(bytes.NewReader(data))
		if err != nil || cfg.Width != size {
			t.Errorf("%s: %dx%d, %v", density, cfg.Width, cfg.Height, err)
		}
		// Older systems' icon, from the same layers without an icon.
		if _, err := os.Stat(filepath.Join(res, "mipmap-"+density, "ic_launcher.png")); err != nil {
			t.Error(err)
		}
	}

	// The two layers as one: the foreground's middle over the background.
	half := image.NewNRGBA(image.Rect(0, 0, 108, 108))
	half.Set(54, 54, color.NRGBA{255, 0, 0, 255})
	flat, err := flattenAdaptiveIcon(half, "#102030")
	if err != nil {
		t.Fatal(err)
	}
	if b := flat.Bounds(); b.Dx() != 72 || b.Dy() != 72 {
		t.Errorf("flattened to %v", b)
	}
	if got := color.NRGBAModel.Convert(flat.At(0, 0)); got != (color.NRGBA{0x10, 0x20, 0x30, 255}) {
		t.Errorf("background %v", got)
	}
	if got := color.NRGBAModel.Convert(flat.At(36, 36)); got != (color.NRGBA{255, 0, 0, 255}) {
		t.Errorf("foreground %v", got)
	}

	// Not square.
	img := image.NewNRGBA(image.Rect(0, 0, 10, 20))
	var b bytes.Buffer
	png.Encode(&b, img)
	writeBytes(t, filepath.Join(dir, "fg.png"), b.Bytes())
	if _, err := androidIcons(c, res); err == nil || !strings.Contains(err.Error(), "square") {
		t.Errorf("not square: %v", err)
	}
}

func TestAndroidIconsWithoutOne(t *testing.T) {
	if has, err := androidIcons(&Config{root: t.TempDir()}, t.TempDir()); has || err != nil {
		t.Errorf("%v, %v", has, err)
	}
}

// The style has its own name: the host's source set has Theme.MyGo, which
// another of the same name there would clash with.
func TestAndroidSplash(t *testing.T) {
	res := t.TempDir()
	if err := writeAndroidTheme(res, Android{Splash: "#102030"}); err != nil {
		t.Fatal(err)
	}
	read := func(name string) string {
		data, err := os.ReadFile(filepath.Join(res, name))
		if err != nil {
			t.Fatal(err)
		}
		return string(data)
	}
	if s := read("values-v31/mygo_splash.xml"); !strings.Contains(s, `android:windowSplashScreenBackground">@color/mygo_splash`) || !strings.Contains(s, `parent="Theme.MyGo"`) {
		t.Errorf("v31: %s", s)
	}
	if s := read("values/mygo_splash.xml"); strings.Contains(s, "windowSplashScreenBackground") || !strings.Contains(s, "windowBackground") {
		t.Errorf("before Android 12, that attribute is unknown: %s", s)
	}
	if s := read("values/mygo_splash_color.xml"); !strings.Contains(s, `<color name="mygo_splash">#102030</color>`) {
		t.Errorf("color: %s", s)
	}
	if s := read("values-v31/mygo_splash.xml"); strings.Contains(s, "windowSplashScreenAnimatedIcon") {
		t.Errorf("the icon is hidden by default: %s", s)
	}
}

// Without its icon, Android 12's splash is its color alone, as an iOS launch
// screen without an image: for an app whose first frame shows its own logo.
func TestAndroidSplashWithoutIcon(t *testing.T) {
	c := &Config{Android: Android{HideSplashIcon: true}}
	if m := string(androidManifest(c, nil)); !strings.Contains(m, `android:theme="@style/`+androidSplashTheme+`"`) {
		t.Errorf("no splash theme:\n%s", m)
	}
	res := t.TempDir()
	if err := writeAndroidSplash(res, c.Android); err != nil {
		t.Fatal(err)
	}
	read := func(name string) string {
		data, err := os.ReadFile(filepath.Join(res, name))
		if err != nil {
			t.Fatal(err)
		}
		return string(data)
	}
	if s := read("values-v31/mygo_splash.xml"); !strings.Contains(s, `<item name="android:windowSplashScreenAnimatedIcon">@android:color/transparent</item>`) {
		t.Errorf("v31: %s", s)
	}
	// Without a color, the theme's stays.
	for _, name := range []string{"values/mygo_splash.xml", "values-v31/mygo_splash.xml"} {
		if s := read(name); strings.Contains(s, "@color/mygo_splash") {
			t.Errorf("%s names a color: %s", name, s)
		}
	}
	if _, err := os.Stat(filepath.Join(res, "values", "mygo_splash_color.xml")); err == nil {
		t.Error("a color without android.splash")
	}
}

// android.splashDark is the splash screen's color in dark mode, a color
// of values-night; without it, dark mode shows android.splash too.
func TestAndroidSplashDark(t *testing.T) {
	res := t.TempDir()
	if err := writeAndroidSplash(res, Android{Splash: "#f0f0f0", SplashDark: "#101010"}); err != nil {
		t.Fatal(err)
	}
	for name, want := range map[string]string{"values": "#f0f0f0", "values-night": "#101010"} {
		data, err := os.ReadFile(filepath.Join(res, name, "mygo_splash_color.xml"))
		if err != nil || !strings.Contains(string(data), `<color name="mygo_splash">`+want+`</color>`) {
			t.Errorf("%s: %s, %v", name, data, err)
		}
	}
	res = t.TempDir()
	if err := writeAndroidSplash(res, Android{Splash: "#f0f0f0"}); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(filepath.Join(res, "values-night")); err == nil {
		t.Error("without android.splashDark, a color for dark mode")
	}
	dir := t.TempDir()
	for cfg, want := range map[string]string{
		`{"android": {"splash": "#f0f0f0", "splashDark": "dark"}}`: "android.splashDark",
		`{"android": {"splashDark": "#101010"}}`:                   "android.splashDark needs android.splash",
	} {
		writeBytes(t, filepath.Join(dir, jsonConfig), []byte(cfg))
		if _, err := loadConfig(dir); err == nil || !strings.Contains(err.Error(), want) {
			t.Errorf("%s: %v", cfg, err)
		}
	}
}

func TestAndroidNavigationContrastIsAnOptInThemeAttribute(t *testing.T) {
	c := &Config{Android: Android{DisableNavigationBarContrast: true}}
	if m := string(androidManifest(c, nil)); !strings.Contains(m, `android:theme="@style/`+androidTransparentNavigationTheme+`"`) {
		t.Fatalf("manifest does not opt into the navigation theme:\n%s", m)
	}
	c.Android.Splash = "#102030"
	res := t.TempDir()
	if err := writeAndroidTheme(res, c.Android); err != nil {
		t.Fatal(err)
	}
	read := func(name string) string {
		t.Helper()
		data, err := os.ReadFile(filepath.Join(res, name))
		if err != nil {
			t.Fatal(err)
		}
		return string(data)
	}
	if s := read("values/mygo_navigation.xml"); strings.Contains(s, "enforceNavigationBarContrast") {
		t.Errorf("the contrast attribute is unavailable before Android 10:\n%s", s)
	}
	if s := read("values-v29/mygo_navigation.xml"); !strings.Contains(s, `name="android:enforceNavigationBarContrast">false<`) {
		t.Errorf("the navigation theme still enforces contrast:\n%s", s)
	}
	for _, version := range []string{"values", "values-v31"} {
		if s := read(filepath.Join(version, "mygo_splash.xml")); !strings.Contains(s, `parent="`+androidTransparentNavigationTheme+`"`) {
			t.Errorf("splash theme did not inherit contrast opt-in:\n%s", s)
		}
	}
}

func TestLaunchScreen(t *testing.T) {
	dir := t.TempDir()
	writeBytes(t, filepath.Join(dir, "logo.png"), solidPNG(t, 30, color.White))
	c := &Config{root: dir}
	catalog := filepath.Join(dir, "Assets.xcassets")
	l := &IOSLaunchScreen{Background: "#ff0080", Image: "logo.png"}
	if err := writeLaunchAssets(c, l, catalog); err != nil {
		t.Fatal(err)
	}
	info := launchScreenInfo(l)
	if info["UIColorName"] != launchColorAsset || info["UIImageName"] != launchImageAsset {
		t.Errorf("info: %v", info)
	}
	data, err := os.ReadFile(filepath.Join(catalog, launchColorAsset+".colorset", "Contents.json"))
	if err != nil {
		t.Fatal(err)
	}
	var set struct {
		Colors []struct {
			Idiom string
			Color struct {
				ColorSpace string `json:"color-space"`
				Components map[string]string
			}
		}
	}
	if err := json.Unmarshal(data, &set); err != nil {
		t.Fatal(err)
	}
	comp := set.Colors[0].Color.Components
	if set.Colors[0].Color.ColorSpace != "srgb" || comp["red"] != "1.000" || comp["green"] != "0.000" || comp["blue"] != "0.502" || comp["alpha"] != "1.000" {
		t.Errorf("color: %s", data)
	}
	if _, err := os.Stat(filepath.Join(catalog, launchImageAsset+".imageset", "launch.png")); err != nil {
		t.Error(err)
	}
	// One or the other.
	if info := launchScreenInfo(&IOSLaunchScreen{Background: "#000"}); len(info) != 1 || info["UIColorName"] == nil {
		t.Errorf("only a color: %v", info)
	}
	writeBytes(t, filepath.Join(dir, "not.png"), []byte("not a PNG"))
	if err := writeLaunchAssets(c, &IOSLaunchScreen{Image: "not.png"}, catalog); err == nil || !strings.Contains(err.Error(), "PNG") {
		t.Errorf("not a PNG: %v", err)
	}
}

func TestAddBackgroundModes(t *testing.T) {
	info := map[string]any{"UIBackgroundModes": []any{"audio", "fetch"}}
	addBackgroundModes(info, []string{"fetch", "remote-notification"})
	got := info["UIBackgroundModes"].([]any)
	if len(got) != 3 || got[2] != "remote-notification" {
		t.Errorf("merged: %v", got)
	}
	empty := map[string]any{}
	addBackgroundModes(empty, nil)
	if _, ok := empty["UIBackgroundModes"]; ok {
		t.Error("no modes wrote the key")
	}
	// plistBytes takes what it makes.
	if !bytes.Contains(plistBytes(info), []byte("<string>remote-notification</string>")) {
		t.Error("plist")
	}
}

func TestChooseProfile(t *testing.T) {
	now := time.Date(2026, 11, 1, 0, 0, 0, 0, time.UTC)
	later, soon := now.AddDate(1, 0, 0), now.AddDate(0, 1, 0)
	ids := map[string]string{"CERT": "Apple Development: Jane"}
	make1 := func(name, kind, appID string, expires time.Time, certs []string, devices ...string) *profile {
		return &profile{name: name, uuid: "uuid-" + name, kind: kind, appID: appID, team: "TEAM", expires: expires, certs: certs, devices: devices}
	}
	cert := []string{"CERT"}
	store := make1("store", "app-store", "TEAM.com.example.app.dev", later, cert)
	wild := make1("wild", "development", "TEAM.*", later, cert, "PHONE")
	exact := make1("exact", "development", "TEAM.com.example.app.dev", later, cert, "PHONE")
	expired := make1("expired", "development", "TEAM.com.example.app.dev", now.AddDate(0, 0, -1), cert, "PHONE")
	other := make1("other device", "development", "TEAM.com.example.app.dev", later, cert, "ANOTHER")
	noCert := make1("no certificate", "development", "TEAM.com.example.app.dev", later, []string{"ELSEWHERE"}, "PHONE")
	otherTeam := make1("other team", "development", "OTHER.com.example.app.dev", later, cert, "PHONE")
	want := profileWant{team: "TEAM", identifier: "com.example.app.dev", dist: "development", device: "PHONE", now: now}

	// The closest fit of the kind asked for, not a store profile for the
	// very identifier.
	if p, _ := chooseProfile([]*profile{store, wild, exact}, ids, want); p != exact {
		t.Errorf("chose %+v", p)
	}
	if p, _ := chooseProfile([]*profile{store, wild}, ids, want); p != wild {
		t.Errorf("wildcard: chose %+v", p)
	}
	if p, _ := chooseProfile([]*profile{wild}, map[string]string{"CERT": "x"}, profileWant{identifier: "com.example.app.dev", dist: "development", device: "NOT LISTED", now: now}); p != nil {
		t.Errorf("a profile without the device: %+v", p)
	}
	// Whatever else there is, it says why it would not do.
	p, near := chooseProfile([]*profile{store, expired, other, noCert, otherTeam}, ids, want)
	if p != nil {
		t.Errorf("chose %+v", p)
	}
	joined := strings.Join(near, "; ")
	for _, s := range []string{`"store" (app-store)`, "expired 2026-10-31", "does not list this device", "not in the keychain"} {
		if !strings.Contains(joined, s) {
			t.Errorf("no %q in %s", s, joined)
		}
	}
	if strings.Contains(joined, "other team") {
		t.Errorf("another team's is not close: %s", joined)
	}
	// Named, its kind does not matter.
	named := want
	named.name, named.device, named.dist = "store", "", "app-store"
	if p, _ := chooseProfile([]*profile{wild, store}, ids, named); p != store {
		t.Errorf("named: %+v", p)
	}
	named.name, named.dist = "uuid-exact", "app-store"
	if p, _ := chooseProfile([]*profile{wild, exact}, ids, named); p != exact {
		t.Errorf("by UUID: %+v", p)
	}
	// As close, the latest to expire.
	a := make1("a", "development", "TEAM.*", soon, cert, "PHONE")
	b := make1("b", "development", "TEAM.*", later, cert, "PHONE")
	if p, _ := chooseProfile([]*profile{a, b}, ids, want); p != b {
		t.Errorf("later: %+v", p)
	}
	if p, _ := chooseProfile([]*profile{b, a}, ids, want); p != b {
		t.Errorf("later, in the other order: %+v", p)
	}
	// Enterprise profiles list no devices.
	ent := make1("enterprise", "enterprise", "TEAM.*", later, cert)
	entWant := want
	entWant.dist = "enterprise"
	if p, _ := chooseProfile([]*profile{ent}, ids, entWant); p != ent {
		t.Errorf("enterprise: %+v", p)
	}
}

// A development build does not take the profile named for the release.
func TestNamedProfile(t *testing.T) {
	o := IOS{Distribution: "app-store", ProvisioningProfile: "Store"}
	if got := o.namedProfile("app-store"); got != "Store" {
		t.Errorf("release: %q", got)
	}
	if got := o.namedProfile("development"); got != "" {
		t.Errorf("development: %q", got)
	}
	o.Distribution = "development"
	if got := o.namedProfile("development"); got != "Store" {
		t.Errorf("a development app's: %q", got)
	}
}

func TestSigningEntitlements(t *testing.T) {
	p := &profile{name: "dev", team: "TEAM", entitlements: map[string]any{
		"application-identifier":              "TEAM.*",
		"get-task-allow":                      true,
		"keychain-access-groups":              []any{"TEAM.*"},
		associatedDomainsKey:                  "*",
		"com.apple.developer.team-identifier": "TEAM",
	}}
	c := &Config{Identifier: "com.example.app"}
	ent, err := p.signingEntitlements(c)
	if err != nil {
		t.Fatal(err)
	}
	if ent["application-identifier"] != "TEAM.com.example.app" || ent["get-task-allow"] != true {
		t.Errorf("entitlements: %v", ent)
	}
	// The profile's wildcard is what it allows, not what the app claims.
	if _, ok := ent[associatedDomainsKey]; ok {
		t.Errorf("no domains asked for: %v", ent)
	}
	if p.entitlements["application-identifier"] != "TEAM.*" {
		t.Error("the profile's own changed")
	}
	c.IOS.AssociatedDomains = []string{"example.com", "webcredentials:example.com", "applinks:*.example.org"}
	ent, err = p.signingEntitlements(c)
	if err != nil {
		t.Fatal(err)
	}
	got, _ := json.Marshal(ent[associatedDomainsKey])
	if string(got) != `["applinks:example.com","webcredentials:example.com","applinks:*.example.org"]` {
		t.Errorf("domains: %s", got)
	}
	out := string(plistBytes(ent))
	if !strings.Contains(out, "<string>applinks:example.com</string>") || !strings.Contains(out, "<true/>") {
		t.Errorf("plist: %s", out)
	}
	delete(p.entitlements, associatedDomainsKey)
	if p.allowsAssociatedDomains() {
		t.Error("allowsAssociatedDomains")
	}
	if _, err := p.signingEntitlements(c); err == nil || !strings.Contains(err.Error(), "Associated Domains") {
		t.Errorf("without the capability: %v", err)
	}
}

// android.extractNativeLibs reaches the host's Gradle build as a property,
// which turns on the legacy packaging of jniLibs: AGP then writes
// android:extractNativeLibs="true", which a module's manifest cannot.
func TestAndroidExtractNativeLibs(t *testing.T) {
	dir := t.TempDir()
	writeBytes(t, filepath.Join(dir, jsonConfig), []byte(`{"android": {"extractNativeLibs": true}}`))
	c, err := loadConfig(dir)
	if err != nil || !c.Android.ExtractNativeLibs {
		t.Fatalf("%+v, %v", c.Android, err)
	}
	src, err := fs.ReadFile(androidHost.Files, "app/build.gradle.kts")
	if err != nil {
		t.Fatal(err)
	}
	if want := `useLegacyPackaging = prop("mygoExtractNativeLibs") == "true"`; !strings.Contains(string(src), want) {
		t.Errorf("build.gradle.kts has no %s", want)
	}
	props := map[string]string{}
	c.Android.packagingProps(props)
	if props["mygoExtractNativeLibs"] != "true" {
		t.Errorf("props %v", props)
	}
	props = map[string]string{}
	Android{}.packagingProps(props)
	if len(props) != 0 {
		t.Errorf("off by default, props %v", props)
	}
}

// android.abis limits the ABIs a build makes, by either name, and refuses
// one it leaves out; the host's app drops a module's libraries of the rest.
func TestAndroidABIs(t *testing.T) {
	dir := t.TempDir()
	writeBytes(t, filepath.Join(dir, jsonConfig), []byte(`{"android": {"abis": ["arm64", "x86_64"]}}`))
	c, err := loadConfig(dir)
	if err != nil {
		t.Fatal(err)
	}
	for _, tc := range []struct {
		arch string
		want []string
		err  string
	}{
		{"", []string{"arm64-v8a", "x86_64"}, ""},
		{"arm64", []string{"arm64-v8a"}, ""},
		{"amd64", []string{"x86_64"}, ""},
		{"arm", nil, "android.abis leaves out arm"},
		{"mips", nil, "unknown Android architecture"},
	} {
		got, err := c.Android.buildABIs(tc.arch)
		if tc.err != "" {
			if err == nil || !strings.Contains(err.Error(), tc.err) {
				t.Errorf("%q: %v, %v, want error %q", tc.arch, got, err, tc.err)
			}
			continue
		}
		if err != nil || !slices.Equal(got, tc.want) {
			t.Errorf("%q: %v, %v, want %v", tc.arch, got, err, tc.want)
		}
	}
	if all, err := (Android{}).buildABIs(""); err != nil || len(all) != len(androidABIs) {
		t.Errorf("default: %v, %v", all, err)
	}
	if !c.Android.allows("x86_64") || c.Android.allows("armeabi-v7a") || !(Android{}).allows("armeabi-v7a") {
		t.Error("allows")
	}

	writeBytes(t, filepath.Join(dir, jsonConfig), []byte(`{"android": {"abis": ["riscv64"]}}`))
	if _, err := loadConfig(dir); err == nil || !strings.Contains(err.Error(), "android.abis") {
		t.Errorf("unknown ABI: %v", err)
	}

	src, err := fs.ReadFile(androidHost.Files, "app/build.gradle.kts")
	if err != nil {
		t.Fatal(err)
	}
	if want := `prop("mygoAbis")?.let { ndk { abiFilters +=`; !strings.Contains(string(src), want) {
		t.Errorf("build.gradle.kts has no %s", want)
	}
}

// A launcherAlias moves the launcher's entry to an activity-alias of that
// name, so an app replacing one whose launcher activity had it keeps its
// home-screen icons; MyGoActivity then has no entry of its own, and the
// launcher shows one icon. Without it the manifest is as before.
func TestAndroidLauncherAlias(t *testing.T) {
	plain := string(androidManifest(&Config{}, nil))
	if strings.Contains(plain, "activity-alias") || !strings.Contains(plain, `<category android:name="android.intent.category.LAUNCHER" />`) {
		t.Errorf("manifest without launcherAlias:\n%s", plain)
	}
	c := &Config{URLSchemes: []string{"myapp"}, Android: Android{LauncherAlias: "com.example.old.MainActivity"}}
	m := string(androidManifest(c, nil))
	if n := strings.Count(m, "android.intent.category.LAUNCHER"); n != 1 {
		t.Errorf("%d launcher entries, want 1:\n%s", n, m)
	}
	act := strings.Index(m, `android:name="dev.mygo.MyGoActivity"`)
	end := strings.Index(m, "</activity>")
	alias := strings.Index(m, `<activity-alias
            android:name="com.example.old.MainActivity"
            android:targetActivity="dev.mygo.MyGoActivity"
            android:exported="true">`)
	aliasEnd := strings.Index(m, "</activity-alias>")
	// Android wants the target before its alias.
	if act < 0 || end < act || alias < end || aliasEnd < alias {
		t.Fatalf("want MyGoActivity, then the alias:\n%s", m)
	}
	if body := m[alias:aliasEnd]; !strings.Contains(body, "android.intent.action.MAIN") || !strings.Contains(body, "android.intent.category.LAUNCHER") {
		t.Errorf("alias has no launcher entry:\n%s", body)
	}
	// Links still reach the activity itself.
	if !strings.Contains(m[act:end], `<data android:scheme="myapp" />`) {
		t.Errorf("the URL scheme left MyGoActivity:\n%s", m)
	}
}

// A TV banner puts the app on Android TV's launcher; without one the
// manifest is a phone's, as before.
func TestAndroidTVBanner(t *testing.T) {
	plain := string(androidManifest(&Config{}, nil))
	for _, s := range []string{"leanback", "LEANBACK_LAUNCHER", "android:banner", "touchscreen"} {
		if strings.Contains(plain, s) {
			t.Errorf("manifest without a banner has %q", s)
		}
	}
	c := &Config{Android: Android{TVBanner: "tv.xml"}}
	m := string(androidManifest(c, nil))
	for _, s := range []string{
		`<uses-feature android:name="android.software.leanback" android:required="false" />`,
		`<uses-feature android:name="android.hardware.touchscreen" android:required="false" />`,
		`android:banner="@drawable/mygo_tv_banner"`,
		`<category android:name="android.intent.category.LEANBACK_LAUNCHER" />`,
		`<category android:name="android.intent.category.LAUNCHER" />`,
	} {
		if !strings.Contains(m, s) {
			t.Errorf("no %s in:\n%s", s, m)
		}
	}
	if strings.Index(m, "<uses-feature") > strings.Index(m, "<application") {
		t.Errorf("uses-feature after <application>:\n%s", m)
	}

	dir := t.TempDir()
	src := filepath.Join(dir, "Banner.XML")
	writeBytes(t, src, []byte("<vector/>"))
	if err := writeTVBanner(src, filepath.Join(dir, "res")); err != nil {
		t.Fatal(err)
	}
	if b, err := os.ReadFile(filepath.Join(dir, "res", "drawable", "mygo_tv_banner.xml")); err != nil || string(b) != "<vector/>" {
		t.Errorf("%q, %v", b, err)
	}
}

// android.v1Signing reaches the host's Gradle build as a property, which
// turns the JAR signature on for every signing config.
func TestAndroidV1Signing(t *testing.T) {
	dir := t.TempDir()
	writeBytes(t, filepath.Join(dir, jsonConfig), []byte(`{"android": {"v1Signing": true}}`))
	c, err := loadConfig(dir)
	if err != nil || !c.Android.V1Signing {
		t.Fatalf("%+v, %v", c.Android, err)
	}
	props := map[string]string{}
	c.Android.packagingProps(props)
	if props["mygoV1Signing"] != "true" {
		t.Errorf("props %v", props)
	}
	src, err := fs.ReadFile(androidHost.Files, "app/build.gradle.kts")
	if err != nil {
		t.Fatal(err)
	}
	if want := `if (prop("mygoV1Signing") == "true") configureEach { enableV1Signing = true }`; !strings.Contains(string(src), want) {
		t.Errorf("build.gradle.kts has no %s", want)
	}
}

// android.identifier is the Android app's package, in place of the
// identifier, for an app whose package was settled before it moved to
// MyGo: Android builds, their development app and Google Play's uploads
// use it, every other platform the identifier.
func TestAndroidIdentifier(t *testing.T) {
	dir := t.TempDir()
	writeBytes(t, filepath.Join(dir, jsonConfig), []byte(`{"identifier": "dev.example.app", "android": {"identifier": "com.example.app_old"}}`))
	c, err := loadConfig(dir)
	if err != nil {
		t.Fatal(err)
	}
	if got := c.forAndroid().Identifier; got != "com.example.app_old" {
		t.Errorf("Android's identifier %q", got)
	}
	if got := devConfig(c.forAndroid()).Identifier; got != "com.example.app_old.dev" {
		t.Errorf("Android's development identifier %q", got)
	}
	if c.Identifier != "dev.example.app" {
		t.Errorf("the other platforms' identifier became %q", c.Identifier)
	}
	c.Android.Identifier = ""
	if got := c.forAndroid().Identifier; got != "dev.example.app" {
		t.Errorf("without android.identifier, Android's is %q", got)
	}
	for _, id := range []string{"app", "com.1example", "com.example-app", "com..example", "com.example."} {
		writeBytes(t, filepath.Join(dir, jsonConfig), []byte(`{"android": {"identifier": "`+id+`"}}`))
		if _, err := loadConfig(dir); err == nil || !strings.Contains(err.Error(), "android.identifier") {
			t.Errorf("%s: %v", id, err)
		}
	}
}

// mygo build -debug makes the release build debuggable, through a property
// of the host's Gradle build, so that run-as and a debugger reach an app
// signed as the releases are.
func TestAndroidDebuggable(t *testing.T) {
	src, err := fs.ReadFile(androidHost.Files, "app/build.gradle.kts")
	if err != nil {
		t.Fatal(err)
	}
	release := string(src)[strings.Index(string(src), "release {"):]
	if want := `isDebuggable = prop("mygoDebuggable") == "true"`; !strings.Contains(release[:strings.Index(release, "\n        }")], want) {
		t.Errorf("the release build type has no %s", want)
	}
}

// ios.identifier is the iOS app's bundle identifier, in place of the
// identifier, for an app whose bundle identifier was settled before it
// moved to MyGo: iOS builds and their development app use it, every other
// platform the identifier.
func TestIOSIdentifier(t *testing.T) {
	dir := t.TempDir()
	writeBytes(t, filepath.Join(dir, jsonConfig), []byte(`{"identifier": "dev.example.app", "ios": {"identifier": "com.example.App-Old"}}`))
	c, err := loadConfig(dir)
	if err != nil {
		t.Fatal(err)
	}
	if got := c.forIOS().Identifier; got != "com.example.App-Old" {
		t.Errorf("iOS's identifier %q", got)
	}
	if got := devConfig(c.forIOS()).Identifier; got != "com.example.App-Old.dev" {
		t.Errorf("iOS's development identifier %q", got)
	}
	if c.Identifier != "dev.example.app" || c.forAndroid().Identifier != "dev.example.app" {
		t.Errorf("the other platforms' identifier became %q", c.Identifier)
	}
	c.IOS.Identifier = ""
	if got := c.forIOS().Identifier; got != "dev.example.app" {
		t.Errorf("without ios.identifier, iOS's is %q", got)
	}
	for _, id := range []string{"app", "com.example_app", "com..example", "com.example.", "com.exämple"} {
		writeBytes(t, filepath.Join(dir, jsonConfig), []byte(`{"ios": {"identifier": "`+id+`"}}`))
		if _, err := loadConfig(dir); err == nil || !strings.Contains(err.Error(), "ios.identifier") {
			t.Errorf("%s: %v", id, err)
		}
	}
}

// With a launcherAlias, TV's launcher entry goes with the phone's to the
// alias, so MyGoActivity keeps none and each launcher shows one entry.
func TestAndroidTVBannerWithAlias(t *testing.T) {
	m := string(androidManifest(&Config{Android: Android{TVBanner: "tv.png", LauncherAlias: "com.example.old.MainActivity"}}, nil))
	alias := strings.Index(m, "<activity-alias")
	if alias < 0 || strings.Count(m, "LEANBACK_LAUNCHER") != 1 || strings.Index(m, "LEANBACK_LAUNCHER") < alias {
		t.Errorf("LEANBACK_LAUNCHER not in the alias alone:\n%s", m)
	}
}

func TestAndroidManifestAllFilesAccessKeepsLegacyStorage(t *testing.T) {
	if m := string(androidManifest(&Config{Android: Android{Permissions: []string{"CAMERA"}}}, nil)); strings.Contains(m, "requestLegacyExternalStorage") {
		t.Fatalf("manifest without MANAGE_EXTERNAL_STORAGE asks for legacy storage:\n%s", m)
	}
	for _, p := range []string{"MANAGE_EXTERNAL_STORAGE", "android.permission.MANAGE_EXTERNAL_STORAGE"} {
		m := string(androidManifest(&Config{Android: Android{Permissions: []string{p}}}, nil))
		if !strings.Contains(m, `<uses-permission android:name="android.permission.MANAGE_EXTERNAL_STORAGE" />`) ||
			!strings.Contains(m, `android:requestLegacyExternalStorage="true"`) {
			t.Fatalf("manifest of %s:\n%s", p, m)
		}
	}
}
