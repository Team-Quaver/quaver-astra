package main

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"testing"
)

func TestDoctorCommandJSON(t *testing.T) {
	if runtime.GOOS != "linux" {
		t.Skip("models Linux library probes")
	}
	exe, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	bin, home := t.TempDir(), t.TempDir()
	for _, tool := range []string{"sh", "grep", "sort"} {
		path, err := exec.LookPath(tool)
		if err != nil {
			t.Skipf("needs %s: %v", tool, err)
		}
		if err := os.Symlink(path, filepath.Join(bin, tool)); err != nil {
			t.Fatal(err)
		}
	}
	for name, output := range map[string]string{"go": "go version test", "ldconfig": "libgtk-4.so.1"} {
		script := "#!/bin/sh\nprintf '%s\\n' '" + output + "'\n"
		if err := os.WriteFile(filepath.Join(bin, name), []byte(script), 0o700); err != nil {
			t.Fatal(err)
		}
	}
	for _, test := range []struct {
		name     string
		webView  bool
		exitCode int
		webkit   doctorStatus
	}{{"webview disabled", false, 0, doctorSkip}, {"missing webkit", true, 1, doctorFail}} {
		t.Run(test.name, func(t *testing.T) {
			dir := t.TempDir()
			config := fmt.Sprintf(`{"name":"Doctor fixture","linux":{"webview":%t}}`, test.webView)
			if err := os.WriteFile(filepath.Join(dir, jsonConfig), []byte(config), 0o600); err != nil {
				t.Fatal(err)
			}
			cmd := exec.CommandContext(t.Context(), exe, "doctor", "--json")
			cmd.Dir = dir
			cmd.Env = []string{"PATH=" + bin, "HOME=" + home, "LOCALAPPDATA=" + home}
			var stderr bytes.Buffer
			cmd.Stderr = &stderr
			out, err := cmd.Output()
			if cmd.ProcessState == nil || cmd.ProcessState.ExitCode() != test.exitCode {
				t.Errorf("exit = %v, want %d, stderr %q", err, test.exitCode, stderr.String())
			}
			if test.exitCode != 0 && !strings.Contains(stderr.String(), "some checks failed") {
				t.Errorf("required failure did not reach stderr: %q", stderr.String())
			}
			var report doctorReport
			if err := json.Unmarshal(out, &report); err != nil {
				t.Fatalf("stdout is not one JSON report: %q (%v)", out, err)
			}
			if report.SchemaVersion != 1 || report.Platform != "linux" || report.Arch != runtime.GOARCH || report.OK != (test.exitCode == 0) {
				t.Errorf("unexpected report metadata: %s", out)
			}
			want := map[string]doctorStatus{"go": doctorPass, "gtk": doctorPass, "vulkan": doctorSkip, "webkit": test.webkit, "bun": doctorSkip, "android": doctorWarn}
			for _, check := range report.Checks {
				if status, ok := want[check.Name]; ok {
					if check.Status != status {
						t.Errorf("%s status = %q, want %q", check.Name, check.Status, status)
					}
					delete(want, check.Name)
				}
			}
			if len(want) != 0 {
				t.Errorf("missing checks %v in %s", want, out)
			}
		})
	}
}

func TestReportDoctorJSON(t *testing.T) {
	type checkJSON struct {
		Name   string `json:"name"`
		Status string `json:"status"`
		Detail string `json:"detail"`
	}
	steps := []struct {
		check  doctorCheck
		status string
	}{
		{doctorCheck{Name: "go", Status: doctorPass, Detail: "go version test"}, "pass"},
		{doctorCheck{Name: "gtk", Status: doctorFail, Detail: "GTK 4 not found"}, "fail"},
		{doctorCheck{Name: "xcode", Status: doctorWarn, Detail: "missing SDK\nSettings › Components"}, "warn"},
		{doctorCheck{Name: "webkit", Status: doctorSkip, Detail: "not needed"}, "skip"},
	}
	for _, test := range []struct {
		name string
		ok   bool
	}{{"required failure", false}, {"warnings and skips", true}} {
		t.Run(test.name, func(t *testing.T) {
			var out bytes.Buffer
			var want []checkJSON
			err := reportDoctor(&out, true, func(emit func(doctorCheck)) {
				for _, step := range steps {
					if test.ok && step.check.Status == doctorFail {
						continue
					}
					emit(step.check)
					want = append(want, checkJSON{step.check.Name, step.status, step.check.Detail})
				}
			})
			if (err == nil) != test.ok {
				t.Errorf("error = %v, want success %v", err, test.ok)
			}
			var report struct {
				SchemaVersion int         `json:"schemaVersion"`
				Platform      string      `json:"platform"`
				Arch          string      `json:"arch"`
				OK            *bool       `json:"ok"`
				Checks        []checkJSON `json:"checks"`
			}
			if err := json.Unmarshal(out.Bytes(), &report); err != nil {
				t.Fatalf("expected one JSON document, got %q: %v", out.String(), err)
			}
			if report.SchemaVersion != 1 || report.Platform != runtime.GOOS || report.Arch != runtime.GOARCH {
				t.Errorf("schema %d, platform %q, arch %q", report.SchemaVersion, report.Platform, report.Arch)
			}
			if report.OK == nil || *report.OK != test.ok {
				t.Errorf("ok should be %v in %s", test.ok, out.String())
			}
			if !slices.Equal(report.Checks, want) {
				t.Errorf("checks %+v, want %+v", report.Checks, want)
			}
		})
	}
}

func TestReportDoctorPrintsAsChecksArrive(t *testing.T) {
	var out bytes.Buffer
	err := reportDoctor(&out, false, func(emit func(doctorCheck)) {
		steps := []struct {
			check doctorCheck
			line  string
		}{
			{doctorCheck{Name: "go", Status: doctorPass, Detail: "found"}, "\x1b[32m✓\x1b[0m go         found\n"},
			{doctorCheck{Name: "gtk", Status: doctorFail, Detail: "missing"}, "\x1b[31m✗\x1b[0m gtk        missing\n"},
			{doctorCheck{Name: "xcode", Status: doctorWarn, Detail: "no SDK"}, "\x1b[33m!\x1b[0m xcode      no SDK\n"},
			{doctorCheck{Name: "webkit", Status: doctorSkip, Detail: "not needed"}, "- webkit     not needed\n"},
		}
		for _, step := range steps {
			emit(step.check)
			if got := out.String(); got != step.line {
				t.Errorf("%s emitted %q, want %q", step.check.Name, got, step.line)
			}
			out.Reset()
		}
	})
	if err == nil || out.Len() != 0 {
		t.Errorf("after the probes, output %q, error %v", out.String(), err)
	}
}

type doctorBrokenWriter struct{ err error }

func (w doctorBrokenWriter) Write([]byte) (int, error) { return 0, w.err }

func TestReportDoctorWriterError(t *testing.T) {
	want := errors.New("write doctor report")
	for _, asJSON := range []bool{false, true} {
		err := reportDoctor(doctorBrokenWriter{want}, asJSON, func(emit func(doctorCheck)) {
			emit(doctorCheck{Name: "go", Status: doctorPass, Detail: "found"})
		})
		if !errors.Is(err, want) {
			t.Errorf("JSON %v: error %v, want %v", asJSON, err, want)
		}
	}
}
