//go:build !mygo_noinspector && ((darwin && !ios) || (linux && !android) || windows)

package automation

import (
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/apptest"
	"github.com/egoist/mygo/internal/automationcli"
	"github.com/egoist/mygo/internal/automationdiscovery"
	"github.com/egoist/mygo/internal/wait"
)

func TestMain(m *testing.M) {
	if os.Getenv("MYGO_DISCOVERY_HELPER") == "1" {
		mygo.App.SetName("Counter")
		os.Exit(apptest.Run(m))
	}
	os.Exit(m.Run())
}

// The helper runs the real plugin on a fake desktop until its parent
// closes the pipe (normal quit) or kills the process (a crash).
func TestDiscoveryHelper(t *testing.T) {
	if os.Getenv("MYGO_DISCOVERY_HELPER") != "1" {
		return
	}
	mygo.NewWindow(mygo.WindowOptions{Title: strconv.Itoa(os.Getpid())})
	fmt.Println("ready")
	io.Copy(io.Discard, os.Stdin)
}

func startInstance(t *testing.T, path string) (int, func(bool)) {
	t.Helper()
	cmd := exec.CommandContext(wait.Context(t), os.Args[0], "-test.run=^TestDiscoveryHelper$")
	cmd.Dir = t.TempDir()
	cmd.Env = append(os.Environ(), "MYGO_DISCOVERY_HELPER=1", "MYGO_AUTOMATION="+path)
	cmd.Stderr = os.Stderr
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
	stop := func(crash bool) {
		if cmd.ProcessState != nil {
			return
		}
		if crash {
			if err := cmd.Process.Kill(); err != nil {
				t.Error(err)
			}
		}
		in.Close()
		if err := cmd.Wait(); err != nil && !crash {
			t.Error(err)
		}
	}
	t.Cleanup(func() { stop(false) })
	var ready string
	if _, err := fmt.Fscanln(out, &ready); err != nil || ready != "ready" {
		t.Fatalf("app startup: %q, %v", ready, err)
	}
	return cmd.Process.Pid, stop
}

func discoveryRoot(t *testing.T) string {
	t.Helper()
	// Keep the socket path short even with macOS's Library/Caches.
	var parent, key string
	switch runtime.GOOS {
	case "darwin":
		parent, key = "/tmp", "HOME"
	case "windows":
		// Inherit the profile's ACL even when TEMP is shared.
		parent, key = os.Getenv("LOCALAPPDATA"), "LOCALAPPDATA"
	case "linux":
		key = "XDG_RUNTIME_DIR"
	}
	root, err := os.MkdirTemp(parent, "ma")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { os.RemoveAll(root) })
	t.Setenv(key, root)
	return root
}

func discoveryCLI(t *testing.T) func(int, ...string) string {
	t.Helper()
	sessions := t.TempDir()
	return func(code int, args ...string) string {
		t.Helper()
		var out bytes.Buffer
		if got := automationcli.Run(args, nil, &out, &out, automationcli.Options{Dir: sessions}); got != code {
			t.Fatalf("%v: exit %d, want %d: %s", args, got, code, out.String())
		}
		return out.String()
	}
}

func TestDiscovery(t *testing.T) {
	root := discoveryRoot(t)
	if err := runAutomationBeforeRunHelper(""); err != nil {
		t.Fatal(err)
	}
	if _, err := automationdiscovery.Dir(false); !os.IsNotExist(err) {
		t.Fatalf("discovery directory before App.Run: %v", err)
	}
	explicit, stopExplicit := startInstance(t, filepath.Join(root, "test.sock"))
	run := discoveryCLI(t)
	if out := run(0, "list", "--json"); out != "[]\n" {
		t.Fatalf("explicit socket discovered: %s", out)
	}
	if out := run(1, "open", "--pid", strconv.Itoa(explicit)); !strings.Contains(out, "no running") {
		t.Fatal(out)
	}
	stopExplicit(false)
	if _, err := automationdiscovery.Dir(false); !os.IsNotExist(err) {
		t.Fatalf("explicit socket or query created the discovery directory: %v", err)
	}
	a, quit := startInstance(t, "")
	b, crash := startInstance(t, "")
	dir, err := automationdiscovery.Dir(false)
	if err != nil {
		t.Fatal(err)
	}
	// A damaged record must not hide other apps or be discarded.
	bad := filepath.Join(dir, "99999999-bad.json")
	if err := os.WriteFile(bad, []byte("{"), 0o600); err != nil {
		t.Fatal(err)
	}
	if out := run(1, "open", "--pid", "99999999"); !strings.Contains(out, "invalid automation record") {
		t.Fatal(out)
	}
	if out := run(0, "list"); strings.Count(out, `"Counter"`) != 2 || !strings.Contains(out, "cwd=") {
		t.Fatalf("list: %s", out)
	}
	if err := os.Remove(bad); err != nil {
		t.Fatal(err)
	}
	var apps []automationdiscovery.Instance
	out := run(0, "list", "--json")
	if err := json.Unmarshal([]byte(out), &apps); err != nil || len(apps) != 2 ||
		apps[0].PID != min(a, b) || apps[1].PID != max(a, b) || apps[0].CWD == apps[1].CWD {
		t.Fatalf("list: %s (%v)", out, err)
	}
	t.Setenv("MYGO_AUTOMATION", filepath.Join(root, "test.sock"))
	for _, app := range apps {
		if app.Name != "Counter" || app.Executable == "" || app.CWD == "" || app.Started.IsZero() {
			t.Fatalf("incomplete record: %+v", app)
		}
		if runtime.GOOS != "windows" {
			for _, ext := range []string{".json", ".sock"} {
				if fi, err := os.Stat(filepath.Join(dir, app.Base()+ext)); err != nil || fi.Mode().Perm() != 0o600 {
					t.Fatalf("mode of %s: %v, %v", ext, fi, err)
				}
			}
		}
		pid := strconv.Itoa(app.PID)
		if out := run(0, "open", "--pid", pid, "--session", pid); !strings.Contains(out, strconv.Quote(pid)) {
			t.Fatalf("opened wrong app: %s", out)
		}
	}
	quit(false)
	if entries, err := os.ReadDir(dir); err != nil || len(entries) != 2 {
		t.Fatalf("after quit: %v, %v", entries, err)
	}
	run(1, "windows", "--session", strconv.Itoa(a))
	run(0, "windows", "--session", strconv.Itoa(b))
	crash(true)
	if out := run(0, "list", "--json"); out != "[]\n" {
		t.Fatalf("stale app: %s", out)
	}
	if entries, err := os.ReadDir(dir); err != nil || len(entries) != 0 {
		t.Fatalf("after crash: %v, %v", entries, err)
	}
}

func TestDiscoveryLongPath(t *testing.T) {
	check := func(t *testing.T, setEnv func(t *testing.T)) {
		t.Helper()
		setEnv(t)
		pid, quit := startInstance(t, "")
		run := discoveryCLI(t)
		var apps []automationdiscovery.Instance
		out := run(0, "list", "--json")
		if json.Unmarshal([]byte(out), &apps) != nil || len(apps) != 1 || apps[0].PID != pid {
			t.Fatalf("list: %s", out)
		}
		dir, err := automationdiscovery.Dir(false)
		if err != nil {
			t.Fatal(err)
		}
		socket, err := automationdiscovery.Socket(filepath.Join(dir, apps[0].Base()), false)
		if err != nil {
			t.Fatal(err)
		}
		run(0, "open", "--pid", strconv.Itoa(pid))
		run(0, "windows")
		quit(false)
		if _, err := os.Lstat(socket); !os.IsNotExist(err) {
			t.Fatalf("socket after quit: %v", err)
		}
	}
	if runtime.GOOS != "windows" {
		check(t, func(t *testing.T) {
			root := filepath.Join(t.TempDir(), strings.Repeat("x", 110))
			t.Setenv("HOME", root)
			t.Setenv("XDG_RUNTIME_DIR", root)
		})
		return
	}
	root := discoveryRoot(t)
	t.Run("long-segment", func(t *testing.T) {
		check(t, func(t *testing.T) {
			t.Setenv("USERPROFILE", root)
			t.Setenv("LOCALAPPDATA", filepath.Join(root, strings.Repeat("x", 76)))
		})
	})
	t.Run("deep-short-segments", func(t *testing.T) {
		check(t, func(t *testing.T) {
			parts := []string{root}
			for i := range 12 {
				parts = append(parts, string(rune('a'+i))+"123456")
			}
			tmp, err := os.MkdirTemp("", "ma")
			if err != nil {
				t.Fatal(err)
			}
			t.Cleanup(func() { os.RemoveAll(tmp) })
			t.Setenv("USERPROFILE", root)
			t.Setenv("LOCALAPPDATA", filepath.Join(parts...))
			t.Setenv("TMP", tmp)
			t.Setenv("TEMP", tmp)
		})
	})
}

// Even a listener answering for the right PID must match the launch time.
// A stale record can go, but its probe must not unlink the live socket.
func TestDiscoveryReusedPID(t *testing.T) {
	discoveryRoot(t)
	dir, err := automationdiscovery.Dir(true)
	if err != nil {
		t.Fatal(err)
	}
	id := automationdiscovery.Identity{PID: os.Getpid(), Started: started}
	app := newApp()
	app.identity = id
	id.Started = id.Started.Add(-time.Hour)
	base := filepath.Join(dir, id.Base())
	l, err := listenPrivate(base + ".sock")
	if err != nil {
		t.Fatal(err)
	}
	defer l.Close()
	go serve(l, app)
	data, _ := json.Marshal(automationdiscovery.Instance{Identity: id})
	if err := publish(base+".json", data); err != nil {
		t.Fatal(err)
	}
	run := discoveryCLI(t)
	if out := run(1, "open", "--pid", strconv.Itoa(id.PID)); !strings.Contains(out, "PID or start time") {
		t.Fatalf("reused PID: %s", out)
	}
	if _, err := os.Stat(base + ".json"); !os.IsNotExist(err) {
		t.Fatalf("stale record: %v", err)
	}
	if _, err := os.Stat(base + ".sock"); err != nil {
		t.Fatal(err)
	}
}
