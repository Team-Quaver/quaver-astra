//go:build linux && !android && (amd64 || arm64 || loong64)

package linux

import (
	"os"

	"github.com/ebitengine/purego"
)

// WebKitGTK's JavaScriptCore suspends threads for garbage collection with a
// POSIX signal, SIGUSR1 (10) by default. Go's runtime installs its own handler
// on every _SigNotify signal at startup (SIGUSR1, SIGUSR2 and 35..64), so
// JavaScriptCore logs "Overriding existing handler for signal 10. Set
// JSC_SIGNAL_FOR_GC if you want WebKit to use a different signal" and replaces
// Go's handler with one that lacks SA_ONSTACK.
//
// Setting JSC_SIGNAL_FOR_GC in the environment avoids the signal conflict, but
// JavaScriptCore's Options::initialize scans every JSC_* environment variable
// and logs "ERROR: invalid option: JSC_SIGNAL_FOR_GC=..." in the UI process
// and every WebKitWebProcess that inherits it.
//
// Go leaves signal 34 untouched because musl reserves it for SIGSYNCCALL
// (_SigSetStack). On glibc, 34 is SIGRTMIN: unused and accepted by sigaction.
// Probing through libc's sigaction (the same function WebKit calls) finds
// SIG_DFL on glibc and fails with EINVAL on musl. When signal 34 is free and
// the user did not set JSC_SIGNAL_FOR_GC, loadWebKit configures signal 34
// directly via JavaScriptCore's JSConfigureSignalForGC before WebKit
// initializes, touching neither the environment nor WebKit's child processes.

const jscGCSig = 34

// configureJSCSignal tells JavaScriptCore to use signal 34 for GC thread
// suspension in this process, when the user did not set JSC_SIGNAL_FOR_GC and
// signal 34 is free.
func configureJSCSignal(jsc ptr) {
	pickJSCSignal(os.Getenv, signalFree, func(sig int32) bool {
		var configure func(int32) bool
		if jsc == 0 || !bind(jsc, &configure, "JSConfigureSignalForGC") {
			return false
		}
		return configure(sig)
	})
}

func pickJSCSignal(getenv func(string) string, free func(int) bool, configure func(int32) bool) bool {
	if getenv("JSC_SIGNAL_FOR_GC") != "" || !free(jscGCSig) {
		return false
	}
	return configure(jscGCSig)
}

// signalHandler queries libc's sigaction for sig and reports its sa_handler
// address and whether the call succeeded.
func signalHandler(sig int) (uintptr, bool) {
	var sigaction func(sig int32, act, old *uintptr) int32
	if !bind(purego.RTLD_DEFAULT, &sigaction, "sigaction") {
		return 0, false
	}
	// struct sigaction is 152 bytes on linux/amd64 and linux/arm64 (glibc and
	// musl), with sa_handler as the first uintptr field (SIG_DFL == 0).
	var old [32]uintptr
	if sigaction(int32(sig), nil, &old[0]) != 0 {
		return 0, false
	}
	return old[0], true
}

// signalFree reports whether libc's sigaction accepts sig and currently has
// SIG_DFL (0) installed for it.
func signalFree(sig int) bool {
	h, ok := signalHandler(sig)
	return ok && h == 0
}
