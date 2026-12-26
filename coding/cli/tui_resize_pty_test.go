//go:build linux

package cli

import (
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"sync"
	"syscall"
	"testing"
	"time"

	"golang.org/x/sys/unix"

	"github.com/Pi-in-Go/PiG/internal/testbudget"
)

// openPTY allocates a Linux pseudo-terminal pair with the given size.
func openPTY(t *testing.T, rows, cols uint16) (*os.File, *os.File) {
	t.Helper()
	master, err := os.OpenFile("/dev/ptmx", os.O_RDWR|syscall.O_NOCTTY|syscall.O_CLOEXEC, 0)
	if err != nil {
		t.Fatalf("open /dev/ptmx: %v", err)
	}
	if err := unix.IoctlSetPointerInt(int(master.Fd()), unix.TIOCSPTLCK, 0); err != nil {
		t.Fatalf("unlock pseudo-terminal: %v", err)
	}
	number, err := unix.IoctlGetInt(int(master.Fd()), unix.TIOCGPTN)
	if err != nil {
		t.Fatalf("pseudo-terminal number: %v", err)
	}
	slave, err := os.OpenFile(fmt.Sprintf("/dev/pts/%d", number), os.O_RDWR|syscall.O_NOCTTY, 0)
	if err != nil {
		t.Fatalf("open pseudo-terminal slave: %v", err)
	}
	setPTYSize(t, master, rows, cols)
	return master, slave
}

func setPTYSize(t *testing.T, master *os.File, rows, cols uint16) {
	t.Helper()
	if err := unix.IoctlSetWinsize(int(master.Fd()), unix.TIOCSWINSZ, &unix.Winsize{Row: rows, Col: cols}); err != nil {
		t.Fatalf("set pseudo-terminal size: %v", err)
	}
}

// ptyOutput collects everything the child writes to its terminal.
type ptyOutput struct {
	mu      sync.Mutex
	buf     bytes.Buffer
	updated time.Time
}

func (o *ptyOutput) Write(p []byte) (int, error) {
	o.mu.Lock()
	defer o.mu.Unlock()
	o.updated = time.Now()
	return o.buf.Write(p)
}

func (o *ptyOutput) mark() int {
	o.mu.Lock()
	defer o.mu.Unlock()
	return o.buf.Len()
}

func (o *ptyOutput) since(mark int) []byte {
	o.mu.Lock()
	defer o.mu.Unlock()
	return bytes.Clone(o.buf.Bytes()[mark:])
}

// waitQuiet returns once output after mark contains needle and has then stayed
// idle for quiet, or at deadline. Waiting for needle first keeps a pause in a
// slow render on a loaded machine from passing for the end of the render.
func (o *ptyOutput) waitQuiet(mark int, needle []byte, quiet, deadline time.Duration) {
	stop := time.Now().Add(deadline)
	for time.Now().Before(stop) {
		o.mu.Lock()
		idle := bytes.Contains(o.buf.Bytes()[mark:], needle) && time.Since(o.updated) >= quiet
		o.mu.Unlock()
		if idle {
			return
		}
		time.Sleep(20 * time.Millisecond)
	}
}

func writeResizeTestSession(t *testing.T, exchanges int) string {
	t.Helper()
	path := filepath.Join(t.TempDir(), "session.jsonl")
	var lines bytes.Buffer
	encode := func(value any) {
		data, err := json.Marshal(value)
		if err != nil {
			t.Fatal(err)
		}
		lines.Write(data)
		lines.WriteByte('\n')
	}
	encode(map[string]any{"type": "session", "version": 3, "id": "resize-test-session", "timestamp": "2026-09-23T00:00:00Z", "cwd": t.TempDir()})
	var parent any
	for i := range exchanges {
		userID, assistantID := fmt.Sprintf("u%07d", i), fmt.Sprintf("a%07d", i)
		encode(map[string]any{"type": "message", "id": userID, "parentId": parent, "timestamp": "2026-09-23T00:00:01Z", "message": map[string]any{"role": "user", "content": []any{map[string]any{"type": "text", "text": fmt.Sprintf("Question %d", i)}}, "timestamp": 1790000000000 + 2*i}})
		encode(map[string]any{"type": "message", "id": assistantID, "parentId": userID, "timestamp": "2026-09-23T00:00:02Z", "message": map[string]any{
			"role": "assistant", "content": []any{map[string]any{"type": "text", "text": fmt.Sprintf("Answer marker %d.\n\nA second paragraph keeps the transcript taller than the terminal.", i)}},
			"api": "faux", "provider": "test-faux", "model": "faux-1", "stopReason": "stop", "timestamp": 1790000000001 + 2*i,
			"usage": map[string]any{"input": 1, "output": 1, "cacheRead": 0, "cacheWrite": 0, "totalTokens": 2, "cost": map[string]any{"input": 0, "output": 0, "cacheRead": 0, "cacheWrite": 0, "total": 0}},
		}})
		parent = assistantID
	}
	if err := os.WriteFile(path, lines.Bytes(), 0o600); err != nil {
		t.Fatal(err)
	}
	return path
}

func startupResumeCancel(t *testing.T, binary string, env []string, want string) {
	home, agentDir := t.TempDir(), t.TempDir()
	if err := os.WriteFile(filepath.Join(agentDir, "settings.json"), []byte(`{"theme":"dark"}`), 0o600); err != nil {
		t.Fatal(err)
	}
	master, slave := openPTY(t, 35, 100)
	defer func() { _ = master.Close() }()
	defer func() { _ = slave.Close() }()
	cmd := exec.CommandContext(t.Context(), binary, "--no-extensions", "--session-dir", t.TempDir(), "--resume")
	cmd.Dir = t.TempDir()
	cmd.Env = append(slices.Clone(env), "PIG_HOME="+home, "PIG_CODING_AGENT_DIR="+agentDir)
	var stderr bytes.Buffer
	cmd.Stdin, cmd.Stdout, cmd.Stderr = slave, slave, &stderr
	cmd.SysProcAttr = &syscall.SysProcAttr{Setsid: true, Setctty: true}
	if err := cmd.Start(); err != nil {
		t.Fatal(err)
	}
	_ = slave.Close()
	var waitErr error
	exited := make(chan struct{})
	go func() {
		waitErr = cmd.Wait()
		close(exited)
	}()
	t.Cleanup(func() {
		_ = cmd.Process.Kill()
		<-exited
	})
	output := &ptyOutput{}
	copied := make(chan struct{})
	go func() {
		_, _ = io.Copy(output, master)
		close(copied)
	}()
	t.Cleanup(func() {
		_ = master.Close()
		<-copied
	})
	ready := []byte("No sessions in current folder.")
	output.waitQuiet(0, ready, 100*time.Millisecond, testbudget.Wait(t))
	if !bytes.Contains(output.since(0), ready) {
		t.Fatalf("startup picker did not render: %q", output.since(0))
	}
	if _, err := master.WriteString("\x1b"); err != nil {
		t.Fatal(err)
	}
	select {
	case <-exited:
	case <-time.After(testbudget.Wait(t)):
		t.Fatal("Escape did not exit the startup picker")
	}
	<-copied
	if waitErr != nil {
		t.Fatalf("cancel exit = %v, want success; stderr = %q", waitErr, stderr.String())
	}
	if stderr.Len() != 0 {
		t.Errorf("cancel stderr = %q, want empty", stderr.String())
	}
	if !bytes.HasSuffix(output.since(0), []byte(want)) {
		t.Errorf("cancel stdout = %q, want suffix %q", output.since(0), want)
	}
}
