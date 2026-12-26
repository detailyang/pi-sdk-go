package cli

import (
	"bytes"
	"context"
	"os"
	"testing"

	"github.com/Pi-in-Go/PiG/internal/testbudget"
)

// runPigWithTiming runs print mode with PI_TIMING=env (unset when env is empty) and returns stderr.
func runPigWithTiming(t *testing.T, bin, env string) string {
	t.Helper()
	ctx, cancel := context.WithTimeout(context.Background(), testbudget.Wait(t))
	defer cancel()
	cmd := modePigCommand(ctx, t, bin, t.TempDir(), "-p", "reply with exactly: timed-ok")
	cmd.Env = append(cmd.Env, "PI_TIMING="+env)
	if env == "" {
		cmd.Env = append(cmd.Env, "PI_TIMING=")
	}
	devNull, err := os.Open(os.DevNull)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = devNull.Close() }()
	cmd.Stdin = devNull
	var stdout, stderr bytes.Buffer
	cmd.Stdout, cmd.Stderr = &stdout, &stderr
	if err := cmd.Run(); err != nil {
		t.Fatalf("pig: %v\nstdout: %q\nstderr: %s", err, stdout.String(), stderr.String())
	}
	if stdout.String() != "timed-ok\n" {
		t.Fatalf("stdout = %q, want the reply: timing output belongs on stderr", stdout.String())
	}
	return stderr.String()
}
