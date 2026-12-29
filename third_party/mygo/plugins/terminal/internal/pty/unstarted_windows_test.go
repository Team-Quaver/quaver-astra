package pty

import (
	"fmt"
	"os"
	"os/exec"
	"strings"
	"syscall"
	"testing"
	"time"
	"unsafe"

	"github.com/egoist/mygo/internal/wait"
)

const createSuspended = 4

const halfwayShell = "PTY_TEST_HALFWAY_SHELL"

// TestHalfwayShell stands in for a shell that is closed as it starts a program:
// one made, and not yet let run. It starts another that does run.
func TestHalfwayShell(t *testing.T) {
	switch os.Getenv(halfwayShell) {
	case "":
		t.Skip("run by TestStoppedShellLeavesNothing")
	case "program":
		time.Sleep(time.Minute)
	}
	for _, flags := range []uint32{createSuspended, 0} {
		program := exec.Command(os.Args[0], "-test.run=^TestHalfwayShell$")
		program.Env = append(os.Environ(), halfwayShell+"=program")
		program.SysProcAttr = &syscall.SysProcAttr{CreationFlags: flags}
		if err := program.Start(); err != nil {
			t.Fatal(err)
		}
	}
	fmt.Println("both are made")
	time.Sleep(time.Minute)
}

// A shell stopped while it starts a program leaves neither that nor its
// console.
func TestStoppedShellLeavesNothing(t *testing.T) {
	self, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	p, err := Start(Options{Path: self, Args: []string{self, "-test.run=^TestHalfwayShell$"}, Env: append(os.Environ(), halfwayShell+"=shell")})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		p.Kill()
		p.Close()
	})
	console := consoleProcess(syscall.Handle(p.console))
	if console == 0 {
		t.Fatal("the console's process is not known")
	}
	defer syscall.CloseHandle(console)
	var said strings.Builder
	buf := make([]byte, 4096)
	for !strings.Contains(said.String(), "both are made") {
		n, err := p.Read(buf)
		if err != nil {
			t.Fatalf("%v: %q", err, said.String())
		}
		said.Write(buf[:n])
	}
	go func() {
		for {
			if _, err := p.Read(buf); err != nil {
				return
			}
		}
	}()
	programs := family(uint32(p.pid))
	if len(programs) < 3 {
		t.Fatalf("the shell has %d programs", len(programs)-1)
	}
	p.Close()
	select {
	case <-p.Exited():
	case <-time.After(2 * time.Second):
		p.Kill()
	}
	wait.Until(t, "the shell's programs and console to end", func() bool {
		event, _ := syscall.WaitForSingleObject(console, 0)
		return len(family(uint32(p.pid))) == 1 && event == syscall.WAIT_OBJECT_0
	})
}

// endUnstarted leaves a suspended program alone while its parent still runs,
// as when that parent is mid-CreateProcess.
func TestEndUnstartedKeepsLiveParentChild(t *testing.T) {
	if unsafe.Sizeof(uintptr(0)) != 8 {
		t.Skip("64-bit Windows only")
	}
	self, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	cmd := exec.Command(self, "-test.run=^TestHalfwayShell$")
	cmd.Env = append(os.Environ(), halfwayShell+"=program")
	cmd.SysProcAttr = &syscall.SysProcAttr{CreationFlags: createSuspended}
	if err := cmd.Start(); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		_ = cmd.Process.Kill()
		_ = cmd.Wait()
	})
	endUnstarted(map[uint32]bool{uint32(os.Getpid()): true})
	h, err := syscall.OpenProcess(syscall.SYNCHRONIZE, false, uint32(cmd.Process.Pid))
	if err != nil {
		t.Fatalf("suspended child was ended while its parent still ran: %v", err)
	}
	defer syscall.CloseHandle(h)
	if event, _ := syscall.WaitForSingleObject(h, 0); event == syscall.WAIT_OBJECT_0 {
		t.Fatal("suspended child was ended while its parent still ran")
	}
}
