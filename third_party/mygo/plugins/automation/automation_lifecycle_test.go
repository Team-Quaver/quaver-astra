//go:build !mygo_noinspector && !android && !ios && !js

package automation

import (
	"fmt"
	"net"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"testing"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/internal/platform"
	"github.com/egoist/mygo/internal/surface"
)

// TestAutomationDoesNotListenBeforeRun locks the behavior that importing the
// plugin without entering App.Run leaves no socket behind, while a live
// listener at the path remains reachable.
func TestAutomationDoesNotListenBeforeRun(t *testing.T) {
	path := automationTestSocketPath(t)
	if err := runAutomationBeforeRunHelper(path); err != nil {
		t.Fatalf("helper process: %v", err)
	}
	if _, err := os.Lstat(path); !os.IsNotExist(err) {
		t.Fatalf("socket created before App.Run: %v", err)
	}

	path = automationTestSocketPath(t)
	l, err := listen(path)
	if err != nil {
		t.Fatal(err)
	}
	defer l.Close()
	if err := runAutomationBeforeRunHelper(path); err != nil {
		t.Fatalf("helper process with live listener: %v", err)
	}
	c, err := net.Dial("unix", path)
	if err != nil {
		t.Fatalf("live listener was clobbered: %v", err)
	}
	c.Close()
}

func TestAutomationBeforeRunHelper(t *testing.T) {
	if os.Getenv("MYGO_AUTOMATION_HELPER") != "1" {
		return
	}
	if surface.Automate == nil {
		t.Fatal("surface.Automate is nil before App.Run")
	}
}

// TestAutomationKeepsEarlyAttachment makes sure a native window that attaches
// before the WhenReady listener starts remains available to automation.
func TestAutomationKeepsEarlyAttachment(t *testing.T) {
	previous := surface.Automate
	t.Cleanup(func() { surface.Automate = previous })

	a := newApp()
	surface.Automate = a.attached
	w := new(mygo.Window)
	content := lifecycleAutomated{}
	surface.Automate(&surface.Conn{Window: w}, content)

	got, ok := a.targets[w]
	if !ok || got.content != content {
		t.Fatal("window attached before the listener was not registered")
	}

	path := socketPath(t)
	if !a.listen(path) {
		t.Fatal("listener did not start")
	}
	close(a.ready)

	c, err := net.Dial("unix", path)
	if err != nil {
		t.Fatalf("listener after early attachment: %v", err)
	}
	c.Close()
	if got := a.targets[w]; got.content != content {
		t.Fatal("early attachment was lost when the listener started")
	}
}

type lifecycleAutomated struct{}

func (lifecycleAutomated) AutomationTree() (*platform.AccessTree, map[uint64]any) {
	return nil, nil
}

func (lifecycleAutomated) FramePending() bool { return false }
func (lifecycleAutomated) Settle()            {}

func automationTestSocketPath(t *testing.T) string {
	t.Helper()
	dir := os.TempDir()
	if runtime.GOOS == "darwin" {
		dir = "/tmp"
	}
	path := filepath.Join(dir, fmt.Sprintf("mygo-automation-before-run-%d.sock", os.Getpid()))
	t.Cleanup(func() { os.Remove(path) })
	return path
}

func runAutomationBeforeRunHelper(path string) error {
	cmd := exec.Command(os.Args[0], "-test.run=^TestAutomationBeforeRunHelper$")
	cmd.Env = automationTestEnv(path)
	output, err := cmd.CombinedOutput()
	if err != nil {
		return fmt.Errorf("%w\n%s", err, output)
	}
	return nil
}

func automationTestEnv(path string) []string {
	env := make([]string, 0, len(os.Environ())+2)
	for _, value := range os.Environ() {
		if strings.HasPrefix(value, "MYGO_AUTOMATION=") || strings.HasPrefix(value, "MYGO_AUTOMATION_HELPER=") {
			continue
		}
		env = append(env, value)
	}
	return append(env, "MYGO_AUTOMATION="+path, "MYGO_AUTOMATION_HELPER=1")
}
