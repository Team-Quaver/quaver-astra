//go:build linux && !android && (amd64 || arm64 || loong64)

package linux

import (
	"errors"
	"fmt"
	"os"
	"os/exec"
	"strings"
	"testing"
	"unsafe"
)

func TestFlatpakAppID(t *testing.T) {
	noFile := func(string) ([]byte, error) { return nil, os.ErrNotExist }
	for _, tc := range []struct {
		name string
		env  string
		info string
		err  error
		want string
	}{
		{
			name: "from FLATPAK_ID",
			env:  "org.example.App",
			want: "org.example.App",
		},
		{
			name: "FLATPAK_ID takes precedence over flatpak-info",
			env:  "org.example.Env",
			info: "[Application]\nname=org.example.Info\n",
			want: "org.example.Env",
		},
		{
			name: "fallback to flatpak-info",
			info: "# comment\n[Instance]\nname=ignored\n\n[Application]\n# app id\nname = org.example.FromInfo\nruntime=org.gnome.Platform/x86_64/47\n[Context]\nname=ignored-too\n",
			want: "org.example.FromInfo",
		},
		{
			name: "flatpak-info without Application section",
			info: "[Instance]\ninstance-id=123\n",
			want: "",
		},
		{
			name: "outside flatpak",
			err:  os.ErrNotExist,
			want: "",
		},
		{
			name: "unreadable flatpak-info",
			err:  errors.New("permission denied"),
			want: "",
		},
		{
			name: "whitespace-only FLATPAK_ID falls back",
			env:  "   ",
			info: "[Application]\nname=org.example.Fallback\n",
			want: "org.example.Fallback",
		},
	} {
		t.Run(tc.name, func(t *testing.T) {
			getenv := func(k string) string {
				if k == "FLATPAK_ID" {
					return tc.env
				}
				return ""
			}
			readFile := noFile
			if tc.err != nil {
				readFile = func(string) ([]byte, error) { return nil, tc.err }
			} else if tc.info != "" {
				readFile = func(p string) ([]byte, error) {
					if p != "/.flatpak-info" {
						t.Errorf("readFile(%q), want /.flatpak-info", p)
					}
					return []byte(tc.info), nil
				}
			}
			if got := flatpakAppID(getenv, readFile); got != tc.want {
				t.Errorf("flatpakAppID() = %q, want %q", got, tc.want)
			}
		})
	}
}

func TestSetupFlatpakApp(t *testing.T) {
	for _, tc := range []struct {
		name       string
		id         string
		hasDefault bool
		valid      bool
		wantNew    string
		wantPtr    ptr
	}{
		{"empty id", "", false, true, "", 0},
		{"default already set", "org.example.App", true, true, "", 0},
		{"invalid id", "not-an-id", false, false, "", 0},
		{"valid id creates app", "org.example.App", false, true, "org.example.App", 42},
	} {
		t.Run(tc.name, func(t *testing.T) {
			var gotNew string
			got := setupFlatpakApp(
				tc.id,
				func() ptr {
					if tc.hasDefault {
						return 99
					}
					return 0
				},
				func(string) bool { return tc.valid },
				func(s string) ptr {
					gotNew = s
					return 42
				},
			)
			if got != tc.wantPtr || gotNew != tc.wantNew {
				t.Errorf("setupFlatpakApp() = (%d, new=%q), want (%d, new=%q)", got, gotNew, tc.wantPtr, tc.wantNew)
			}
		})
	}
}

func readWTFApplicationID(jsc ptr) (string, bool) {
	var appID func() ptr
	if !bind(jsc, &appID, "_ZN3WTF13applicationIDEv") {
		return "", false
	}
	cs := appID()
	if cs == 0 {
		return "", false
	}
	// WTF::CString stores a single RefPtr<CStringBuffer>; on 64-bit Linux
	// CStringBuffer has refcount (+0), length (+8), and NUL-terminated bytes (+16).
	buf := *(*ptr)(*(*unsafe.Pointer)(unsafe.Pointer(&cs)))
	if buf == 0 {
		return "", false
	}
	base := *(*unsafe.Pointer)(unsafe.Pointer(&buf))
	length := *(*uintptr)(unsafe.Add(base, 8))
	if length == 0 || length > 256 || *(*byte)(unsafe.Add(base, 16+length)) != 0 {
		return "", false
	}
	return string(unsafe.Slice((*byte)(unsafe.Add(base, 16)), length)), true
}

func TestEnsureFlatpakApp(t *testing.T) {
	if mode := os.Getenv("MYGO_TEST_FLATPAK_APP_CHILD"); mode != "" {
		glib, err := open("libglib-2.0.so.0")
		if err != nil {
			t.Skipf("GLib unavailable: %v", err)
		}
		gio, err := open("libgio-2.0.so.0")
		if err != nil {
			t.Skipf("GIO unavailable: %v", err)
		}
		libGLib = glib
		libGIO = gio

		var (
			setPrgname    func(*byte)
			getPrgname    func() ptr
			appNew        func(*byte, int32) ptr
			appGetDefault func() ptr
			appGetID      func(ptr) ptr
			appRegistered func(ptr) bool
		)
		mustBind(glib, &setPrgname, "g_set_prgname")
		mustBind(glib, &getPrgname, "g_get_prgname")
		mustBind(gio, &appNew, "g_application_new")
		mustBind(gio, &appGetDefault, "g_application_get_default")
		mustBind(gio, &appGetID, "g_application_get_application_id")
		mustBind(gio, &appRegistered, "g_application_get_is_registered")

		// Mimic Init naming the program after a non-app-ID executable.
		setPrgname(cs("myapp"))

		var ownApp ptr
		if mode == "existing" {
			ownApp = appNew(cs("org.example.Existing"), 0)
		}
		_ = ownApp

		if mode != "without-fix" {
			ensureFlatpakApp()
		}

		var gotID string
		var gotRegistered bool
		if def := appGetDefault(); def != 0 {
			gotID = goStr(appGetID(def))
			gotRegistered = appRegistered(def)
		}
		gotPrg := goStr(getPrgname())

		var gotWebKit string
		if jsc, err := open("libjavascriptcoregtk-6.0.so.1"); err == nil {
			if id, ok := readWTFApplicationID(jsc); ok {
				gotWebKit = id
			}
		}
		fmt.Printf("RESULT id=%s registered=%v prg=%s webkit=%s\n", gotID, gotRegistered, gotPrg, gotWebKit)
		return
	}

	run := func(t *testing.T, mode, flatpakID string) (string, string) {
		t.Helper()
		cmd := exec.Command(os.Args[0], "-test.run=^TestEnsureFlatpakApp$", "-test.v")
		env := make([]string, 0, len(os.Environ())+2)
		for _, kv := range os.Environ() {
			if strings.HasPrefix(kv, "FLATPAK_ID=") || strings.HasPrefix(kv, "MYGO_TEST_FLATPAK_APP_CHILD=") {
				continue
			}
			env = append(env, kv)
		}
		env = append(env, "MYGO_TEST_FLATPAK_APP_CHILD="+mode)
		if flatpakID != "" {
			env = append(env, "FLATPAK_ID="+flatpakID)
		}
		cmd.Env = env
		out, err := cmd.CombinedOutput()
		if err != nil {
			t.Fatalf("child failed: %v\n%s", err, out)
		}
		full := string(out)
		if strings.Contains(full, "SKIP") {
			t.Skip(full)
		}
		for line := range strings.SplitSeq(full, "\n") {
			if rest, ok := strings.CutPrefix(line, "RESULT "); ok {
				return rest, full
			}
		}
		t.Fatalf("missing RESULT line in output:\n%s", full)
		return "", full
	}

	t.Run("FLATPAK_ID creates unregistered default GApplication", func(t *testing.T) {
		const id = "org.example.FlatpakApp"
		res, full := run(t, "normal", id)
		wantPrefix := fmt.Sprintf("id=%s registered=false prg=myapp webkit=", id)
		if !strings.HasPrefix(res, wantPrefix) {
			t.Fatalf("got %q, want prefix %q\n%s", res, wantPrefix, full)
		}
		if wk := strings.TrimPrefix(res, wantPrefix); wk != "" && wk != id {
			t.Fatalf("WTF::applicationID() = %q, want %q", wk, id)
		}
	})

	t.Run("preserves existing default GApplication", func(t *testing.T) {
		res, full := run(t, "existing", "org.example.FlatpakApp")
		wantPrefix := "id=org.example.Existing registered=false prg=myapp webkit="
		if !strings.HasPrefix(res, wantPrefix) {
			t.Fatalf("got %q, want prefix %q\n%s", res, wantPrefix, full)
		}
		if wk := strings.TrimPrefix(res, wantPrefix); wk != "" && wk != "org.example.Existing" {
			t.Fatalf("WTF::applicationID() = %q, want org.example.Existing", wk)
		}
	})

	t.Run("invalid FLATPAK_ID is ignored without GLib critical", func(t *testing.T) {
		res, full := run(t, "invalid", "not-a-valid-id")
		wantPrefix := "id= registered=false prg=myapp webkit="
		if !strings.HasPrefix(res, wantPrefix) {
			t.Fatalf("got %q, want prefix %q\n%s", res, wantPrefix, full)
		}
		if strings.Contains(full, "GLib-GIO-CRITICAL") || strings.Contains(full, "g_application_id_is_valid") {
			t.Fatalf("unexpected GLib-GIO CRITICAL warning:\n%s", full)
		}
	})

	t.Run("without fix WebKit falls back to org.webkit.app hash", func(t *testing.T) {
		res, full := run(t, "without-fix", "org.example.FlatpakApp")
		wantPrefix := "id= registered=false prg=myapp webkit="
		if !strings.HasPrefix(res, wantPrefix) {
			t.Fatalf("got %q, want prefix %q\n%s", res, wantPrefix, full)
		}
		if wk := strings.TrimPrefix(res, wantPrefix); wk != "" && !strings.HasPrefix(wk, "org.webkit.app-") {
			t.Fatalf("WTF::applicationID() without fix = %q, want org.webkit.app-*", wk)
		}
	})
}
