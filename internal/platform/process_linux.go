//go:build linux

package platform

import (
	"os/exec"
	"sync"
	"syscall"
)

var rlimitMu sync.Mutex

func configureDetached(cmd *exec.Cmd, ignoreHUP bool) {
	if ignoreHUP {
		cmd.SysProcAttr = &syscall.SysProcAttr{
			Setsid: true,
		}
	}
}

// SetNoFileLimit sets RLIMIT_NOFILE for the current process on Linux.
func SetNoFileLimit(limit uint64) error {
	var cur syscall.Rlimit
	if err := syscall.Getrlimit(syscall.RLIMIT_NOFILE, &cur); err != nil {
		return err
	}
	maxVal := cur.Max
	if limit > maxVal {
		maxVal = limit
	}
	return syscall.Setrlimit(syscall.RLIMIT_NOFILE, &syscall.Rlimit{
		Cur: limit,
		Max: maxVal,
	})
}

func startWithNoFileLimit(cmd *exec.Cmd, limit uint64) error {
	if limit == 0 {
		return cmd.Start()
	}
	rlimitMu.Lock()
	defer rlimitMu.Unlock()

	var old syscall.Rlimit
	haveOld := syscall.Getrlimit(syscall.RLIMIT_NOFILE, &old) == nil
	changed := false
	if haveOld {
		maxVal := old.Max
		if limit > maxVal {
			maxVal = limit
		}
		if syscall.Setrlimit(syscall.RLIMIT_NOFILE, &syscall.Rlimit{Cur: limit, Max: maxVal}) == nil {
			changed = true
		}
	}
	err := cmd.Start()
	if changed {
		_ = syscall.Setrlimit(syscall.RLIMIT_NOFILE, &old)
	}
	return err
}

func terminatePID(pid int) error {
	return syscall.Kill(pid, syscall.SIGTERM)
}

func forceKillPID(pid int) error {
	return syscall.Kill(pid, syscall.SIGKILL)
}

func isPIDAliveOS(pid int) bool {
	return syscall.Kill(pid, 0) == nil
}
