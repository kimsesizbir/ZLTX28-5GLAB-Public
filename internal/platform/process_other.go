//go:build !linux

package platform

import (
	"os"
	"os/exec"
)

func configureDetached(_ *exec.Cmd, _ bool) {}

// SetNoFileLimit is a no-op on non-Linux platforms.
func SetNoFileLimit(_ uint64) error {
	return nil
}

func startWithNoFileLimit(cmd *exec.Cmd, _ uint64) error {
	return cmd.Start()
}

func terminatePID(pid int) error {
	p, err := os.FindProcess(pid)
	if err != nil {
		return err
	}
	return p.Kill()
}

func forceKillPID(pid int) error {
	return terminatePID(pid)
}

func isPIDAliveOS(pid int) bool {
	return pid == os.Getpid()
}
