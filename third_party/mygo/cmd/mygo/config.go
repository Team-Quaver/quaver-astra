package main

import (
	"encoding/json"
	"errors"
	"fmt"
	"mime"
	"net/url"
	"os"
	"path"
	"path/filepath"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"unicode"

	"github.com/egoist/mygo/i18n"
)

// The configuration of a project is in one of these files at its root.
const (
	jsonConfig = "mygo.json"
	tsConfig   = "mygo.config.ts"
)

// Config is read from mygo.json or mygo.config.ts in the project root.
// Every field is optional.
type Config struct {
	// Name is the display name of the app (default: directory name).
	Name string `json:"name"`
	// Slug names the app's files where a name must be plain ASCII: the disk
	// images of macOS, the installers of Windows, the Linux executable, its
	// desktop entry, icon and Debian package, the update archives and
	// deltas of every platform, the variables of the install scripts, and
	// the MIME types the app defines. Lower-case
	// letters, digits and hyphens (default: the name as slugify makes it,
	// as my-app of "My App" and yun-yin-le of "云音乐").
	Slug string `json:"slug"`
	// Identifier is the reverse-DNS bundle identifier.
	Identifier string `json:"identifier"`
	Version    string `json:"version"`
	Copyright  string `json:"copyright"`
	// Publisher is who makes the app, which Windows lists with the
	// installed app (default: the copyright notice without its "©" and
	// years, as "Example Inc." of "Copyright © 2026 Example Inc.").
	Publisher string `json:"publisher"`
	// License is the SPDX license expression of the app, such as "MIT" or
	// "Apache-2.0 WITH LLVM-exception", which the RPM package and the
	// PKGBUILD of Arch Linux record. It defaults to the license of
	// package.json, for apps whose frontend declares one (default:
	// package.json's license).
	License string `json:"license"`
	// Icon is a square PNG, ideally 1024x1024 (default:
	// resources/icon.png when it exists). Beside it, the same name with
	// -dev, as icon-dev.png, is the development app's, when it exists.
	Icon string `json:"icon"`
	// Main is the Go package of the app (default ".").
	Main string `json:"main"`
	// Out is where builds are written (default "dist").
	Out string `json:"out"`
	// WebBasePath is where the browser app is served, as "/" or "/app/".
	// Without it the page loads its files by relative URL.
	WebBasePath string `json:"webBasePath"`
	// Bindings is the path of the generated TypeScript client (default:
	// frontend/src/mygo.ts when frontend/package.json depends on
	// mygo-runtime, src/mygo.ts when package.json at the root does, else
	// mygo.ts when the configuration has a frontend, and no client for an
	// app without one, such as an app of native UI).
	Bindings string `json:"bindings"`

	// DevURL is what the app loads during `mygo dev` in place of its built
	// frontend, usually the dev server that DevCommand starts, e.g.
	// "http://localhost:5173". Windows load it with relative URLs such as
	// "/" (see mygo.WindowOptions.URL).
	DevURL string `json:"devUrl"`
	// DevCommand runs in the project directory while `mygo dev` runs, e.g.
	// "bun run --cwd frontend dev". mygo dev launches the app once DevURL
	// answers.
	DevCommand string `json:"devCommand"`
	// BuildCommand builds the frontend before `mygo build` compiles the
	// app, e.g. "bun run --cwd frontend build". It runs in the project
	// directory.
	BuildCommand string `json:"buildCommand"`
	// FrontendDist is the directory of the built frontend. `mygo build`
	// embeds it into the app, which serves it at mygo://localhost/. During
	// `mygo dev` without DevURL, it is served from disk.
	FrontendDist string `json:"frontendDist"`

	// Resources lists extra files and directories to ship with the app of
	// every platform. Each is copied under its base name into the app's
	// resource directory (mygo.PathResources), next to the contents of the
	// project's resources directory, which are always included; its
	// directories named after a platform, such as resources/linux-amd64,
	// hold the files of one platform.
	Resources []string `json:"resources"`
	// ResourcesExclude leaves files of the project's resources directory
	// out of the apps: patterns of their paths there, with slashes, whose
	// segments match as path.Match matches them, but **, which matches any
	// number of directories, as in "**/*.psd". A directory that matches is
	// left out with what it holds. Go source files are always left out:
	// builds read them, such as a package that embeds the files beside it,
	// and apps never do. Listed Resources ship whole.
	ResourcesExclude []string `json:"resourcesExclude"`

	// URLSchemes are the custom URL schemes (deep links) of the app, e.g.
	// "myapp" for myapp://…, whose URLs reach mygo.App.OnOpenURL. macOS
	// registers them with the app bundle, Linux with the desktop entry
	// `mygo build` writes; apps register them at run time with
	// mygo.App.RegisterURLScheme where there is no installer.
	URLSchemes []string `json:"urlSchemes"`
	// FileAssociations are the types of files the app opens, which reach
	// mygo.App.OnOpenFile. On Android they also make the app a target of
	// the Share sheet for one or many files of their MIME types.
	FileAssociations []FileAssociation `json:"fileAssociations"`
	// I18n configures the catalogs of the app's messages, which make the
	// languages it ships. Without it, the app ships English only.
	I18n *I18n `json:"i18n"`
	// Updates configures signed updates, which mygo.Updater installs.
	Updates *Updates `json:"updates"`
	MacOS   MacOS    `json:"macos"`
	Windows Windows  `json:"windows"`
	Linux   Linux    `json:"linux"`
	IOS     IOS      `json:"ios"`
	Android Android  `json:"android"`

	root string
	file string // the configuration file, "" without one
	// native is what the app's native modules add to its bundle, once
	// prepareNative built them.
	native *nativeApp
	// deps caches the directories of the packages the app is built from,
	// by target, for one build: listing them once serves both the native
	// libraries (natives) and the native modules (appNativeModules).
	deps map[string][]string
	// langs are the languages the app ships, which languages reads once.
	langs     []appLanguage
	langsErr  error
	langsRead bool
}

// copyrightNoise is what publisher strips off a copyright notice: the
// words and signs of copyright, years and ranges of years, and "All rights
// reserved".
var copyrightNoise = regexp.MustCompile(`(?i)\bcopyright\b|©|\(c\)|\b\d{4}\b(\s*[-–]\s*(\d{4}\b|present\b))?|\ball rights reserved\b\.?`)

// publisher returns Publisher, or else the copyright notice without its
// "©" and years, or "".
func (c *Config) publisher() string {
	if p := strings.TrimSpace(c.Publisher); p != "" {
		return p
	}
	p := copyrightNoise.ReplaceAllString(c.Copyright, " ")
	return strings.Trim(strings.Join(strings.Fields(p), " "), " ,;:-–")
}

// configName names the configuration file in messages.
func (c *Config) configName() string {
	if c.file == "" {
		return jsonConfig
	}
	return filepath.Base(c.file)
}

// FileAssociation is a type of file the app opens: the system lists the app
// to open them, and opening one starts the app with it.
type FileAssociation struct {
	// Ext lists the file name extensions, without dots, e.g. ["md"].
	Ext []string `json:"ext"`
	// Name describes the files, e.g. "Markdown Document".
	Name string `json:"name"`
	// MimeType of the files. Linux and Android identify files by it; the app defines
	// an unregistered one (x-), and without one
	// application/x-<name>-<first extension>.
	MimeType string `json:"mimeType"`
	// Role is "Editor" (default) or "Viewer" (macOS and iOS).
	Role string `json:"role"`
	// Platforms limits the association to these build platforms (default all):
	// "darwin", "windows", "linux", "ios" or "android".
	Platforms []string `json:"platforms,omitempty"`
}

var fileAssociationPlatforms = []string{"darwin", "windows", "linux", "ios", "android"}

// appliesTo reports whether the association belongs to platform. An empty
// platform means that the caller is asking for all associations.
func (f FileAssociation) appliesTo(platform string) bool {
	return len(f.Platforms) == 0 || platform == "" || slices.Contains(f.Platforms, platform)
}

// mimeType returns the MIME type of an association, and whether the app
// defines it: an unregistered type (x-) is the app's, as no system knows
// it.
func (c *Config) mimeType(fa FileAssociation) (string, bool) {
	if fa.MimeType != "" {
		_, sub, _ := strings.Cut(fa.MimeType, "/")
		return fa.MimeType, strings.HasPrefix(sub, "x-")
	}
	return "application/x-" + c.slug() + "-" + strings.ToLower(fa.Ext[0]), true
}

// I18n configures the catalogs of the app's messages: a JSON file per
// language in Dir, named after its BCP 47 tag ("de.json", "zh-Hant.json"),
// whose messages `mygo generate` writes typed Go and TypeScript functions
// for. The languages the app ships are those of the files.
type I18n struct {
	// Dir is the directory of the catalogs (default "locales"), a Go
	// package of its own, where the Go functions are written.
	Dir string `json:"dir"`
	// Source is the language the app is written in, whose catalog has
	// every message, and which the others fall back to (default "en").
	Source string `json:"source"`
}

// MacOS configures macOS packaging.
type MacOS struct {
	// Icon is the app's icon on macOS as an asset catalog: an Assets.car
	// compiled with actool, whose app icon is named AppIcon unless
	// infoPlist's CFBundleIconName says otherwise, or an Icon Composer .icon,
	// which builds compile on a Mac with Xcode 26 or later and skip
	// elsewhere. The .icns from icon remains the fallback. Or it is an .icns
	// in place of the one rendered from icon, for an icon drawn per size.
	// Beside it, the same name with -dev, as AppIcon-dev.icon, is the
	// development app's, when it exists.
	Icon string `json:"icon"`
	// MinimumSystemVersion is the oldest macOS version supported (default
	// "13.0", the oldest Go's programs run on).
	MinimumSystemVersion string `json:"minimumSystemVersion"`
	// SigningIdentity signs the app and the disk image, e.g.
	// "Developer ID Application: Jane Doe (TEAMID)". The default "-" signs
	// ad hoc: the app runs on the Mac that built it, but Gatekeeper blocks
	// it on others.
	SigningIdentity string `json:"signingIdentity"`
	// SignCommand signs the app bundle instead of codesign, with %1
	// standing for its path, on any system, e.g. with rcodesign on Linux:
	//   "scripts/sign-macos.sh %1"
	// `mygo build` runs it where it would run codesign, once the bundle
	// holds everything, provisioning profile included, and before the disk
	// image and the update files take it; a failing command fails the
	// build. It signs the whole bundle, the code among its resources
	// included, with the entitlements it chooses, and may notarize and
	// staple it. SigningIdentity still signs the disk image, which only
	// macOS makes, and `mygo dev` still signs with codesign.
	SignCommand string `json:"signCommand"`
	// Entitlements is a plist of entitlements to sign the app with.
	Entitlements string `json:"entitlements"`
	// ProvisioningProfile is embedded as Contents/embedded.provisionprofile
	// before signing. It must authorize the app's identifier and entitlements
	// and match its signing identity; ad-hoc signing cannot use a profile.
	ProvisioningProfile string `json:"provisioningProfile"`
	// HelperEntitlements gives code among the resources entitlements of its
	// own, by its path there: executables, libraries and bundles, e.g.
	//   "bin/server": "server.entitlements.plist"
	// for a helper that needs com.apple.security.cs.allow-jit under the
	// hardened runtime. Other code keeps the entitlements it is signed with.
	HelperEntitlements map[string]string `json:"helperEntitlements"`
	// InfoPlist holds extra keys for the Info.plist of the bundle, which
	// replace MyGo's own, e.g. usage descriptions for apps whose pages use
	// the camera or the microphone:
	//   "NSCameraUsageDescription": "Scan documents with the camera."
	InfoPlist map[string]any `json:"infoPlist"`
	// DMGTitle is the volume name of the disk image (default: name).
	DMGTitle string `json:"dmgTitle"`
	// Formats lists what mygo build packages the app in besides its
	// bundle: "dmg", a disk image to drag it from, and "pkg", an installer
	// package that installs it in /Applications, which the Mac App Store
	// takes and device management services install (default: "dmg").
	Formats []string `json:"formats"`
	// InstallerIdentity signs the installer package: "Developer ID
	// Installer: …" outside the Mac App Store, "3rd Party Mac Developer
	// Installer: …" for it. Without one the package is unsigned.
	InstallerIdentity string `json:"installerIdentity"`
	// Notarize submits the app, then the disk image holding it, to Apple's
	// notary service and staples the tickets to both. It needs a Developer
	// ID signing identity.
	Notarize *Notarize `json:"notarize"`
	// Extensions are app extensions and system extensions built apart, as
	// a share extension or a Network Extension's content filter built with
	// Xcode, which the app carries in Contents/PlugIns and
	// Contents/Library/SystemExtensions, each signed with the app's
	// identity before the app, keeping its entitlements. mygo dev leaves
	// them out.
	Extensions []MacOSExtension `json:"extensions"`
}

// MacOSExtension is a prebuilt app extension or system extension of the
// macOS app.
type MacOSExtension struct {
	// Path is the .appex or the .systemextension, signed with its own
	// entitlements: an app extension's hold the App Sandbox, as macOS loads
	// one only in it, and a system extension's are those its embedded
	// provisioning profile grants. Its identifier starts with the app's and
	// a dot, as com.example.app.share.
	Path string `json:"path"`
}

// IOS configures the iOS app (mygo build -platform ios, ios/simulator).
type IOS struct {
	// Identifier is the iOS app's bundle identifier, in place of the
	// identifier (default: the identifier): for an app whose bundle
	// identifier was settled before, as one moving to MyGo that must update
	// the app it replaces. iOS builds and their development app
	// ("<identifier>.dev") use it; the other platforms the identifier.
	Identifier string `json:"identifier"`
	// MinimumSystemVersion is the oldest iOS version supported (default
	// "17.0").
	MinimumSystemVersion string `json:"minimumSystemVersion"`
	// Team is the ID of the Apple developer team that signs the app for
	// devices, as Xcode's Signing & Capabilities shows it.
	Team string `json:"team"`
	// ProvisioningProfile is the profile to sign with: its name, UUID or
	// the path of a .mobileprovision (default: the installed profile that
	// best fits the identifier and the distribution).
	ProvisioningProfile string `json:"provisioningProfile"`
	// Distribution is what the build is for: "app-store" (default, and
	// TestFlight), "ad-hoc", "development" or "enterprise"; or "unsigned",
	// an .ipa with no signature or profile, which needs neither, signed
	// later, as a sideloading tool signs it.
	Distribution string `json:"distribution"`
	// MultipleWindows lets WindowOptions.OwnScene open windows of the system's
	// own on iPad, beside each other (default: the app has one).
	MultipleWindows bool `json:"multipleWindows"`
	// BuildNumber is CFBundleVersion, which must grow with every upload of
	// a version (default: the version).
	BuildNumber string `json:"buildNumber"`
	// Orientations are those the app turns to on iPhones: "portrait" and
	// "landscape" (default both). iPads take every one.
	Orientations []string `json:"orientations"`
	// InfoPlist holds extra keys for the app's Info.plist, which replace
	// MyGo's own, e.g. the usage descriptions of what the app asks for:
	//   "NSCameraUsageDescription": "Scan documents with the camera."
	InfoPlist map[string]any `json:"infoPlist"`
	// AssociatedDomains are the hosts of the app's universal links, which
	// reach mygo.App.OnOpenURL: "example.com" signs the app with the
	// entitlement applinks:example.com, and a value with its own service, as
	// "webcredentials:example.com", stays as it is. The provisioning profile
	// needs the capability Associated Domains, and each host an
	// apple-app-site-association file.
	AssociatedDomains []string `json:"associatedDomains"`
	// DarkIcon and TintedIcon are optional PNGs for the iOS 18 and later
	// Home Screen. They use icon as the default appearance.
	DarkIcon   string `json:"darkIcon"`
	TintedIcon string `json:"tintedIcon"`
	// LaunchScreen is what the system shows while the app starts (default:
	// the system background).
	LaunchScreen *IOSLaunchScreen `json:"launchScreen"`
	// BackgroundModes are the app's UIBackgroundModes, as "audio", "fetch"
	// or "remote-notification", with those its plugins ask for.
	BackgroundModes []string `json:"backgroundModes"`
	// Extensions are app extensions built apart, as a WidgetKit widget,
	// a Live Activity's widget or a Network Extension's packet tunnel
	// built with Xcode, which the app carries in PlugIns/, each signed
	// with its own provisioning profile before the app.
	Extensions []IOSExtension `json:"extensions"`
}

// IOSExtension is a prebuilt app extension of the iOS app.
type IOSExtension struct {
	// Path is the .appex, whose identifier starts with the app's and a
	// dot, as com.example.app.tunnel or com.example.app.widget.
	Path string `json:"path"`
	// ProvisioningProfile is the profile to sign it with for
	// ios.distribution: its name, UUID or the path of a .mobileprovision
	// (default: the installed profile that best fits its identifier and the
	// distribution, with the app's certificate).
	ProvisioningProfile string `json:"provisioningProfile"`
}

// IOSLaunchScreen is the app's launch screen, which has no storyboard: a
// UILaunchScreen in Info.plist that names a color and an image of the app's
// asset catalog.
type IOSLaunchScreen struct {
	// Background is its color, as "#102030".
	Background string `json:"background"`
	// Image is a PNG shown centered, at the size of a 3x screen: a logo of
	// 600x600 pixels takes 200x200 points.
	Image string `json:"image"`
}

// Android configures the Android app (mygo build -platform android).
type Android struct {
	// Identifier is the Android app's package, in place of the identifier
	// (default: the identifier): for an app whose package was settled
	// before, as one moving to MyGo that must update the app it replaces.
	// Android builds, their development app ("<identifier>.dev") and
	// Google Play's uploads use it; the other platforms the identifier.
	Identifier string `json:"identifier"`
	// MinSdk is the oldest Android API level supported (default 26,
	// Android 8.0).
	MinSdk int `json:"minSdk"`
	// VersionCode is the integer version Google Play orders uploads by
	// (default: from the version, major×10000 + minor×100 + patch).
	VersionCode int `json:"versionCode"`
	// Permissions are those the manifest declares, in addition to INTERNET,
	// as "android.permission.CAMERA" or just "CAMERA". With
	// MANAGE_EXTERNAL_STORAGE the app also asks for the legacy storage of
	// Android 10 (requestLegacyExternalStorage).
	Permissions []string `json:"permissions"`
	// Keystore is the keystore of the upload key that signs release
	// builds, KeyAlias the key's alias in it; their passwords come from
	// MYGO_ANDROID_KEYSTORE_PASSWORD and MYGO_ANDROID_KEY_PASSWORD
	// (default: the latter the former). Without a keystore, builds are
	// signed with the debug key.
	Keystore string `json:"keystore"`
	KeyAlias string `json:"keyAlias"`
	// AppLinks are the hosts of the app's https deep links, verified by
	// Android (android:autoVerify), which reach mygo.App.OnOpenURL: each
	// serves /.well-known/assetlinks.json naming the app. "*.example.com"
	// takes its subdomains; "example.com/s" only that path, leaving the
	// host's other pages to the browser.
	AppLinks []string `json:"appLinks"`
	// ReceiveSharedText lists the app in Android's Share sheet for plain
	// text and links (ACTION_SEND, text/plain). See mygo.App.OnOpenShare.
	ReceiveSharedText bool `json:"receiveSharedText"`
	// CleartextLocalhost lets the app's web views and requests reach
	// localhost, 127.0.0.1 and ::1 over plain http, which Android refuses
	// otherwise before Android 16: for a server of the app's own on the
	// loopback, as a sidecar's. Every other host stays https only.
	// Development builds always have it, and the dev server's host too.
	CleartextLocalhost bool `json:"cleartextLocalhost"`

	// dev is set on development builds' configuration, which reach the dev
	// server over plain http.
	dev bool
	// AdaptiveIcon is the launcher icon of Android 8.0 and later, which the
	// launcher masks and moves. Without it, launchers show icon as it is.
	AdaptiveIcon *AndroidAdaptiveIcon `json:"adaptiveIcon"`
	// Splash is the color of the screen the system shows while the app
	// starts, as "#102030" (default: the theme's).
	Splash string `json:"splash"`
	// SplashDark is Splash's color while the system is in dark mode
	// (default: Splash).
	SplashDark string `json:"splashDark"`
	// HideSplashIcon shows the splash of Android 12 and later without the
	// app's icon, which it has by default: its color alone, as an iOS launch
	// screen without an image, for an app whose first screen shows its own
	// logo.
	HideSplashIcon bool `json:"hideSplashIcon"`
	// ExtractNativeLibs has the installer extract the app's native
	// libraries to nativeLibraryDir, the one place an app may exec its own
	// files from: for an executable that ships as lib<name>.so in a native
	// module's jniLibs. By default they stay in the APK, uncompressed, and
	// are loaded from it.
	ExtractNativeLibs bool `json:"extractNativeLibs"`
	// ABIs are those the app is built for, as "arm64", "arm" or "amd64"
	// (or "arm64-v8a", "armeabi-v7a", "x86_64"): for an app whose native
	// modules ship prebuilt libraries for some only, such as an executable
	// it runs. The APK then carries no library of another ABI. Default:
	// all three.
	ABIs []string `json:"abis"`
	// V1Signing signs the APK with the JAR signature (v1) as well as the
	// newer schemes. Android does not need it from 7.0, so the build leaves
	// it out from minSdk 24, but some phones' installers still refuse an
	// APK without it.
	V1Signing bool `json:"v1Signing"`
	// LauncherAlias is the fully qualified name of the launcher's entry,
	// for an app moving to MyGo from one whose launcher activity had
	// another: launchers keep home-screen icons and pinned shortcuts by
	// that name, and drop them when it vanishes. The entry is then an
	// activity-alias of MyGoActivity under this name, and MyGoActivity
	// itself has none, so the launcher shows one icon.
	LauncherAlias string `json:"launcherAlias"`
	// DisableNavigationBarContrast lets app content supply the background
	// for the three-button navigation bar on Android 10 and later.
	DisableNavigationBarContrast bool `json:"disableNavigationBarContrast"`
	// TVBanner puts the app on Android TV's launcher: the banner it shows
	// there, a 320x180dp PNG or vector drawable (.xml). The manifest then
	// declares LEANBACK_LAUNCHER, and leanback and a touchscreen as not
	// required, so TVs install it from a store too; phones are unchanged.
	TVBanner string `json:"tvBanner"`
	// Gradle configures the Gradle Wrapper the build runs, which downloads
	// Gradle itself on its first build.
	Gradle AndroidGradle `json:"gradle"`
}

// AndroidGradle configures the Gradle Wrapper.
type AndroidGradle struct {
	// Mirror is the URL of a directory serving Gradle's distributions as
	// https://services.gradle.org/distributions does, such as a regional
	// mirror's or a repository manager's: the wrapper downloads the
	// version MyGo builds with, gradle-<version>-bin.zip, from there.
	Mirror string `json:"mirror"`
	// NetworkTimeout is how long the wrapper waits on that download, in
	// milliseconds (default 10000).
	NetworkTimeout int `json:"networkTimeout"`
}

// AndroidAdaptiveIcon is an icon of two layers.
type AndroidAdaptiveIcon struct {
	// Foreground is a square PNG, ideally 432x432 or more, with transparency
	// around what it shows: launchers crop to the middle 72/108 of it.
	Foreground string `json:"foreground"`
	// Background is the color under it, as "#102030".
	Background string `json:"background"`
}

// Notarize holds notarytool credentials stored in the keychain with
// `xcrun notarytool store-credentials <profile>`.
type Notarize struct {
	KeychainProfile string `json:"keychainProfile"`
	// Keychain is the keychain holding the profile (default: the login
	// keychain).
	Keychain string `json:"keychain"`
}

func loadConfig(root string) (*Config, error) {
	abs, err := filepath.Abs(root)
	if err != nil {
		return nil, err
	}
	if !isDir(abs) {
		return nil, fmt.Errorf("%s is not a directory", root)
	}
	c := &Config{root: abs}
	data, file, err := readConfig(abs)
	c.file = file
	if err != nil {
		return nil, fmt.Errorf("%s: %w", c.configName(), err)
	}
	if data != nil {
		if err := json.Unmarshal(data, c); err != nil {
			return nil, fmt.Errorf("%s: %w", c.configName(), err)
		}
	}
	c.applyDefaults()
	if err := c.validate(); err != nil {
		return nil, fmt.Errorf("%s: %w", c.configName(), err)
	}
	return c, nil
}

// readConfig returns the configuration of the project in root as JSON, and
// the file it comes from: mygo.json, or mygo.config.ts, which a JavaScript
// runtime evaluates. Without either it returns nothing. A configuration
// that cannot be looked at is not one that is not there: carrying on would
// build an app the project did not configure, so the failure is said.
func readConfig(root string) (data []byte, file string, err error) {
	jsonFile, tsFile := filepath.Join(root, jsonConfig), filepath.Join(root, tsConfig)
	_, jsonErr := os.Stat(jsonFile)
	if jsonErr != nil && !os.IsNotExist(jsonErr) {
		return nil, jsonFile, fmt.Errorf("looking for a configuration: %w", jsonErr)
	}
	_, tsErr := os.Stat(tsFile)
	if tsErr != nil && !os.IsNotExist(tsErr) {
		return nil, tsFile, fmt.Errorf("looking for a configuration: %w", tsErr)
	}
	switch hasJSON, hasTS := jsonErr == nil, tsErr == nil; {
	case hasJSON && hasTS:
		return nil, "", fmt.Errorf("%s configures the project too; keep one of them", jsonConfig)
	case hasTS:
		data, err = evalTSConfig(root, tsFile)
		return data, tsFile, err
	case hasJSON:
		data, err = os.ReadFile(jsonFile)
		return data, jsonFile, err
	}
	return nil, "", nil
}

// setVersion makes v the app's version, in place of mygo.json's (mygo build
// -version): a release's tag, whose prefix is dropped, updates.tagPrefix or
// else a leading v.
func (c *Config) setVersion(v string) error {
	v = strings.TrimSpace(v)
	prefix := "v"
	if c.Updates != nil && c.Updates.TagPrefix != "" {
		prefix = c.Updates.TagPrefix
	}
	v = strings.TrimPrefix(v, prefix)
	if v == "" || versionBad(v) {
		return fmt.Errorf("-version %q is not a version", v)
	}
	c.Version = v
	return c.validate()
}

// minMacOS is the oldest macOS Go's programs run on: Go 1.27's linker marks
// them for macOS 13 and later, which older systems refuse to launch.
const minMacOS = "13.0"

// versionBad reports whether v cannot be a version: it holds a path
// separator, whitespace or a control character. Versions name files
// (delta archives), so a separator in one is a traversal.
func versionBad(v string) bool {
	return strings.ContainsFunc(v, func(r rune) bool {
		return unicode.IsSpace(r) || unicode.IsControl(r) || r == '/' || r == '\\'
	})
}

func (c *Config) validate() error {
	if v := c.MacOS.MinimumSystemVersion; v != "" && olderMacOS(v, minMacOS) {
		return fmt.Errorf("macos.minimumSystemVersion: %s is older than macOS %s, the oldest the app's Go program runs on", v, minMacOS)
	}
	if n := c.MacOS.Notarize; n != nil && n.KeychainProfile == "" {
		return errors.New("macos.notarize needs a keychainProfile (see xcrun notarytool store-credentials)")
	}
	for i, fa := range c.FileAssociations {
		if len(fa.Ext) == 0 {
			return fmt.Errorf("fileAssociations[%d] has no ext", i)
		}
		for _, ext := range fa.Ext {
			if !extRe.MatchString(ext) {
				return fmt.Errorf("fileAssociations[%d]: %q is not a file name extension (without the dot)", i, ext)
			}
		}
		if fa.MimeType != "" {
			mediaType, params, err := mime.ParseMediaType(fa.MimeType)
			if err != nil || !strings.Contains(mediaType, "/") || len(params) != 0 || strings.ContainsAny(fa.MimeType, ";\r\n") {
				return fmt.Errorf("fileAssociations[%d].mimeType %q is not a MIME type (type/subtype, as text/markdown, without parameters)", i, fa.MimeType)
			}
			c.FileAssociations[i].MimeType = mediaType
		}
		if fa.Role != "" && fa.Role != "Editor" && fa.Role != "Viewer" {
			return fmt.Errorf("fileAssociations[%d].role is Editor or Viewer", i)
		}
		seenPlatforms := map[string]bool{}
		for j, platform := range fa.Platforms {
			if platform == "" {
				return fmt.Errorf("fileAssociations[%d].platforms[%d] is empty, want one of %s", i, j, strings.Join(fileAssociationPlatforms, ", "))
			}
			if !slices.Contains(fileAssociationPlatforms, platform) {
				return fmt.Errorf("fileAssociations[%d].platforms[%d] %q is unknown, want one of %s", i, j, platform, strings.Join(fileAssociationPlatforms, ", "))
			}
			if seenPlatforms[platform] {
				return fmt.Errorf("fileAssociations[%d].platforms[%d] repeats %q", i, j, platform)
			}
			seenPlatforms[platform] = true
		}
	}
	if icon := c.Windows.Icon; icon != "" && !strings.EqualFold(filepath.Ext(icon), ".ico") {
		return fmt.Errorf("windows.icon %s must be an .ico file", icon)
	}
	if ext := strings.ToLower(filepath.Ext(c.MacOS.Icon)); c.MacOS.Icon != "" && ext != ".car" && ext != ".icon" && ext != ".icns" {
		return fmt.Errorf("macos.icon %s is an Assets.car, an Icon Composer .icon or an .icns", c.MacOS.Icon)
	}
	for name, file := range c.MacOS.HelperEntitlements {
		if name == "" || file == "" {
			return fmt.Errorf("macos.helperEntitlements maps the path of code among the resources to a property list of entitlements, not %q to %q", name, file)
		}
	}
	extensions := map[string]bool{}
	for i, e := range c.MacOS.Extensions {
		ext, _ := macOSExtensionKind(e.Path)
		if ext == "" {
			return fmt.Errorf("macos.extensions[%d].path: %q is not an app extension or a system extension, as build/ShareExtension.appex or build/com.example.app.filter.systemextension", i, e.Path)
		}
		name := filepath.Base(e.Path)
		if extensions[name] {
			return fmt.Errorf("macos.extensions[%d].path: another extension is %s, which Contents/%s holds one of", i, name, filepath.ToSlash(macOSExtensionDirs[ext]))
		}
		extensions[name] = true
	}
	if c.Windows.Certificate != "" && c.Windows.SignCommand != "" {
		return errors.New("windows.certificate and windows.signCommand exclude each other")
	}
	if strings.ContainsFunc(c.Windows.DisplayName, unicode.IsControl) {
		return fmt.Errorf("windows.displayName %q cannot hold control characters, such as line breaks", c.Windows.DisplayName)
	}
	if n := c.Windows.InstallDirName; n != "" {
		if err := checkFolderName(n); err != nil {
			return fmt.Errorf("windows.installDirName %q is the name of the app's folder, which %w", n, err)
		}
	}
	if id := c.Windows.PackageIdentity; id != nil {
		if strings.TrimSpace(id.Name) == "" || strings.TrimSpace(id.Publisher) == "" || strings.TrimSpace(id.ApplicationID) == "" {
			return errors.New("windows.packageIdentity needs name, publisher and applicationId")
		}
		for _, v := range []string{id.Name, id.Publisher, id.ApplicationID} {
			if strings.ContainsFunc(v, unicode.IsControl) {
				return fmt.Errorf("windows.packageIdentity %q cannot hold control characters", v)
			}
		}
	}
	if c.Slug != "" && !slugRe.MatchString(c.Slug) {
		return fmt.Errorf("slug %q is not a slug (lower-case letters and digits, with single hyphens between them)", c.Slug)
	}
	for i, cmd := range c.Linux.Command {
		if !commandRe.MatchString(cmd) {
			return fmt.Errorf("linux.command %q is not a command name (a letter or digit, then letters, digits, ., _, + or -)", cmd)
		}
		if slices.Contains(c.Linux.Command[:i], cmd) {
			return fmt.Errorf("linux.command names %q twice", cmd)
		}
	}
	// Name, comment, maintainer and categories land raw on lines of
	// the .desktop entry and the deb control file, as the catalog
	// strings in languages.go are already held to: a break in any of
	// them would forge whole extra fields there.
	for _, f := range []struct{ what, v string }{
		{"name", c.Name},
		{"linux.comment", c.Linux.Comment},
		{"linux.maintainer", c.Linux.Maintainer},
	} {
		if strings.ContainsFunc(f.v, unicode.IsControl) {
			return fmt.Errorf("%s %q cannot hold control characters, such as line breaks", f.what, f.v)
		}
	}
	for _, cat := range c.Linux.Categories {
		if strings.ContainsFunc(cat, unicode.IsControl) {
			return fmt.Errorf("linux.categories %q cannot hold control characters, such as line breaks", cat)
		}
	}
	for _, f := range c.MacOS.Formats {
		if !slices.Contains(macOSFormats, f) {
			return fmt.Errorf("macos.formats %q is not a macOS package format, which are %s", f, strings.Join(macOSFormats, ", "))
		}
	}
	for _, f := range c.Linux.Formats {
		if !slices.Contains(linuxFormats, f) {
			return fmt.Errorf("linux.formats %q is not a Linux package format, which are %s", f, strings.Join(linuxFormats, ", "))
		}
	}
	if c.Updates != nil {
		if err := c.Updates.validate(); err != nil {
			return err
		}
	}
	for _, p := range c.ResourcesExclude {
		if !validPattern(p) {
			return fmt.Errorf("resourcesExclude: %q is not a pattern of paths in the resources directory (path.Match patterns or **, between single slashes)", p)
		}
	}
	for _, scheme := range c.URLSchemes {
		if !schemeRe.MatchString(scheme) {
			return fmt.Errorf("urlSchemes: %q is not a URL scheme (a letter, then letters, digits, +, - or .)", scheme)
		}
	}
	if versionBad(c.Version) {
		return fmt.Errorf("version %q is not a version", c.Version)
	}
	for _, v := range []string{c.Name, c.Version, c.Identifier} {
		if strings.Contains(v, "'") && strings.Contains(v, `"`) {
			return fmt.Errorf("%q cannot contain both kinds of quotes", v)
		}
	}
	if c.I18n != nil {
		if src := i18n.Normalize(c.I18n.Source); src != c.I18n.Source || i18n.IsPseudo(src) {
			return fmt.Errorf("i18n.source %q is not a BCP 47 tag in its canonical form, as en, de-CH or zh-Hans", c.I18n.Source)
		}
		if filepath.IsAbs(c.I18n.Dir) || filepath.Clean(c.I18n.Dir) == "." || strings.HasPrefix(filepath.Clean(c.I18n.Dir), "..") {
			return fmt.Errorf("i18n.dir %q is not a directory of the project: the catalogs are a Go package of their own, as locales", c.I18n.Dir)
		}
	}
	if err := c.validateMobile(); err != nil {
		return err
	}
	if c.DevURL != "" {
		if u, err := url.Parse(c.DevURL); err != nil || (u.Scheme != "http" && u.Scheme != "https") || u.Host == "" {
			return fmt.Errorf("devUrl %q is not an http(s) URL", c.DevURL)
		}
	}
	return nil
}

// validateMobile checks the sections of phones, which say what the stores
// and the systems would refuse only much later.
func (c *Config) validateMobile() error {
	if c.Icon == "" && (c.IOS.DarkIcon != "" || c.IOS.TintedIcon != "") {
		return errors.New("ios.darkIcon and ios.tintedIcon need a default icon (icon or resources/icon.png)")
	}
	for _, d := range c.IOS.AssociatedDomains {
		// A value with a service keeps it; its host may name a mode, as
		// applinks:example.com?mode=developer.
		host := d
		if _, after, ok := strings.Cut(d, ":"); ok {
			host, _, _ = strings.Cut(after, "?")
		}
		if !hostRe.MatchString(host) {
			return fmt.Errorf("ios.associatedDomains: %q is not a host, as example.com or applinks:example.com", d)
		}
	}
	if l := c.IOS.LaunchScreen; l != nil {
		if l.Background == "" && l.Image == "" {
			return errors.New("ios.launchScreen needs a background or an image")
		}
		if l.Background != "" {
			if _, err := parseHexColor(l.Background); err != nil {
				return fmt.Errorf("ios.launchScreen.background: %w", err)
			}
		}
	}
	for _, m := range c.IOS.BackgroundModes {
		if m == "" || strings.ContainsFunc(m, unicode.IsSpace) {
			return fmt.Errorf("ios.backgroundModes: %q is not a mode, as audio or fetch", m)
		}
	}
	names := map[string]bool{}
	for i, e := range c.IOS.Extensions {
		if !strings.HasSuffix(strings.TrimRight(e.Path, `/\`), ".appex") {
			return fmt.Errorf("ios.extensions[%d].path: %q is not an app extension, as build/PacketTunnel.appex", i, e.Path)
		}
		name := filepath.Base(e.Path)
		if names[name] {
			return fmt.Errorf("ios.extensions[%d].path: another extension is %s, which PlugIns/ holds one of", i, name)
		}
		names[name] = true
	}
	for _, l := range c.Android.AppLinks {
		h, path, ok := strings.Cut(l, "/")
		if !hostRe.MatchString(h) || ok && !appLinkPathRe.MatchString(path) {
			return fmt.Errorf("android.appLinks: %q is not a host, as example.com or *.example.com, or a host and a path, as example.com/s, without https://", l)
		}
	}
	if a := c.Android.AdaptiveIcon; a != nil {
		if a.Foreground == "" {
			return errors.New("android.adaptiveIcon needs a foreground")
		}
		if _, err := parseHexColor(a.Background); err != nil {
			return fmt.Errorf("android.adaptiveIcon.background: %w", err)
		}
	}
	if id := c.IOS.Identifier; id != "" && !bundleIDRe.MatchString(id) {
		return fmt.Errorf("ios.identifier: %q is not a bundle identifier, as com.example.app (two or more names of letters, digits and -)", id)
	}
	if id := c.Android.Identifier; id != "" && !packageRe.MatchString(id) {
		return fmt.Errorf("android.identifier: %q is not a package, as com.example.app (two or more names of letters, digits and _, each starting with a letter)", id)
	}
	if a := c.Android.LauncherAlias; a != "" && !packageRe.MatchString(a) {
		return fmt.Errorf("android.launcherAlias: %q is not a fully qualified class name, as com.example.app.MainActivity", a)
	}
	if b := c.Android.TVBanner; b != "" {
		if ext := strings.ToLower(filepath.Ext(b)); ext != ".png" && ext != ".xml" {
			return fmt.Errorf("android.tvBanner: %q is not a PNG or a vector drawable (.xml)", b)
		}
	}
	if c.Android.Splash != "" {
		if _, err := parseHexColor(c.Android.Splash); err != nil {
			return fmt.Errorf("android.splash: %w", err)
		}
	}
	if c.Android.SplashDark != "" {
		if c.Android.Splash == "" {
			return errors.New("android.splashDark needs android.splash")
		}
		if _, err := parseHexColor(c.Android.SplashDark); err != nil {
			return fmt.Errorf("android.splashDark: %w", err)
		}
	}
	for _, a := range c.Android.ABIs {
		if androidABI(a) == "" {
			return fmt.Errorf("android.abis: %q is not an ABI, as arm64, arm or amd64", a)
		}
	}
	if m := c.Android.Gradle.Mirror; m != "" {
		u, err := url.Parse(m)
		if err != nil || (u.Scheme != "https" && u.Scheme != "http" && u.Scheme != "file") || strings.ContainsAny(m, "\r\n") {
			return fmt.Errorf("android.gradle.mirror: %q is not an https, http or file URL", m)
		}
	}
	if c.Android.Gradle.NetworkTimeout < 0 {
		return fmt.Errorf("android.gradle.networkTimeout: %d is negative", c.Android.Gradle.NetworkTimeout)
	}
	return nil
}

// parseHexColor reads a color as "#rgb" or "#rrggbb".
func parseHexColor(s string) ([3]uint8, error) {
	hex, ok := strings.CutPrefix(s, "#")
	if ok && len(hex) == 3 {
		hex = string([]byte{hex[0], hex[0], hex[1], hex[1], hex[2], hex[2]})
	}
	var out [3]uint8
	if !ok || len(hex) != 6 {
		return out, fmt.Errorf("%q is not a color, as #102030", s)
	}
	for i := range out {
		v, err := strconv.ParseUint(hex[i*2:i*2+2], 16, 8)
		if err != nil {
			return out, fmt.Errorf("%q is not a color, as #102030", s)
		}
		out[i] = uint8(v)
	}
	return out, nil
}

var (
	hostRe   = regexp.MustCompile(`^(\*\.)?[a-zA-Z0-9]([a-zA-Z0-9-]*[a-zA-Z0-9])?(\.[a-zA-Z0-9]([a-zA-Z0-9-]*[a-zA-Z0-9])?)*$`)
	nonIdent = regexp.MustCompile(`[^a-zA-Z0-9]+`)
	slugRe   = regexp.MustCompile(`^[a-z0-9]+(-[a-z0-9]+)*$`)
	schemeRe = regexp.MustCompile(`^[a-zA-Z][a-zA-Z0-9+.-]*$`)
	extRe    = regexp.MustCompile(`^[a-zA-Z0-9][a-zA-Z0-9_+-]*$`)
	// packageRe matches an Android package, as Android's build takes it.
	packageRe = regexp.MustCompile(`^[a-zA-Z][a-zA-Z0-9_]*(\.[a-zA-Z][a-zA-Z0-9_]*)+$`)
	// appLinkPathRe matches the path of an app link after its host's
	// slash, as s or open/app.
	appLinkPathRe = regexp.MustCompile(`^[a-zA-Z0-9._~-]+(/[a-zA-Z0-9._~-]+)*$`)
	// bundleIDRe matches a bundle identifier, as App Store Connect takes it.
	bundleIDRe = regexp.MustCompile(`^[a-zA-Z0-9-]+(\.[a-zA-Z0-9-]+)+$`)
)

// forAndroid is the configuration of the Android app: its identifier is
// android.identifier, when it is set.
func (c *Config) forAndroid() *Config {
	if c.Android.Identifier == "" {
		return c
	}
	d := *c
	d.Identifier = c.Android.Identifier
	return &d
}

// forIOS is the configuration of the iOS app: its identifier is
// ios.identifier, when it is set.
func (c *Config) forIOS() *Config {
	if c.IOS.Identifier == "" {
		return c
	}
	d := *c
	d.Identifier = c.IOS.Identifier
	return &d
}

func (c *Config) applyDefaults() {
	if c.Name == "" {
		c.Name = filepath.Base(c.root)
	}
	if c.Identifier == "" {
		slug := strings.ToLower(nonIdent.ReplaceAllString(c.Name, ""))
		if slug == "" {
			slug = "app"
		}
		c.Identifier = "com.mygo." + slug
	}
	if c.Version == "" {
		c.Version = "0.1.0"
	}
	if c.Main == "" {
		c.Main = "."
	}
	if c.Out == "" {
		c.Out = "dist"
	}
	if c.WebBasePath != "" {
		c.WebBasePath = strings.TrimSuffix(path.Clean("/"+c.WebBasePath), "/") + "/"
	}
	if c.Icon == "" && fileExists(filepath.Join(c.root, resourcesDir, "icon.png")) {
		c.Icon = filepath.Join(resourcesDir, "icon.png")
	}
	if c.MacOS.MinimumSystemVersion == "" {
		c.MacOS.MinimumSystemVersion = minMacOS
	}
	if c.MacOS.SigningIdentity == "" {
		c.MacOS.SigningIdentity = "-"
	}
	if c.IOS.MinimumSystemVersion == "" {
		c.IOS.MinimumSystemVersion = "17.0"
	}
	if c.IOS.Distribution == "" {
		c.IOS.Distribution = "app-store"
	}
	if c.Android.MinSdk == 0 {
		c.Android.MinSdk = 26
	}
	if c.MacOS.DMGTitle == "" {
		c.MacOS.DMGTitle = c.Name
	}
	if c.Linux.Maintainer == "" {
		c.Linux.Maintainer = packageAuthor(c.root)
	}
	if c.Linux.Maintainer == "" {
		c.Linux.Maintainer = c.Name
	}
	if c.I18n != nil {
		if c.I18n.Dir == "" {
			c.I18n.Dir = "locales"
		}
		if c.I18n.Source == "" {
			c.I18n.Source = "en"
		}
	}
	frontendOptions := c.DevURL != "" || c.DevCommand != "" || c.BuildCommand != "" || c.FrontendDist != ""
	// The client imports mygo-runtime: a package.json without it is not
	// the app's frontend, as that of an app of native UI that runs the
	// CLI from npm, or a workspace root that holds the app's website.
	switch {
	case c.Bindings != "":
	case usesRuntime(filepath.Join(c.root, "frontend")):
		c.Bindings = filepath.Join("frontend", "src", "mygo.ts")
	case usesRuntime(c.root):
		c.Bindings = filepath.Join("src", "mygo.ts")
	case frontendOptions:
		c.Bindings = "mygo.ts"
	}
}

// usesRuntime reports whether the package.json in dir depends on
// mygo-runtime.
func usesRuntime(dir string) bool {
	data, err := os.ReadFile(filepath.Join(dir, "package.json"))
	if err != nil {
		return false
	}
	var pkg struct {
		Dependencies    map[string]json.RawMessage `json:"dependencies"`
		DevDependencies map[string]json.RawMessage `json:"devDependencies"`
	}
	if json.Unmarshal(data, &pkg) != nil {
		return false
	}
	_, dep := pkg.Dependencies["mygo-runtime"]
	_, dev := pkg.DevDependencies["mygo-runtime"]
	return dep || dev
}

// packageAuthor returns the author in the package.json of root, which npm
// writes as "Name <email> (url)" or {"name", "email", "url"}, as
// "Name <email>", or "" without one.
func packageAuthor(root string) string {
	data, err := os.ReadFile(filepath.Join(root, "package.json"))
	if err != nil {
		return ""
	}
	var pkg struct {
		Author json.RawMessage `json:"author"`
	}
	if json.Unmarshal(data, &pkg) != nil || pkg.Author == nil {
		return ""
	}
	var name, email string
	var person struct{ Name, Email string }
	if err := json.Unmarshal(pkg.Author, &name); err == nil {
		name, _, _ = strings.Cut(name, "(")
		name, email, _ = strings.Cut(name, "<")
		email, _, _ = strings.Cut(email, ">")
	} else if err := json.Unmarshal(pkg.Author, &person); err == nil {
		name, email = person.Name, person.Email
	}
	name, email = strings.Join(strings.Fields(name), " "), strings.TrimSpace(email)
	switch {
	case name == "":
		return ""
	case email == "":
		return name
	}
	return name + " <" + email + ">"
}

func (c *Config) path(p string) string {
	if filepath.IsAbs(p) {
		return p
	}
	return filepath.Join(c.root, p)
}

// executableName is a file system friendly version of Name.
func (c *Config) executableName() string {
	if name := fsName(c.Name); name != "" {
		return name
	}
	return "app"
}

// windowsName returns the name Windows shows the app by: windows.displayName,
// or else Name.
func (c *Config) windowsName() string {
	if n := strings.TrimSpace(c.Windows.DisplayName); n != "" {
		return n
	}
	return c.Name
}

// shortcutName is the file name of the app's shortcuts on Windows, without
// .lnk: windowsName made a file name, or the executable's name without one.
func (c *Config) shortcutName() string {
	if name := fsName(c.windowsName()); name != "" {
		return name
	}
	return c.executableName()
}

// installDirName returns the name of the app's install folder on Windows:
// windows.installDirName, or else Name made a file name.
func (c *Config) installDirName() string {
	if n := strings.TrimSpace(c.Windows.InstallDirName); n != "" {
		return n
	}
	return fsName(c.Name)
}

// reservedFileName matches the names Windows keeps for devices, which no
// file or folder can have, with an extension or without.
var reservedFileName = regexp.MustCompile(`(?i)^(con|prn|aux|nul|com[0-9¹²³]|lpt[0-9¹²³])(\..*)?$`)

// checkFolderName reports why name, trimmed, cannot name a folder on
// Windows: it is empty, "." or "..", holds a path separator or another
// character file names cannot hold, ends with a dot, which Windows drops,
// or is the name of a device.
func checkFolderName(name string) error {
	name = strings.TrimSpace(name)
	switch {
	case name == "":
		return errors.New("is empty")
	case strings.ContainsFunc(name, func(r rune) bool { return unicode.IsControl(r) || strings.ContainsRune(`/\:*?"<>|`, r) }):
		return errors.New(`cannot hold control characters, path separators or :*?"<>|`)
	case strings.HasSuffix(name, "."):
		return errors.New("cannot be . or .., or end with a dot")
	case reservedFileName.MatchString(name):
		return errors.New("is the name of a device on Windows")
	}
	return nil
}

// slug returns Slug, or else Name as slugify makes it.
func (c *Config) slug() string {
	if c.Slug != "" {
		return c.Slug
	}
	return slugify(c.executableName())
}

// fsName makes s usable as a file name on every platform.
func fsName(s string) string {
	return strings.Map(func(r rune) rune {
		if r < ' ' || strings.ContainsRune(`/\:*?"<>|`, r) {
			return '-'
		}
		return r
	}, strings.TrimSpace(s))
}

func isDir(path string) bool {
	st, err := os.Stat(path)
	return err == nil && st.IsDir()
}

// devIcon returns the development app's icon, the icon's name with -dev
// before its extension (icon.png, icon-dev.png), when it exists, else "".
func (c *Config) devIcon() string {
	if c.Icon == "" {
		return ""
	}
	dev := devIconPath(c.Icon)
	if !fileExists(c.path(dev)) {
		return ""
	}
	return dev
}

// olderMacOS reports whether the macOS version a, as "12.0" or "13", is
// older than b.
func olderMacOS(a, b string) bool {
	as, bs := strings.Split(a, "."), strings.Split(b, ".")
	for i := range max(len(as), len(bs)) {
		var x, y int
		if i < len(as) {
			x, _ = strconv.Atoi(as[i])
		}
		if i < len(bs) {
			y, _ = strconv.Atoi(bs[i])
		}
		if x != y {
			return x < y
		}
	}
	return false
}

// devIconPath names the -dev sibling of icon, preserving its extension.
func devIconPath(icon string) string {
	ext := filepath.Ext(icon)
	return strings.TrimSuffix(icon, ext) + "-dev" + ext
}
