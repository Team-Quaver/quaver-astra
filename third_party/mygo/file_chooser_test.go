//go:build !js

package mygo

import (
	"os"
	"path/filepath"
	"slices"
	"sync"
	"testing"

	"github.com/egoist/mygo/internal/fake"
	"github.com/egoist/mygo/internal/platform"
	"github.com/egoist/mygo/internal/wait"
	"github.com/egoist/mygo/ui"
)

func askFileChooser(fw *fake.Window, req platform.FileChooserRequest) platform.FileChooserResponse {
	return onMainValue(func() platform.FileChooserResponse { return fw.H.FileChooser(req) })
}

func TestFileChooserDefaultAndIntercept(t *testing.T) {
	w, fw := testWindow(t, WindowOptions{})
	handles := func() bool { return onMainValue(fw.H.HandlesFileChooser) }

	if handles() {
		t.Error("HandlesFileChooser without a listener")
	}
	if fw.FileChooserIntercept() {
		t.Error("FileChooserIntercept enabled without a listener")
	}
	if r := askFileChooser(fw, platform.FileChooserRequest{}); r.Decision != platform.FileChooserDefault {
		t.Errorf("decision without listener = %v, want Default", r.Decision)
	}

	off1 := w.Page().OnFileChooser(func(*FileChooser) {})
	if !handles() {
		t.Error("HandlesFileChooser false with a listener")
	}
	if !fw.FileChooserIntercept() {
		t.Error("FileChooserIntercept false with a listener")
	}
	// Listener that leaves fc unanswered falls back to the system dialog.
	if r := askFileChooser(fw, platform.FileChooserRequest{}); r.Decision != platform.FileChooserDefault {
		t.Errorf("decision of silent listener = %v, want Default", r.Decision)
	}

	off2 := w.Page().OnFileChooser(func(*FileChooser) {})
	off1()
	if !handles() || !fw.FileChooserIntercept() {
		t.Error("interception disabled while a second listener remains")
	}
	off2()
	if handles() || fw.FileChooserIntercept() {
		t.Error("interception still enabled after all listeners removed")
	}
	// Calling off twice is safe.
	off2()
	if handles() || fw.FileChooserIntercept() {
		t.Error("interception changed after duplicate off")
	}
}

func TestFileChooserSetFilesAndMultiple(t *testing.T) {
	dir := t.TempDir()
	f1 := filepath.Join(dir, "one.txt")
	f2 := filepath.Join(dir, "two.txt")
	if err := os.WriteFile(f1, []byte("one"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(f2, []byte("two"), 0o600); err != nil {
		t.Fatal(err)
	}

	w, fw := testWindow(t, WindowOptions{})

	var gotPage *Page
	var gotMult, gotDirs bool
	off := w.Page().OnFileChooser(func(fc *FileChooser) {
		gotPage = fc.Page()
		gotMult = fc.IsMultiple()
		gotDirs = fc.AllowsDirectories()
		if err := fc.SetFiles(f1); err != nil {
			t.Errorf("SetFiles(%q): %v", f1, err)
		}
	})
	r := askFileChooser(fw, platform.FileChooserRequest{})
	if gotPage != w.Page() || gotMult || gotDirs {
		t.Errorf("got page=%v multiple=%v dirs=%v", gotPage, gotMult, gotDirs)
	}
	if r.Decision != platform.FileChooserFiles || !slices.Equal(r.Paths, []string{f1}) {
		t.Errorf("single file response = %+v", r)
	}
	off()

	off = w.Page().OnFileChooser(func(fc *FileChooser) {
		if !fc.IsMultiple() {
			t.Error("expected IsMultiple to be true")
		}
		if err := fc.SetFiles(f1, f2); err != nil {
			t.Errorf("SetFiles(f1, f2): %v", err)
		}
	})
	r = askFileChooser(fw, platform.FileChooserRequest{Multiple: true})
	if r.Decision != platform.FileChooserFiles || !slices.Equal(r.Paths, []string{f1, f2}) {
		t.Errorf("multiple files response = %+v", r)
	}
	off()

	off = w.Page().OnFileChooser(func(fc *FileChooser) {
		if !fc.AllowsDirectories() {
			t.Error("expected AllowsDirectories to be true")
		}
		if err := fc.SetFiles(dir); err != nil {
			t.Errorf("SetFiles(dir): %v", err)
		}
	})
	r = askFileChooser(fw, platform.FileChooserRequest{Directories: true})
	if r.Decision != platform.FileChooserFiles || !slices.Equal(r.Paths, []string{dir}) {
		t.Errorf("directory response = %+v", r)
	}
	off()
}

func TestFileChooserListenerOrder(t *testing.T) {
	f1 := filepath.Join(t.TempDir(), "a.bin")
	if err := os.WriteFile(f1, []byte("a"), 0o600); err != nil {
		t.Fatal(err)
	}
	w, fw := testWindow(t, WindowOptions{})

	var calls []int
	off1 := w.Page().OnFileChooser(func(fc *FileChooser) {
		calls = append(calls, 1)
	})
	off2 := w.Page().OnFileChooser(func(fc *FileChooser) {
		calls = append(calls, 2)
		_ = fc.SetFiles(f1)
	})
	off3 := w.Page().OnFileChooser(func(fc *FileChooser) {
		calls = append(calls, 3)
		fc.Cancel()
	})

	r := askFileChooser(fw, platform.FileChooserRequest{})
	if r.Decision != platform.FileChooserFiles || !slices.Equal(r.Paths, []string{f1}) {
		t.Errorf("response = %+v", r)
	}
	if !slices.Equal(calls, []int{1, 2}) {
		t.Errorf("listener call order = %v, want [1 2]", calls)
	}
	off1()
	off2()
	off3()

	// Calling Default stops later listeners too.
	calls = nil
	off1 = w.Page().OnFileChooser(func(fc *FileChooser) {
		calls = append(calls, 1)
		fc.Default()
	})
	off2 = w.Page().OnFileChooser(func(fc *FileChooser) {
		calls = append(calls, 2)
		fc.Cancel()
	})
	r = askFileChooser(fw, platform.FileChooserRequest{})
	if r.Decision != platform.FileChooserDefault {
		t.Errorf("Default decision = %v, want Default", r.Decision)
	}
	if !slices.Equal(calls, []int{1}) {
		t.Errorf("Default listener calls = %v, want [1]", calls)
	}
	off1()
	off2()
}

func TestFileChooserCancelAndExpiry(t *testing.T) {
	f1 := filepath.Join(t.TempDir(), "a.bin")
	if err := os.WriteFile(f1, []byte("a"), 0o600); err != nil {
		t.Fatal(err)
	}
	w, fw := testWindow(t, WindowOptions{})

	var escaped *FileChooser
	off := w.Page().OnFileChooser(func(fc *FileChooser) {
		escaped = fc
		fc.Cancel()
		if err := fc.SetFiles(f1); err == nil {
			t.Error("SetFiles succeeded after Cancel")
		}
		fc.Default() // no-op after Cancel
	})
	r := askFileChooser(fw, platform.FileChooserRequest{})
	if r.Decision != platform.FileChooserCancel || len(r.Paths) != 0 {
		t.Errorf("cancel response = %+v", r)
	}
	off()

	// Escaped chooser is expired after callback returns, even from another goroutine.
	done := make(chan error, 1)
	go func() {
		escaped.Cancel()
		escaped.Default()
		done <- escaped.SetFiles(f1)
	}()
	if err := <-done; err == nil {
		t.Error("SetFiles succeeded after callback returned")
	}

	// Unanswered chooser also expires once callbacks return.
	escaped = nil
	off = w.Page().OnFileChooser(func(fc *FileChooser) {
		escaped = fc
	})
	r = askFileChooser(fw, platform.FileChooserRequest{})
	if r.Decision != platform.FileChooserDefault {
		t.Errorf("unanswered response = %+v", r)
	}
	if err := escaped.SetFiles(f1); err == nil {
		t.Error("SetFiles succeeded on expired unanswered chooser")
	}
	off()
}

func TestFileChooserValidation(t *testing.T) {
	dir := t.TempDir()
	f1 := filepath.Join(dir, "a.txt")
	f2 := filepath.Join(dir, "b.txt")
	if err := os.WriteFile(f1, []byte("a"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(f2, []byte("b"), 0o600); err != nil {
		t.Fatal(err)
	}

	w, fw := testWindow(t, WindowOptions{})
	off := w.Page().OnFileChooser(func(fc *FileChooser) {
		cases := []struct {
			name  string
			paths []string
		}{
			{"empty slice", nil},
			{"multiple when single", []string{f1, f2}},
			{"empty path", []string{""}},
			{"relative path", []string{"relative.txt"}},
			{"missing file", []string{filepath.Join(dir, "missing.txt")}},
			{"directory disallowed", []string{dir}},
			{"nul byte", []string{f1 + "\x00"}},
		}
		for _, tc := range cases {
			if err := fc.SetFiles(tc.paths...); err == nil {
				t.Errorf("%s: expected error, got nil", tc.name)
			}
		}
		// Failed validations must not settle the chooser: a valid call still works.
		if err := fc.SetFiles(f1); err != nil {
			t.Errorf("valid SetFiles after validation errors: %v", err)
		}
	})
	r := askFileChooser(fw, platform.FileChooserRequest{})
	if r.Decision != platform.FileChooserFiles || !slices.Equal(r.Paths, []string{f1}) {
		t.Errorf("response after recovery = %+v", r)
	}
	off()

	// Nil receivers and nil callbacks are safe no-ops.
	var nilFC *FileChooser
	if nilFC.Page() != nil || nilFC.IsMultiple() || nilFC.AllowsDirectories() {
		t.Error("nil FileChooser getters")
	}
	if err := nilFC.SetFiles(f1); err == nil {
		t.Error("nil FileChooser SetFiles succeeded")
	}
	nilFC.Cancel()
	nilFC.Default()

	var nilPage *Page
	nilPage.OnFileChooser(func(*FileChooser) {})()
	w.Page().OnFileChooser(nil)()
}

func TestFileChooserConcurrentRegistration(t *testing.T) {
	w, fw := testWindow(t, WindowOptions{})

	var wg sync.WaitGroup
	for range 8 {
		wg.Go(func() {
			for range 20 {
				off := w.Page().OnFileChooser(func(fc *FileChooser) { fc.Cancel() })
				off()
			}
		})
	}
	for range 20 {
		askFileChooser(fw, platform.FileChooserRequest{})
	}
	wg.Wait()

	if onMainValue(fw.H.HandlesFileChooser) {
		t.Error("HandlesFileChooser true after all goroutines unregistered")
	}
	if fw.FileChooserIntercept() {
		t.Error("FileChooserIntercept true after all goroutines unregistered")
	}
}

func TestWebViewFileChooser(t *testing.T) {
	f1 := filepath.Join(t.TempDir(), "embed.txt")
	if err := os.WriteFile(f1, []byte("embed"), 0o600); err != nil {
		t.Fatal(err)
	}
	show := ui.NewSignal(true)
	_, v, _, fv := webViewWindow(t, show)

	var gotPage *Page
	off := v.Page().OnFileChooser(func(fc *FileChooser) {
		gotPage = fc.Page()
		if err := fc.SetFiles(f1); err != nil {
			t.Errorf("SetFiles: %v", err)
		}
	})
	if !fv.FileChooserIntercept() {
		t.Error("embedded WebView FileChooserIntercept not enabled")
	}
	r := askFileChooser(fv.Window, platform.FileChooserRequest{})
	if gotPage != v.Page() {
		t.Errorf("embedded Page = %v, want %v", gotPage, v.Page())
	}
	if r.Decision != platform.FileChooserFiles || !slices.Equal(r.Paths, []string{f1}) {
		t.Errorf("embedded response = %+v", r)
	}
	off()
	if fv.FileChooserIntercept() {
		t.Error("embedded WebView FileChooserIntercept not disabled after off")
	}
}

func TestFileChooserInterceptWaitsForAck(t *testing.T) {
	w, fw := testWindow(t, WindowOptions{})

	// Hold the acknowledgement of enabling interception until the test
	// checks that OnFileChooser is still waiting for it.
	ack := make(chan func(), 1)
	fw.OnFileChooserIntercept = func(enabled bool, done func()) {
		if enabled {
			ack <- done
			return
		}
		if done != nil {
			done()
		}
	}

	registered := make(chan func(), 1)
	go func() {
		registered <- w.Page().OnFileChooser(func(fc *FileChooser) { fc.Cancel() })
	}()

	done := wait.For(t, "interception enabled", ack)
	if done == nil {
		t.Fatal("OnFileChooser enabled interception without waiting for its acknowledgement")
	}
	select {
	case <-registered:
		t.Fatal("OnFileChooser returned before interception was acknowledged")
	default:
	}

	onMain(done)
	off := wait.For(t, "OnFileChooser to return", registered)
	off()

	// Re-entrant registration inside a FileChooser callback must not deadlock
	// waiting on a nested main-loop step.
	var innerOff func()
	fw.OnFileChooserIntercept = nil
	outerOff := w.Page().OnFileChooser(func(fc *FileChooser) {
		innerOff = w.Page().OnFileChooser(func(*FileChooser) {})
		fc.Cancel()
	})
	fw.OnFileChooserIntercept = func(enabled bool, done func()) {
		if done != nil {
			t.Errorf("re-entrant OnFileChooser passed non-nil done callback")
			done()
		}
	}
	r := askFileChooser(fw, platform.FileChooserRequest{})
	fw.OnFileChooserIntercept = nil
	if r.Decision != platform.FileChooserCancel {
		t.Errorf("re-entrant decision = %v, want Cancel", r.Decision)
	}
	if innerOff != nil {
		innerOff()
	}
	outerOff()
}
