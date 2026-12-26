package cli

// pi: packages/coding-agent/src/cli/agent-dir-arg.ts
// Ports packages/coding-agent/test/agent-dir-arg.test.ts (Pi dd71a6fc7)
// and packages/coding-agent/test/args.test.ts resumeFlags (Pi 145785f0d).

import (
	"reflect"
	"testing"
)

func TestParseArgsResumeFlags(t *testing.T) {
	t.Run("records restriction and resource flags as typed in order", func(t *testing.T) {
		in := []string{
			"-t", "read,grep",
			"--no-extensions",
			"-e", "./ext.ts",
			"--extension", "/abs/other.ts",
			"--skill", "./skills",
			"--append-system-prompt", "Be terse",
			"-na",
		}
		got := parseArgs(in).ResumeFlags
		if !reflect.DeepEqual(got, in) {
			t.Fatalf("ResumeFlags = %v, want %v", got, in)
		}
	})

	t.Run("leaves out session, picker, secret, cosmetic, and message args", func(t *testing.T) {
		got := parseArgs([]string{
			"--model", "sonnet",
			"--thinking", "high",
			"--api-key", "secret",
			"--session", "abc",
			"-c",
			"--offline",
			"--tools", "read",
			"@notes.md",
			"hello",
			"--",
			"--no-tools",
		}).ResumeFlags
		want := []string{"--tools", "read"}
		if !reflect.DeepEqual(got, want) {
			t.Fatalf("ResumeFlags = %v, want %v", got, want)
		}
	})
}
