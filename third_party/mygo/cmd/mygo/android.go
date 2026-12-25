package main

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"html"
	"image"
	"image/color"
	"image/draw"
	"image/png"
	"io"
	"io/fs"
	"net"
	"net/url"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"slices"
	"sort"
	"strconv"
	"strings"

	androidHost "github.com/egoist/mygo/internal/mobile/android"
)

// The Android app is the Kotlin host (internal/mobile/android), a Gradle
// project mygo build writes into .mygo/android and builds, with the app's
// Go code built as a shared library for each ABI by the NDK's clang:
// Android loads Go into its process, which needs cgo to link. Gradle
// builds the .apk and the .aab with the SDK's tools.

// androidABIs are the ABIs apps ship for: what Google Play asks of apps
// with native code, and the emulators'.
var androidABIs = []struct{ abi, goarch, triple string }{
	{"arm64-v8a", "arm64", "aarch64-linux-android"},
	{"armeabi-v7a", "arm", "armv7a-linux-androideabi"},
	{"x86_64", "amd64", "x86_64-linux-android"},
}

// androidABI is the Android name of an ABI named by it or by its GOARCH,
// or "".
func androidABI(name string) string {
	for _, a := range androidABIs {
		if name == a.abi || name == a.goarch {
			return a.abi
		}
	}
	return ""
}

// allows reports whether the app is built for abi (android.abis).
func (o Android) allows(abi string) bool {
	return len(o.ABIs) == 0 || slices.ContainsFunc(o.ABIs, func(a string) bool { return androidABI(a) == abi })
}

// buildABIs are the ABIs a build for arch makes: arch's, or every one
// android.abis allows when arch is "".
func (o Android) buildABIs(arch string) ([]string, error) {
	if arch != "" {
		abi := androidABI(arch)
		if abi == "" {
			return nil, fmt.Errorf("unknown Android architecture %q: arm64, arm or amd64", arch)
		}
		if !o.allows(abi) {
			return nil, fmt.Errorf("android.abis leaves out %s", arch)
		}
		return []string{abi}, nil
	}
	var abis []string
	for _, a := range androidABIs {
		if o.allows(a.abi) {
			abis = append(abis, a.abi)
		}
	}
	return abis, nil
}

// androidToolchain is the Android SDK, its NDK and the JDK Gradle runs on.
type androidToolchain struct {
	sdk, ndk, ndkBin, javaHome string
}

func newAndroidToolchain() (*androidToolchain, error) {
	t := &androidToolchain{sdk: findAndroidSDK()}
	if t.sdk == "" {
		return nil, errors.New("no Android SDK: install Android Studio, or set ANDROID_HOME")
	}
	ndk := findAndroidNDK(t.sdk)
	if ndk == "" {
		return nil, errors.New("no Android NDK: install it in Android Studio (SDK Manager › SDK Tools › NDK), or set ANDROID_NDK_HOME")
	}
	hosts, _ := filepath.Glob(filepath.Join(ndk, "toolchains", "llvm", "prebuilt", "*", "bin"))
	if len(hosts) == 0 {
		return nil, fmt.Errorf("the NDK in %s has no clang", ndk)
	}
	t.ndk, t.ndkBin = ndk, hosts[0]
	t.javaHome = findJavaHome()
	return t, nil
}

// findAndroidSDK returns the directory of the Android SDK, in ANDROID_HOME
// or its usual place, or "".
func findAndroidSDK() string {
	home, _ := os.UserHomeDir()
	for _, d := range []string{os.Getenv("ANDROID_HOME"), os.Getenv("ANDROID_SDK_ROOT"),
		filepath.Join(home, "Library", "Android", "sdk"), filepath.Join(home, "Android", "Sdk"),
		filepath.Join(os.Getenv("LOCALAPPDATA"), "Android", "Sdk")} {
		if d != "" && isDir(filepath.Join(d, "platforms")) {
			return d
		}
	}
	return ""
}

// findAndroidNDK returns the directory of the NDK, in ANDROID_NDK_HOME or
// the newest of the SDK's, or "".
func findAndroidNDK(sdk string) string {
	if ndk := os.Getenv("ANDROID_NDK_HOME"); ndk != "" {
		return ndk
	}
	versions, _ := filepath.Glob(filepath.Join(sdk, "ndk", "*"))
	sort.Slice(versions, func(i, j int) bool { return versionLess(filepath.Base(versions[i]), filepath.Base(versions[j])) })
	if len(versions) == 0 {
		return ""
	}
	return versions[len(versions)-1]
}

// findJavaHome returns the JDK Gradle runs on, in JAVA_HOME or Android
// Studio's, or "": then Gradle looks for java itself.
func findJavaHome() string {
	if h := os.Getenv("JAVA_HOME"); h != "" {
		return h
	}
	home, _ := os.UserHomeDir()
	for _, d := range []string{"/Applications/Android Studio.app/Contents/jbr/Contents/Home",
		filepath.Join(home, "Applications", "Android Studio.app", "Contents", "jbr", "Contents", "Home"),
		"/opt/android-studio/jbr", filepath.Join(os.Getenv("ProgramFiles"), "Android", "Android Studio", "jbr")} {
		if isDir(d) {
			return d
		}
	}
	return ""
}

// sdkTool returns the path of a tool in a directory of the SDK, or its name
// to find on the PATH.
func sdkTool(dir, name string) string {
	if sdk := findAndroidSDK(); sdk != "" {
		p := filepath.Join(sdk, dir, name)
		if runtime.GOOS == "windows" {
			p += ".exe"
		}
		if fileExists(p) {
			return p
		}
	}
	return name
}

// versionLess orders NDK versions, 27.1.12297006 after 27.0.12077973.
func versionLess(a, b string) bool {
	pa, pb := strings.Split(a, "."), strings.Split(b, ".")
	for i := 0; i < len(pa) && i < len(pb); i++ {
		na, _ := strconv.Atoi(pa[i])
		nb, _ := strconv.Atoi(pb[i])
		if na != nb {
			return na < nb
		}
	}
	return len(pa) < len(pb)
}

// buildGo builds the app's Go code for abi into jniLibs/<abi>/libmygoapp.so.
func (t *androidToolchain) buildGo(ctx context.Context, c, dc *Config, tk *task, opts buildOptions, abi, jniLibs string) error {
	var a struct{ abi, goarch, triple string }
	for _, x := range androidABIs {
		if x.abi == abi {
			a = x
		}
	}
	env := []string{"GOOS=android", "GOARCH=" + a.goarch, "CGO_ENABLED=1", "CC=" + t.clang(c, abi),
		// 16 KB pages, which new devices have and Google Play asks for,
		// after the user's flags, which replacing them would drop.
		"CGO_LDFLAGS=" + androidCgoLDFlags(os.Getenv("CGO_LDFLAGS"))}
	if a.goarch == "arm" {
		env = append(env, "GOARM=7")
	}
	overlay, err := writeOverlay(filepath.Join(opts.work, "overlay-android.json"), opts.overlay)
	if err != nil {
		return err
	}
	buildFlags := productionTags(opts.debug)
	if overlay != "" {
		buildFlags = append(buildFlags, "-overlay", overlay)
	}
	ldflags := "-s -w" + packageFlags(dc, "android")
	if !opts.debug {
		ldflags += " -X github.com/egoist/mygo.production=1"
	}
	ldflags += " -X " + ldflagsQuote("runtime.godebugDefault="+androidGodebugDefault(ctx, c, env, buildFlags))
	ldflags += extraLDFlags()
	flags := append([]string{"-trimpath", "-buildmode=c-shared", "-ldflags", ldflags}, buildFlags...)
	out := filepath.Join(jniLibs, abi, "libmygoapp.so")
	if err := os.MkdirAll(filepath.Dir(out), 0o755); err != nil {
		return err
	}
	tk.set("compiling Go for " + abi)
	if err := goBuild(ctx, c, tk, out, env, flags...); err != nil {
		return err
	}
	os.Remove(strings.TrimSuffix(out, ".so") + ".h")
	natives, err := c.natives("android", a.goarch)
	if err != nil {
		return err
	}
	for _, n := range natives {
		if !strings.HasSuffix(n.name, ".so") {
			continue
		}
		data, err := os.ReadFile(n.path)
		if err != nil {
			return fmt.Errorf("read android native library %s: %w", n.name, err)
		}
		if err := os.WriteFile(filepath.Join(jniLibs, abi, filepath.Base(n.name)), data, 0o755); err != nil {
			return fmt.Errorf("stage android native library %s: %w", n.name, err)
		}
	}
	return checkSize(out, opts.maxSize)
}

// androidGodebugDefault returns runtime.godebugDefault for an Android c-shared
// build: the main package's DefaultGODEBUG (from go.mod and //go:debug) merged
// with madvdontneed=1. Go defaults madvdontneed to 1 on GOOS=linux but leaves
// GOOS=android on MADV_FREE, and an Android c-shared library starts with an
// empty environment so GODEBUG in the host process is never read at startup.
func androidGodebugDefault(ctx context.Context, c *Config, env, buildFlags []string) string {
	var out bytes.Buffer
	args := append([]string{"list", "-f", "{{.DefaultGODEBUG}}"}, buildFlags...)
	args = append(args, c.Main)
	cmd := goCommandContext(ctx, c.root, env, args...)
	cmd.Stdout = &out
	cmd.Stderr = io.Discard
	if err := cmd.Run(); err != nil {
		return "madvdontneed=1"
	}
	return mergeGodebugDefault(out.String())
}

// mergeGodebugDefault appends madvdontneed=1 to base unless base already sets
// madvdontneed, preserving existing settings from go.mod or //go:debug.
func mergeGodebugDefault(base string) string {
	base = strings.TrimSpace(base)
	if base == "" {
		return "madvdontneed=1"
	}
	for item := range strings.SplitSeq(base, ",") {
		if strings.HasPrefix(item, "madvdontneed=") {
			return base
		}
	}
	return base + ",madvdontneed=1"
}

// clang is the NDK's compiler for abi.
func (t *androidToolchain) clang(c *Config, abi string) string {
	triple := ""
	for _, x := range androidABIs {
		if x.abi == abi {
			triple = x.triple
		}
	}
	clang := filepath.Join(t.ndkBin, triple+strconv.Itoa(max(c.Android.MinSdk, 21))+"-clang")
	if runtime.GOOS == "windows" {
		clang += ".cmd"
	}
	return clang
}

// project writes the host's Gradle project into dir, where Gradle keeps
// its outputs between builds, and leaves files that did not change as
// they are.
func (t *androidToolchain) project(dir string, g AndroidGradle) error {
	return fs.WalkDir(androidHost.Files, ".", func(path string, d fs.DirEntry, err error) error {
		if err != nil || path == "." {
			return err
		}
		dst := filepath.Join(dir, filepath.FromSlash(path))
		if d.IsDir() {
			return os.MkdirAll(dst, 0o755)
		}
		data, err := fs.ReadFile(androidHost.Files, path)
		if err != nil {
			return err
		}
		if path == "gradle/wrapper/gradle-wrapper.properties" {
			data = gradleWrapperProperties(data, g)
		}
		if old, err := os.ReadFile(dst); err == nil && bytes.Equal(old, data) {
			return nil
		}
		mode := os.FileMode(0o644)
		if filepath.Base(path) == "gradlew" {
			mode = 0o755
		}
		return os.WriteFile(dst, data, mode)
	})
}

// gradleWrapperProperties returns the wrapper's properties with
// android.gradle's mirror and timeout in place of the host's.
func gradleWrapperProperties(data []byte, g AndroidGradle) []byte {
	lines := strings.Split(string(data), "\n")
	for i, l := range lines {
		key, value, _ := strings.Cut(l, "=")
		switch {
		case key == "distributionUrl" && g.Mirror != "":
			value = strings.ReplaceAll(value, `\:`, ":")
			zip := value[strings.LastIndexByte(value, '/')+1:]
			u := strings.TrimSuffix(g.Mirror, "/") + "/" + zip
			// As Gradle writes it: a backslash escapes these in a value.
			u = strings.NewReplacer(`\`, `\\`, ":", `\:`, "=", `\=`).Replace(u)
			lines[i] = key + "=" + u
		case key == "networkTimeout" && g.NetworkTimeout > 0:
			lines[i] = key + "=" + strconv.Itoa(g.NetworkTimeout)
		}
	}
	return []byte(strings.Join(lines, "\n"))
}

// manifest is the app's AndroidManifest.xml: its permissions and URL
// schemes over the host's.
func androidManifest(c *Config, plugins mobilePlugins) []byte {
	perms := []string{"android.permission.INTERNET", "android.permission.ACCESS_NETWORK_STATE", "android.permission.POST_NOTIFICATIONS"}
	for _, p := range append(plugins.permissions(), c.Android.Permissions...) {
		if !strings.Contains(p, ".") {
			p = "android.permission." + p
		}
		if !slices.Contains(perms, p) {
			perms = append(perms, p)
		}
	}
	var b strings.Builder
	b.WriteString(`<manifest xmlns:android="http://schemas.android.com/apk/res/android">` + "\n")
	for _, p := range perms {
		fmt.Fprintf(&b, "    <uses-permission android:name=\"%s\" />\n", xmlEscape(p))
	}
	banner, leanback := "", ""
	if c.Android.TVBanner != "" {
		// Android TV: an entry on its launcher, and no touchscreen needed.
		b.WriteString(`    <uses-feature android:name="android.software.leanback" android:required="false" />
    <uses-feature android:name="android.hardware.touchscreen" android:required="false" />
`)
		banner = "\n        android:banner=\"@drawable/mygo_tv_banner\""
		leanback = "\n                <category android:name=\"android.intent.category.LEANBACK_LAUNCHER\" />"
	}
	theme := c.Android.windowTheme()
	if c.Android.Splash != "" || c.Android.HideSplashIcon {
		theme = androidSplashTheme
	}
	security := ""
	if len(c.Android.cleartextHosts(c.DevURL)) > 0 {
		security = "\n        android:networkSecurityConfig=\"@xml/" + androidNetworkSecurity + "\""
	}
	// An app that reads the shared storage by path (All files access from
	// Android 11) keeps the storage permissions' access to it on Android
	// 10, which would otherwise give it media alone; later versions ignore
	// it.
	if slices.Contains(perms, "android.permission.MANAGE_EXTERNAL_STORAGE") {
		security += "\n        android:requestLegacyExternalStorage=\"true\""
	}
	b.WriteString(`    <application
        android:label="${mygoAppName}"
        android:icon="${mygoIcon}"` + banner + security + `
        android:supportsRtl="true"
        android:enableOnBackInvokedCallback="true"
        android:theme="@style/` + theme + `">
        <activity
            android:name="dev.mygo.MyGoActivity"
            android:exported="true"
            android:launchMode="singleTask"
            android:configChanges="orientation|screenSize|screenLayout|smallestScreenSize|keyboard|keyboardHidden|navigation|uiMode|fontScale|density|locale|layoutDirection"
            android:windowSoftInputMode="adjustResize">
`)
	launcher := `            <intent-filter>
                <action android:name="android.intent.action.MAIN" />
                <category android:name="android.intent.category.LAUNCHER" />` + leanback + `
            </intent-filter>
`
	// With a launcherAlias the launcher's entry is the alias's alone: one icon.
	alias := c.Android.LauncherAlias
	if alias == "" {
		b.WriteString(launcher)
	}
	for _, s := range c.URLSchemes {
		fmt.Fprintf(&b, `            <intent-filter>
                <action android:name="android.intent.action.VIEW" />
                <category android:name="android.intent.category.DEFAULT" />
                <category android:name="android.intent.category.BROWSABLE" />
                <data android:scheme="%s" />
            </intent-filter>
`, xmlEscape(s))
	}
	for _, l := range c.Android.AppLinks {
		// One filter a host: Android verifies the hosts of a filter together.
		// A path keeps the host's other pages in the browser.
		h, path, ok := strings.Cut(l, "/")
		data := fmt.Sprintf(`android:host="%s"`, xmlEscape(h))
		if ok {
			data += fmt.Sprintf(` android:path="%s"`, xmlEscape("/"+path))
		}
		fmt.Fprintf(&b, `            <intent-filter android:autoVerify="true">
                <action android:name="android.intent.action.VIEW" />
                <category android:name="android.intent.category.DEFAULT" />
                <category android:name="android.intent.category.BROWSABLE" />
                <data android:scheme="https" %s />
            </intent-filter>
`, data)
	}
	mimeFilter := func(action, mimeType string) {
		fmt.Fprintf(&b, `            <intent-filter>
                <action android:name="%s" />
                <category android:name="android.intent.category.DEFAULT" />
                <data android:mimeType="%s" />
            </intent-filter>
`, xmlEscape(action), xmlEscape(mimeType))
	}
	shareMIMEs := make(map[string]bool)
	for _, fa := range c.FileAssociations {
		if !fa.appliesTo("android") {
			continue
		}
		mimeType := fa.MimeType
		if mimeType == "" && len(fa.Ext) > 0 {
			mimeType, _ = c.mimeType(fa)
		}
		if mimeType == "" || shareMIMEs[mimeType] {
			continue
		}
		shareMIMEs[mimeType] = true
		// File associations are also Android's share target declaration. Keep
		// each action in its own filter so Android can match the same MIME type
		// for opening one file and sharing one or many files.
		for _, action := range []string{"android.intent.action.VIEW", "android.intent.action.SEND", "android.intent.action.SEND_MULTIPLE"} {
			mimeFilter(action, mimeType)
		}
	}
	if c.Android.ReceiveSharedText && !shareMIMEs["text/plain"] {
		mimeFilter("android.intent.action.SEND", "text/plain")
	}
	b.WriteString("        </activity>\n")
	if alias != "" {
		fmt.Fprintf(&b, `        <activity-alias
            android:name=%q
            android:targetActivity="dev.mygo.MyGoActivity"
            android:exported="true">
%s        </activity-alias>
`, alias, launcher)
	}
	for _, x := range plugins.manifestApplication() {
		b.WriteString(x + "\n")
	}
	b.WriteString("    </application>\n</manifest>\n")
	return []byte(b.String())
}

// androidIconSizes are the sizes of a launcher icon, in pixels at each
// density: 48dp. Those of an adaptive icon's layers are 108dp.
var androidIconSizes = map[string]int{"mdpi": 48, "hdpi": 72, "xhdpi": 96, "xxhdpi": 144, "xxxhdpi": 192}

// androidIcons writes the launcher icon at each density into res, with the
// adaptive icon of Android 8.0 and later over it. It reports whether the app
// has one.
func androidIcons(c *Config, res string) (bool, error) {
	var legacy image.Image
	if c.Icon != "" {
		src, err := os.ReadFile(c.path(c.Icon))
		if err != nil {
			return false, err
		}
		if legacy, err = png.Decode(bytes.NewReader(src)); err != nil {
			return false, fmt.Errorf("%s: %v", c.Icon, err)
		}
	}
	if a := c.Android.AdaptiveIcon; a != nil {
		fg, err := writeAdaptiveIcon(c, a, res)
		if err != nil {
			return false, err
		}
		if legacy == nil {
			// Systems older than Android 8.0 show the icon's two layers as one.
			if legacy, err = flattenAdaptiveIcon(fg, a.Background); err != nil {
				return false, err
			}
		}
	}
	if legacy == nil {
		return false, nil
	}
	for density, size := range androidIconSizes {
		if err := writeIconPNG(filepath.Join(res, "mipmap-"+density, "ic_launcher.png"), resize(legacy, size)); err != nil {
			return false, err
		}
	}
	return true, nil
}

func writeIconPNG(path string, img image.Image) error {
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return err
	}
	var b bytes.Buffer
	if err := png.Encode(&b, img); err != nil {
		return err
	}
	return os.WriteFile(path, b.Bytes(), 0o644)
}

// writeAdaptiveIcon writes the layers of an adaptive icon into res, and
// returns its foreground.
func writeAdaptiveIcon(c *Config, a *AndroidAdaptiveIcon, res string) (image.Image, error) {
	src, err := os.ReadFile(c.path(a.Foreground))
	if err != nil {
		return nil, err
	}
	if err := validateIcon(src); err != nil {
		return nil, fmt.Errorf("android.adaptiveIcon.foreground: %w", err)
	}
	fg, err := png.Decode(bytes.NewReader(src))
	if err != nil {
		return nil, fmt.Errorf("%s: %v", a.Foreground, err)
	}
	for density, size := range androidIconSizes {
		if err := writeIconPNG(filepath.Join(res, "mipmap-"+density, "ic_launcher_foreground.png"), resize(fg, size*108/48)); err != nil {
			return nil, err
		}
	}
	files := map[string]string{
		filepath.Join("mipmap-anydpi-v26", "ic_launcher.xml"): `<adaptive-icon xmlns:android="http://schemas.android.com/apk/res/android">
    <background android:drawable="@color/ic_launcher_background" />
    <foreground android:drawable="@mipmap/ic_launcher_foreground" />
</adaptive-icon>
`,
		filepath.Join("values", "mygo_icon.xml"): fmt.Sprintf("<resources>\n    <color name=\"ic_launcher_background\">%s</color>\n</resources>\n", a.Background),
	}
	return fg, writeResFiles(res, files)
}

// flattenAdaptiveIcon draws what launchers show of an adaptive icon, the
// middle 72/108 of its foreground, over its background.
func flattenAdaptiveIcon(fg image.Image, background string) (image.Image, error) {
	col, err := parseHexColor(background)
	if err != nil {
		return nil, err
	}
	b := fg.Bounds()
	inset := b.Dx() * 18 / 108
	out := image.NewNRGBA(image.Rect(0, 0, b.Dx()-2*inset, b.Dy()-2*inset))
	draw.Draw(out, out.Bounds(), image.NewUniform(color.NRGBA{col[0], col[1], col[2], 255}), image.Point{}, draw.Src)
	draw.Draw(out, out.Bounds(), fg, b.Min.Add(image.Pt(inset, inset)), draw.Over)
	return out, nil
}

// androidSplashTheme is the style the manifest names with android.splash or
// android.hideSplashIcon: the host's theme, which a resource of the same name
// could not replace in its source set, with the splash screen's color and
// icon.
const androidSplashTheme = "Theme.MyGo.Splash"

const androidTransparentNavigationTheme = "Theme.MyGo.TransparentNavigation"

func (o Android) windowTheme() string {
	if o.DisableNavigationBarContrast {
		return androidTransparentNavigationTheme
	}
	return "Theme.MyGo"
}

func writeAndroidTheme(res string, options Android) error {
	if options.DisableNavigationBarContrast {
		style := func(items string) string {
			return "<resources>\n    <style name=\"" + androidTransparentNavigationTheme +
				"\" parent=\"Theme.MyGo\">\n" + items + "    </style>\n</resources>\n"
		}
		const item = "        <item name=\"android:enforceNavigationBarContrast\">false</item>\n"
		if err := writeResFiles(res, map[string]string{
			filepath.Join("values", "mygo_navigation.xml"):     style(""),
			filepath.Join("values-v29", "mygo_navigation.xml"): style(item),
		}); err != nil {
			return err
		}
	}
	if options.Splash != "" || options.HideSplashIcon {
		return writeAndroidSplash(res, options)
	}
	return nil
}

// writeAndroidSplash writes the style of the splash screen into res. Android
// 12 and later take its color from windowSplashScreenBackground and show
// the app's icon on it unless windowSplashScreenAnimatedIcon hides it, and
// earlier systems show the window's background while the app starts.
// o.SplashDark, if any, is the color in dark mode.
func writeAndroidSplash(res string, o Android) error {
	style := func(items string) string {
		return `<resources>
    <style name="` + androidSplashTheme + `" parent="` + o.windowTheme() + `">
` + items + `    </style>
</resources>
`
	}
	color := func(c string) string {
		return fmt.Sprintf("<resources>\n    <color name=\"mygo_splash\">%s</color>\n</resources>\n", c)
	}
	files := map[string]string{}
	var items, v31 string
	if o.Splash != "" {
		files[filepath.Join("values", "mygo_splash_color.xml")] = color(o.Splash)
		if o.SplashDark != "" {
			files[filepath.Join("values-night", "mygo_splash_color.xml")] = color(o.SplashDark)
		}
		items = "        <item name=\"android:windowBackground\">@color/mygo_splash</item>\n"
		v31 = "        <item name=\"android:windowSplashScreenBackground\">@color/mygo_splash</item>\n"
	}
	if o.HideSplashIcon {
		v31 += "        <item name=\"android:windowSplashScreenAnimatedIcon\">@android:color/transparent</item>\n"
	}
	files[filepath.Join("values", "mygo_splash.xml")] = style(items)
	files[filepath.Join("values-v31", "mygo_splash.xml")] = style(items + v31)
	return writeResFiles(res, files)
}

// writeTVBanner copies the banner of Android TV's launcher into res as
// drawable/mygo_tv_banner, a PNG or a vector drawable.
func writeTVBanner(src, res string) error {
	data, err := os.ReadFile(src)
	if err != nil {
		return fmt.Errorf("android.tvBanner: %w", err)
	}
	return writeResFiles(res, map[string]string{
		filepath.Join("drawable", "mygo_tv_banner"+strings.ToLower(filepath.Ext(src))): string(data),
	})
}

// androidNetworkSecurity is the network security configuration the
// manifest names when the app may reach hosts over plain http.
const androidNetworkSecurity = "mygo_network_security"

// cleartextHosts returns the hosts the app may reach over plain http: the
// loopback with cleartextLocalhost, and in development builds also the dev
// server's host, which a device that isn't reaching it through adb reverse
// loads from the network (Capacitor's and Expo's live reload do the same).
// Release builds without cleartextLocalhost have none.
func (a *Android) cleartextHosts(devURL string) []string {
	if !a.dev && !a.CleartextLocalhost {
		return nil
	}
	hosts := []string{"localhost", "127.0.0.1", "::1"}
	if !a.dev || devURL == "" {
		return hosts
	}
	if u, err := url.Parse(devURL); err == nil && u.Scheme == "http" && u.Hostname() != "" && !slices.Contains(hosts, u.Hostname()) {
		hosts = append(hosts, u.Hostname())
	}
	return hosts
}

// writeAndroidNetworkSecurity writes the network security configuration that
// lets the app reach hosts over plain http. Everything else keeps the
// system's default, https only.
func writeAndroidNetworkSecurity(res string, hosts []string) error {
	var b strings.Builder
	b.WriteString("<network-security-config>\n    <domain-config cleartextTrafficPermitted=\"true\">\n")
	for _, h := range hosts {
		fmt.Fprintf(&b, "        <domain includeSubdomains=\"false\">%s</domain>\n", html.EscapeString(h))
	}
	b.WriteString("    </domain-config>\n</network-security-config>\n")
	return writeResFiles(res, map[string]string{filepath.Join("xml", androidNetworkSecurity+".xml"): b.String()})
}

func writeResFiles(res string, files map[string]string) error {
	for name, content := range files {
		path := filepath.Join(res, name)
		if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
			return err
		}
		if err := os.WriteFile(path, []byte(content), 0o644); err != nil {
			return err
		}
	}
	return nil
}

// packagingProps sets the Gradle properties of how the APK holds the app's
// native libraries.
func (o Android) packagingProps(props map[string]string) {
	if o.ExtractNativeLibs {
		props["mygoExtractNativeLibs"] = "true"
	}
	if o.V1Signing {
		props["mygoV1Signing"] = "true"
	}
}

// versionCode is the integer version Google Play orders uploads by.
func (o Android) versionCode(version string) int {
	if o.VersionCode > 0 {
		return o.VersionCode
	}
	p := strings.SplitN(strings.SplitN(version, "-", 2)[0], ".", 3)
	n := 0
	for i, mul := range []int{10000, 100, 1} {
		if i < len(p) {
			v, _ := strconv.Atoi(p[i])
			n += v * mul
		}
	}
	return max(n, 1)
}

// gradle builds the app with the host's project in dir: tasks such as
// :app:assembleRelease, with the app's Go libraries in jniLibs and its
// resources, manifest and icons in work. A debug build is debuggable, a
// release one too (mygo build -debug).
func (t *androidToolchain) gradle(ctx context.Context, c, dc *Config, dir, work, jniLibs string, debug bool, tasks ...string) error {
	res := filepath.Join(work, "res")
	os.RemoveAll(res)
	hasIcon, err := androidIcons(dc, res)
	if err != nil {
		return err
	}
	if err := writeAndroidTheme(res, dc.Android); err != nil {
		return err
	}
	if b := dc.Android.TVBanner; b != "" {
		if err := writeTVBanner(dc.path(b), res); err != nil {
			return err
		}
	}
	if hosts := dc.Android.cleartextHosts(dc.DevURL); len(hosts) > 0 {
		if err := writeAndroidNetworkSecurity(res, hosts); err != nil {
			return err
		}
	}
	plugins, err := c.mobilePlugins("android")
	if err != nil {
		return err
	}
	if err := plugins.writeKotlin(filepath.Join(dir, "mygo", "src", "main", "java", "dev", "mygo")); err != nil {
		return err
	}
	manifest := filepath.Join(work, "AndroidManifest.xml")
	if err := os.WriteFile(manifest, androidManifest(dc, plugins), 0o644); err != nil {
		return err
	}
	assets := filepath.Join(work, "assets")
	os.RemoveAll(assets)
	list, err := dc.resourcesWith("android", "arm64", nil, reservedNames(dc, "android")...)
	if err != nil {
		return err
	}
	if err := os.MkdirAll(filepath.Join(assets, "resources"), 0o755); err != nil {
		return err
	}
	if err := copyResources(list, filepath.Join(assets, "resources")); err != nil {
		return err
	}
	mods, err := c.phoneModules("android", debug)
	if err != nil {
		return err
	}
	nativeModules, err := androidModules(mods, dir)
	if err != nil {
		return err
	}
	props := map[string]string{
		"mygoNativeModules":      nativeModules,
		"mygoNdk":                t.ndk,
		"mygoAbis":               strings.Join(abisIn(jniLibs), ","),
		"mygoApplicationId":      dc.Identifier,
		"mygoAppName":            dc.Name,
		"mygoVersionCode":        strconv.Itoa(dc.Android.versionCode(dc.Version)),
		"mygoVersionName":        dc.Version,
		"mygoMinSdk":             strconv.Itoa(dc.Android.MinSdk),
		"mygoJniLibs":            jniLibs,
		"mygoAssets":             assets,
		"mygoRes":                res,
		"mygoManifest":           manifest,
		"mygoPluginDependencies": strings.Join(plugins.dependencies(), ","),
	}
	if hasIcon {
		props["mygoIcon"] = "@mipmap/ic_launcher"
	}
	if debug {
		props["mygoDebuggable"] = "true"
	}
	dc.Android.packagingProps(props)
	if ks := dc.Android.Keystore; ks != "" {
		pass := os.Getenv("MYGO_ANDROID_KEYSTORE_PASSWORD")
		if pass == "" {
			return errors.New("android.keystore needs its password in MYGO_ANDROID_KEYSTORE_PASSWORD")
		}
		props["mygoKeystore"] = c.path(ks)
		props["mygoKeystorePassword"] = pass
		props["mygoKeyAlias"] = dc.Android.KeyAlias
		if kp := os.Getenv("MYGO_ANDROID_KEY_PASSWORD"); kp != "" {
			props["mygoKeyPassword"] = kp
		}
	}
	args := []string{"-q", "--console=plain"}
	keys := make([]string, 0, len(props))
	for k := range props {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	var env []string
	for _, k := range keys {
		// Passwords go in the environment, out of the command line that
		// other users' ps shows.
		env = append(env, "ORG_GRADLE_PROJECT_"+k+"="+props[k])
	}
	args = append(args, tasks...)
	gradlew := filepath.Join(dir, "gradlew")
	if runtime.GOOS == "windows" {
		gradlew += ".bat"
	}
	cmd := exec.CommandContext(ctx, gradlew, args...)
	cmd.Dir = dir
	cmd.Env = append(os.Environ(), "ANDROID_HOME="+t.sdk)
	if t.javaHome != "" {
		cmd.Env = append(cmd.Env, "JAVA_HOME="+t.javaHome)
	}
	cmd.Env = append(cmd.Env, env...)
	if out, err := cmd.CombinedOutput(); err != nil {
		return fmt.Errorf("gradle failed: %v\n%s", err, bytes.TrimSpace(out))
	}
	return nil
}

// androidSkipABIWarning formats the warning printed when an automatic
// multi-ABI build skips an ABI that a plugin's native library lacks.
func androidSkipABIWarning(abi string, miss *missingNativeError) string {
	plugin := filepath.Base(miss.pkgDir)
	return fmt.Sprintf("skipping %s: plugin %q (%s) has no build for %s; set android.abis to 64-bit ABIs (e.g. [\"arm64\", \"amd64\"]) to silence this warning", abi, plugin, miss.library, miss.target)
}

// abisIn returns the ABIs that Go was built for in jniLibs, which the
// native modules' C builds for too.
func abisIn(jniLibs string) []string {
	var abis []string
	entries, _ := os.ReadDir(jniLibs)
	for _, e := range entries {
		if e.IsDir() {
			abis = append(abis, e.Name())
		}
	}
	return abis
}

// buildAndroid builds the app for Android: an .apk and an .aab for Google
// Play, for every ABI, or one (android/arm64, android/arm, android/amd64).
func buildAndroid(c *Config, opts buildOptions, arch string) ([]string, error) {
	c = c.forAndroid()
	t, err := newAndroidToolchain()
	if err != nil {
		return nil, err
	}
	abis, err := c.Android.buildABIs(arch)
	if err != nil {
		return nil, err
	}
	dir := c.path(filepath.Join(".mygo", "android"))
	if err := t.project(dir, c.Android.Gradle); err != nil {
		return nil, err
	}
	work := filepath.Join(opts.work, "android")
	jniLibs := filepath.Join(work, "jniLibs")
	os.RemoveAll(jniLibs)
	tk := con.start("Building for Android")
	err = func() error {
		// Their generated Go, which the app's compiles with, is fresh.
		if _, err := c.phoneModules("android", opts.debug); err != nil {
			return err
		}
		autoABIs := arch == "" && len(c.Android.ABIs) == 0
		built := 0
		var lastSkipErr error
		for _, abi := range abis {
			if autoABIs {
				var goarch string
				for _, x := range androidABIs {
					if x.abi == abi {
						goarch = x.goarch
					}
				}
				if _, err := c.natives("android", goarch); err != nil {
					if miss, ok := errors.AsType[*missingNativeError](err); ok {
						warnf("%s", androidSkipABIWarning(abi, miss))
						lastSkipErr = err
						continue
					}
					return err
				}
			}
			if err := t.buildGo(context.Background(), c, c, tk, opts, abi, jniLibs); err != nil {
				return err
			}
			built++
		}
		if built == 0 && lastSkipErr != nil {
			return lastSkipErr
		}
		tk.set("building the APK and the bundle (Gradle)")
		return t.gradle(context.Background(), c, c, dir, work, jniLibs, opts.debug, ":app:assembleRelease", ":app:bundleRelease")
	}()
	if err := tk.end(err, "Built for Android"); err != nil {
		return nil, err
	}
	warnAPKPageSize(filepath.Join(dir, "app", "build", "outputs", "apk", "release", "app-release.apk"))
	out := c.path(filepath.Join(c.Out, "android"))
	if err := os.MkdirAll(out, 0o755); err != nil {
		return nil, err
	}
	name := c.slug() + "-" + c.Version
	var artifacts []string
	for src, dst := range map[string]string{
		filepath.Join(dir, "app", "build", "outputs", "apk", "release", "app-release.apk"):    name + ".apk",
		filepath.Join(dir, "app", "build", "outputs", "bundle", "release", "app-release.aab"): name + ".aab",
	} {
		data, err := os.ReadFile(src)
		if err != nil {
			return nil, err
		}
		p := filepath.Join(out, dst)
		if err := os.WriteFile(p, data, 0o644); err != nil {
			return nil, err
		}
		artifacts = append(artifacts, p)
	}
	sort.Strings(artifacts)
	if c.Android.Keystore == "" {
		warnf("Signed with the debug key: set android.keystore for Google Play")
	}
	return artifacts, nil
}

// adb runs adb of the SDK.
func adb(serial string, args ...string) *exec.Cmd {
	if serial != "" {
		args = append([]string{"-s", serial}, args...)
	}
	return exec.Command(sdkTool("platform-tools", "adb"), args...)
}

// androidDevice finds the device or emulator to run on: id if set (adb's
// serial, the name of a running emulator's AVD or a device's model), else
// the first adb reaches. An AVD that is not running starts.
func androidDevice(ctx context.Context, id string) (*mobileDevice, error) {
	devs, err := adbDevices()
	if err != nil {
		return nil, fmt.Errorf("adb: %v (install the SDK's platform tools)", err)
	}
	d, err := pickAndroidDevice(devs, id)
	if err == nil {
		return &mobileDevice{platform: "android", id: d.serial, name: d.displayName()}, nil
	}
	avds := listAVDs()
	// One adb lists is starting or stuck, and a second would not start.
	running := slices.ContainsFunc(devs, func(d adbDevice) bool { return d.avd == id })
	if id != "" && !running && slices.Contains(avds, id) {
		booted, err := startAVD(ctx, id)
		if err != nil {
			return nil, err
		}
		return &mobileDevice{platform: "android", id: booted.serial, name: id}, nil
	}
	if id == "" && len(avds) > 0 {
		return nil, fmt.Errorf("%v; or start an emulator with -device %s", err, avds[0])
	}
	return nil, err
}

// buildAndroidDev builds the debug APK for the device's ABI.
func (s *devSession) buildAndroidDev(ctx context.Context, c, dc *Config, t *task, opts buildOptions, stage string) (string, error) {
	tc, err := newAndroidToolchain()
	if err != nil {
		return "", err
	}
	abiOut, err := adb(s.device.id, "shell", "getprop", "ro.product.cpu.abi").Output()
	if err != nil {
		return "", fmt.Errorf("adb: %v", err)
	}
	abi := strings.TrimSpace(string(abiOut))
	if !dc.Android.allows(abi) {
		return "", fmt.Errorf("%s is %s, which android.abis leaves out", s.device.name, abi)
	}
	dir := c.path(filepath.Join(".mygo", "android"))
	if err := tc.project(dir, dc.Android.Gradle); err != nil {
		return "", err
	}
	jniLibs := filepath.Join(opts.work, "jniLibs")
	os.RemoveAll(jniLibs)
	if _, err := c.phoneModules("android", true); err != nil {
		return "", err
	}
	if err := tc.buildGo(ctx, c, dc, t, opts, abi, jniLibs); err != nil {
		return "", err
	}
	// Only Go changed: the app the device has takes the new library, without
	// Gradle.
	key, keyErr := androidHostKey(c, dc, dir)
	if keyErr == nil && key == s.androidHost && s.installedOn == s.device.id {
		lib := filepath.Join(stage, dc.slug()+".lib")
		if err := os.MkdirAll(lib, 0o755); err != nil {
			return "", err
		}
		data, err := os.ReadFile(filepath.Join(jniLibs, abi, "libmygoapp.so"))
		if err != nil {
			return "", err
		}
		return lib, os.WriteFile(filepath.Join(lib, "libmygoapp.so"), data, 0o755)
	}
	s.androidHost = key
	s.installedOn = s.device.id
	t.set("building the APK (Gradle)")
	if err := tc.gradle(ctx, c, dc, dir, opts.work, jniLibs, true, ":app:assembleDebug"); err != nil {
		return "", err
	}
	apk := filepath.Join(stage, dc.slug()+".apk")
	built := filepath.Join(dir, "app", "build", "outputs", "apk", "debug", "app-debug.apk")
	data, err := os.ReadFile(built)
	if err != nil {
		return "", err
	}
	warnAPKPageSize(built)
	if err := os.MkdirAll(apk, 0o755); err != nil {
		return "", err
	}
	// A directory holding the APK, as replacePath and hashTree take.
	return apk, os.WriteFile(filepath.Join(apk, "app.apk"), data, 0o644)
}

// launchAndroid installs the APK and starts the app with env, its log the
// output of the process it returns.
func (s *devSession) launchAndroid(dc *Config, app string, env []string) (*exec.Cmd, func(), error) {
	adb(s.device.id, "shell", "am", "force-stop", dc.Identifier).Run()
	if lib := filepath.Join(app, "libmygoapp.so"); fileExists(lib) {
		if err := s.pushAndroidLib(dc, lib); err != nil {
			return nil, nil, err
		}
	} else {
		apk := filepath.Join(app, "app.apk")
		if out, err := adb(s.device.id, "install", "-r", "-t", apk).CombinedOutput(); err != nil {
			return nil, nil, fmt.Errorf("adb install: %v\n%s", err, bytes.TrimSpace(out))
		}
		// The library of the APK, not the last one pushed.
		adb(s.device.id, "shell", "run-as", dc.Identifier, "rm", "-rf", "files/mygo-dev").Run()
	}
	adb(s.device.id, "logcat", "-c").Run()
	quoted := strings.ReplaceAll(strings.Join(env, "\n"), "'", `'\''`)
	if out, err := adb(s.device.id, "shell", "am start -W -n "+dc.Identifier+"/dev.mygo.MyGoActivity --es mygo.env '"+quoted+"'").CombinedOutput(); err != nil {
		return nil, nil, fmt.Errorf("adb am start: %v\n%s", err, bytes.TrimSpace(out))
	}
	// The app's log: what it writes (the tag mygo) and its crashes: the Go
	// runtime's report of a panic (Go), Java's (AndroidRuntime) and native
	// code's (DEBUG). androidLog reads it.
	cmd := adb(s.device.id, "logcat", "-v", "tag", "-s", "mygo:V", "Go:V", "AndroidRuntime:E", "DEBUG:V")
	serial, id := s.device.id, dc.Identifier
	return cmd, func() { adb(serial, "shell", "am", "force-stop", id).Run() }, nil
}

// pushAndroidLib gives the debuggable app on the device a new library of the
// app's Go code, which the host loads rather than its own (DevLibrary).
func (s *devSession) pushAndroidLib(dc *Config, lib string) error {
	tmp := "/data/local/tmp/mygo-" + dc.Identifier + ".so"
	if out, err := adb(s.device.id, "push", lib, tmp).CombinedOutput(); err != nil {
		return fmt.Errorf("adb push: %v\n%s", err, bytes.TrimSpace(out))
	}
	script := "mkdir -p files/mygo-dev && rm -f files/mygo-dev/libmygoapp.so && cp " + tmp + " files/mygo-dev/libmygoapp.so && chmod 500 files/mygo-dev/libmygoapp.so"
	if out, err := adb(s.device.id, "shell", "run-as "+dc.Identifier+" sh -c '"+script+"'").CombinedOutput(); err != nil {
		return fmt.Errorf("adb run-as: %v\n%s", err, bytes.TrimSpace(out))
	}
	adb(s.device.id, "shell", "rm", "-f", tmp).Run()
	return nil
}

// androidHostKey hashes what an APK holds besides the app's Go code: the host's
// project and the plugins' code in dir, the manifest, the resources and the
// configuration. While it stays, a change of the Go code needs no Gradle.
func androidHostKey(c, dc *Config, dir string) (string, error) {
	h := sha256.New()
	cfg, err := json.Marshal(dc)
	if err != nil {
		return "", err
	}
	h.Write(cfg)
	plugins, err := c.mobilePlugins("android")
	if err != nil {
		return "", err
	}
	h.Write(androidManifest(dc, plugins))
	for _, sub := range []string{"mygo/src", "mygo/build.gradle.kts", "app/build.gradle.kts", "app/src"} {
		if err := hashIfExists(h, filepath.Join(dir, filepath.FromSlash(sub))); err != nil {
			return "", err
		}
	}
	mods, err := c.phoneModules("android", true)
	if err != nil {
		return "", err
	}
	if err := hashModules(h, mods); err != nil {
		return "", err
	}
	for _, p := range plugins {
		if p.Android == nil {
			continue
		}
		files, err := p.sourcesOf(p.Android.Sources)
		if err != nil {
			return "", err
		}
		for _, f := range files {
			if err := hashIfExists(h, f); err != nil {
				return "", err
			}
		}
	}
	res, err := dc.appResources("android", "arm64")
	if err != nil {
		return "", err
	}
	for _, r := range res {
		if err := hashIfExists(h, r.src); err != nil {
			return "", err
		}
	}
	return hex.EncodeToString(h.Sum(nil)), nil
}

func hashIfExists(h io.Writer, path string) error {
	if _, err := os.Stat(path); err != nil {
		return nil
	}
	return hashTree(h, path)
}

// reachDevURL returns the URL at which the device reaches the dev server
// at u: the simulator shares the Mac's network, an iOS device reaches it over
// the network, which the server must listen on, and Android's devices reach
// it at the same port through adb reverse.
func (d *mobileDevice) reachDevURL(u string) (string, error) {
	if d.platform != "android" {
		if !d.physical {
			return u, nil
		}
		ip, err := lanAddress()
		if err != nil {
			return u, fmt.Errorf("%s reaches the dev server over the network, and this computer has none: %v", d.name, err)
		}
		reached, err := lanDevURL(u, ip)
		if err != nil {
			return u, err
		}
		if reached != u {
			warnf("%s loads the dev server at %s: it must listen on the network, as vite --host", d.name, reached)
		}
		return reached, nil
	}
	p, err := url.Parse(u)
	if err != nil {
		return u, err
	}
	port := p.Port()
	if port == "" {
		port = map[string]string{"http": "80", "https": "443"}[p.Scheme]
	}
	if out, err := adb(d.id, "reverse", "tcp:"+port, "tcp:"+port).CombinedOutput(); err != nil {
		return u, fmt.Errorf("adb reverse: %v\n%s", err, bytes.TrimSpace(out))
	}
	if h := p.Hostname(); h != "localhost" && h != "127.0.0.1" {
		return u, nil
	}
	p.Host = "localhost:" + port
	return p.String(), nil
}

// lanDevURL replaces a local host of a URL with ip, what another machine
// reaches this one at. Other hosts stay.
func lanDevURL(u, ip string) (string, error) {
	p, err := url.Parse(u)
	if err != nil {
		return u, err
	}
	switch p.Hostname() {
	case "localhost", "127.0.0.1", "::1":
	default:
		return u, nil
	}
	if port := p.Port(); port != "" {
		p.Host = net.JoinHostPort(ip, port)
	} else {
		p.Host = ip
	}
	return p.String(), nil
}

// lanAddress returns this computer's address on its network. Connecting a
// UDP socket sends nothing: it only picks the route.
func lanAddress() (string, error) {
	conn, err := net.Dial("udp4", "192.0.2.1:9")
	if err != nil {
		return "", err
	}
	defer conn.Close()
	return conn.LocalAddr().(*net.UDPAddr).IP.String(), nil
}

// androidLog reads the lines of logcat -v tag ("E/mygo: text") for the
// console: their text, each line the app wrote once. The Go runtime writes
// what it prints, as panics and println, both to the system's log (the tag
// Go) and to the standard error, which the app's library sends there too
// (the tag mygo), unless the app ends first, as a panic does. Of a line
// both tags have, the second is dropped.
type androidLog struct {
	unmatched [2]map[string]int // by tag (0 Go, 1 mygo): lines the other has not had
	order     [2][]string       // the oldest first, to forget beyond androidLogMemory
}

// androidLogMemory is how many lines of a tag androidLog waits for the
// other to have.
const androidLogMemory = 256

// line returns the text of a line of logcat's and whether to show it.
func (a *androidLog) line(l string) (string, bool) {
	head, text, ok := strings.Cut(l, ": ")
	if !ok && strings.HasSuffix(l, ":") { // an empty line, whose space logcat may trim
		head, ok = l[:len(l)-1], true
	}
	if !ok || len(head) < 3 || head[1] != '/' {
		return l, true
	}
	var tag int
	switch strings.TrimSpace(head[2:]) {
	case "Go":
		tag = 0
	case "mygo":
		tag = 1
	default:
		return text, true
	}
	other := 1 - tag
	if a.unmatched[other][text] > 0 {
		a.forget(other, text)
		return text, false
	}
	if a.unmatched[tag] == nil {
		a.unmatched[tag] = map[string]int{}
	}
	a.unmatched[tag][text]++
	a.order[tag] = append(a.order[tag], text)
	if len(a.order[tag]) > androidLogMemory {
		a.forget(tag, a.order[tag][0])
	}
	return text, true
}

// forget drops the oldest of tag's unmatched lines that are text.
func (a *androidLog) forget(tag int, text string) {
	if a.unmatched[tag][text]--; a.unmatched[tag][text] <= 0 {
		delete(a.unmatched[tag], text)
	}
	if i := slices.Index(a.order[tag], text); i >= 0 {
		a.order[tag] = slices.Delete(a.order[tag], i, i+1)
	}
}
