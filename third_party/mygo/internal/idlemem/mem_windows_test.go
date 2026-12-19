package main

import (
	"os"
	"os/exec"
	"slices"
	"syscall"
	"testing"
)

// TestReusedParentID checks that a process whose parent exited is not
// taken for a child of the app that got the parent's ID, nor are those it
// started: stop would end them.
func TestReusedParentID(t *testing.T) {
	const app, browser, renderer, stranger, strangers = 100, 104, 108, 40, 44
	at := map[int]int64{stranger: 1, strangers: 2, app: 10, browser: 11, renderer: 12}
	children := map[int][]int{
		app:      {stranger, browser},
		browser:  {renderer},
		stranger: {strangers},
	}
	got := startedBy(app, children, func(pid int) (int64, bool) {
		t, ok := at[pid]
		return t, ok
	})
	if want := []int{browser, renderer}; !slices.Equal(got, want) {
		t.Errorf("the app's processes are %v, want %v", got, want)
	}
}

// TestDescendants checks that a process this one started is among its
// descendants, and that once it exited, when it started can still be read
// while a handle on it is open, as stop needs for the app it ended.
func TestDescendants(t *testing.T) {
	cmd := exec.Command("cmd", "/c", "pause")
	stdin, err := cmd.StdinPipe() // which pause waits on
	if err != nil {
		t.Fatal(err)
	}
	defer stdin.Close()
	if err := cmd.Start(); err != nil {
		t.Fatal(err)
	}
	pid := cmd.Process.Pid
	found := descendants(os.Getpid())
	h, err := syscall.OpenProcess(syscall.SYNCHRONIZE, false, uint32(pid))
	cmd.Process.Kill()
	cmd.Wait()
	if err != nil {
		t.Fatal(err)
	}
	defer syscall.CloseHandle(h)
	if !slices.Contains(found, pid) {
		t.Errorf("the test's processes are %v, without %d, which it started", found, pid)
	}
	if _, ok := started(pid); !ok {
		t.Error("when a process held by a handle started cannot be read once it exited")
	}
}
