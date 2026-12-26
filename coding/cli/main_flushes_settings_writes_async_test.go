package cli

// pi: packages/coding-agent/src/core/settings-manager.ts

import (
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"testing"
	"time"
)

// flushGatedSettingsStorage is a settings storage whose write waits in entered, then fails with fail or reports stored.
type flushGatedSettingsStorage struct {
	entered func()
	stored  func()
	fail    error
}

func (s *flushGatedSettingsStorage) WithLock(_ string, fn func(current *string) (*string, error)) error {
	next, err := fn(nil)
	if err != nil || next == nil {
		return err
	}
	s.entered()
	if s.fail != nil {
		return s.fail
	}
	s.stored()
	return nil
}

const mainFlushHelper = "PIG_TEST_MAIN_FLUSH_HELPER"

// mainFlushReleaseDelay is how long the gated write is held once the child has started Main: far longer than a faux print run, so a Main that does not wait for the write returns first.
const mainFlushReleaseDelay = 700 * time.Millisecond

// runMainFlushHelper is the child of the two tests below: a setter on another goroutine is writing settings when Main is called, the write is released 700 ms after Main has started, long after a faux print run is done, and the trace file records the order of what happens. A write that failed is recorded for DrainErrors, and the trace says what was recorded after Main returned.
func runMainFlushHelper(t *testing.T, mode string) (trace string, output []byte, err error) {
	t.Helper()
	path := filepath.Join(t.TempDir(), "main-flush.txt")
	command := exec.CommandContext(t.Context(), os.Args[0], "-test.run=^"+t.Name()+"$")
	home := t.TempDir()
	command.Env = append(os.Environ(), mainFlushHelper+"="+mode+":"+path, "HOME="+home, "PIG_CODING_AGENT_DIR="+filepath.Join(home, "agent"), "PIG_TEST_FAUX=1", "PIG_OFFLINE=1")
	output, err = command.CombinedOutput()
	data, readErr := os.ReadFile(path)
	if readErr != nil && !errors.Is(readErr, os.ErrNotExist) {
		t.Fatal(readErr)
	}
	return string(data), output, err
}
