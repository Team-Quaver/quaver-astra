//go:build (darwin && !ios) || (linux && !android)

package pty

import (
	"io"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"syscall"
	"testing"
	"time"

	"github.com/egoist/mygo/internal/wait"
)

// job starts a shell with job control, has it run line, which writes a
// process ID to $OUT, and returns the shell and that ID.
func job(t *testing.T, line string) (*PTY, int) {
	t.Helper()
	file := filepath.Join(t.TempDir(), "pid")
	p, err := Start(Options{Path: "/bin/bash", Args: []string{"bash", "--norc", "--noprofile", "-i"},
		Env: []string{"TERM=dumb", "PATH=/bin:/usr/bin", "OUT=" + file, "HISTFILE="}})
	if err != nil {
		t.Skip(err)
	}
	go io.Copy(io.Discard, p)
	if _, err := p.Write([]byte(line + "\r")); err != nil {
		t.Fatal(err)
	}
	pid := 0
	wait.Until(t, "the job to start", func() bool {
		data, _ := os.ReadFile(file)
		pid, _ = strconv.Atoi(strings.TrimSpace(string(data)))
		return pid != 0 && strings.HasSuffix(string(data), "\n")
	})
	t.Cleanup(func() {
		p.Close()
		p.Kill()
		syscall.Kill(-pid, syscall.SIGKILL)
		syscall.Kill(pid, syscall.SIGKILL)
	})
	return p, pid
}

// hangUp closes the terminal, waits for what a hangup ends, and kills the rest.
func hangUp(p *PTY) {
	p.Close()
	select {
	case <-p.Ended():
	case <-time.After(200 * time.Millisecond):
		p.Kill()
	}
}

func alive(pid int) bool { return syscall.Kill(pid, 0) == nil }

// What belongs to the terminal ends with it, also what a hangup does not end
// and what the shell gave a process group of its own.
func TestCloseEndsJobs(t *testing.T) {
	for name, line := range map[string]string{
		"foreground":        `sh -c 'trap "" HUP; echo $$ >$OUT; sleep 30; :'`,
		"shell's own group": `set +m; sh -c 'trap "" HUP; echo $$ >$OUT; sleep 30; :' &`,
		"background":        `sh -c 'trap "" HUP; echo $$ >$OUT; sleep 30; :' &`,
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			p, pid := job(t, line)
			hangUp(p)
			wait.Until(t, "the job to exit", func() bool { return !alive(pid) })
		})
	}
}

// Calling Close more than once (including concurrently with Ended) keeps the
// foreground group recorded on the first Close.
func TestDoubleCloseKeepsForegroundJob(t *testing.T) {
	t.Parallel()
	p, pid := job(t, `sh -c 'trap "" HUP; echo $$ >$OUT; sleep 30; :'`)
	p.Close()
	ended := p.Ended()
	p.Close()
	if len(p.savedJobs()) == 0 {
		t.Fatal("second Close cleared recorded jobs")
	}
	p.Kill()
	wait.Until(t, "the job to exit", func() bool { return !alive(pid) })
	wait.For(t, "Ended to close", ended)
}

// What the user took off the terminal goes on without it.
func TestCloseLeavesDetachedJobs(t *testing.T) {
	for name, line := range map[string]string{
		"nohup":  `nohup sh -c 'echo $$ >$OUT; exec sleep 30' >/dev/null 2>&1 &`,
		"disown": `sh -c 'exec sleep 30' & pid=$! ; disown $pid; echo $pid >$OUT`,
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			p, pid := job(t, line)
			p.Close()
			wait.For(t, "the shell to exit", p.Ended())
			if jobs := p.savedJobs(); len(jobs) != 0 {
				t.Fatalf("detached job recorded as terminal job: %v", jobs)
			}
			p.Kill()
			time.Sleep(100 * time.Millisecond)
			if !alive(pid) {
				t.Fatal("the job ended with the terminal")
			}
		})
	}
}
