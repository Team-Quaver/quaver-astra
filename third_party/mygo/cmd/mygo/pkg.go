package main

import (
	"path/filepath"
	"slices"
	"strings"
)

// macOSFormats are the packages macos.formats chooses from.
var macOSFormats = []string{"dmg", "pkg"}

// builds reports whether mygo build packages the app in format, which
// macos.formats lists, or a disk image when it is left out.
func (m *MacOS) builds(format string) bool {
	if m.Formats == nil {
		return format == "dmg"
	}
	return slices.Contains(m.Formats, format)
}

// pkgFileName is the installer package's file, named as the disk image is.
func pkgFileName(c *Config, goarch string) string {
	return strings.TrimSuffix(dmgFileName(c, goarch), ".dmg") + ".pkg"
}

// productbuildArgs are the arguments of productbuild that package app,
// signed, into an installer package at out that installs it in
// /Applications, as Apple's guide to uploading to the Mac App Store has it.
func productbuildArgs(app, identity, out string) []string {
	args := []string{"--component", app, "/Applications"}
	if identity != "" {
		args = append(args, "--sign", identity, "--timestamp")
	}
	return append(args, out)
}

// buildPkg packages app, built and signed for goarch, into an installer
// package in dir and returns its path. productbuild, which ships with
// macOS, makes it. A package signed with a Developer ID Installer identity
// is notarized, as the disk image is, when macos.notarize is set; one for
// the Mac App Store is notarized by its review instead.
func buildPkg(c *Config, app, dir, goarch string, opts buildOptions) (_ string, err error) {
	file := pkgFileName(c, goarch)
	t := con.start("Creating " + file)
	defer func() { t.end(err, "Created "+file) }()
	pkg := filepath.Join(dir, file)
	args := productbuildArgs(app, c.MacOS.InstallerIdentity, pkg)
	if err := command("productbuild", args...); err != nil {
		return "", err
	}
	t.done("Created " + file)
	if c.MacOS.Notarize != nil && !opts.skipNotarize && strings.HasPrefix(c.MacOS.InstallerIdentity, "Developer ID Installer") {
		if err := notarize(c.MacOS.Notarize, pkg); err != nil {
			return "", err
		}
	}
	return pkg, nil
}
