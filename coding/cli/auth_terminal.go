package cli

// Ports packages/coding-agent/src/cli/auth-terminal.ts

import (
	"context"
	"io"

	"github.com/Pi-in-Go/PiG/internal/terminalquestion"
)

// AuthOutput is the output shared by the terminal authentication commands.
type AuthOutput interface {
	Write(line string)
	Error(line string)
}

// LoginTerminal is line-based terminal I/O for `pig auth login`. Prompts fail with the cause of ctx when it ends.
type LoginTerminal interface {
	AuthOutput
	// Interactive reports whether stdin and stdout are a terminal; login prompts need one.
	Interactive() bool
	Question(ctx context.Context, message string) (string, error)
	// Secret reads a line without echoing it.
	Secret(ctx context.Context, message string) (string, error)
	OpenURL(url string)
}

// processLoginTerminal is terminal I/O on stdin and stdout.
type processLoginTerminal struct {
	reader      *terminalquestion.Reader
	output      io.Writer
	onInterrupt func()
}

// secretEntry is the line a secret prompt has collected: the `onData` handler of Pi's readSecret.
type secretEntry struct {
	value []rune
}
