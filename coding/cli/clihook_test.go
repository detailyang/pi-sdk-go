package cli

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"testing"

	"github.com/Pi-in-Go/PiG/agent"
	"github.com/Pi-in-Go/PiG/ai"
	"github.com/Pi-in-Go/PiG/coding/extension"
	"github.com/Pi-in-Go/PiG/extensions/sdk/clihook"
)

// clihookChildEnv makes the test binary a program that links a fused member's CLI hook and runs the command line through Main: the value names the hook.
const clihookChildEnv = "PIG_TEST_CLIHOOK_CHILD"

// clihookExitEnv is the status the child's hook returns when it serves the invocation, and the one its extension records after a print run.
const clihookExitEnv = "PIG_TEST_CLIHOOK_EXIT"

// clihookRetryEnv is "max,base,cap" for the retry policy the child's hook asks for.
const clihookRetryEnv = "PIG_TEST_CLIHOOK_RETRY"

// clihookRewritten is the command line the "rewrite" hook hands PiG whatever it was given.
var clihookRewritten = []string{"--offline", "--no-session", "--model", "test-faux/faux-1", "-p", "reply with exactly: rewritten"}

// clihookMember is the extension of a fused member that owns a print run's output: it prints the answer on clihook.Stdout, or the words of the failure on stderr, and records the status.
func clihookMember(api extension.API) error {
	api.OnAgentEnd(func(_ context.Context, evt extension.AgentEndEvent) error {
		var last *agent.AssistantMessage
		for _, message := range evt.Messages {
			if message.Assistant != nil {
				last = message.Assistant
			}
		}
		if last == nil {
			return nil
		}
		if last.StopReason == ai.StopReasonError {
			_, _ = fmt.Fprintln(os.Stderr, "member says: the run failed")
		} else if out := clihook.Stdout(); out != nil {
			for _, block := range last.Content {
				if text, ok := block.(ai.TextContent); ok {
					_, _ = fmt.Fprintf(out, "member: %s\n", strings.TrimSpace(text.Text))
				}
			}
		}
		if code, err := strconv.Atoi(os.Getenv(clihookExitEnv)); err == nil {
			clihook.SetExitCode(code)
		}
		return nil
	})
	return nil
}

type clihookRun struct {
	stdout, stderr string
	exit           int
}

// runClihookChild runs the command line as a program whose fused member registered the named hook.
func runClihookChild(t *testing.T, hook string, env []string, args ...string) clihookRun {
	t.Helper()
	home := t.TempDir()
	command := exec.CommandContext(t.Context(), os.Args[0], append([]string{"-test.run=^TestClihookChildProgram$", "--"}, args...)...)
	command.Dir = t.TempDir()
	command.Env = append(os.Environ(), "HOME="+home, "USERPROFILE="+home, "PIG_HOME="+filepath.Join(home, "pig"), "PIG_CODING_AGENT_DIR="+filepath.Join(home, "agent"),
		"PIG_TEST_FAUX=1", "PIG_OFFLINE=1", clihookChildEnv+"="+hook)
	command.Env = append(command.Env, env...)
	var stdout, stderr bytes.Buffer
	command.Stdout, command.Stderr = &stdout, &stderr
	run := clihookRun{}
	if err := command.Run(); err != nil {
		var exit *exec.ExitError
		if !errors.As(err, &exit) {
			t.Fatalf("%s %v: %v", hook, args, err)
		}
		run.exit = exit.ExitCode()
	}
	run.stdout, run.stderr = stdout.String(), stderr.String()
	return run
}

// printArgs is a print run of the test provider that answers prompt (reply with exactly: ok) or, for any other prompt, fails with `test-faux: unhandled request`.
func printArgs(mode, prompt string) []string {
	return []string{"--offline", "--no-session", "--model", "test-faux/faux-1", "--mode", mode, "-p", prompt}
}

const clihookAnswer = "reply with exactly: ok"
