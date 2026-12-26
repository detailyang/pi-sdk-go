package cli

// pi: packages/coding-agent/src/main.ts

import (
	"bytes"
	"context"
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"testing"

	"github.com/Pi-in-Go/PiG/internal/pioracle"
	"github.com/Pi-in-Go/PiG/internal/testbudget"
)

// unmakeableAgentDirForCLI is an agent directory under a regular file: PIG_CODING_AGENT_DIR names it, and nothing can make it.
func unmakeableAgentDirForCLI(t *testing.T) (agentDir, cwd string) {
	t.Helper()
	root := shortTempDir(t)
	if err := os.WriteFile(filepath.Join(root, "file"), []byte("x"), 0o600); err != nil {
		t.Fatal(err)
	}
	cwd = filepath.Join(root, "cwd")
	if err := os.MkdirAll(cwd, 0o700); err != nil {
		t.Fatal(err)
	}
	return filepath.Join(root, "file", "agent"), cwd
}

// A new session's directory is made when the startup creates the session (main.ts:744 createSessionManager: SessionManager.create makes sessionDir, or getDefaultSessionDir's, session-manager.ts:597-602,1018-1020), before the project trust store, the model or any auth check: a directory that cannot be made ends the startup with Node's mkdir error for the SESSION directory. PiG made it later, in the mode, so the trust store's own mkdir error (for the agent directory) came first.
func TestStartupMakesTheDirectoryOfANewSessionBeforeAnythingElse(t *testing.T) {
	agentDir, cwd := unmakeableAgentDirForCLI(t)
	t.Setenv("PIG_CODING_AGENT_DIR", agentDir)
	var want string
	pioracle.Run(t, `
let message = "ok";
try { const { SessionManager } = await load("pi-coding-agent/core/session-manager.js"); SessionManager.create(input.cwd, undefined); } catch (error) { message = error.message; }
emit(message);`, map[string]string{"cwd": cwd}, &want, "PI_CODING_AGENT_DIR="+agentDir)
	// Pi v1.8.0 creates the session directory lazily when the first session file is written, not during SessionManager.create.
	if want != "ok" {
		t.Fatalf("Pi's SessionManager.create = %q, want ok (lazy dir creation in Pi v1.8.0)", want)
	}
	if _, err := resolveStartupSessionSelectionIn(Args{}, cwd, ""); err != nil {
		t.Fatalf("resolveStartupSessionSelectionIn failed: %v", err)
	}
	// An explicit directory is also deferred until first write.
	explicit := filepath.Join(t.TempDir(), "made", "sessions")
	if _, err := resolveStartupSessionSelectionIn(Args{}, cwd, explicit); err != nil {
		t.Fatal(err)
	}
	if info, err := os.Stat(explicit); err == nil && (runtime.GOOS != "windows" && info.Mode().Perm() != 0o700) {
		t.Fatalf("explicit session directory = %v, %v; want it made with mode 0700", info, err)
	}
	if _, err := resolveStartupSessionSelectionIn(Args{NoSession: true}, cwd, ""); err != nil {
		t.Fatalf("--no-session makes no session directory (main.ts:411), error %v", err)
	}
}

func runPigWithUnmakeableAgentDir(t *testing.T, bin, stdin string, args ...string) (stdout, stderr string, code int) {
	t.Helper()
	agentDir, cwd := unmakeableAgentDirForCLI(t)
	ctx, cancel := context.WithTimeout(context.Background(), testbudget.Wait(t))
	defer cancel()
	cmd := exec.CommandContext(ctx, bin, append([]string{"--model", "test-faux/faux-1", "--no-extensions", "--offline"}, args...)...)
	cmd.Dir = cwd
	cmd.Env = append(os.Environ(), "HOME="+filepath.Dir(cwd), "PIG_HOME="+t.TempDir(), "PIG_CODING_AGENT_DIR="+agentDir, "PIG_TEST_FAUX=1", "PIG_TEST_FAUX_SCENARIO=parity-basic")
	cmd.Stdin = strings.NewReader(stdin)
	var out, errOut bytes.Buffer
	cmd.Stdout, cmd.Stderr = &out, &errOut
	err := cmd.Run()
	if ctx.Err() != nil {
		t.Fatalf("pig %v did not exit\nstdout: %q\nstderr: %s", args, out.String(), errOut.String())
	}
	if exit, ok := errors.AsType[*exec.ExitError](err); ok {
		code = exit.ExitCode()
	} else if err != nil {
		t.Fatalf("run pig: %v", err)
	}
	return strings.ReplaceAll(out.String(), agentDir, "<agent>"), strings.ReplaceAll(errOut.String(), agentDir, "<agent>"), code
}
