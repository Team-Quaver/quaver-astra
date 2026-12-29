//go:build linux && !android && (amd64 || arm64 || loong64)

package linux

import (
	"os"
	"strings"
	"sync"
)

// Inside a Flatpak (Flatpak 1.16+, portal version 7+), WebKitGTK starts each
// page's sandboxed WebKitWebProcess through the Flatpak portal and passes
// --sandbox-a11y-own-name=<application ID>.Sandboxed.WebProcess-<uuid>.
//
// WebKit's WTF::applicationID() caches its answer once per process: it reads
// GLib's default GApplication ID, else g_get_prgname() when that is a valid
// application ID, else hashes /proc/self/exe into org.webkit.app-<sha256>.
// MyGo creates no GApplication and names the program after its executable,
// which is normally not the Flatpak's application ID; the portal refuses a
// name outside the Flatpak's ID and WebKit aborts the app.
//
// Creating an unregistered GApplication with the Flatpak's ID before the first
// call into WebKit makes it GLib's default without changing g_get_prgname(),
// window classes, data directories or taking a D-Bus name.

var (
	flatpakAppOnce sync.Once
	// flatpakApp holds the reference to the unregistered default GApplication
	// so GLib does not dispose it and clear g_application_get_default().
	flatpakApp ptr
)

func ensureFlatpakApp() {
	id := flatpakAppID(os.Getenv, os.ReadFile)
	if id == "" || libGIO == 0 {
		return
	}
	var (
		getDefault func() ptr
		isValid    func(id *byte) bool
		appNew     func(id *byte, flags int32) ptr
	)
	if !bind(libGIO, &getDefault, "g_application_get_default") ||
		!bind(libGIO, &isValid, "g_application_id_is_valid") ||
		!bind(libGIO, &appNew, "g_application_new") {
		return
	}
	flatpakApp = setupFlatpakApp(
		id,
		getDefault,
		func(s string) bool { return isValid(cs(s)) },
		func(s string) ptr { return appNew(cs(s), 0) }, // G_APPLICATION_DEFAULT_FLAGS
	)
}

func setupFlatpakApp(id string, getDefault func() ptr, isValid func(string) bool, newApp func(string) ptr) ptr {
	if id == "" || getDefault() != 0 || !isValid(id) {
		return 0
	}
	return newApp(id)
}

// flatpakAppID returns the Flatpak application ID from FLATPAK_ID, falling
// back to the [Application] section of /.flatpak-info when FLATPAK_ID was
// stripped from the environment inside a sandbox.
func flatpakAppID(getenv func(string) string, readFile func(string) ([]byte, error)) string {
	if id := strings.TrimSpace(getenv("FLATPAK_ID")); id != "" {
		return id
	}
	data, err := readFile("/.flatpak-info")
	if err != nil {
		return ""
	}
	return flatpakInfoAppID(data)
}

func flatpakInfoAppID(data []byte) string {
	inApp := false
	for s := string(data); s != ""; {
		var line string
		line, s, _ = strings.Cut(s, "\n")
		line = strings.TrimSpace(line)
		if line == "" || line[0] == '#' {
			continue
		}
		if line[0] == '[' && line[len(line)-1] == ']' {
			inApp = line == "[Application]"
			continue
		}
		if !inApp {
			continue
		}
		if k, v, ok := strings.Cut(line, "="); ok && strings.TrimSpace(k) == "name" {
			return strings.TrimSpace(v)
		}
	}
	return ""
}
