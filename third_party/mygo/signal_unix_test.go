//go:build unix

package mygo

import (
	"bufio"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"strings"
	"syscall"
	"testing"
	"time"

	"github.com/egoist/mygo/internal/wait"
)

// TestSystemTerm: where the system ends apps, SIGTERM ends the process by
// SIGTERM, after the session's end and OnQuit ran ("ok"), and also when
// the main thread is stuck ("stuck"), instead of quitting and staying
// until the system kills it.
func TestSystemTerm(t *testing.T) {
	exe, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	for mode, want := range map[string]string{
		"ok":    "ready\nwill true\nquit\n",
		"stuck": "ready\n",
	} {
		t.Run(mode, func(t *testing.T) {
			cmd := exec.Command(exe, "-test.run=^$")
			cmd.Env = append(os.Environ(), "MYGO_TEST_SYSTEM_TERM="+mode)
			stdout, err := cmd.StdoutPipe()
			if err != nil {
				t.Fatal(err)
			}
			if err := cmd.Start(); err != nil {
				t.Fatal(err)
			}
			t.Cleanup(func() { _ = cmd.Process.Kill() })
			// The output after the first line, and how the process ended,
			// come together once it has: a process that never ends fails
			// in wait.For instead of hanging the test.
			type end struct {
				out string
				err error
			}
			ready := make(chan string, 1)
			exited := make(chan end, 1)
			go func() {
				s := bufio.NewScanner(stdout)
				if s.Scan() {
					ready <- s.Text()
				}
				close(ready)
				var out string
				for s.Scan() {
					out += s.Text() + "\n"
				}
				exited <- end{out, cmd.Wait()}
			}()
			if got := wait.For(t, "the app ready", ready); got != "ready" {
				t.Fatalf("first line %q", got)
			}
			if err := cmd.Process.Signal(syscall.SIGTERM); err != nil {
				t.Fatal(err)
			}
			e := wait.For(t, "the process ended", exited)
			out, err := "ready\n"+e.out, e.err
			var exit *exec.ExitError
			if !errors.As(err, &exit) {
				t.Fatalf("exit: %v", err)
			}
			if ws, ok := exit.Sys().(syscall.WaitStatus); !ok || !ws.Signaled() || ws.Signal() != syscall.SIGTERM {
				t.Errorf("not ended by SIGTERM: %v", err)
			}
			if out != want {
				t.Errorf("output:\n%s\nwant:\n%s", out, strings.TrimSpace(want))
			}
		})
	}
}

// systemTerm is a helper process for TestSystemTerm: an app where the
// system ends apps, whose quit leaves the process running (as a phone's
// does), with a main thread that is free ("ok", given all the time it
// needs) or stuck ("stuck", given none).
func systemTerm(mode string) {
	systemEndsProcess = true
	termGrace = time.Hour
	if mode == "stuck" {
		termGrace = 0
	}
	fb.IgnoresQuit = true
	stopGrace = 0
	App.OnWindowAllClosed(func() {})
	App.OnWillQuit(func(e *QuitEvent) { fmt.Println("will", e.SessionEnding) })
	App.OnQuit(func() { fmt.Println("quit") })
	App.WhenReady(func() {
		NewWindow(WindowOptions{})
		if mode == "stuck" {
			// "ready" only once the main thread is stuck: printed before,
			// SIGTERM could post the session's end ahead of the sleep, and
			// a free main thread run it before the process was killed.
			postMain(func() {
				fmt.Println("ready")
				time.Sleep(time.Hour)
			})
			return
		}
		fmt.Println("ready")
	})
	App.Run()
	fmt.Println("the loop stopped")
	os.Exit(1)
}
