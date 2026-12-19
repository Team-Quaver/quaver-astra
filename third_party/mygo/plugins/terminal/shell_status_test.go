package terminal

import (
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"sync"
	"testing"

	"github.com/egoist/mygo/internal/wait"
)

func TestShellStatusFromFeed(t *testing.T) {
	loadLib(t)
	var changes []ShellStatus
	var term *Terminal
	term, err := New(Options{Conn: newPipe(), OnShellStatus: func(status ShellStatus) {
		if got := term.ShellStatus(); got != status {
			t.Errorf("ShellStatus inside callback = %+v, want %+v", got, status)
		}
		changes = append(changes, status)
	}})
	if err != nil {
		t.Fatal(err)
	}
	defer term.Close()

	unknown := ShellStatus{}
	idle := ShellStatus{Phase: ShellIdle}
	running := ShellStatus{Phase: ShellRunning}
	failed := ShellStatus{Phase: ShellIdle, ExitCode: 42, HasExitCode: true}
	runningAfterFailure := ShellStatus{Phase: ShellRunning, ExitCode: 42, HasExitCode: true}
	succeeded := ShellStatus{Phase: ShellIdle, ExitCode: 0, HasExitCode: true}
	for _, step := range []struct {
		feed string
		want ShellStatus
	}{
		{"ordinary output\r\n\x1b]13", unknown},
		{"3;A\x1b", unknown},
		{"\\prompt\x1b]133;B\a", idle},
		{"\x1bP\x1b]133;C\a\x1b\\", idle}, // an opaque control string
		{"\x1b]133;C\a", running},
		{"\x1b]133;D;4", running},
		{"2\a\x1b]133;A\a", failed},
		{"\x1b]133;C\a", runningAfterFailure},
		{"\x1b]133;A\a", idle}, // prompt with no completion marker
		{"\x1b]133;C\a\x1b]133;D;0\a\x1b]133;A\a", succeeded},
		{"\x1b]133;C\a\x1b]133;D;invalid\a", idle},
		{"\x1b]133;C\a\x1b]133;D\a\x1b]133;A\a", idle},
		{"\x1b]133;C;cmdline_url=" + strings.Repeat("x", 1024) + "\a", running}, // fish
		{"\x1b]133;D;42;aid=1\a\x1b]133;A\a", failed},
		{"\x1b]133;D\a\x1b]133;A\a", failed}, // an empty line
		{"\x1bc", unknown},
	} {
		term.Feed([]byte(step.feed))
		if got := term.ShellStatus(); got != step.want {
			t.Fatalf("after %q, status = %+v, want %+v", step.feed, got, step.want)
		}
	}
	if want := []ShellStatus{idle, running, failed, runningAfterFailure, idle, succeeded, idle, running, failed, unknown}; !slices.Equal(changes, want) {
		t.Fatalf("callbacks = %+v, want %+v", changes, want)
	}
	term.Feed([]byte("\x1b]133;C\a\x1b[?1003h\x1b]133;D;0\a\x1b]133;A\a"))
	term.mu.Lock()
	tracking := term.term.MouseTracking()
	term.mu.Unlock()
	if !tracking {
		t.Fatal("observation alone reset the program's terminal modes")
	}
}

func TestShellStatusWithZsh(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("requires a Unix zsh PTY")
	}
	zsh, err := exec.LookPath("zsh")
	if err != nil {
		t.Skip("zsh is not installed")
	}
	loadLib(t)
	t.Setenv("SHELL", zsh)
	config := t.TempDir()
	// What startup files leave in $? is no command's result.
	if err := os.WriteFile(filepath.Join(config, ".zshrc"), []byte("PS1='$ '\nfalse\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	// Every status, as the terminal's reader reports them.
	var mu sync.Mutex
	var changes []ShellStatus
	term, err := New(Options{ShellIntegration: true, Env: []string{"ZDOTDIR=" + config}, OnShellStatus: func(status ShellStatus) {
		mu.Lock()
		defer mu.Unlock()
		changes = append(changes, status)
	}})
	if err != nil {
		t.Fatal(err)
	}
	defer func() {
		term.Close()
		wait.For(t, "zsh exit", term.Done()) // it writes its history first
	}()
	term.Resize(80, 24)
	wait.Until(t, "initial prompt", func() bool { return term.ShellStatus().Phase == ShellIdle })
	// An empty line and an interrupted one run nothing.
	term.Send([]byte("\r"))
	wait.Until(t, "prompt after an empty line", func() bool { return strings.Count(term.Text(), "$") == 2 })
	term.Send([]byte("typed"))
	wait.Until(t, "typed line", func() bool { return strings.Contains(term.Text(), "typed") })
	term.Send([]byte("\x03"))
	wait.Until(t, "prompt after an interrupted line", func() bool { return strings.Count(term.Text(), "$") == 3 })
	mu.Lock()
	if want := []ShellStatus{{Phase: ShellIdle}}; !slices.Equal(changes, want) {
		t.Errorf("before any command, statuses = %+v, want %+v", changes, want)
	}
	mu.Unlock()
	term.Send([]byte("read hold; false\r"))
	wait.Until(t, "running command", func() bool { return term.ShellStatus().Phase == ShellRunning })
	term.Send([]byte("continue\r"))
	wait.Until(t, "failed command result", func() bool {
		return term.ShellStatus() == (ShellStatus{Phase: ShellIdle, ExitCode: 1, HasExitCode: true})
	})
	term.Send([]byte("true\r"))
	wait.Until(t, "successful command result", func() bool {
		return term.ShellStatus() == (ShellStatus{Phase: ShellIdle, HasExitCode: true})
	})
}
