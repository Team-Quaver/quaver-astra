package main

import (
	"encoding/json"
	"fmt"
	"io"
	"os"
	"os/exec"
	"runtime"
	"strconv"
	"strings"

	"github.com/egoist/mygo/internal/nsis"
	"github.com/egoist/mygo/internal/webview2"
)

type doctorStatus string

const (
	doctorPass doctorStatus = "pass"
	doctorFail doctorStatus = "fail"
	doctorWarn doctorStatus = "warn"
	doctorSkip doctorStatus = "skip"
)

type doctorCheck struct {
	Name   string       `json:"name"`
	Status doctorStatus `json:"status"`
	Detail string       `json:"detail"`
}

type doctorReport struct {
	SchemaVersion int           `json:"schemaVersion"`
	Platform      string        `json:"platform"`
	Arch          string        `json:"arch"`
	OK            bool          `json:"ok"`
	Checks        []doctorCheck `json:"checks"`
}

func runDoctor(args []string) error {
	flags := newFlags("doctor", "[flags]", "Checks the tools and system libraries MyGo needs.")
	asJSON := flags.Bool("json", false, "print the report as JSON")
	if err := flags.Parse(args); err != nil {
		return err
	}
	return reportDoctor(os.Stdout, *asJSON, probeDoctor)
}

// reportDoctor streams text checks as they finish, or writes one JSON
// document after all checks. Both formats return an error for a failed
// requirement, after writing its result.
func reportDoctor(out io.Writer, asJSON bool, probe func(func(doctorCheck))) error {
	report := doctorReport{SchemaVersion: 1, Platform: runtime.GOOS, Arch: runtime.GOARCH, OK: true, Checks: []doctorCheck{}}
	var writeErr error
	probe(func(c doctorCheck) {
		if c.Status == doctorFail {
			report.OK = false
		}
		if asJSON {
			report.Checks = append(report.Checks, c)
			return
		}
		if writeErr == nil {
			writeErr = c.print(out)
		}
	})
	if asJSON {
		enc := json.NewEncoder(out)
		enc.SetIndent("", "  ")
		if err := enc.Encode(report); err != nil {
			return err
		}
	} else if writeErr != nil {
		return writeErr
	}
	if !report.OK {
		return fmt.Errorf("some checks failed")
	}
	return nil
}

func (c doctorCheck) print(out io.Writer) error {
	mark := "-"
	switch c.Status {
	case doctorPass:
		mark = "\033[32m✓\033[0m"
	case doctorFail:
		mark = "\033[31m✗\033[0m"
	case doctorWarn:
		mark = "\033[33m!\033[0m"
	}
	_, err := fmt.Fprintf(out, "%s %-10s %s\n", mark, c.Name, c.Detail)
	return err
}

func probeDoctor(emit func(doctorCheck)) {
	check := func(name string, good bool, detail string) {
		status := doctorFail
		if good {
			status = doctorPass
		}
		emit(doctorCheck{name, status, detail})
	}
	skip := func(name, detail string) {
		emit(doctorCheck{name, doctorSkip, detail})
	}

	goOut, err := exec.Command("go", "version").Output()
	check("go", err == nil, strings.TrimSpace(string(goOut)))
	if bunOut, err := exec.Command("bun", "--version").Output(); err == nil {
		check("bun", true, strings.TrimSpace(string(bunOut)))
	} else {
		skip("bun", "not found (optional, used by the frontend template: https://bun.sh)")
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
			skip("vulkan", "not found (optional: native UI draws on the CPU without it; install libvulkan1 and mesa-vulkan-drivers)")
		}
		// Only web pages need WebKitGTK: not the project in the current
		// directory when it says it shows none.
		if c, err := loadConfig("."); err == nil && !c.Linux.webView() {
			skip("webkit", "not needed (linux.webview is false)")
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
			emit(doctorCheck{name, doctorPass, detail})
		} else {
			skip(name, "not found (optional: "+feature+")")
		}
	}
	tool := func(name string) string {
		p, _ := exec.LookPath(name)
		return p
	}
	if compiler := makensis(); compiler != "" || runtime.GOOS != "windows" {
		optional("makensis", "the Windows installer, https://nsis.sourceforge.io", compiler != "", compiler)
	} else {
		skip("makensis", fmt.Sprintf("not found (mygo build downloads NSIS %s for the Windows installer, unless -skip-installer)", nsis.Release.Version))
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
	mobile := func(lines []doctorLine) {
		for _, l := range lines {
			status := doctorWarn
			if l.good {
				status = doctorPass
			}
			emit(doctorCheck{l.name, status, l.detail})
		}
	}
	if runtime.GOOS == "darwin" {
		mobile(iosDoctorLines(probeIOS()))
	}
	mobile(androidDoctorLines(probeAndroid()))
}

func or(s, fallback string) string {
	if s == "" {
		return fallback
	}
	return s
}
