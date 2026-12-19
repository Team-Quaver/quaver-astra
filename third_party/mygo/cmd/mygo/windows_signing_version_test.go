package main

import (
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
)

func TestUninstallerSigningRequiresSupportedNSIS(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("uses a local shell fixture; native signing is covered by TestWindowsSigning")
	}
	for _, version := range []string{"v3.07", "unknown", "v3.08", "v3.13"} {
		t.Run(version, func(t *testing.T) {
			tool := filepath.Join(t.TempDir(), "makensis fixture")
			if err := os.WriteFile(tool, []byte(`#!/bin/sh
printf '%s\n' '`+version+`'
`), 0o700); err != nil {
				t.Fatal(err)
			}
			c := &Config{Windows: Windows{SignCommand: "echo %1"}}
			script, env, err := uninstallerSigning(c, tool)
			if version == "v3.07" || version == "unknown" {
				if err == nil || script != "" || len(env) != 0 {
					t.Fatalf("unsupported NSIS must stop signed packaging: %q, %v, %v", script, env, err)
				}
			} else if err != nil || !strings.Contains(script, "!uninstfinalize") || !strings.Contains(script, "= 0") || len(env) != 2 {
				t.Fatalf("supported NSIS must require signed uninstaller: %q, %v, %v", script, env, err)
			}
			if _, _, err := uninstallerSigning(&Config{}, tool); err != nil {
				t.Fatalf("unsigned development packaging must remain available: %v", err)
			}
		})
	}
}
