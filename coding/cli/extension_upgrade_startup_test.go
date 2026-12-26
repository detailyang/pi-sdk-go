//go:build linux

package cli

import (
	"bytes"
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"testing"

	"github.com/Pi-in-Go/PiG/internal/testenv"
)

// startupDriftFixture is an agent directory whose extension was written for an older SDK.
func startupDriftFixture(t *testing.T) (home, agentDir, extension string) {
	t.Helper()
	home = t.TempDir()
	agentDir = filepath.Join(home, "agent")
	extension = filepath.Join(agentDir, "extensions", "ask")
	writeOldExtension(t, extension)
	return home, agentDir, extension
}

func runDriftStartup(t *testing.T, binary, home, agentDir string, extraEnv []string, args ...string) (stdout, stderr string, exitCode int) {
	t.Helper()
	testenv.DisableGoTelemetryForChild(t, home)
	cmd := exec.Command(binary, append([]string{"--model", "test-faux/faux-1", "--offline"}, args...)...)
	cmd.Dir = home
	cmd.Env = append(os.Environ(), "HOME="+home, "PIG_HOME="+filepath.Join(home, "pig"), "PI_HOME="+filepath.Join(home, "pi"), "PIG_CODING_AGENT_DIR="+agentDir, "PI_CODING_AGENT_DIR="+agentDir, "PIG_TEST_FAUX=1", "PIG_TEST_FAUX_SCENARIO=parity-basic")
	cmd.Env = append(cmd.Env, extraEnv...)
	var out, errOut bytes.Buffer
	cmd.Stdout, cmd.Stderr = &out, &errOut
	err := cmd.Run()
	if exitErr, ok := errors.AsType[*exec.ExitError](err); ok {
		exitCode = exitErr.ExitCode()
	} else if err != nil {
		t.Fatal(err)
	}
	return out.String(), errOut.String(), exitCode
}
