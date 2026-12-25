//go:build !mygo_noinspector && !android && !ios && !js

package apptest_test

import (
	"bufio"
	"bytes"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"image/png"
	"net"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"testing"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/apptest"
	"github.com/egoist/mygo/internal/wait"
	_ "github.com/egoist/mygo/plugins/automation"
	"github.com/egoist/mygo/ui"
)

func init() {
	mainHelper = runHeadlessHelper
}

func runHeadlessHelper() (int, bool) {
	mode := os.Getenv("APPTEST_HEADLESS_HELPER")
	if mode == "" {
		return 0, false
	}
	switch mode {
	case "automation":
		apptest.Install()
		apptest.AnswerOpen([]string{"/tmp/picked.txt"})
		mygo.App.WhenReady(func() {
			count := ui.NewSignal(0)
			picked := ui.NewSignal("none")
			mygo.NewWindow(mygo.WindowOptions{
				Title:  "Headless Counter",
				Width:  320,
				Height: 240,
				Content: ui.View(func() {
					ui.Column().Children(func() {
						ui.Textf("Count: %d", count)
						ui.Textf("Picked: %s", picked)
						ui.Button("Add").Key("add").OnClick(func() {
							count.Set(count.Get() + 1)
						})
						ui.Button("Open").Key("open").OnClick(func() {
							paths, err := mygo.Dialog.Open(mygo.OpenDialogOptions{Title: "Pick"})
							if err == nil && len(paths) > 0 {
								picked.Set(paths[0])
							}
						})
						ui.Button("Quit").Key("quit").OnClick(func() {
							mygo.App.Quit()
						})
					})
				}),
			})
		})
		if err := mygo.App.Run(); err != nil {
			fmt.Fprintln(os.Stderr, "App.Run:", err)
			return 1, true
		}
		return 0, true

	case "close-last":
		apptest.Install()
		mygo.App.WhenReady(func() {
			w := mygo.NewWindow(mygo.WindowOptions{
				Title:  "Close Me",
				Width:  200,
				Height: 150,
				Content: ui.View(func() {
					ui.Text("bye")
				}),
			})
			w.Close()
		})
		if err := mygo.App.Run(); err != nil {
			fmt.Fprintln(os.Stderr, "App.Run:", err)
			return 1, true
		}
		return 0, true

	case "already-created":
		_ = mygo.WebViewAvailable()
		panicked := false
		func() {
			defer func() {
				if recover() != nil {
					panicked = true
				}
			}()
			apptest.Install()
		}()
		if !panicked {
			fmt.Fprintln(os.Stderr, "expected Install to panic after desktop was created")
			return 1, true
		}
		return 0, true

	default:
		fmt.Fprintln(os.Stderr, "unknown helper mode:", mode)
		return 1, true
	}
}

func headlessSocketPath(t *testing.T, name string) string {
	t.Helper()
	dir := t.TempDir()
	switch runtime.GOOS {
	case "darwin":
		// macOS limits sun_path to 104 bytes; t.TempDir() can be long.
		dir = "/tmp"
	case "windows":
		// Windows limits sun_path to 108 bytes with its NUL; t.TempDir()
		// under a runner's profile reaches it.
		dir = os.TempDir()
	}
	path := filepath.Join(dir, fmt.Sprintf("mygo-apptest-%s-%d.sock", name, os.Getpid()))
	t.Cleanup(func() { os.Remove(path) })
	return path
}

func headlessEnv(extra ...string) []string {
	env := make([]string, 0, len(os.Environ())+len(extra))
	for _, kv := range os.Environ() {
		if strings.HasPrefix(kv, "DISPLAY=") ||
			strings.HasPrefix(kv, "WAYLAND_DISPLAY=") ||
			strings.HasPrefix(kv, "MYGO_AUTOMATION=") ||
			strings.HasPrefix(kv, "APPTEST_HEADLESS_HELPER=") {
			continue
		}
		env = append(env, kv)
	}
	return append(env, extra...)
}

type autoClient struct {
	t    *testing.T
	conn net.Conn
	r    *bufio.Reader
	id   int
}

func (c *autoClient) call(method string, params any) map[string]any {
	c.t.Helper()
	c.send(method, params)
	line, err := c.r.ReadBytes('\n')
	if err != nil {
		c.t.Fatalf("%s read: %v", method, err)
	}
	var resp map[string]any
	if err := json.Unmarshal(line, &resp); err != nil {
		c.t.Fatalf("%s unmarshal %q: %v", method, line, err)
	}
	if errObj, ok := resp["error"]; ok && errObj != nil {
		c.t.Fatalf("%s error: %v", method, errObj)
	}
	res, _ := resp["result"].(map[string]any)
	return res
}

// send writes a request without reading its answer.
func (c *autoClient) send(method string, params any) {
	c.t.Helper()
	c.id++
	req := map[string]any{"id": c.id, "method": method}
	if params != nil {
		req["params"] = params
	}
	b, err := json.Marshal(req)
	if err != nil {
		c.t.Fatal(err)
	}
	b = append(b, '\n')
	if _, err := c.conn.Write(b); err != nil {
		c.t.Fatalf("%s write: %v", method, err)
	}
}

func hasNodeLabel(tree map[string]any, want string) bool {
	nodes, _ := tree["nodes"].([]any)
	for _, raw := range nodes {
		n, _ := raw.(map[string]any)
		if n["label"] == want {
			return true
		}
	}
	return false
}

// TestInstallHeadlessAutomation drives a real App.Run subprocess installed
// with apptest.Install over plugins/automation with no display server:
// frames tick at 60 Hz, windows show, actions and dialogs work, capture
// renders a PNG, and App.Run returns cleanly on quit.
func TestInstallHeadlessAutomation(t *testing.T) {
	sock := headlessSocketPath(t, "auto")
	ctx := wait.Context(t)
	cmd := exec.CommandContext(ctx, os.Args[0], "-test.run=^$")
	cmd.Env = headlessEnv(
		"APPTEST_HEADLESS_HELPER=automation",
		"MYGO_AUTOMATION="+sock,
	)
	var out bytes.Buffer
	cmd.Stdout = &out
	cmd.Stderr = &out
	if err := cmd.Start(); err != nil {
		t.Fatal(err)
	}
	exited := make(chan error, 1)
	go func() { exited <- cmd.Wait() }()
	waited := false
	t.Cleanup(func() {
		if !waited {
			_ = cmd.Process.Kill()
			<-exited
		}
	})

	var conn net.Conn
	wait.Until(t, "automation socket to accept", func() bool {
		select {
		case err := <-exited:
			waited = true
			t.Fatalf("headless process exited early: %v\noutput:\n%s", err, out.String())
		default:
		}
		c, err := net.Dial("unix", sock)
		if err != nil {
			return false
		}
		conn = c
		return true
	})
	defer conn.Close()

	cli := &autoClient{t: t, conn: conn, r: bufio.NewReader(conn)}

	// First frame draws via fake backend's 60 Hz frame loop and settles.
	cli.call("idle", map[string]any{"timeout": 5000})

	winsRes := cli.call("windows", nil)
	wins, _ := winsRes["windows"].([]any)
	if len(wins) != 1 {
		t.Fatalf("windows = %v, want 1", wins)
	}
	w0, _ := wins[0].(map[string]any)
	if w0["title"] != "Headless Counter" || w0["kind"] != "content" || w0["visible"] != true || w0["focused"] != true {
		t.Fatalf("window = %v", w0)
	}

	tree := cli.call("tree", nil)
	if !hasNodeLabel(tree, "Count: 0") {
		t.Fatalf("initial tree missing Count: 0: %v", tree)
	}

	// Act on the Add button and verify the updated frame.
	cli.call("act", map[string]any{"key": "add", "action": "press"})
	cli.call("idle", map[string]any{"timeout": 5000})
	tree = cli.call("tree", nil)
	if !hasNodeLabel(tree, "Count: 1") {
		t.Fatalf("tree after add missing Count: 1: %v", tree)
	}

	// Dialog answered via apptest.AnswerOpen inside the headless process.
	cli.call("act", map[string]any{"key": "open", "action": "press"})
	cli.call("idle", map[string]any{"timeout": 5000})
	tree = cli.call("tree", nil)
	if !hasNodeLabel(tree, "Picked: /tmp/picked.txt") {
		t.Fatalf("tree after open dialog missing picked path: %v", tree)
	}

	// Capture renders a real PNG of the window headlessly.
	capRes := cli.call("capture", nil)
	b64, _ := capRes["png"].(string)
	raw, err := base64.StdEncoding.DecodeString(b64)
	if err != nil {
		t.Fatalf("capture base64: %v", err)
	}
	img, err := png.Decode(bytes.NewReader(raw))
	if err != nil {
		t.Fatalf("capture png decode: %v", err)
	}
	if b := img.Bounds(); b.Dx() != 320 || b.Dy() != 240 {
		t.Fatalf("capture size = %dx%d, want 320x240", b.Dx(), b.Dy())
	}

	// Trigger App.Quit via UI and verify App.Run returns cleanly. The app
	// may quit before it answers, so the answer is not waited for.
	cli.send("act", map[string]any{"key": "quit", "action": "press"})
	conn.Close()

	err = <-exited
	waited = true
	if err != nil {
		t.Fatalf("headless process exited with error: %v\noutput:\n%s", err, out.String())
	}
}

// TestInstallHeadlessLastWindowCloseQuits verifies Install does not
// suppress the app's default quit-on-last-window-close behavior.
func TestInstallHeadlessLastWindowCloseQuits(t *testing.T) {
	ctx := wait.Context(t)
	cmd := exec.CommandContext(ctx, os.Args[0], "-test.run=^$")
	cmd.Env = headlessEnv("APPTEST_HEADLESS_HELPER=close-last")
	out, err := cmd.CombinedOutput()
	if err != nil {
		t.Fatalf("close-last exited with error: %v\noutput:\n%s", err, out)
	}
}

// TestInstallPanicsAfterDesktopCreated verifies Install panics if the real
// desktop was created before it.
func TestInstallPanicsAfterDesktopCreated(t *testing.T) {
	ctx := wait.Context(t)
	cmd := exec.CommandContext(ctx, os.Args[0], "-test.run=^$")
	cmd.Env = headlessEnv("APPTEST_HEADLESS_HELPER=already-created")
	out, err := cmd.CombinedOutput()
	if err != nil {
		t.Fatalf("already-created exited with error: %v\noutput:\n%s", err, out)
	}
}
