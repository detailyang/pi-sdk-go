package cli

import (
	"io"
	"os"
	"testing"
)

func captureCLIErrorStderr(t *testing.T, fn func()) string {
	t.Helper()
	r, w, err := os.Pipe()
	if err != nil {
		t.Fatal(err)
	}
	old := os.Stderr
	os.Stderr = w
	done := make(chan string)
	go func() {
		data, _ := io.ReadAll(r)
		done <- string(data)
	}()
	fn()
	os.Stderr = old
	_ = w.Close()
	return <-done
}

// chalk takes its level from stdout (supports-color), whatever stream it writes to: Pi under script(1) prints
// "\x1b[31mError: @file arguments are not supported in RPC mode\x1b[39m" on the terminal, and the plain text when only stdout is
// redirected; FORCE_COLOR=1 colors it with no terminal at all. In a test stdout and stderr are pipes, so only FORCE_COLOR decides.
func TestCLIErrorColorFollowsChalkStdoutLevel(t *testing.T) {
	t.Setenv("FORCE_COLOR", "1")
	if got, want := captureCLIErrorStderr(t, func() { printCLIError("boom") }), "\x1b[31mError: boom\x1b[39m\n"; got != want {
		t.Errorf("FORCE_COLOR=1: got %q, want %q", got, want)
	}
	t.Setenv("FORCE_COLOR", "0")
	if got, want := captureCLIErrorStderr(t, func() { printCLIError("boom") }), "Error: boom\n"; got != want {
		t.Errorf("FORCE_COLOR=0: got %q, want %q", got, want)
	}
}
