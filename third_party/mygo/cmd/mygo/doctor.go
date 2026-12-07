package main

import (
	"fmt"
	"os/exec"
	"runtime"
	"strconv"
	"strings"

	"github.com/egoist/mygo/internal/nsis"
	"github.com/egoist/mygo/internal/webview2"
)

func runDoctor(args []string) error {
	flags := newFlags("doctor", "", "Checks the tools and system libraries MyGo needs.")
	if err := flags.Parse(args); err != nil {
		return err
	}
	ok := true
	check := func(name string, good bool, detail string) {
		mark := "\033[32m✓\033[0m"
		if !good {
			mark, ok = "\033[31m✗\033[0m", false
		}
		fmt.Printf("%s %-10s %s\n", mark, name, detail)
	}

	goOut, err := exec.Command("go", "version").Output()
	check("go", err == nil, strings.TrimSpace(string(goOut)))
	if bunOut, err := exec.Command("bun", "--version").Output(); err == nil {
		check("bun", true, strings.TrimSpace(string(bunOut)))
	} else {
		fmt.Println("- bun        not found (optional, used by the frontend template: https://bun.sh)")
	}

	switch runtime.GOOS {
	case "darwin":
		out, err := exec.Command("sw_vers", "-productVersion").Output()
		v := strings.TrimSpace(string(out))
		major, _ := strconv.Atoi(strings.Split(v, ".")[0])
		check("macOS", err == nil && major >= 12, v+" (WKWebView; macOS 12 or later is required)")
	case "linux":
		libs := func(pattern string) string {
			out, _ := exec.Command("sh", "-c", "ldconfig -p 2>/dev/null | grep -o '"+pattern+"' | sort -u").Output()
			return strings.TrimSpace(string(out))
		}
		gtk := libs(`libgtk-4\.so\.1`)
		check("gtk", gtk != "", or(gtk, "GTK 4 not found: install libgtk-4-1 (Debian/Ubuntu) or gtk4 (Fedora, Arch Linux); MyGo needs GTK 4.14 or later"))
		// Native UI draws with Vulkan where a driver has it, else on the
		// CPU.
		if vk := libs(`libvulkan\.so\.1`); vk != "" {
			check("vulkan", true, vk)
		} else {
			fmt.Printf("- %-10s not found (optional: native UI draws on the CPU without it; install libvulkan1 and mesa-vulkan-drivers)\n", "vulkan")
		}
		// Only web pages need WebKitGTK: not the project in the current
		// directory when it says it shows none.
		if c, err := loadConfig("."); err == nil && !c.Linux.webView() {
			fmt.Printf("- %-10s not needed (linux.webview is false)\n", "webkit")
			break
		}
		webkit := libs(`libwebkitgtk-6\.0\.so\.4`)
		check("webkit", webkit != "", or(webkit, "WebKitGTK 6.0 not found: install libwebkitgtk-6.0-4 (Debian/Ubuntu), webkitgtk6.0 (Fedora) or webkitgtk-6.0 (Arch Linux)"))
	case "windows":
		// The runtime a window showing a web page gets, not the install
		// EdgeUpdate registers, which outlives its files.
		dir, _, err := webview2.Find()
		if err != nil {
			dir = err.Error()
		}
		check("webview2", err == nil, dir)
	default:
		check(runtime.GOOS, false, "no MyGo backend for this platform yet")
	}

	// Tools of optional mygo build features.
	optional := func(name, feature string, found bool, detail string) {
		if found {
			fmt.Printf("\033[32m✓\033[0m %-10s %s\n", name, detail)
		} else {
			fmt.Printf("- %-10s not found (optional: %s)\n", name, feature)
		}
	}
	tool := func(name string) string {
		p, _ := exec.LookPath(name)
		return p
	}
	if compiler := makensis(); compiler != "" || runtime.GOOS != "windows" {
		optional("makensis", "the Windows installer, https://nsis.sourceforge.io", compiler != "", compiler)
	} else {
		fmt.Printf("- %-10s not found (mygo build downloads NSIS %s for the Windows installer, unless -skip-installer)\n", "makensis", nsis.Release.Version)
	}
	if runtime.GOOS == "windows" {
		st := signtool()
		optional("signtool", "signing Windows apps, from the Windows SDK", st != "", st)
	} else {
		ossl := tool("osslsigncode")
		optional("osslsign", "signing Windows apps here (osslsigncode)", ossl != "", ossl)
	}
	gh := tool("gh")
	optional("gh", "mygo build -upload to GitHub releases, https://cli.github.com", gh != "", gh)
	// The tools of native libraries built from their sources.
	cargo := tool("cargo")
	optional("cargo", "native libraries in Rust, https://rustup.rs", cargo != "", cargo)
	zig := tool("zig")
	optional("zig", "native libraries in Zig, https://ziglang.org/download", zig != "", zig)
	if cargo != "" {
		zb := tool("cargo-zigbuild")
		optional("zigbuild", "Rust libraries for older Linux and other platforms (cargo install cargo-zigbuild)", zb != "" && zig != "", zb)
	}
	if runtime.GOOS == "darwin" {
		out, _ := exec.Command("security", "find-identity", "-v", "-p", "codesigning").Output()
		ids := strings.Count(string(out), "Developer ID Application")
		optional("codesign", "a Developer ID to sign apps for other Macs", ids > 0, fmt.Sprintf("%d Developer ID identities", ids))
	}

	// Phones: what is missing only warns, as desktop apps need none of it.
	if runtime.GOOS == "darwin" {
		for _, l := range iosDoctorLines(probeIOS()) {
			l.print()
		}
	}
	for _, l := range androidDoctorLines(probeAndroid()) {
		l.print()
	}

	if !ok {
		return fmt.Errorf("some checks failed")
	}
	return nil
}

func or(s, fallback string) string {
	if s == "" {
		return fallback
	}
	return s
}
