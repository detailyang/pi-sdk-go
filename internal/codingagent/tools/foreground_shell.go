// SPDX-License-Identifier: MIT

package tools

import (
	"context"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"strings"
	"time"

	"github.com/Pi-in-Go/PiG/internal/crash"
	"github.com/Pi-in-Go/PiG/internal/nodespawn"
	"github.com/Pi-in-Go/PiG/internal/sessionenv"
)

// pig additive (D672): Pi's bash tool reads a pipe and kills the whole process group on a timeout. This runner serves the opt-in tools of coding/oppi.

const (
	// foregroundKillGrace is the time a timed out command has between SIGINT and SIGKILL.
	foregroundKillGrace = 2 * time.Second // pig additive (D672): oppi's KILL_GRACE_MS.
	// foregroundProgressInterval is how often a running command's new output is reported.
	foregroundProgressInterval = 500 * time.Millisecond // pig additive (D672): the output goes to a file, which has to be polled.
)

// ForegroundShell describes one command whose output goes to a file, so that a background job it leaves behind can go on writing: nothing reads a
// pipe that could fill up or break.
type ForegroundShell struct {
	Command, CWD string
	// ShellPath selects the shell, as the shellPath setting does.
	ShellPath string
	// BinDir is prepended to PATH.
	BinDir string
	// OutputDir holds the output file; empty is the temporary directory of the system.
	OutputDir string
	Timeout   time.Duration
	// Progress, if set, is called from time to time while the command runs and its output grew. It must not keep the file.
	Progress func(output *os.File, size int64)
}

// ForegroundResult is a finished command. The caller closes Output and removes it when nobody needs the full output.
type ForegroundResult struct {
	Output            *os.File
	ExitCode          int
	TimedOut, Aborted bool
	Elapsed           time.Duration
}

// Run runs the command until its shell exits. A timeout stops the foreground part only: a job started with `&` keeps running where the platform can
// tell it apart (Linux), and one that left the process group keeps running on every Unix. The end of ctx kills the whole group.
func (s ForegroundShell) Run(ctx context.Context) (result ForegroundResult, err error) {
	if s.CWD, err = toolCWD(ctx, s.CWD); err != nil {
		return result, err
	}
	if _, err := os.Stat(s.CWD); err != nil {
		return result, fmt.Errorf("Working directory does not exist: %s", s.CWD)
	}
	if ctx.Err() != nil {
		return result, errBashAborted
	}
	shell, err := GetShellConfig(s.ShellPath)
	if err != nil {
		return result, err
	}
	env := sessionEnvironment(ctx, true, s.BinDir)
	args := append([]string{}, shell.Args...)
	var stdin *os.File
	switch shell.CommandTransport {
	case "stdin":
		if stdin, err = commandFile(s.Command); err != nil {
			return result, err
		}
		defer func() { _ = os.Remove(stdin.Name()) }()
	case "env":
		env = append(env, ShellCommandEnvVar+"="+s.Command)
	default:
		args = append(args, s.Command)
	}
	if s.OutputDir != "" {
		if err := os.MkdirAll(s.OutputDir, 0o700); err != nil {
			return result, err
		}
	}
	output, err := os.CreateTemp(s.OutputDir, "pi-bash-*.log")
	if err != nil {
		return result, err
	}
	defer func() {
		if err != nil {
			_ = output.Close()
			_ = os.Remove(output.Name())
		}
	}()
	// Appending keeps the writers of stdout and stderr from overwriting each other when one of them opened /dev/stderr again.
	sink, err := os.OpenFile(output.Name(), os.O_WRONLY|os.O_APPEND, 0o600)
	if err != nil {
		return result, err
	}
	//nolint:gosec // G204: the command the model proposes, as in LocalShellOperations.Exec.
	//portlint:allow ctxmapping the loop below kills the process group when ctx ends
	cmd := exec.Command(shell.Shell, args...)
	cmd.Dir, cmd.Stdout, cmd.Stderr = s.CWD, sink, sink
	if stdin != nil {
		cmd.Stdin = stdin
	}
	nodespawn.SetEnv(cmd, env)
	setProcessGroup(cmd)
	nodespawn.HideWindow(cmd, nodespawn.Ignore, nodespawn.Pipe, nodespawn.Pipe)
	nodespawn.SetProgram(cmd)
	nodespawn.SetCommandLine(cmd)
	// Start closes the child's files.
	if err := startTrackedShell(cmd, sessionenv.From(ctx)); err != nil {
		return result, &shellSpawnError{path: shell.Shell, cause: err}
	}
	started := time.Now()
	defer releaseProcessGroup(cmd.Process)
	defer UntrackDetachedChild(cmd.Process)

	waited := make(chan error, 1)
	go func() { //portlint:allow golifetime it ends with the shell, which the loop below kills on a timeout and when ctx ends
		defer crash.Recover()
		waited <- cmd.Wait()
	}()
	deadline := time.NewTimer(s.Timeout)
	defer deadline.Stop()
	var progress <-chan time.Time
	if s.Progress != nil {
		ticker := time.NewTicker(foregroundProgressInterval)
		defer ticker.Stop()
		progress = ticker.C
	}
	var grace <-chan time.Time
	var reported int64
	done, running := ctx.Done(), true
	for running {
		select {
		case err := <-waited:
			if _, ok := errors.AsType[*exec.ExitError](err); err != nil && !ok {
				return result, err
			}
			running = false
		case <-done:
			done, result.Aborted = nil, true
			_ = killProcessGroup(cmd.Process)
		case <-deadline.C:
			result.TimedOut = true
			interruptForeground(cmd.Process)
			timer := time.NewTimer(foregroundKillGrace)
			defer timer.Stop()
			grace = timer.C
		case <-grace:
			killForeground(cmd.Process)
		case <-progress:
			if info, err := output.Stat(); err == nil && info.Size() != reported {
				reported = info.Size()
				s.Progress(output, reported)
			}
		}
	}
	if result.TimedOut && !result.Aborted {
		// The shell can end before the commands it ran.
		killForeground(cmd.Process)
	}
	result.Output, result.ExitCode, result.Elapsed = output, shellExitCode(cmd.ProcessState), time.Since(started)
	return result, nil
}

// commandFile holds command for a shell that reads it from its standard input.
func commandFile(command string) (*os.File, error) {
	file, err := os.CreateTemp("", "pi-bash-*.sh")
	if err != nil {
		return nil, err
	}
	if _, err = strings.NewReader(command).WriteTo(file); err == nil {
		_, err = file.Seek(0, 0)
	}
	if err != nil {
		_ = file.Close()
		_ = os.Remove(file.Name())
		return nil, err
	}
	return file, nil
}
