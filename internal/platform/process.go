package platform

import (
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"time"
)

// StartDetachedProcess starts a background child process detached from stdin and
// optionally detached from SIGHUP (Setsid on Linux), with optional log redirection,
// custom environment, and RLIMIT_NOFILE. It reaps the child asynchronously so no
// zombie processes accumulate.
func StartDetachedProcess(name string, args []string, opts StartOptions) (int, error) {
	cmd := exec.Command(name, args...)
	if opts.Dir != "" {
		cmd.Dir = opts.Dir
	}
	if opts.ReplaceEnv {
		if opts.Env == nil {
			cmd.Env = []string{}
		} else {
			cmd.Env = append([]string(nil), opts.Env...)
		}
	} else if len(opts.Env) > 0 {
		cmd.Env = append(os.Environ(), opts.Env...)
	}

	var closers []*os.File
	defer func() {
		for _, f := range closers {
			_ = f.Close()
		}
	}()

	devNull, err := os.OpenFile(os.DevNull, os.O_RDWR, 0)
	if err != nil {
		return 0, fmt.Errorf("platform: open %s: %w", os.DevNull, err)
	}
	closers = append(closers, devNull)
	cmd.Stdin = devNull

	openOut := func(path string) (*os.File, error) {
		if path == "" {
			return devNull, nil
		}
		if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
			return nil, err
		}
		flags := os.O_CREATE | os.O_WRONLY
		if opts.AppendOutput {
			flags |= os.O_APPEND
		} else {
			flags |= os.O_TRUNC
		}
		f, err := os.OpenFile(path, flags, 0o644)
		if err != nil {
			return nil, err
		}
		closers = append(closers, f)
		return f, nil
	}

	outFile, err := openOut(opts.StdoutPath)
	if err != nil {
		return 0, fmt.Errorf("platform: open stdout %s: %w", opts.StdoutPath, err)
	}
	cmd.Stdout = outFile

	if opts.StderrPath == opts.StdoutPath {
		cmd.Stderr = outFile
	} else {
		errFile, err := openOut(opts.StderrPath)
		if err != nil {
			return 0, fmt.Errorf("platform: open stderr %s: %w", opts.StderrPath, err)
		}
		cmd.Stderr = errFile
	}

	configureDetached(cmd, opts.IgnoreHUP)

	if err := startWithNoFileLimit(cmd, opts.NoFileLimit); err != nil {
		return 0, fmt.Errorf("platform: start %s: %w", name, err)
	}

	pid := cmd.Process.Pid
	// Reap child asynchronously to prevent zombie processes.
	go func() {
		_ = cmd.Wait()
	}()
	return pid, nil
}

// KillByMatch sends SIGTERM to all processes matching substrings in order (excluding self).
// Returns the number of processes signaled.
func KillByMatch(proc *ProcFS, substrings ...string) (int, error) {
	if proc == nil {
		proc = DefaultProcFS()
	}
	pids, err := proc.FindPIDsBySubstrings(substrings...)
	if err != nil {
		return 0, err
	}
	self := os.Getpid()
	killed := 0
	for _, pid := range pids {
		if pid == self {
			continue
		}
		if err := terminatePID(pid); err == nil {
			killed++
		}
	}
	return killed, nil
}

// KillByMatchForce sends SIGTERM to matching processes, waits up to grace, and
// sends SIGKILL to any stragglers.
func KillByMatchForce(proc *ProcFS, grace time.Duration, substrings ...string) (int, error) {
	if proc == nil {
		proc = DefaultProcFS()
	}
	pids, err := proc.FindPIDsBySubstrings(substrings...)
	if err != nil {
		return 0, err
	}
	self := os.Getpid()
	var targets []int
	for _, pid := range pids {
		if pid == self {
			continue
		}
		if err := terminatePID(pid); err == nil {
			targets = append(targets, pid)
		}
	}
	if len(targets) == 0 || grace <= 0 {
		return len(targets), nil
	}
	deadline := time.Now().Add(grace)
	for time.Now().Before(deadline) {
		anyAlive := false
		for _, pid := range targets {
			if IsPIDAlive(pid) {
				anyAlive = true
				break
			}
		}
		if !anyAlive {
			return len(targets), nil
		}
		time.Sleep(50 * time.Millisecond)
	}
	for _, pid := range targets {
		if IsPIDAlive(pid) {
			_ = forceKillPID(pid)
		}
	}
	return len(targets), nil
}

// IsPIDAlive reports whether a process with the given PID currently exists.
func IsPIDAlive(pid int) bool {
	if pid <= 0 {
		return false
	}
	return isPIDAliveOS(pid)
}
