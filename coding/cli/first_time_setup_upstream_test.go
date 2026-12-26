//go:build linux

package cli

import (
	"context"
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"syscall"
	"testing"
	"time"

	"golang.org/x/sys/unix"

	"github.com/Pi-in-Go/PiG/internal/codingagent"
	"github.com/Pi-in-Go/PiG/internal/codingagent/tools"
	"github.com/Pi-in-Go/PiG/internal/testbudget"
)

// A completed interactive Provider turn proves startup did not wait for setup input. The trace is only a readiness barrier, not the acceptance assertion.
func firstTimeStartupShowsSetup(t *testing.T, binary string, experimental, custom, existing bool) bool {
	t.Helper()
	root := t.TempDir()
	home, cwd := filepath.Join(root, "home"), filepath.Join(root, "project")
	agentDir := filepath.Join(home, codingagent.CONFIG_DIR_NAME, "agent")
	if custom {
		agentDir = filepath.Join(root, "custom-agent")
	}
	for _, dir := range []string{home, cwd, agentDir} {
		if err := os.MkdirAll(dir, 0o755); err != nil {
			t.Fatal(err)
		}
	}
	settings := filepath.Join(agentDir, "settings.json")
	if existing {
		if err := os.WriteFile(settings, []byte("{}"), 0o600); err != nil {
			t.Fatal(err)
		}
	} else if _, err := os.Stat(settings); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("expected no settings.json: %v", err)
	}
	env := slices.DeleteFunc(os.Environ(), func(value string) bool {
		name, _, _ := strings.Cut(value, "=")
		return slices.Contains([]string{"HOME", "PIG_HOME", "XDG_CONFIG_HOME", "PI_HOME", "PIG_CODING_AGENT_DIR", "PI_CODING_AGENT_DIR", "PI_PACKAGE_DIR", "PIG_USE_PI_DIRS", "PI_EXPERIMENTAL", "PIG_TEST_FAUX", "PIG_TEST_FAUX_SCENARIO", "PIG_STARTUP_TRACE", "PIG_OFFLINE", "PI_OFFLINE"}, name)
	})
	env = append(env, "HOME="+home, "PIG_TEST_FAUX=1", "PIG_TEST_FAUX_SCENARIO=parity-basic", "PIG_STARTUP_TRACE=1", "TERM=xterm-256color")
	if experimental {
		env = append(env, "PI_EXPERIMENTAL=1")
	}
	if custom {
		env = append(env, codingagent.ENV_AGENT_DIR+"="+agentDir)
	}
	master, slave := openPTY(t, 40, 160)
	defer master.Close()
	defer slave.Close()
	ctx, cancel := context.WithTimeout(t.Context(), testbudget.Wait(t))
	defer cancel()
	// The reply is found as an output line, which the regular renderer writes; fullscreen is the default since Pi 1.0.0 (settings-manager.ts:1348-1350) and positions rows instead.
	cmd := exec.CommandContext(ctx, binary, "--offline", "--no-extensions", "--no-session", "--model", "test-faux/faux-1", "--tui-mode", "regular")
	cmd.Dir, cmd.Env = cwd, env
	output, diagnostics := &ptyOutput{}, &ptyOutput{}
	cmd.Stdin, cmd.Stdout, cmd.Stderr = slave, slave, diagnostics
	captureCtx, cancelCapture := context.WithCancel(ctx)
	captured := make(chan struct{})
	fd := int(master.Fd())
	go func() {
		defer close(captured)
		buffer := make([]byte, 4096)
		for captureCtx.Err() == nil {
			ready, err := unix.Poll([]unix.PollFd{{Fd: int32(fd), Events: unix.POLLIN}}, 20)
			if errors.Is(err, syscall.EINTR) {
				continue
			}
			if err != nil {
				return
			}
			if ready == 0 {
				continue
			}
			n, err := unix.Read(fd, buffer)
			if n > 0 {
				_, _ = output.Write(buffer[:n])
			}
			if err != nil || n == 0 {
				return
			}
		}
	}()
	defer func() { cancelCapture(); <-captured }()
	if err := cmd.Start(); err != nil {
		t.Fatal(err)
	}
	_ = slave.Close()
	done := make(chan error, 1)
	go func() { defer close(done); done <- cmd.Wait() }()
	defer func() { cancel(); <-done }()
	tick := time.NewTicker(10 * time.Millisecond)
	defer tick.Stop()
	sent := false
	for {
		text := string(tools.StripANSI(output.since(0)))
		stderr := string(diagnostics.since(0))
		for _, marker := range []string{"Pick a theme.", "Opt-in to anonymous usage data sharing?", "skip setup", ", the minimal coding agent."} {
			if strings.Contains(text+stderr, marker) {
				return true
			}
		}
		if !sent && strings.Contains(stderr, "interactive-ready") {
			if _, err := master.Write([]byte("What is 20+22?\r")); err != nil {
				t.Fatal(err)
			}
			sent = true
		}
		if sent {
			for _, line := range strings.FieldsFunc(text, func(r rune) bool { return r == '\r' || r == '\n' }) {
				if strings.TrimSpace(line) == "42" {
					return false
				}
			}
		}
		select {
		case err := <-done:
			t.Fatalf("startup exited before an interactive answer: %v\nstdout=%s\nstderr=%s", err, text, stderr)
		case <-ctx.Done():
			t.Fatalf("startup did not complete an interactive answer without setup input: %v\nstdout=%s\nstderr=%s", ctx.Err(), text, stderr)
		case <-tick.C:
		}
	}
}
