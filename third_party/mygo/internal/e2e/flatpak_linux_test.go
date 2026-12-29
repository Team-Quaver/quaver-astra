//go:build linux && !android && (amd64 || arm64 || loong64)

package e2e

import (
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"unsafe"

	"github.com/ebitengine/purego"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/internal/linux"
	"github.com/egoist/mygo/internal/wait"
)

// flatpakApp is the helper process of TestFlatpakWebViewApplication: it runs
// an app with a web view under FLATPAK_ID and prints GLib's default
// GApplication ID, registration state, program name and WebKit's
// WTF::applicationID.
func flatpakApp() {
	gio, err := purego.Dlopen("libgio-2.0.so.0", purego.RTLD_NOW|purego.RTLD_GLOBAL)
	if err != nil {
		fmt.Println("dlopen gio:", err)
		os.Exit(1)
	}
	var (
		appNew        func(id *byte, flags int32) uintptr
		appGetDefault func() uintptr
		appGetID      func(app uintptr) uintptr
		appRegistered func(app uintptr) bool
	)
	purego.RegisterLibFunc(&appNew, gio, "g_application_new")
	purego.RegisterLibFunc(&appGetDefault, gio, "g_application_get_default")
	purego.RegisterLibFunc(&appGetID, gio, "g_application_get_application_id")
	purego.RegisterLibFunc(&appRegistered, gio, "g_application_get_is_registered")

	if prg := os.Getenv("MYGO_E2E_FLATPAK_PRGNAME"); prg != "" {
		if err := linux.TestSetProgramName(prg); err != nil {
			fmt.Println("set prgname:", err)
			os.Exit(1)
		}
	}

	var ownApp uintptr
	if own := os.Getenv("MYGO_E2E_FLATPAK_OWN_APP"); own != "" {
		ownApp = appNew(cstr(own), 0)
	}
	_ = ownApp

	mygo.App.WhenReady(func() {
		before := appGetDefault()
		w := mygo.NewWindow(mygo.WindowOptions{
			URL:    "about:blank",
			Hidden: true,
		})
		after := appGetDefault()
		var id string
		var registered bool
		if after != 0 {
			id = cGoStr(appGetID(after))
			registered = appRegistered(after)
		}
		fmt.Printf("before=%v id=%s registered=%v program=%s webkit=%s\n",
			before != 0, id, registered, linux.TestProgramName(), wtfApplicationID())
		w.Close()
		go mygo.App.Quit()
	})
	if err := mygo.App.Run(); err != nil {
		fmt.Println(err)
		os.Exit(1)
	}
}

func cstr(s string) *byte {
	b := make([]byte, len(s)+1)
	copy(b, s)
	return &b[0]
}

func cGoStr(p uintptr) string {
	if p == 0 {
		return ""
	}
	base := *(*unsafe.Pointer)(unsafe.Pointer(&p))
	var n int
	for *(*byte)(unsafe.Add(base, n)) != 0 {
		n++
	}
	return string(unsafe.Slice((*byte)(base), n))
}

// wtfApplicationID calls libjavascriptcoregtk's WTF::applicationID(), which
// WebKitGTK passes to Flatpak's portal in --sandbox-a11y-own-name.
func wtfApplicationID() string {
	jsc, err := purego.Dlopen("libjavascriptcoregtk-6.0.so.1", purego.RTLD_NOW|purego.RTLD_GLOBAL)
	if err != nil {
		return ""
	}
	sym, err := purego.Dlsym(jsc, "_ZN3WTF13applicationIDEv")
	if err != nil || sym == 0 {
		return ""
	}
	var appID func() uintptr
	purego.RegisterFunc(&appID, sym)
	cs := appID()
	if cs == 0 {
		return ""
	}
	// WTF::CString has a single RefPtr<CStringBuffer> field; CStringBuffer
	// stores refcount (4B + 4B pad), length (uintptr at +8) and NUL-terminated
	// bytes at +16 on 64-bit Linux.
	buf := *(*uintptr)(*(*unsafe.Pointer)(unsafe.Pointer(&cs)))
	if buf == 0 {
		return ""
	}
	base := *(*unsafe.Pointer)(unsafe.Pointer(&buf))
	length := *(*uintptr)(unsafe.Add(base, 8))
	if length == 0 || length > 256 || *(*byte)(unsafe.Add(base, 16+length)) != 0 {
		return ""
	}
	return string(unsafe.Slice((*byte)(unsafe.Add(base, 16)), length))
}

// TestFlatpakWebViewApplication verifies that inside a Flatpak, opening the
// first web view installs an unregistered default GApplication with
// FLATPAK_ID so WebKitGTK's WTF::applicationID matches the Flatpak app ID
// without altering g_get_prgname or clobbering an existing GApplication
// (#4641).
func TestFlatpakWebViewApplication(t *testing.T) {
	exe, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	wantPrg := filepath.Base(exe)
	ctx := wait.Context(t)

	run := func(extraEnv ...string) (string, string) {
		t.Helper()
		cmd := exec.CommandContext(ctx, exe, "-test.run=^$")
		env := make([]string, 0, len(os.Environ())+len(extraEnv)+1)
		for _, kv := range os.Environ() {
			if strings.HasPrefix(kv, "FLATPAK_ID=") || strings.HasPrefix(kv, "MYGO_E2E_FLATPAK_") {
				continue
			}
			env = append(env, kv)
		}
		env = append(env, "MYGO_E2E_FLATPAK_APP=1")
		env = append(env, extraEnv...)
		cmd.Env = env
		var stderr strings.Builder
		cmd.Stderr = &stderr
		out, err := cmd.Output()
		if err != nil {
			t.Fatalf("helper failed: %v\nstdout: %s\nstderr: %s", err, out, stderr.String())
		}
		return strings.TrimSpace(string(out)), stderr.String()
	}

	t.Run("FLATPAK_ID sets unregistered GApplication for WebKit", func(t *testing.T) {
		const id = "org.example.FlatpakWebView"
		out, stderr := run("FLATPAK_ID="+id, "MYGO_E2E_FLATPAK_PRGNAME=myapp")
		wantPrefix := fmt.Sprintf("before=false id=%s registered=false program=myapp webkit=", id)
		if !strings.HasPrefix(out, wantPrefix) {
			t.Fatalf("got %q, want prefix %q\nstderr:\n%s", out, wantPrefix, stderr)
		}
		if wk := strings.TrimPrefix(out, wantPrefix); wk != "" && wk != id {
			t.Fatalf("WTF::applicationID() = %q, want %q\nstderr:\n%s", wk, id, stderr)
		}
	})

	t.Run("preserves app's own GApplication", func(t *testing.T) {
		const own = "org.example.CustomApp"
		out, stderr := run("FLATPAK_ID=org.example.FlatpakWebView", "MYGO_E2E_FLATPAK_OWN_APP="+own)
		wantPrefix := fmt.Sprintf("before=true id=%s registered=false program=%s webkit=", own, wantPrg)
		if !strings.HasPrefix(out, wantPrefix) {
			t.Fatalf("got %q, want prefix %q\nstderr:\n%s", out, wantPrefix, stderr)
		}
		if wk := strings.TrimPrefix(out, wantPrefix); wk != "" && wk != own {
			t.Fatalf("WTF::applicationID() = %q, want %q\nstderr:\n%s", wk, own, stderr)
		}
	})

	t.Run("invalid FLATPAK_ID is ignored without GLib critical", func(t *testing.T) {
		out, stderr := run("FLATPAK_ID=not-a-valid-id", "MYGO_E2E_FLATPAK_PRGNAME=myapp")
		wantPrefix := "before=false id= registered=false program=myapp webkit="
		if !strings.HasPrefix(out, wantPrefix) {
			t.Fatalf("unexpected output %q\nstderr:\n%s", out, stderr)
		}
		if wk := strings.TrimPrefix(out, wantPrefix); wk != "" && !strings.HasPrefix(wk, "org.webkit.app-") {
			t.Fatalf("WTF::applicationID() = %q, want org.webkit.app-*\nstderr:\n%s", wk, stderr)
		}
		if strings.Contains(stderr, "GLib-GIO-CRITICAL") || strings.Contains(stderr, "g_application_id_is_valid") {
			t.Fatalf("unexpected GLib-GIO CRITICAL warning:\n%s", stderr)
		}
	})
}
