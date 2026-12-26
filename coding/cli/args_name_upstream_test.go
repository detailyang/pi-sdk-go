package cli

import (
	"testing"
)

func BenchmarkParseFlagsEndOfOptions(b *testing.B) {
	args := []string{"--provider", "anthropic", "--model", "claude-sonnet", "--print", "--thinking", "high", "--", "@prompt.md", "- Do the task"}
	for b.Loop() {
		_ = parseArgs(args)
	}
}
