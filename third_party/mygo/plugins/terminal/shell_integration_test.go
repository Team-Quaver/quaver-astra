package terminal

import (
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/egoist/mygo/internal/wait"
)

func TestShellIntegrationMarkedPromptResize(t *testing.T) {
	loadLib(t)
	term, err := New(Options{Conn: newPipe(), ShellIntegration: true})
	if err != nil {
		t.Fatal(err)
	}
	defer term.Close()
	term.Resize(100, 20)
	term.Feed([]byte("history\r\n\x1b]133;A\a\r\n\x1b[Aresize-prompt\x1b[90Gclock\r\n> pending-command\x1b]133;B\a"))
	// The rows stay, shrink by one, grow or shrink by more.
	for _, size := range [][2]int{{80, 20}, {100, 19}, {40, 18}, {120, 24}, {80, 23}, {60, 23}} {
		cols, rows := size[0], size[1]
		term.Resize(cols, rows)
		want := "history\nresize-prompt" + strings.Repeat(" ", cols-18) + "clock\n> pending-command"
		if got := term.Text(); got != "history" {
			t.Fatalf("at %dx%d, the prompt was left: %q", cols, rows, got)
		}
		term.Feed([]byte(fmt.Sprintf("\r\x1b[A\x1b]133;A\aresize-prompt\x1b[%dGclock\r\n> pending-command\x1b]133;B\a", cols-4)))
		if got := term.Text(); got != want {
			t.Fatalf("at %dx%d: %q", cols, rows, got)
		}
	}
	term.Feed([]byte("\x1b]133;C\a\r\n"))
	output := strings.Repeat("long command output ", 20)
	term.Feed([]byte(output))
	term.Resize(40, 10)
	term.Resize(120, 30)
	if got := term.Text(); !strings.Contains(got, strings.TrimSpace(output)) {
		t.Fatalf("resizing command output lost text: %q", got)
	}
}

func TestShellIntegrationPreservesAlternateScreen(t *testing.T) {
	loadLib(t)
	term, err := New(Options{Conn: newPipe(), ShellIntegration: true})
	if err != nil {
		t.Fatal(err)
	}
	defer term.Close()
	term.Resize(100, 20)
	term.Feed([]byte("\x1b]133;A\aprompt\x1b]133;B\a\x1b[?1049halt-program"))
	term.Resize(40, 20)
	if got := term.Text(); !strings.Contains(got, "alt-program") {
		t.Fatalf("prompt tracking cleared a full-screen program: %q", got)
	}
}

func TestShellIntegrationConnRestoresMouse(t *testing.T) {
	loadLib(t)
	conn := newPipe()
	term, err := New(Options{Conn: conn, ShellIntegration: true})
	if err != nil {
		t.Fatal(err)
	}
	defer term.Close()
	mouseTracking := func() bool {
		term.mu.Lock()
		defer term.mu.Unlock()
		return term.term.MouseTracking()
	}

	const mouseOn = "\x1b[?1003h\x1b[?1006h"
	term.Feed([]byte(mouseOn + "\x1b]133;A\a"))
	if !mouseTracking() {
		t.Fatal("the first prompt cleared mouse reporting")
	}

	term.Feed([]byte("\x1b]133;C\a" + mouseOn + "\x1b]133;D;130\a\x1b]13"))
	if !mouseTracking() {
		t.Fatal("mouse reporting stopped before the prompt")
	}
	term.Feed([]byte("3;A\x1b\\$ "))
	if mouseTracking() {
		t.Fatal("mouse reporting stayed on after the command returned")
	}

	// The shell can set its own modes in the output after the prompt mark.
	term.Feed([]byte("\x1b]133;C\a" + mouseOn + "\x1b]133;A\a" + mouseOn))
	if !mouseTracking() {
		t.Fatal("the shell's prompt modes were cleared")
	}

	// A prompt inside a full-screen program does not return the outer PTY.
	term.Feed([]byte("\x1b]133;C\a\x1b[?1049h" + mouseOn + "\x1b]133;A\a"))
	if !mouseTracking() {
		t.Fatal("a prompt inside the alternate screen cleared mouse reporting")
	}
	term.Feed([]byte("\x1b[?1049l\x1b]133;A\a"))
	if mouseTracking() {
		t.Fatal("mouse reporting stayed on after returning to the main screen")
	}
}

func TestShellIntegrationOtherShells(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("runs sleep")
	}
	loadLib(t)
	term, err := New(Options{Command: []string{"sleep", "60"}, ShellIntegration: true})
	if err != nil {
		t.Fatal(err)
	}
	defer term.Close()
	if term.shellDir != "" {
		t.Fatal("a program other than zsh was configured")
	}
	// Its own marks don't make it redraw its prompt on a resize: the
	// prompt stays, as without ShellIntegration.
	term.Feed([]byte("\x1b]133;A\aprompt\x1b]133;B\a"))
	term.Resize(40, 24)
	if got := term.Text(); got != "prompt" {
		t.Fatalf("the prompt of a program other than zsh was cleared: %q", got)
	}
}

func TestShellIntegrationUserStartup(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("requires zsh")
	}
	zsh, err := exec.LookPath("zsh")
	if err != nil {
		t.Skip("zsh is not installed")
	}
	for _, custom := range []bool{false, true} {
		t.Run(fmt.Sprint(custom), func(t *testing.T) {
			home := t.TempDir()
			config := home
			env := []string{"HOME=" + home, "PATH=" + os.Getenv("PATH"), "TERM=xterm-256color"}
			if custom {
				config = t.TempDir()
				env = append(env, "ZDOTDIR="+config)
			}
			for _, name := range []string{".zshenv", ".zprofile", ".zshrc", ".zlogin"} {
				if err := os.WriteFile(filepath.Join(config, name), []byte("print -r -- startup-"+name+"\n"), 0o600); err != nil {
					t.Fatal(err)
				}
			}
			env, dir, err := zshEnvironment(env)
			if err != nil {
				t.Fatal(err)
			}
			defer os.RemoveAll(dir)
			cmd := exec.CommandContext(wait.Context(t), zsh, "-lic", `print -r -- restored:${+ZDOTDIR}:${ZDOTDIR-unset}:${+MYGO_TERMINAL_ZDOTDIR}`)
			cmd.Env = env
			output, err := cmd.CombinedOutput()
			if err != nil {
				t.Fatalf("zsh startup: %v: %s", err, output)
			}
			for _, name := range []string{".zshenv", ".zprofile", ".zshrc", ".zlogin"} {
				if strings.Count(string(output), "startup-"+name) != 1 {
					t.Fatalf("startup file %s did not run exactly once: %q", name, output)
				}
			}
			want := "restored:0:unset:0"
			if custom {
				want = "restored:1:" + config + ":0"
			}
			if !strings.Contains(string(output), want) {
				t.Fatalf("ZDOTDIR was not restored: %q", output)
			}
		})
	}
}

func TestShellIntegrationPromptTracker(t *testing.T) {
	var p promptTracker
	feed := func(data string) { p.feed([]byte(data), nil, nil) }
	for _, part := range []string{"\x1b]13", "3;A;redraw=1\x1b", "\\prompt\x1b]133;B\a"} {
		feed(part)
	}
	if !p.atPrompt {
		t.Fatal("fragmented prompt was missed")
	}
	for _, data := range []string{"\x1b]2;title\a", "\x1b]133;Command\a", "\x1bP\x1b]133;C\a\x1b\\"} {
		feed(data)
		if !p.atPrompt {
			t.Fatalf("unrelated or opaque control data changed prompt state: %q", data)
		}
	}
	feed("\x1b]133;C\a")
	if p.atPrompt {
		t.Fatal("command output was marked as a prompt")
	}
	feed("\x1b]133;A;" + strings.Repeat("x", 1024) + "\a")
	if p.atPrompt || len(p.body) > 64 {
		t.Fatal("oversized OSC was retained or accepted")
	}
	feed("\x1b]133;A\x18ignored\a")
	if p.atPrompt {
		t.Fatal("canceled OSC was accepted")
	}
	feed("\x1b]133;A\a\x1bc")
	if p.atPrompt {
		t.Fatal("terminal reset retained prompt state")
	}
	feed("\x1b]133;N\a")
	if !p.atPrompt {
		t.Fatal("a new command's prompt was missed")
	}
}

func TestShellIntegrationZshResize(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("requires a Unix zsh PTY")
	}
	zsh, err := exec.LookPath("zsh")
	if err != nil {
		t.Skip("zsh is not installed")
	}
	loadLib(t)
	config := filepath.Join(t.TempDir(), "user config")
	if err := os.MkdirAll(config, 0o700); err != nil {
		t.Fatal(err)
	}
	files := map[string]string{
		".zshenv": "export STARTUP_ENV=loaded\nprint -r -- startup-env:$ZDOTDIR:$NO_COLOR\n",
		".zshrc":  "setopt promptsubst\nPROMPT=$'resize-prompt:${COLUMNS}${(l:COLUMNS-24:)}clock\\n> '\nRPROMPT=right-prompt\n",
	}
	for name, content := range files {
		if err := os.WriteFile(filepath.Join(config, name), []byte(content), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	t.Setenv("SHELL", zsh)
	term, err := New(Options{ShellIntegration: true, Env: []string{"ZDOTDIR=" + config, "NO_COLOR=user-preference"}})
	if err != nil {
		t.Fatal(err)
	}
	defer term.Close()
	term.Resize(100, 24)
	wait.Until(t, "initial zsh prompt", func() bool { return strings.Contains(term.Text(), "right-prompt") })
	if got := term.Text(); strings.Count(got, "startup-env:") != 1 || !strings.Contains(got, config+":user-preference") {
		t.Fatalf("user startup/environment not preserved: %q", got)
	}
	term.Send([]byte("echo pending-command"))
	wait.Until(t, "pending input", func() bool { return strings.Contains(term.Text(), "echo pending-command") })
	for _, cols := range []int{40, 120, 60, 100, 40} {
		term.Resize(cols, 24)
		wait.Until(t, fmt.Sprintf("zsh redraw at %d columns", cols), func() bool {
			text := term.Text()
			return strings.Contains(text, fmt.Sprintf("resize-prompt:%d", cols)) && strings.Contains(text, "echo pending-command")
		})
		if got := term.Text(); strings.Count(got, "resize-prompt:") != 1 {
			t.Fatalf("prompt duplicated at %d columns: %q", cols, got)
		}
	}
	for name, want := range files {
		got, err := os.ReadFile(filepath.Join(config, name))
		if err != nil || string(got) != want {
			t.Fatal("shell integration modified user startup files")
		}
	}
	dir := term.shellDir
	term.Close()
	wait.For(t, "zsh exit", term.Done())
	if _, err := os.Stat(dir); !os.IsNotExist(err) {
		t.Fatalf("temporary shell configuration was not removed: %v", err)
	}
}

// A resize clears zsh's prompt, for zsh to draw it anew. It does not when its
// terminal has the size it knows again by the time it looks.
func TestShellIntegrationZshResizeThereAndBack(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("requires a Unix zsh PTY")
	}
	zsh, err := exec.LookPath("zsh")
	if err != nil {
		t.Skip("zsh is not installed")
	}
	loadLib(t)
	config := t.TempDir()
	if err := os.WriteFile(filepath.Join(config, ".zshrc"), []byte("PROMPT='ready> '\nunset HISTFILE\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	t.Setenv("SHELL", zsh)
	for _, test := range []struct {
		name       string
		cols, rows int
	}{{"width", 100, 24}, {"height", 80, 30}, {"both", 100, 30}} {
		t.Run(test.name, func(t *testing.T) {
			term, err := New(Options{ShellIntegration: true, Env: []string{"ZDOTDIR=" + config}})
			if err != nil {
				t.Fatal(err)
			}
			defer term.Close()
			term.Resize(80, 24)
			shown := func() bool { return strings.Contains(term.Text(), "ready>") }
			wait.Until(t, "initial zsh prompt", shown)
			for range 10 {
				term.Resize(test.cols, test.rows)
				term.Resize(80, 24)
				// Not at once: the prompt may go only now.
				time.Sleep(50 * time.Millisecond)
				wait.Until(t, "the prompt at the size it had", func() bool {
					cols, rows := term.Size()
					return cols == 80 && rows == 24 && shown()
				})
			}
		})
	}
}

// A view that bounces back to a size it just had still calls OnResize on the
// main thread and keeps the prompt.
func TestShellIntegrationZshViewResizeThereAndBack(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("requires a Unix zsh PTY")
	}
	zsh, err := exec.LookPath("zsh")
	if err != nil {
		t.Skip("zsh is not installed")
	}
	loadLib(t)
	config := t.TempDir()
	if err := os.WriteFile(filepath.Join(config, ".zshrc"), []byte("PROMPT='ready> '\nunset HISTFILE\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	t.Setenv("SHELL", zsh)
	var inFrame atomic.Bool
	var offMain atomic.Bool
	var sizes [][2]int
	term, err := New(Options{
		ShellIntegration: true,
		Env:              []string{"ZDOTDIR=" + config},
		OnResize: func(cols, rows int) {
			if !inFrame.Load() {
				offMain.Store(true)
			}
			sizes = append(sizes, [2]int{cols, rows})
		},
	})
	if err != nil {
		t.Fatal(err)
	}
	defer term.Close()
	inFrame.Store(true)
	tt := newTester(func() { show(term) }, 600, 400)
	inFrame.Store(false)
	frame := func() {
		inFrame.Store(true)
		tt.Frame()
		inFrame.Store(false)
	}
	origCols, origRows := term.Size()
	shown := func() bool { return strings.Contains(term.Text(), "ready>") }
	wait.Until(t, "initial zsh prompt", func() bool {
		frame()
		return shown()
	})
	sizes = nil
	tt.Resize(800, 400)
	frame()
	widerCols, _ := term.Size()
	if widerCols == origCols {
		t.Fatalf("wider view kept %d columns", origCols)
	}
	tt.Resize(600, 400)
	frame()
	wait.Until(t, "view returned to original size with prompt", func() bool {
		frame()
		cols, rows := term.Size()
		return cols == origCols && rows == origRows && shown()
	})
	if offMain.Load() {
		t.Fatal("OnResize ran off the main thread for a view")
	}
	want := [][2]int{{widerCols, origRows}, {origCols, origRows}}
	if len(sizes) != len(want) || sizes[0] != want[0] || sizes[1] != want[1] {
		t.Fatalf("OnResize saw %v, want %v", sizes, want)
	}
}

func TestShellIntegrationCloseBeforeStart(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("requires zsh")
	}
	zsh, err := exec.LookPath("zsh")
	if err != nil {
		t.Skip("zsh is not installed")
	}
	loadLib(t)
	t.Setenv("SHELL", zsh)
	t.Setenv("HOME", t.TempDir())
	term, err := New(Options{ShellIntegration: true})
	if err != nil {
		t.Fatal(err)
	}
	dir := term.shellDir
	term.Close()
	wait.For(t, "unstarted terminal close", term.Done())
	if dir == "" {
		t.Fatal("zsh integration was not configured")
	}
	if _, err := os.Stat(dir); !os.IsNotExist(err) {
		t.Fatalf("temporary configuration leaked before start: %v", err)
	}
}

func TestShellIntegrationZshReportsDir(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("requires a Unix zsh PTY")
	}
	zsh, err := exec.LookPath("zsh")
	if err != nil {
		t.Skip("zsh is not installed")
	}
	loadLib(t)
	root, err := filepath.EvalSymlinks(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	sub := filepath.Join(root, "odd dir", "中文 %#?")
	if err := os.MkdirAll(sub, 0o700); err != nil {
		t.Fatal(err)
	}
	t.Setenv("SHELL", zsh)
	t.Setenv("HOME", t.TempDir()) // no user configuration that reports it
	changes := make(chan string, 16)
	term, err := New(Options{Dir: root, ShellIntegration: true, OnDirChange: func(dir string) { changes <- dir }})
	if err != nil {
		t.Fatal(err)
	}
	defer func() {
		term.Close()
		wait.For(t, "zsh exit", term.Done()) // it writes its history first
	}()
	term.Resize(100, 24)
	next := func(what string) string {
		select {
		case dir := <-changes:
			return dir
		case <-wait.Context(t).Done():
			t.Fatalf("%s: no directory change (Dir %q): %q", what, term.Dir(), term.Text())
			return ""
		}
	}
	if got := next("the first prompt"); got != root {
		t.Fatalf("the first prompt reported %q, want %q", got, root)
	}
	// Reported on chpwd, while the command after cd still runs. A glob
	// names the directory: a line editor without a UTF-8 locale would
	// mangle typed text.
	term.Send([]byte("cd odd\\ dir/* && read -r\r"))
	if got := next("cd"); got != sub {
		t.Fatalf("cd reported %q, want %q", got, sub)
	}
	if got := term.Dir(); got != sub {
		t.Fatalf("Dir is %q, want %q", got, sub)
	}
	term.Send([]byte("\r"))
	// A subshell, a command substitution and redirected output change
	// nothing; the marker shows they ran.
	term.Send([]byte("(cd /); x=$(cd / && pwd); cd / >/dev/null; cd - >/dev/null; print -r -- done-$x\r"))
	wait.Until(t, "the commands", func() bool { return strings.Contains(term.Text(), "done-/") })
	term.Send([]byte("cd ..\r"))
	if got := next("cd .."); got != filepath.Dir(sub) {
		t.Fatalf("cd .. reported %q, want %q", got, filepath.Dir(sub))
	}
	select {
	case dir := <-changes:
		t.Fatalf("an extra directory change was reported: %q", dir)
	default:
	}
}
