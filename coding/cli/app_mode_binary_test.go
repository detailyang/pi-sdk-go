package cli

import (
	"bytes"
	"context"
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"testing"

	"github.com/Pi-in-Go/PiG/internal/testbudget"
	"github.com/Pi-in-Go/PiG/internal/testenv"
)

// runPigForModeTest runs the pig binary with the faux provider and returns its
// stdout, stderr, and exit code. stdin and stdout are the given files; a nil
// stdout captures into a pipe. A nil stdin is the null device.
func runPigForModeTest(t *testing.T, bin string, stdin, stdout *os.File, args ...string) (string, string, int) {
	t.Helper()
	return runPigForModeTestIn(t, bin, t.TempDir(), stdin, stdout, args...)
}

// runPigForModeTestIn is runPigForModeTest with the agent directory, which
// holds the run's session files, chosen by the caller. Runs sharing an agent
// directory also share a working directory, so --continue finds the session.
func runPigForModeTestIn(t *testing.T, bin, agentDir string, stdin, stdout *os.File, args ...string) (string, string, int) {
	t.Helper()
	ctx, cancel := context.WithTimeout(context.Background(), testbudget.Wait(t))
	defer cancel()
	cmd := modePigCommand(ctx, t, bin, agentDir, args...)
	// A nil *os.File stored in cmd.Stdin is not a nil interface: Windows rejects its invalid handle, where a nil interface gets the null device.
	if stdin != nil {
		cmd.Stdin = stdin
	}
	var outBuf, errBuf bytes.Buffer
	if stdout != nil {
		cmd.Stdout = stdout
	} else {
		cmd.Stdout = &outBuf
	}
	cmd.Stderr = &errBuf
	err := testenv.Run(t, cmd)
	if ctx.Err() != nil {
		t.Fatalf("pig %v did not exit (interactive mode waiting for keys?)\nstdout: %q\nstderr: %s", args, outBuf.String(), errBuf.String())
	}
	code := 0
	if exitErr, ok := errors.AsType[*exec.ExitError](err); ok {
		code = exitErr.ExitCode()
	} else if err != nil {
		t.Fatalf("run pig: %v", err)
	}
	return outBuf.String(), errBuf.String(), code
}

// modePigCommand builds the pig command that runPigForModeTestIn runs: the
// faux provider, a private PIG_HOME, and the agent directory's work
// directory as the working directory.
func modePigCommand(ctx context.Context, t *testing.T, bin, agentDir string, args ...string) *exec.Cmd {
	t.Helper()
	workDir := filepath.Join(agentDir, "work")
	if err := os.MkdirAll(workDir, 0o700); err != nil {
		t.Fatal(err)
	}
	cmd := exec.CommandContext(ctx, bin, append([]string{"--model", "test-faux/faux-1", "--no-extensions"}, args...)...)
	cmd.Dir = workDir
	cmd.Env = append(os.Environ(),
		"PIG_HOME="+t.TempDir(),
		"PIG_CODING_AGENT_DIR="+agentDir,
		"PIG_TEST_FAUX=1",
		"PIG_TEST_FAUX_SCENARIO=parity-basic",
	)
	return cmd
}
