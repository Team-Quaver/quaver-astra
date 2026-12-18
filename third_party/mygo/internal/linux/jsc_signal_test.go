//go:build linux && !android && (amd64 || arm64 || loong64)

package linux

import (
	"os"
	"os/exec"
	"strings"
	"syscall"
	"testing"
)

func TestPickJSCSignal(t *testing.T) {
	for _, c := range []struct {
		name      string
		env       string
		free      bool
		wantSig   int32
		wantProbe int
	}{
		{"unset and free", "", true, jscGCSig, jscGCSig},
		{"unset and unavailable", "", false, 0, jscGCSig},
		{"user set", "12", true, 0, 0},
		{"user set and unavailable", "35", false, 0, 0},
	} {
		t.Run(c.name, func(t *testing.T) {
			getenv := func(k string) string {
				if k == "JSC_SIGNAL_FOR_GC" {
					return c.env
				}
				return ""
			}
			var probed int
			free := func(sig int) bool {
				probed = sig
				return c.free
			}
			var configured int32
			ok := pickJSCSignal(getenv, free, func(sig int32) bool {
				configured = sig
				return true
			})
			if ok != (c.wantSig != 0) || configured != c.wantSig {
				t.Errorf("pickJSCSignal = (%v, sig %d), want (%v, sig %d)", ok, configured, c.wantSig != 0, c.wantSig)
			}
			if probed != c.wantProbe {
				t.Errorf("probed signal %d, want %d", probed, c.wantProbe)
			}
		})
	}
}

func TestSignalFree(t *testing.T) {
	// Go's runtime installs its handler on SIGUSR1 at startup, so signalFree
	// must report it as in use.
	if signalFree(int(syscall.SIGUSR1)) {
		t.Errorf("signalFree(SIGUSR1) = true, want false")
	}
	// Invalid signal numbers must be rejected by sigaction.
	if signalFree(0) || signalFree(-1) {
		t.Errorf("signalFree accepted an invalid signal number")
	}
}

func TestWebKitNoSignalOverrideWarning(t *testing.T) {
	if os.Getenv("MYGO_TEST_JSC_SIGNAL_CHILD") == "1" {
		usr1Before, ok := signalHandler(int(syscall.SIGUSR1))
		if !ok || usr1Before == 0 {
			t.Fatalf("SIGUSR1 handler before init = (%#x, %v), want Go's handler", usr1Before, ok)
		}
		if err := loadWebKit(); err != nil {
			t.Skipf("WebKitGTK unavailable: %v", err)
		}
		if got := os.Getenv("JSC_SIGNAL_FOR_GC"); got != "" {
			t.Fatalf("loadWebKit set JSC_SIGNAL_FOR_GC=%q, want unset", got)
		}
		var wtfInit func()
		if !bind(libJSC, &wtfInit, "_ZN3WTF10initializeEv") {
			t.Skip("WTF::initialize symbol not exported")
		}
		wtfInit()
		usr1After, ok := signalHandler(int(syscall.SIGUSR1))
		if !ok || usr1After != usr1Before {
			t.Fatalf("SIGUSR1 handler changed: %#x -> %#x", usr1Before, usr1After)
		}
		if signalFree(jscGCSig) {
			t.Fatalf("signal %d still SIG_DFL after WTF::initialize", jscGCSig)
		}
		// Also initialize JSC options (via a JSC context) to verify no
		// "ERROR: invalid option: JSC_SIGNAL_FOR_GC=..." is logged.
		var newCtx func() ptr
		if bind(libJSC, &newCtx, "jsc_context_new") {
			if ctx := newCtx(); ctx != 0 {
				var unref func(ptr)
				if bind(libGObject, &unref, "g_object_unref") {
					unref(ctx)
				}
			}
		}
		return
	}

	if !signalFree(jscGCSig) {
		t.Skip("signal 34 is not free on this libc")
	}
	cmd := exec.Command(os.Args[0], "-test.run=^TestWebKitNoSignalOverrideWarning$")
	env := make([]string, 0, len(os.Environ())+1)
	for _, kv := range os.Environ() {
		if !strings.HasPrefix(kv, "JSC_SIGNAL_FOR_GC=") {
			env = append(env, kv)
		}
	}
	cmd.Env = append(env, "MYGO_TEST_JSC_SIGNAL_CHILD=1")
	out, err := cmd.CombinedOutput()
	if err != nil {
		t.Fatalf("child failed: %v\n%s", err, out)
	}
	if strings.Contains(string(out), "Overriding existing handler for signal") {
		t.Fatalf("unexpected WebKit signal warning:\n%s", out)
	}
	if strings.Contains(string(out), "invalid option") {
		t.Fatalf("unexpected JSC option error:\n%s", out)
	}
}
