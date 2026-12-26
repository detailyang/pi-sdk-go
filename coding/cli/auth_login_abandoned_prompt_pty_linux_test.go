//go:build linux

package cli

// pi: packages/coding-agent/src/cli/auth-terminal.ts (readSecret and the login's abort, on a pseudo-terminal)

import (
	"context"
	"io"
	"os"
)

// readSecretTerminal asks its secret through readSecret on a pseudo-terminal and prints the login's error lines to the same output, so the order of the two is the
// order of the bytes a user sees.
type readSecretTerminal struct {
	*scriptedTerminal
	slave  *os.File
	cancel context.CancelFunc
	out    *syncBuffer
}

func (t *readSecretTerminal) Error(line string) { _, _ = io.WriteString(t.out, line+"\n") }
