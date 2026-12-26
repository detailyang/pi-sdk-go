package cli

// pi: packages/coding-agent/src/cli/auth-terminal.ts

// Ports packages/coding-agent/test/auth-terminal.test.ts

import (
	"context"
	"io"
	"testing"

	"github.com/Pi-in-Go/PiG/internal/terminalquestion"
)

func setupAuthTerminal(t *testing.T, input io.Reader) (processLoginTerminal, context.Context, *int) {
	t.Helper()
	ctx, cancel := context.WithCancel(t.Context())
	interrupts := 0
	terminal := processLoginTerminal{
		reader:      terminalquestion.NewReader(input),
		output:      io.Discard,
		onInterrupt: func() { interrupts++; cancel() },
	}
	return terminal, ctx, &interrupts
}
