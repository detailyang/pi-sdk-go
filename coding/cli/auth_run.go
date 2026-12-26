package cli

// Ports packages/coding-agent/src/main.ts runAuthCommand: the `auth` command
// dispatch, its output, and its exit codes.

import (
	"context"
	"io"
	"time"
)

const credentialPrintTimeout = 15 * time.Second // upstream: coding-agent/src/main.ts:resolveCredentialForPrint

// authRunEnv is the process state runAuthCommand reads.
type authRunEnv struct {
	// ctx is the process lifetime the commands derive from; the entry point supplies it.
	ctx            context.Context
	stdout, stderr io.Writer
	agentDir       string
	color          bool
}

// authOutput writes the lines of the terminal authentication commands to stdout and stderr.
type authOutput struct{ stdout, stderr io.Writer }
