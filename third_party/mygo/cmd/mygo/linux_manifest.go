package main

import (
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"strings"
)

// linuxManifest is what a package tells the CLI of the Linux packages the
// apps that import it need, in its mygo-plugin.json, beside its sources:
//
//	{"linux": {
//		"depends": {"deb": ["gstreamer1.0-plugins-base"], "rpm": ["gstreamer1-plugins-base"], "arch": ["gst-plugins-base"]},
//		"recommends": {"deb": ["gstreamer1.0-libav"], "rpm": ["gstreamer1-plugin-libav"], "arch": ["gst-libav: h.264 and aac"]}
//	}}
//
// The packages of each format are named exactly, as the app's own
// linux.depends names them, and only the object form is taken here: a
// package author knows the names of the packages of each format, and MyGo
// maps no names for them. The Arch Linux recommends may carry a reason
// after a colon, as the optdepends of a PKGBUILD do.
type linuxManifest struct {
	Depends    linuxDepends `json:"depends"`
	Recommends linuxDepends `json:"recommends"`
}

// check rejects the legacy list of Debian packages, which a manifest takes
// not: its entries name the packages of each format.
func (m *linuxManifest) check() error {
	if m.Depends.legacy {
		return errors.New("linux.depends is an object with deb, rpm and arch lists, not a list of packages")
	}
	if m.Recommends.legacy {
		return errors.New("linux.recommends is an object with deb, rpm and arch lists, not a list of packages")
	}
	return nil
}

// linuxFormat is a Linux package format: deb, rpm or arch.
type linuxFormat string

// The formats of the Linux packages MyGo writes.
const (
	formatDeb  linuxFormat = "deb"
	formatRPM  linuxFormat = "rpm"
	formatArch linuxFormat = "arch"
)

// packages returns the packages the manifest names as the depends and the
// recommends of the format.
func (m linuxManifest) packages(format linuxFormat) (depends, recommends []string) {
	switch format {
	case formatDeb:
		return m.Depends.Deb, m.Recommends.Deb
	case formatRPM:
		return m.Depends.RPM, m.Recommends.RPM
	default:
		return m.Depends.Arch, m.Recommends.Arch
	}
}

// linuxManifests returns what the packages of the app for goarch tell the
// CLI of the Linux packages they need, in their manifests.
func (c *Config) linuxManifests(goarch string) ([]linuxManifest, error) {
	dirs, err := c.packageDirs("linux", goarch)
	if err != nil {
		return nil, err
	}
	var list []linuxManifest
	for _, dir := range dirs {
		dir = strings.TrimSpace(dir)
		if dir == "" {
			continue
		}
		m, err := readLinuxManifest(filepath.Join(dir, pluginFile))
		if err != nil {
			return nil, err
		}
		if m == nil {
			continue
		}
		list = append(list, *m)
	}
	return list, nil
}

// readLinuxManifest reads what a package tells the CLI of the Linux
// packages it needs, in its manifest, or nothing when it says none.
func readLinuxManifest(path string) (*linuxManifest, error) {
	data, err := os.ReadFile(path)
	if errors.Is(err, fs.ErrNotExist) {
		return nil, nil
	} else if err != nil {
		return nil, err
	}
	var f struct {
		Linux *linuxManifest `json:"linux"`
	}
	if err := json.Unmarshal(data, &f); err != nil {
		return nil, fmt.Errorf("%s: %w", path, err)
	}
	if f.Linux == nil {
		return nil, nil
	}
	if err := f.Linux.check(); err != nil {
		return nil, fmt.Errorf("%s: %w", path, err)
	}
	return f.Linux, nil
}

// linuxPackages are the Linux packages of an app for one format: what it
// depends on and what it recommends.
type linuxPackages struct {
	depends    []string
	recommends []string
}

// mergeLinuxPackages returns what the app depends on and recommends for
// one format: its own packages, the ones the packages it imports name in
// their manifests, and the ones MyGo recommends for every app. A package
// the app depends on is not recommended too, and none is named twice.
func mergeLinuxPackages(format linuxFormat, own []string, manifests []linuxManifest, defaults []string) linuxPackages {
	depends := slices.Clone(own)
	var recommends []string
	for _, m := range manifests {
		deps, recs := m.packages(format)
		for _, dep := range deps {
			if !slices.Contains(depends, dep) {
				depends = append(depends, dep)
			}
		}
		recommends = append(recommends, recs...)
	}
	recommends = append(recommends, defaults...)
	var out []string
	seen := map[string]bool{}
	for _, r := range recommends {
		name := linuxPkgName(r)
		if seen[name] || linuxDependsOn(depends, r) {
			continue
		}
		seen[name] = true
		out = append(out, r)
	}
	return linuxPackages{depends: depends, recommends: out}
}

// linuxDependsOn reports whether the app depends on the package of the
// entry, whose name comes before a colon: the reason of an Arch Linux
// recommend comes after it.
func linuxDependsOn(depends []string, entry string) bool {
	name := linuxPkgName(entry)
	for _, d := range depends {
		if linuxPkgName(d) == name {
			return true
		}
	}
	return false
}

// linuxPkgName returns the name of the package of an entry: what comes
// before a colon.
func linuxPkgName(entry string) string {
	name, _, _ := strings.Cut(entry, ":")
	return strings.TrimSpace(name)
}
