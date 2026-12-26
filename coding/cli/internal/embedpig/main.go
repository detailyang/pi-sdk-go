// Command embedpig runs one embedded session on its own standard streams, so the tests of coding/cli that need a process of their own drive the entry
// points an embedding program calls: RunEmbeddedRPC for `--mode rpc` and RunEmbeddedTerminal otherwise. It is test support, not a product.
package main

import (
	"context"
	"fmt"
	"os"
	"os/signal"
	"slices"
	"syscall"

	_ "github.com/Pi-in-Go/PiG/ai/all"
	"github.com/Pi-in-Go/PiG/coding/cli"
	"github.com/Pi-in-Go/PiG/internal/codingagent"
)

func main() {
	if err := run(); err != nil {
		fmt.Fprintln(os.Stderr, "Error:", err)
		os.Exit(1)
	}
}

func run() error {
	args := os.Args[1:]
	cwd, err := os.Getwd()
	if err != nil {
		return err
	}
	agentDir, err := codingagent.ResolveAgentDir()
	if err != nil {
		return err
	}
	ctx, stop := signal.NotifyContext(context.Background(), syscall.SIGTERM, os.Interrupt)
	defer stop()
	cli.SetupEmbedding(cli.EmbedProcess{})
	session := cli.EmbeddedSession{Args: args, CWD: cwd, AgentDir: agentDir, Env: os.Environ(), Stderr: os.Stderr}
	rpc := slices.Contains(args, "--mode=rpc")
	if i := slices.Index(args, "--mode"); i >= 0 && i+1 < len(args) {
		rpc = rpc || args[i+1] == "rpc"
	}
	if rpc {
		session.In, session.Out = os.Stdin, os.Stdout
		return cli.RunEmbeddedRPC(ctx, session)
	}
	session.TTY, err = os.OpenFile("/dev/tty", os.O_RDWR, 0)
	if err != nil {
		return err
	}
	defer func() { _ = session.TTY.Close() }()
	return cli.RunEmbeddedTerminal(ctx, session)
}
