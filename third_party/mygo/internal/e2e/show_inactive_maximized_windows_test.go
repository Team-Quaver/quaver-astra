//go:build windows && (amd64 || arm64)

package e2e

import (
	"bufio"
	"os"
	"os/exec"
	"strings"
	"syscall"
	"testing"

	"github.com/egoist/mygo"
	win "github.com/egoist/mygo/internal/windows"
)

// An app started from the one in front, which Windows lets take the
// foreground, shows a maximized window without the focus: the window in
// front keeps the foreground.
func TestShowInactiveMaximizedKeepsForeground(t *testing.T) {
	front := newWindow(t, mygo.WindowOptions{Title: "front", Width: 300, Height: 200})
	takeForeground(front)
	var ok bool
	mygo.RunOnMain(func() { ok = win.TestForeground(front.NativeHandle()) })
	if !ok {
		t.Skip("Windows keeps the foreground from the test")
	}
	cmd := exec.CommandContext(t.Context(), os.Args[0], "-test.run=^$")
	cmd.Env = append(os.Environ(), "MYGO_E2E_SHOW_INACTIVE_MAXIMIZED=1")
	in, err := cmd.StdinPipe()
	if err != nil {
		t.Fatal(err)
	}
	out, err := cmd.StdoutPipe()
	if err != nil {
		t.Fatal(err)
	}
	if err := cmd.Start(); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		in.Close()
		cmd.Wait()
	})
	if line, err := bufio.NewReader(out).ReadString('\n'); err != nil || strings.TrimSpace(line) != "true" {
		t.Fatalf("the app's window maximized: %q, %v", line, err)
	}
	fg, _, _ := syscall.NewLazyDLL("user32.dll").NewProc("GetForegroundWindow").Call()
	if fg != front.NativeHandle() {
		t.Errorf("the foreground is %#x, not the window in front, %#x", fg, front.NativeHandle())
	}
}
