//go:build (darwin && !ios) || (linux && !android && (amd64 || arm64 || loong64)) || (windows && (amd64 || arm64))

package platform

import (
	"os/exec"
	"path/filepath"
	"syscall"
)

// Start runs path directly. The backend can place the child in its own
// scope before Wait reaps it and the system can reuse its process ID.
func (o LaunchOptions) Start(path string, attr *syscall.SysProcAttr, started func(int)) error {
	abs, err := filepath.Abs(path)
	if err != nil {
		return err
	}
	cmd := exec.Command(abs, o.Args...)
	cmd.Env, cmd.Dir, cmd.SysProcAttr = o.Env, o.Dir, attr
	if err := cmd.Start(); err != nil {
		return err
	}
	if started != nil {
		started(cmd.Process.Pid)
	}
	go cmd.Wait()
	return nil
}
