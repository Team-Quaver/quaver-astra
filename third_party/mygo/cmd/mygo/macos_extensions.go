package main

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
)

// Extensions of macOS (macos.extensions) are bundles the app builds apart,
// as a share extension or a Network Extension's content filter built with
// Xcode, signed with their own entitlements: macOS loads an app extension
// only in the App Sandbox, which the app itself need not be in, and a
// system extension's entitlements come with its own embedded profile.
// writeBundle copies each where macOS looks for its kind, an app extension
// (.appex) into the app's Contents/PlugIns and a system extension
// (.systemextension) into Contents/Library/SystemExtensions, the only
// place OSSystemExtensionRequest activates one from. codesign signs each
// before the app, with the app's identity and the entitlements it was
// signed with (appCodesigning).

// macOSExtensionDirs are where the app's Contents holds its extensions, by
// the extension of their bundles' names.
var macOSExtensionDirs = map[string]string{
	".appex":           "PlugIns",
	".systemextension": filepath.Join("Library", "SystemExtensions"),
}

// macOSExtensionKind returns the extension of the name of the bundle at
// path, .appex or .systemextension, and its kind, or "" for neither.
func macOSExtensionKind(path string) (ext, kind string) {
	ext = filepath.Ext(strings.TrimRight(path, `/\`))
	switch ext {
	case ".appex":
		return ext, "app extension"
	case ".systemextension":
		return ext, "system extension"
	}
	return "", ""
}

// embedMacOSExtensions copies the extensions of c's macos.extensions into
// contents, the bundle's Contents: app extensions into PlugIns, system
// extensions into Library/SystemExtensions. The identifier in each one's
// Info.plist must start with the app's and a dot, as Apple asks of them.
func embedMacOSExtensions(c *Config, contents string) error {
	for i, e := range c.MacOS.Extensions {
		src := c.path(e.Path)
		ext, kind := macOSExtensionKind(e.Path)
		raw, err := os.ReadFile(filepath.Join(src, "Contents", "Info.plist"))
		if err != nil {
			return fmt.Errorf("macos.extensions[%d]: %s is not a built %s: %v", i, e.Path, kind, err)
		}
		info, err := readPlist(raw)
		if err != nil {
			return fmt.Errorf("macos.extensions[%d]: %s's Info.plist: %v", i, e.Path, err)
		}
		id, _ := info["CFBundleIdentifier"].(string)
		if _, err := extensionIdentifier(c.Identifier, c.Identifier, id); err != nil {
			return fmt.Errorf("macos.extensions[%d]: %s: %v", i, e.Path, err)
		}
		if err := copyResource(src, filepath.Join(contents, macOSExtensionDirs[ext], filepath.Base(src))); err != nil {
			return err
		}
	}
	return nil
}

// readPlist reads a property list whose root is a dictionary: XML in Go,
// which builds off macOS need, and a binary one with plutil, which only
// macOS has.
func readPlist(raw []byte) (map[string]any, error) {
	if !bytes.HasPrefix(raw, []byte("bplist")) {
		return parsePlist(raw)
	}
	js, err := plistToJSON(raw)
	if errors.Is(err, exec.ErrNotFound) {
		return nil, errors.New("reading a binary property list needs macOS: convert it to XML with plutil -convert xml1")
	}
	if err != nil {
		return nil, err
	}
	var d map[string]any
	return d, json.Unmarshal(js, &d)
}

// appCodesigning returns the arguments of each codesign that signs the
// bundle app, in order, the app with the property list entitlements, if
// any. signNestedCode has already signed the code in Contents/Resources and
// Contents/Frameworks from the inside out, so the app is signed without
// --deep: --deep would apply the app's entitlements to that code again.
//
// Extensions are the exception. --deep would sign the app extensions in
// Contents/PlugIns and the system extensions in
// Contents/Library/SystemExtensions with the app's entitlements, or none,
// in place of their own: macOS loads an app extension only in the App
// Sandbox, and a system extension only with the entitlements its embedded
// profile grants. So each extension is signed with what it holds (--deep),
// keeping the entitlements it was signed with and its profile, before the
// app alone, whose signature seals them.
func appCodesigning(app, identity, entitlements string, production bool) ([][]string, error) {
	var calls [][]string
	for _, dir := range []string{"PlugIns", macOSExtensionDirs[".systemextension"]} {
		extensions, err := bundleItems(app, dir)
		if err != nil {
			return nil, err
		}
		for _, path := range extensions {
			calls = append(calls, append(nestedCodesignArgs(identity, "", production), "--deep", path))
		}
	}
	return append(calls, codesignArgs(app, identity, entitlements, production, false)), nil
}

// bundleItems returns the paths of what the directory dir of the bundle
// app's Contents holds, sorted, or none without it.
func bundleItems(app, dir string) ([]string, error) {
	entries, err := os.ReadDir(filepath.Join(app, "Contents", dir))
	if errors.Is(err, fs.ErrNotExist) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	var paths []string
	for _, e := range entries {
		paths = append(paths, filepath.Join(app, "Contents", dir, e.Name()))
	}
	return paths, nil
}
