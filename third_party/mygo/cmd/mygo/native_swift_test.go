package main

import (
	"slices"
	"strings"
	"testing"
)

// SwiftPM run inside another sandbox, as an agent's or some CI's, fails to
// apply its own: its error says only "Invalid manifest", once per load of
// the manifest, and the line after it says why.
const swiftSandboxed = `error: 'tiny': Invalid manifest (compiled with: ["/usr/bin/swiftc", "-L", "/usr/lib/swift/pm/ManifestAPI", "/tmp/tiny/Package.swift", "-o", "/tmp/T/TemporaryDirectory.U7YvhA/tiny-manifest"])
sandbox-exec: sandbox_apply: Operation not permitted
error: 'tiny': Invalid manifest (compiled with: ["/usr/bin/swiftc", "-L", "/usr/lib/swift/pm/ManifestAPI", "/tmp/tiny/Package.swift", "-o", "/tmp/T/TemporaryDirectory.dDlvIk/tiny-manifest"])
sandbox-exec: sandbox_apply: Operation not permitted
`

const swiftCompileError = `[0/1] Planning build
Building for debugging...
[0/3] Write sources
[4/5] Compiling Tiny Tiny.swift
/tmp/tiny/Sources/Tiny/Tiny.swift:1:29: error: cannot find 'missing' in scope
1 | public func tiny() -> Int { missing }
  |                             ` + "`" + `- error: cannot find 'missing' in scope
2 |
`

func TestSwiftProblemsKeepsCause(t *testing.T) {
	got := swiftProblems(swiftSandboxed)
	if !strings.Contains(got, "sandbox_apply: Operation not permitted") {
		t.Errorf("the cause is gone:\n%s", got)
	}
	if strings.Count(got, "Invalid manifest") != 1 {
		t.Errorf("the error is not once:\n%s", got)
	}
	if !strings.Contains(got, "MYGO_SWIFT_FLAGS=--disable-sandbox") {
		t.Errorf("no word of the way out:\n%s", got)
	}
}

func TestSwiftProblemsCompileError(t *testing.T) {
	got := swiftProblems(swiftCompileError)
	for _, want := range []string{"Tiny.swift:1:29: error: cannot find 'missing' in scope", "1 | public func tiny() -> Int { missing }"} {
		if !strings.Contains(got, want) {
			t.Errorf("no %q in:\n%s", want, got)
		}
	}
	for _, not := range []string{"Compiling", "Planning", "MYGO_SWIFT_FLAGS"} {
		if strings.Contains(got, not) {
			t.Errorf("%q in:\n%s", not, got)
		}
	}
}

func TestSwiftFlags(t *testing.T) {
	t.Setenv("MYGO_SWIFT_FLAGS", "  --disable-sandbox -Xswiftc  -g ")
	if got, want := swiftFlags(), []string{"--disable-sandbox", "-Xswiftc", "-g"}; !slices.Equal(got, want) {
		t.Errorf("swiftFlags = %q, want %q", got, want)
	}
	t.Setenv("MYGO_SWIFT_FLAGS", "")
	if got := swiftFlags(); got != nil {
		t.Errorf("swiftFlags = %q without MYGO_SWIFT_FLAGS", got)
	}
}

// swift build builds both of a Mac's architectures with Xcode's build
// system, which the Command Line Tools lack.
const swiftNoXcode = `error: xcbuild executable at '/Library/Developer/SharedFrameworks/XCBuild.framework/Versions/A/Support/xcbuild' does not exist or is not executable
`

func TestSwiftProblemsWithoutXcode(t *testing.T) {
	got := swiftProblems(swiftNoXcode)
	if !strings.Contains(got, "xcbuild executable") {
		t.Errorf("the cause is gone:\n%s", got)
	}
	for _, want := range []string{"Xcode", "-target host", "-platform darwin/"} {
		if !strings.Contains(got, want) {
			t.Errorf("no word of %q:\n%s", want, got)
		}
	}
	if strings.Contains(swiftProblems(swiftCompileError), "Xcode") {
		t.Error("a compile error asks for Xcode")
	}
}
