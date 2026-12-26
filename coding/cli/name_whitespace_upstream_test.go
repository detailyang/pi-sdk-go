package cli

import (
	"bytes"
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

func runNameWhitespaceCLI(t *testing.T, bin, name string, extra ...string) (string, string, int) {
	t.Helper()
	root := t.TempDir()
	agentDir := filepath.Join(root, "agent")
	project := filepath.Join(root, "project")
	if err := os.MkdirAll(agentDir, 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(project, 0o700); err != nil {
		t.Fatal(err)
	}
	args := append([]string{"--name", name, "--no-extensions", "--offline"}, extra...)
	command := exec.CommandContext(t.Context(), bin, args...)
	command.Dir = project
	command.Env = append(os.Environ(), "HOME="+root, "PIG_HOME="+root, "PIG_CODING_AGENT_DIR="+agentDir, "PI_CODING_AGENT_DIR="+agentDir, "PIG_USE_PI_DIRS=", "PIG_OFFLINE=1", "PI_OFFLINE=1", "PIG_TEST_FAUX=1", "PIG_TEST_FAUX_SCENARIO=parity-basic", "FORCE_COLOR=0", "NO_COLOR=1")
	command.Stdin = strings.NewReader("{\"type\":\"get_state\",\"id\":\"name-state\"}\n")
	var stdout, stderr bytes.Buffer
	command.Stdout, command.Stderr = &stdout, &stderr
	code := 0
	if err := command.Run(); err != nil {
		var exit *exec.ExitError
		if !errors.As(err, &exit) {
			t.Fatal(err)
		}
		code = exit.ExitCode()
	}
	return stdout.String(), stderr.String(), code
}

// upstream: packages/coding-agent/src/cli/args.ts:parseArgs retains a present empty --name argument for validation in main.
// Pi: packages/coding-agent/src/cli/args.ts:25 (Args.name).
func TestCLINameArgumentPresenceUpstream(t *testing.T) {
	if flags := parseArgs(nil); flags.NameSet {
		t.Fatal("absent --name marked present")
	} else if name, err := sessionNameFromFlags(flags); name != "" || err != nil {
		t.Fatalf("absent --name: name=%q err=%v", name, err)
	}
	for _, option := range []string{"--name", "-n"} {
		for _, tc := range []struct {
			raw, want string
			invalid   bool
		}{
			{"", "", true}, {"\ufeff", "", true}, {"\u0085", "\u0085", false}, {"  Named  ", "Named", false},
		} {
			flags := parseArgs([]string{option, tc.raw})
			if !flags.NameSet || flags.Name != tc.raw || len(flags.Diagnostics) != 0 {
				t.Fatalf("%s %q: %#v", option, tc.raw, flags)
			}
			name, err := sessionNameFromFlags(flags)
			if name != tc.want || (err != nil) != tc.invalid {
				t.Fatalf("%s %q: name=%q err=%v", option, tc.raw, name, err)
			}
		}
	}
}
