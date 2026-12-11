package platform

import (
	"bytes"
	"context"
	"fmt"
	"os"
	"os/exec"
)

// StartOptions configures detached process execution.
type StartOptions struct {
	// Dir sets the working directory of the child process.
	Dir string
	// Env specifies additional environment variables ("KEY=VALUE"), or the full
	// environment when ReplaceEnv is true.
	Env []string
	// ReplaceEnv uses Env exclusively instead of appending to os.Environ().
	ReplaceEnv bool
	// StdoutPath optionally redirects stdout to a file (otherwise os.DevNull).
	StdoutPath string
	// StderrPath optionally redirects stderr to a file (otherwise os.DevNull).
	// If equal to StdoutPath, both share the same open file descriptor.
	StderrPath string
	// AppendOutput opens StdoutPath/StderrPath in append mode instead of truncating.
	AppendOutput bool
	// NoFileLimit, when > 0, raises/sets RLIMIT_NOFILE for the child on Linux
	// (e.g. 32768 for xray.bin).
	NoFileLimit uint64
	// IgnoreHUP detaches the child into a new session (Setsid on Linux) so SIGHUP
	// on the parent terminal does not kill it.
	IgnoreHUP bool
}

// CmdRunner abstracts external command execution so firewall, xray, and modem
// packages can be unit-tested cleanly on both Windows and Linux.
type CmdRunner interface {
	// Run executes name with args and returns any error.
	Run(ctx context.Context, name string, args ...string) error
	// Output executes name with args and returns stdout bytes.
	Output(ctx context.Context, name string, args ...string) ([]byte, error)
	// CombinedOutput executes name with args and returns combined stdout+stderr bytes.
	CombinedOutput(ctx context.Context, name string, args ...string) ([]byte, error)
	// RunWithInput executes name with stdin bytes and optional custom env, returning stdout bytes.
	// When replaceEnv is true, only env is passed (equivalent to `env -i`).
	RunWithInput(ctx context.Context, stdin []byte, env []string, replaceEnv bool, name string, args ...string) ([]byte, error)
	// StartDetached spawns a background child process and returns its PID without waiting.
	StartDetached(name string, args []string, opts StartOptions) (int, error)
}

// OSRunner is the production CmdRunner backed by os/exec.
type OSRunner struct{}

// NewOSRunner creates a new production OSRunner.
func NewOSRunner() *OSRunner {
	return &OSRunner{}
}

func (r *OSRunner) Run(ctx context.Context, name string, args ...string) error {
	cmd := exec.CommandContext(ctx, name, args...)
	if err := cmd.Run(); err != nil {
		return fmt.Errorf("platform: run %s: %w", name, err)
	}
	return nil
}

func (r *OSRunner) Output(ctx context.Context, name string, args ...string) ([]byte, error) {
	cmd := exec.CommandContext(ctx, name, args...)
	out, err := cmd.Output()
	if err != nil {
		return out, fmt.Errorf("platform: output %s: %w", name, err)
	}
	return out, nil
}

func (r *OSRunner) CombinedOutput(ctx context.Context, name string, args ...string) ([]byte, error) {
	cmd := exec.CommandContext(ctx, name, args...)
	out, err := cmd.CombinedOutput()
	if err != nil {
		return out, fmt.Errorf("platform: combined output %s: %w", name, err)
	}
	return out, nil
}

func (r *OSRunner) RunWithInput(ctx context.Context, stdin []byte, env []string, replaceEnv bool, name string, args ...string) ([]byte, error) {
	cmd := exec.CommandContext(ctx, name, args...)
	if len(stdin) > 0 {
		cmd.Stdin = bytes.NewReader(stdin)
	}
	if replaceEnv {
		if env == nil {
			cmd.Env = []string{}
		} else {
			cmd.Env = append([]string(nil), env...)
		}
	} else if len(env) > 0 {
		cmd.Env = append(os.Environ(), env...)
	}
	var stdout, stderr bytes.Buffer
	cmd.Stdout = &stdout
	cmd.Stderr = &stderr
	if err := cmd.Run(); err != nil {
		return stdout.Bytes(), fmt.Errorf("platform: run with input %s: %w (stderr: %s)", name, err, bytes.TrimSpace(stderr.Bytes()))
	}
	return stdout.Bytes(), nil
}

func (r *OSRunner) StartDetached(name string, args []string, opts StartOptions) (int, error) {
	return StartDetachedProcess(name, args, opts)
}
