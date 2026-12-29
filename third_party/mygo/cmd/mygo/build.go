package main

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/egoist/mygo/internal/update"
)

type buildOptions struct {
	debug         bool
	sign          string // macOS signing identity
	skipDMG       bool
	skipNotarize  bool
	skipInstaller bool              // no Windows installer, nor NSIS for it
	maxSize       int64             // the most bytes a compiled program may have (-max-size), 0 for no limit
	pkg           string            // directory of the main package
	work          string            // for generated files
	overlay       map[string]string // go build -overlay entries (the frontend)
}

func runBuild(args []string) error {
	flags := newFlags("build", "[flags] [dir]", `Builds a production app for each platform. It runs buildCommand from
mygo.json, then compiles the app with the frontendDist files embedded, served
at mygo://localhost/. macOS gets a signed .app bundle and a
"<slug>-<version>-<arch>.dmg" disk image (slug in mygo.json, by default
the name in lower case), without the arch for darwin/universal, whose
window invites dragging the app to Applications, and with "pkg" in
macos.formats an installer package of it; other platforms get an
executable. Linux also gets the app as
<slug>-<version>-linux-<arch>.tar.gz with install.sh, which installs it
for the user in ~/.local, where it can update itself, and the packages of
linux.formats in mygo.json, by default all but the AppImage: a Debian
package, an RPM package and a PKGBUILD, from which makepkg -si packages
the archive for Arch Linux and installs it; "appimage" adds an AppImage
of amd64 and arm64 builds, which updates itself. The contents of the
resources directory and the resources listed in mygo.json are copied into
the bundle's Contents/Resources, or next to the executable, and the programs
among them are signed with the app. Directories of resources named after a
platform, such as resources/darwin or resources/linux-amd64, only ship with
that platform's apps; darwin/universal combines darwin-arm64 and
darwin-amd64. Go source files in resources, and the paths there that match
resourcesExclude in mygo.json, such as "**/*.psd", are left out. MyGo needs
no cgo, so any platform can be compiled from any machine; signing and disk
images need macOS. Windows also gets
"<slug>-setup-<version>-<arch>.exe", made with NSIS, which mygo build
downloads on Windows when it is not installed; -skip-installer leaves both
out.

Set macos.signingIdentity in mygo.json (or -sign) to a Developer ID to ship
outside the Mac App Store, and macos.notarize to notarize the app and the disk image.
Off a Mac, macos.signCommand signs the app instead, e.g. with rcodesign,
before the update files take it.

With updates in mygo.json and the key of mygo keygen in
MYGO_UPDATER_PRIVATE_KEY (and those of updates.publicKeys in
MYGO_UPDATER_PRIVATE_KEY_<ALGORITHM>), each platform also gets a signed update archive,
delta updates from the last versions published (updates.deltas), and
update-<platform>.json: publish them where updates point to.

The platform web (or js/wasm) builds an app of native UI for browsers into
<out>/web: index.html, which loads the app, Go's wasm_exec.js and the app's
WebAssembly, named by its content: a static site, to serve from anywhere.`)
	platforms := flags.String("platform", runtime.GOOS+"/"+runtime.GOARCH, "comma separated GOOS/GOARCH targets, e.g. darwin/universal,linux/amd64,windows/amd64, or web for browsers")
	debug := flags.Bool("debug", false, "keep development features such as the web inspector, and make Android's APK debuggable")
	skipBuildCommand := flags.Bool("skip-build-command", false, "do not run buildCommand")
	skipDMG := flags.Bool("skip-dmg", false, "do not create a disk image for macOS")
	skipNotarize := flags.Bool("skip-notarize", false, "do not notarize even when macos.notarize is set")
	skipInstaller := flags.Bool("skip-installer", false, "do not create the Windows installer (<slug>-setup-<version>-<arch>.exe), nor download NSIS for it")
	sign := flags.String("sign", "", `macOS signing identity (default: macos.signingIdentity, or "-" for ad hoc)`)
	out := flags.String("o", "", "output directory (default: out from mygo.json or dist)")
	upload := flags.Bool("upload", false, "upload the installers and updates to the GitHub release of this version (updates.github), as a draft, or to the bucket of updates.s3")
	version := flags.String("version", "", "the version of the build, in place of mygo.json's, as a release's tag gives it (a leading v is dropped)")
	maxSize := flags.Float64("max-size", 0, "fail when a compiled program is larger than this many MB, as a budget of the app's size")
	if err := flags.Parse(args); err != nil {
		return err
	}
	targets, err := buildPlatforms(*platforms)
	if err != nil {
		return err
	}
	c, err := loadConfig(dirArg(flags.Args()))
	if err != nil {
		return err
	}
	if *out != "" {
		c.Out = *out
	}
	if *version != "" {
		if err := c.setVersion(*version); err != nil {
			return err
		}
	}
	if !(*maxSize >= 0 && *maxSize <= 1<<20) {
		return fmt.Errorf("-max-size %v is not a size in MB", *maxSize)
	}
	// The catalogs name the languages the packages declare.
	if _, err := c.languages(); err != nil {
		return err
	}
	if *upload {
		if err := checkUpload(c); err != nil {
			return err
		}
	}
	opts := buildOptions{debug: *debug, sign: c.MacOS.SigningIdentity, skipDMG: *skipDMG, skipNotarize: *skipNotarize, skipInstaller: *skipInstaller, maxSize: int64(*maxSize * (1 << 20))}
	if *sign != "" {
		opts.sign = *sign
	}
	hasDarwin := slices.ContainsFunc(targets, func(p string) bool { return strings.HasPrefix(p, "darwin/") })
	if hasDarwin && c.MacOS.Notarize != nil && !opts.skipNotarize && opts.sign == "-" {
		return fmt.Errorf("notarization needs a Developer ID signing identity: set macos.signingIdentity or pass -sign")
	}
	if hasDarwin && c.MacOS.ProvisioningProfile != "" && c.MacOS.SignCommand == "" && opts.sign == "-" {
		// Before building anything, as codesign would.
		return errProfileAdHoc
	}

	con.startBanner("build")
	started := time.Now()
	// The accessors of the catalogs come first, which the app calls, then
	// the TypeScript client: the frontend build type-checks and bundles
	// them.
	if err := generateI18n(c); err != nil {
		return err
	}
	if c.I18n != nil {
		if dirs := compiledDirs(c); dirs != nil {
			checkCatalogImported(c, dirs)
		}
	}
	if err := writeClient(context.Background(), c, false); err != nil {
		return err
	}
	if c.BuildCommand != "" && !*skipBuildCommand {
		t := con.start("Building the frontend")
		if err := t.end(run(t, "web", c.root, c.BuildCommand), "Built the frontend"); err != nil {
			return err
		}
	}
	work, err := os.MkdirTemp("", "mygo-build-")
	if err != nil {
		return err
	}
	defer os.RemoveAll(work)
	opts.work = work
	if opts.pkg, err = packageDir(c); err != nil {
		return err
	}
	// Left behind by an interrupted build.
	for _, p := range sysoFiles(opts.pkg) {
		if strings.HasPrefix(filepath.Base(p), "mygo_windows_") {
			os.Remove(p)
		}
	}
	if opts.overlay, err = frontendFiles(c, opts.pkg, work); err != nil {
		return err
	}
	if !opts.debug {
		if err := catalogOverlay(c, work, opts.overlay); err != nil {
			return err
		}
	}

	var built []string
	for _, p := range targets {
		if isWebPlatform(p) {
			paths, err := buildWeb(c, opts)
			built = append(built, paths...)
			if err != nil {
				return err
			}
			continue
		}
		if mobile, ok := mobilePlatform(p); ok {
			paths, err := mobile(c, opts)
			built = append(built, paths...)
			if err != nil {
				return err
			}
			continue
		}
		goos, goarch, _ := strings.Cut(p, "/")
		paths, err := buildPlatform(c, goos, goarch, opts)
		built = append(built, paths...)
		if err != nil {
			return err
		}
	}
	if c.Updates != nil {
		sums, err := writeChecksums(c.path(c.Out), built)
		if err != nil {
			return err
		}
		if sums != "" {
			built = append(built, sums)
		}
	}
	con.println(buildSummary(c, built, time.Since(started)))
	if *upload {
		return publish(c, built)
	}
	return nil
}

// buildPlatforms checks the whole list before generation or a frontend build.
// Go checks the architectures; the CLI only packages its supported platforms.
func buildPlatforms(raw string) ([]string, error) {
	targets := splitList(raw)
	if len(targets) == 0 {
		return nil, fmt.Errorf("-platform requires at least one target")
	}
	for _, p := range targets {
		if isWebPlatform(p) {
			continue
		}
		if _, ok := mobilePlatform(p); ok {
			continue
		}
		goos, goarch, ok := strings.Cut(p, "/")
		if !ok || goos == "" || goarch == "" || strings.Contains(goarch, "/") {
			return nil, fmt.Errorf("invalid platform %q, want GOOS/GOARCH, web, ios or android", p)
		}
		switch goos {
		case "darwin", "linux", "windows":
		default:
			return nil, fmt.Errorf("unsupported build platform %q: use darwin, linux, windows, web, ios or android", p)
		}
	}
	return targets, nil
}

// buildSummary lists what a build made, by directory, with sizes.
func buildSummary(c *Config, artifacts []string, took time.Duration) string {
	var b strings.Builder
	b.WriteString("\n  " + green(con.sym.ok) + " " + bold("Built "+c.Name+" "+c.Version) + dim(" in "+formatDuration(took)) + "\n")
	width := 0
	for _, a := range artifacts {
		width = max(width, utf8.RuneCountInString(filepath.Base(a)))
	}
	dir := ""
	for _, a := range artifacts {
		if d := relPathTo(c.root, filepath.Dir(a)) + "/"; d != dir {
			dir = d
			b.WriteString("\n    " + dim(dir) + "\n")
		}
		name := filepath.Base(a)
		b.WriteString("      " + cyan(name) + strings.Repeat(" ", width-utf8.RuneCountInString(name)) + "  " + dim(fmt.Sprintf("%9s", sizeOf(a))) + "\n")
	}
	return b.String()
}

// buildPlatform builds and packages the app for one platform into
// <out>/<goos>-<goarch> and returns the artifacts. Everything is prepared
// in a staging directory that then replaces the platform directory, so a
// failed build keeps the previous one and nothing stale remains.
func buildPlatform(c *Config, goos, goarch string, opts buildOptions) ([]string, error) {
	out := c.path(c.Out)
	if err := os.MkdirAll(out, 0o755); err != nil {
		return nil, err
	}
	stage, err := os.MkdirTemp(out, ".staging-"+goos+"-"+goarch+"-")
	if err != nil {
		return nil, err
	}
	defer os.RemoveAll(stage)
	if err := os.Chmod(stage, 0o755); err != nil {
		return nil, err
	}
	res, err := c.appResources(goos, goarch)
	if err != nil {
		return nil, err
	}
	if other := c.otherArch(goos, goarch); other != "" {
		warnf("No %s for %s/%s, though there is %s", filepath.Join(resourcesDir, goos+"-"+goarch), goos, goarch, filepath.Join(resourcesDir, other))
	}

	target := goos + "-" + goarch
	if !opts.debug && keepInspector() {
		logf("Keeping the inspector of native UI (MYGO_INSPECTOR=1)")
	}
	ldflags := "-s -w" + packageFlags(c, goos) + updateFlags(c, target)
	if !opts.debug {
		ldflags += " -X github.com/egoist/mygo.production=1"
	}
	if goos == "windows" {
		// A GUI app, not a console one.
		ldflags += " -H=windowsgui"
	}
	ldflags += extraLDFlags()
	compile := func(arch, out string) error {
		t := con.start("Compiling " + goos + "/" + arch)
		err := func() error {
			if goos == "windows" {
				cleanup, err := windowsResources(c, opts.pkg, arch)
				if err != nil {
					return err
				}
				defer cleanup()
			}
			overlay, err := writeOverlay(filepath.Join(opts.work, "overlay.json"), opts.overlay)
			if err != nil {
				return err
			}
			flags := []string{"-trimpath", "-ldflags", ldflags}
			flags = append(flags, productionTags(opts.debug, updateTags(c)...)...)
			if overlay != "" {
				flags = append(flags, "-overlay", overlay)
			}
			if err := goBuild(context.Background(), c, t, out, []string{"GOOS=" + goos, "GOARCH=" + arch}, flags...); err != nil {
				return err
			}
			return checkSize(out, opts.maxSize)
		}()
		return t.end(err, "Compiled "+goos+"/"+arch)
	}

	if err := prepareNative(c, goos, goarch, nativeRelease); err != nil {
		return nil, err
	}
	defer func() { c.native = nil }()
	name := c.executableName()
	var artifacts []string
	switch goos {
	case "darwin":
		bin := filepath.Join(stage, name)
		if goarch == "universal" {
			arm, amd := bin+".arm64", bin+".amd64"
			if err := compile("arm64", arm); err != nil {
				return nil, err
			}
			if err := compile("amd64", amd); err != nil {
				return nil, err
			}
			if err := writeUniversal(bin, arm, amd); err != nil {
				return nil, err
			}
			os.Remove(arm)
			os.Remove(amd)
		} else if err := compile(goarch, bin); err != nil {
			return nil, err
		}
		car, err := appCatalog(c)
		if err != nil {
			return nil, err
		}
		icns, err := bundleICNS(c, car)
		if err != nil {
			return nil, err
		}
		app, err := writeBundle(c, stage, bin, icns, car, res)
		if err != nil {
			return nil, err
		}
		inProject := func(r resource) bool {
			return r.lipo != "" && strings.HasPrefix(r.src, c.path(resourcesDir)+string(filepath.Separator))
		}
		if slices.ContainsFunc(res, inProject) {
			logf("Made universal binaries of the code in %s and %s", filepath.Join(resourcesDir, "darwin-arm64"), filepath.Join(resourcesDir, "darwin-amd64"))
		}
		// Before the disk image, installer package and update files, which
		// take the bundle as signed and notarized.
		if err := signApp(c, app, opts.sign); err != nil {
			return nil, err
		}
		artifacts = append(artifacts, app)
		packaged, err := packageMacOS(c, app, stage, goarch, opts)
		if err != nil {
			return nil, err
		}
		artifacts = append(artifacts, packaged...)
	case "windows":
		exe := filepath.Join(stage, name+".exe")
		if err := compile(goarch, exe); err != nil {
			return nil, err
		}
		if err := copyResources(res, stage); err != nil {
			return nil, err
		}
		if c.Windows.signs() {
			if err := signWindows(c, exe); err != nil {
				return nil, err
			}
			if err := signWindowsResources(c, stage, res); err != nil {
				return nil, err
			}
		}
		artifacts = append(artifacts, exe)
	default:
		exe := filepath.Join(stage, c.slug())
		if err := compile(goarch, exe); err != nil {
			return nil, err
		}
		files, err := writeLinuxDesktop(c, stage, c.slug())
		if err != nil {
			return nil, err
		}
		if err := copyResources(res, stage); err != nil {
			return nil, err
		}
		artifacts = append(append(artifacts, exe), files...)
	}

	// The app as installed: the bundle, else everything next to the
	// executable. Packages hold it, and updates replace it.
	var installed []string
	if goos == "darwin" {
		installed = []string{filepath.Base(artifacts[0])}
	} else {
		all, err := os.ReadDir(stage)
		if err != nil {
			return nil, err
		}
		for _, e := range all {
			installed = append(installed, e.Name())
		}
		// The list of what this version installs, from which the update to
		// the next one knows what to remove.
		if err := update.WriteFileList(stage, installed); err != nil {
			return nil, err
		}
		installed = append(installed, update.FileList)
	}
	if goos == "windows" && !opts.skipInstaller {
		setup, err := writeInstaller(c, stage, opts.work, name+".exe", goarch, installed)
		if err != nil {
			return nil, err
		}
		if setup != "" {
			if c.Windows.signs() {
				if err := signWindows(c, setup); err != nil {
					return nil, err
				}
			}
			artifacts = append(artifacts, setup)
		}
	}
	var files []string
	if goos == "linux" {
		files, err = writeLinuxPackages(c, stage, target, goarch, installed)
	} else {
		files, err = writeArchive(c, stage, target, installed, "")
	}
	if err != nil {
		return nil, err
	}
	artifacts = append(artifacts, files...)
	// install.sh installs on Linux, and with updates on macOS; install.ps1
	// runs the Windows installer of the latest version, so a build without
	// one has none.
	if goos == "linux" || goos == "darwin" && c.Updates != nil {
		manifestArch := goarch
		if goos == "darwin" {
			manifestArch = "amd64"
		}
		manifests, err := c.linuxManifests(manifestArch)
		if err != nil {
			return nil, err
		}
		script, err := writeInstallScript(c, stage, manifests...)
		if err != nil {
			return nil, err
		}
		artifacts = append(artifacts, script)
	}
	if goos == "windows" && c.Updates != nil && opts.skipInstaller {
		warnf("Not writing install.ps1, which runs the installer that -skip-installer leaves out")
	}
	if goos == "windows" && c.Updates != nil && slices.ContainsFunc(artifacts, func(a string) bool { return filepath.Base(a) == installerFileName(c, goarch) }) {
		script, err := writeInstallPS1(c, stage)
		if err != nil {
			return nil, err
		}
		artifacts = append(artifacts, script)
	}

	final := filepath.Join(out, target)
	if err := replacePath(stage, final); err != nil {
		return nil, err
	}
	for i, a := range artifacts {
		artifacts[i] = filepath.Join(final, filepath.Base(a))
	}
	if goos != "darwin" {
		top := 0 // entries of the resource directory; the others are inside them
		for _, r := range res {
			if !strings.Contains(r.name, "/") {
				top++
			}
		}
		if top > 0 {
			logf("Copied %d resources next to the executable", top)
		}
	}
	return artifacts, nil
}

// packageMacOS notarizes and staples the signed app bundle when macos.notarize
// is set, then builds the configured macOS installer artifacts (disk image
// and/or installer package). Doing app notarization here rather than inside
// buildDMG ensures the stapled app ships in .pkg installers and update
// archives even when -skip-dmg or macos.formats leaves out "dmg".
func packageMacOS(c *Config, app, stage, goarch string, opts buildOptions) ([]string, error) {
	return packageMacOSWith(c, app, stage, goarch, opts, notarizeApp, buildDMG, buildPkg)
}

func packageMacOSWith(
	c *Config, app, stage, goarch string, opts buildOptions,
	notarizeBundle func(*Notarize, string) error,
	makeDMG func(*Config, string, string, string, buildOptions) (string, error),
	makePkg func(*Config, string, string, string, buildOptions) (string, error),
) ([]string, error) {
	switch {
	case c.MacOS.Notarize == nil || opts.skipNotarize:
	case buildHost != "darwin":
		warnf("Skipping notarization: it needs macOS")
	default:
		if err := notarizeBundle(c.MacOS.Notarize, app); err != nil {
			return nil, err
		}
	}
	var artifacts []string
	switch {
	case opts.skipDMG || !c.MacOS.builds("dmg"):
	case buildHost != "darwin":
		warnf("Skipping the disk image: it needs macOS")
	default:
		dmg, err := makeDMG(c, app, stage, goarch, opts)
		if err != nil {
			return nil, err
		}
		artifacts = append(artifacts, dmg)
	}
	switch {
	case !c.MacOS.builds("pkg"):
	case buildHost != "darwin":
		warnf("Skipping the installer package: it needs macOS")
	default:
		pkg, err := makePkg(c, app, stage, goarch, opts)
		if err != nil {
			return nil, err
		}
		artifacts = append(artifacts, pkg)
	}
	return artifacts, nil
}

// writeLinuxPackages writes the Linux app in stage, the files of installed,
// as the packages of linux.formats for goarch and their archive with its
// update files, which install.sh installs and updates from, and returns
// their paths.
func writeLinuxPackages(c *Config, stage, target, goarch string, installed []string) ([]string, error) {
	// The Linux packages the app's own packages name in their manifests.
	var manifests []linuxManifest
	if _, ok := debArch[goarch]; ok && c.Linux.builds("deb") ||
		rpmArch[goarch] != "" && c.Linux.builds("rpm") ||
		archArch[goarch] != "" && c.Linux.builds("pkgbuild") {
		var err error
		if manifests, err = c.linuxManifests(goarch); err != nil {
			return nil, err
		}
	}
	var written []string
	if _, ok := debArch[goarch]; ok && c.Linux.builds("deb") {
		deb, err := writeDeb(c, stage, c.slug(), goarch, installed, manifests)
		if err != nil {
			return nil, err
		}
		written = append(written, deb)
	}
	if _, ok := rpmArch[goarch]; ok && c.Linux.builds("rpm") {
		rpm, err := writeRpm(c, stage, c.slug(), goarch, installed, manifests)
		if err != nil {
			return nil, err
		}
		written = append(written, rpm)
	}
	// Before the archive, whose manifest names it.
	var appImage string
	if _, ok := appImageArch[goarch]; ok && c.Linux.builds("appimage") {
		var err error
		if appImage, err = writeAppImage(c, stage, c.slug(), goarch, installed); err != nil {
			return nil, err
		}
		written = append(written, appImage)
	}
	files, err := writeArchive(c, stage, target, installed, appImage)
	if err != nil {
		return nil, err
	}
	written = append(written, files...)
	// Arch Linux packages the app from its archive, as the Debian package
	// has it.
	if _, ok := archArch[goarch]; ok && c.Linux.builds("pkgbuild") {
		archive := files[slices.IndexFunc(files, func(f string) bool { return strings.HasSuffix(f, ".tar.gz") })]
		pkg, err := writePKGBUILD(c, stage, c.slug(), goarch, installed, archive, manifests)
		if err != nil {
			return nil, err
		}
		written = append(written, pkg...)
	}
	return written, nil
}

// inspectorTag leaves the inspector of native UI out of a build (package
// ui's inspector_off.go), some 400 KB of a binary: production builds have
// their developer tools off.
const inspectorTag = "mygo_noinspector"

// keepInspector reports whether MYGO_INSPECTOR=1 keeps the inspector in
// production builds, as to look into one with DevToolsEnabled.
func keepInspector() bool { return os.Getenv("MYGO_INSPECTOR") == "1" }

// noDownloadTag leaves out of a build what downloads native libraries for
// programs that are not packaged apps (package ffi's fetch.go), and HTTP
// with it: packaged apps carry theirs.
const noDownloadTag = "mygo_nodownload"

// productionTags returns the -tags of a build: those GOFLAGS sets, which a
// -tags flag would override, extra, and in a production build the
// downloader's and the inspector's unless it keeps it.
func productionTags(debug bool, extra ...string) []string {
	if debug && len(extra) == 0 {
		return nil
	}
	var tags []string
	for f := range strings.FieldsSeq(os.Getenv("GOFLAGS")) {
		if v, ok := strings.CutPrefix(strings.TrimLeft(f, "-"), "tags="); ok && v != "" {
			tags = append(tags, v)
		}
	}
	tags = append(tags, extra...)
	if !debug {
		tags = append(tags, noDownloadTag)
		if !keepInspector() {
			tags = append(tags, inspectorTag)
		}
	}
	return []string{"-tags", strings.Join(tags, ",")}
}

// extraLDFlags returns the -ldflags of MYGO_LDFLAGS, which a build adds
// after its own, so that its -X flags win: GOFLAGS cannot give any, as
// the -ldflags of mygo build override those of GOFLAGS.
func extraLDFlags() string {
	if f := strings.TrimSpace(os.Getenv("MYGO_LDFLAGS")); f != "" {
		return " " + f
	}
	return ""
}

// packageFlags are the -ldflags that link what mygo.json says about the app
// into it: Linux executables carry no metadata of their own, and the URL
// schemes tell every platform which launch arguments are deep links. Linux
// also learns the slug, which names the desktop entry.
func packageFlags(c *Config, platform string) string {
	var slug string
	if platform == "linux" {
		slug = c.slug()
	}
	var b strings.Builder
	for _, v := range [][2]string{
		{"packageName", c.Name},
		{"packageVersion", c.Version},
		{"packageIdentifier", c.Identifier},
		{"packageSlug", slug},
		{"packageURLSchemes", strings.Join(c.URLSchemes, ",")},
		{"packageFileExtensions", strings.Join(c.fileExtensions(platform), ",")},
	} {
		if v[1] != "" {
			b.WriteString(" -X " + ldflagsQuote("github.com/egoist/mygo."+v[0]+"="+v[1]))
		}
	}
	return b.String()
}

// fileExtensions lists the extensions of the file associations for platform
// (a GOOS), or of all of them when platform is "".
func (c *Config) fileExtensions(platform string) []string {
	var exts []string
	for _, fa := range c.FileAssociations {
		if !fa.appliesTo(platform) {
			continue
		}
		for _, ext := range fa.Ext {
			exts = append(exts, strings.ToLower(ext))
		}
	}
	return exts
}

// ldflagsQuote quotes an argument in -ldflags, which go build splits at
// spaces outside single or double quotes, without escapes (loadConfig
// rejects values with both kinds of quotes).
func ldflagsQuote(s string) string {
	switch {
	case !strings.ContainsAny(s, " \t'\""):
		return s
	case !strings.Contains(s, "'"):
		return "'" + s + "'"
	}
	return `"` + s + `"`
}

// windowsResources puts the resources of the executable (icon, manifest,
// version) in the main package for one build, unless the app has resources
// of its own. go build -overlay does not apply to .syso files, so the file
// is written into the package and removed by cleanup.
func windowsResources(c *Config, pkg, arch string) (cleanup func(), err error) {
	cleanup = func() {}
	for _, p := range sysoFiles(pkg) {
		if !mygoSyso(filepath.Base(p)) {
			logf("Using the .syso resources of the app")
			return cleanup, nil
		}
	}
	syso, err := winresSyso(c, arch)
	if err != nil {
		return cleanup, err
	}
	path := filepath.Join(pkg, "mygo_windows_"+arch+".syso")
	if err := os.WriteFile(path, syso, 0o644); err != nil {
		return cleanup, err
	}
	return func() { os.Remove(path) }, nil
}

func sysoFiles(pkg string) []string {
	files, _ := filepath.Glob(filepath.Join(pkg, "*.syso"))
	return files
}

// mygoSyso reports whether name is a .syso file that windowsResources
// writes.
func mygoSyso(name string) bool {
	return strings.HasPrefix(name, "mygo_windows_") && strings.HasSuffix(name, ".syso")
}

// checkSize fails when the compiled program at path has more than max bytes
// (-max-size); max 0 is no limit. It checks executables, Android's
// libraries and the WebAssembly of browsers, not iOS's archive, which Xcode
// links.
func checkSize(path string, max int64) error {
	if max <= 0 {
		return nil
	}
	st, err := os.Stat(path)
	if err != nil {
		return err
	}
	if st.Size() > max {
		return fmt.Errorf("%s is %s, over -max-size (%s)", filepath.Base(path), formatSize(st.Size()), formatSize(max))
	}
	return nil
}

func sizeOf(path string) string {
	var total int64
	_ = filepath.Walk(path, func(_ string, info os.FileInfo, err error) error {
		if err == nil && !info.IsDir() {
			total += info.Size()
		}
		return nil
	})
	return formatSize(total)
}

// formatSize formats a number of bytes for messages.
func formatSize(n int64) string {
	if n < 1<<20 {
		return fmt.Sprintf("%d KB", (n+1<<10-1)>>10)
	}
	return fmt.Sprintf("%.1f MB", float64(n)/(1<<20))
}

// writeLinuxDesktop writes a .desktop entry, the icon and the MIME package
// of the file types the app defines, for the binary name in dir, and
// returns the files written. install.sh registers them, and updates
// register them again.
func writeLinuxDesktop(c *Config, dir, name string) ([]string, error) {
	var files []string
	icon := ""
	if c.Icon != "" {
		data, err := os.ReadFile(c.path(c.Icon))
		if err != nil {
			return nil, err
		}
		icon = name
		path := filepath.Join(dir, icon+".png")
		if err := os.WriteFile(path, data, 0o644); err != nil {
			return nil, err
		}
		files = append(files, path)
	}
	if xml := mimePackage(c); xml != "" {
		path := filepath.Join(dir, name+".xml")
		if err := os.WriteFile(path, []byte(xml), 0o644); err != nil {
			return nil, err
		}
		files = append(files, path)
	}
	path := filepath.Join(dir, name+".desktop")
	if err := os.WriteFile(path, []byte(linuxDesktopEntry(c, name, icon)), 0o644); err != nil {
		return nil, err
	}
	return append(files, path), nil
}

// linuxDesktopEntry renders the desktop entry of the app, which runs exec
// and shows icon, with its name and comment in the languages its catalogs
// have them in (mygo.appName, mygo.appDescription), which launchers show
// for the system's locale.
func linuxDesktopEntry(c *Config, exec, icon string) string {
	// The WM_CLASS of the window is the basename of argv[0], which the
	// .deb and the PKGBUILD name with its path in /opt, before the arguments
	// of a file or URL land in Exec.
	wmClass := filepath.Base(exec)
	exec = desktopExec(exec)
	categories := c.Linux.Categories
	if len(categories) == 0 {
		categories = []string{"Utility"}
	}
	langs, _ := c.languages()
	// localized writes the key of each language whose value is its own,
	// once a locale.
	localized := func(b *strings.Builder, key, value string, of func(l appLanguage) string) {
		seen := map[string]bool{}
		for _, l := range langs {
			v, locale := of(l), desktopTag(l.Tag)
			if v == "" || v == value || seen[locale] {
				continue
			}
			seen[locale] = true
			b.WriteString(key + "[" + locale + "]=" + v + "\n")
		}
	}
	var b strings.Builder
	b.WriteString("[Desktop Entry]\nType=Application\nName=" + c.Name + "\n")
	localized(&b, "Name", c.Name, func(l appLanguage) string { return l.Name })
	if c.Linux.Comment != "" {
		b.WriteString("Comment=" + c.Linux.Comment + "\n")
	}
	localized(&b, "Comment", c.Linux.Comment, func(l appLanguage) string { return l.Description })
	var mime []string
	for _, fa := range c.FileAssociations {
		if !fa.appliesTo("linux") {
			continue
		}
		t, _ := c.mimeType(fa)
		mime = append(mime, t)
	}
	for _, s := range c.URLSchemes {
		mime = append(mime, "x-scheme-handler/"+s)
	}
	if len(mime) > 0 {
		// Files and deep links, which reach mygo.App.OnOpenFile and
		// OnOpenURL.
		exec += " %U"
	}
	b.WriteString("Exec=" + exec + "\nIcon=" + icon + "\nCategories=" + strings.Join(categories, ";") + ";\nTerminal=false\n")
	// The window of a GTK app is its executable's, whose WM_CLASS is the
	// program name: an X11 session groups a window with the entry that names
	// it here, and shows its icon in the taskbar. Wayland matches by app id,
	// which GTK takes from the same name.
	b.WriteString("StartupWMClass=" + wmClass + "\n")
	if len(mime) > 0 {
		b.WriteString("MimeType=" + strings.Join(mime, ";") + ";\n")
	}
	return b.String()
}
